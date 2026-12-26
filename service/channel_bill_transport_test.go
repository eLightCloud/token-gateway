package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type channelBillFixtureClient func(*http.Request) (*http.Response, error)

func (fixture channelBillFixtureClient) Do(request *http.Request) (*http.Response, error) {
	return fixture(request)
}

func TestChannelBillHTTPDispatchRecordsObservedAttempts(t *testing.T) {
	prior := model.DB
	fixture, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	model.DB = fixture
	sqlDB, err := fixture.DB()
	require.NoError(t, err)
	t.Cleanup(func() { model.DB = prior; require.NoError(t, sqlDB.Close()) })

	var upstreamCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamCalls.Add(1)
		w.Header().Set("X-Amzn-RequestId", "wire-attempt")
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	newClient := func(client interface {
		Do(*http.Request) (*http.Response, error)
	}) (ChannelBillHTTPClient, *gin.Context) {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 7}, IsChannelTest: true}
		return ChannelBillHTTPClient{Context: c, Client: client, Info: info}, c
	}
	request, err := http.NewRequest(http.MethodPost, server.URL, nil)
	require.NoError(t, err)

	actual, c := newClient(server.Client())
	response, err := actual.Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	raw, _ := c.Get(channelBillTestDispatch)
	recorded := raw.([]model.ChannelBillAttempt)
	require.Len(t, recorded, 1)
	assert.Equal(t, "upstream_error", recorded[0].Outcome)
	assert.Equal(t, "wire-attempt", recorded[0].Upstream)

	for _, tc := range []struct {
		name                     string
		oneAPI, standard, amazon []string
		want                     string
	}{
		{"three competing IDs", []string{"one", "other"}, []string{"standard"}, []string{"aws"}, "one"},
		{"empty OneAPI falls back to standard", []string{""}, []string{"standard"}, []string{"aws"}, "standard"},
		{"later OneAPI value wins", []string{"", "one"}, []string{"standard"}, []string{"aws"}, "one"},
		{"invalid OneAPI and repeated standard", []string{strings.Repeat("x", 129)}, []string{"", "standard"}, []string{"aws"}, "standard"},
		{"invalid and empty IDs fall back to Amazon", []string{"\xff"}, []string{""}, []string{"", "aws"}, "aws"},
		{"empty retry clears previous ID", []string{""}, []string{""}, []string{""}, ""},
		{"missing retry IDs clear previous ID", nil, nil, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := make(http.Header)
			for _, value := range tc.oneAPI {
				headers.Add("x-OnEaPi-ReQuEsT-iD", value)
			}
			for _, value := range tc.standard {
				headers.Add("X-Request-ID", value)
			}
			for _, value := range tc.amazon {
				headers.Add("X-Amzn-RequestId", value)
			}
			client, ctx := newClient(channelBillFixtureClient(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Header: headers, Body: http.NoBody}, nil
			}))
			ctx.Set(common.UpstreamRequestIdKey, "previous-attempt")
			resp, err := client.Do(request)
			require.NoError(t, err)
			attempts, _ := ctx.Get(channelBillTestDispatch)
			require.IsType(t, []model.ChannelBillAttempt{}, attempts)
			records := attempts.([]model.ChannelBillAttempt)
			require.Len(t, records, 1)
			assert.Equal(t, tc.want, records[0].Upstream)
			assert.Equal(t, tc.want, ctx.GetString(common.UpstreamRequestIdKey))

			IOCopyBytesGracefully(ctx, resp, []byte("{}"))
			assert.Equal(t, tc.want, ctx.GetString(common.UpstreamRequestIdKey))
			assert.Nil(t, ctx.Writer.Header().Values("X-Oneapi-Request-Id"))
		})
	}

	t.Run("paused snapshots still retain failed diagnostics", func(t *testing.T) {
		const option = operation_setting.ChannelBillSnapshotOptionKey
		common.OptionMapRWMutex.Lock()
		wasNil := common.OptionMap == nil
		if wasNil {
			common.OptionMap = make(map[string]string)
		}
		previous, exists := common.OptionMap[option]
		common.OptionMap[option] = "false"
		common.OptionMapRWMutex.Unlock()
		t.Cleanup(func() {
			common.OptionMapRWMutex.Lock()
			defer common.OptionMapRWMutex.Unlock()
			if wasNil {
				common.OptionMap = nil
			} else if exists {
				common.OptionMap[option] = previous
			} else {
				delete(common.OptionMap, option)
			}
		})
		require.NoError(t, fixture.AutoMigrate(&model.ChannelBillAttempt{}, &model.ChannelBillDay{}))
		failed, diagnostic := newClient(server.Client())
		resp, err := failed.Do(request)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		FinishChannelBillTest(diagnostic, failed.Info, 99, time.Now(), false, 0, 0, nil)
		var registered model.ChannelBillAttempt
		require.NoError(t, fixture.Where("actor_id = ?", 99).First(&registered).Error)
		assert.Equal(t, "upstream_error", registered.Outcome)
	})

	for _, table := range []string{"channel_bill_attempts", "channel_bill_cost_evidences"} {
		t.Run("replays the same dispatch after a write failure in "+table, func(t *testing.T) {
			originalLogDir := *common.LogDir
			*common.LogDir = t.TempDir()
			t.Cleanup(func() { *common.LogDir = originalLogDir })
			require.NoError(t, fixture.AutoMigrate(&model.ChannelBillAttempt{}, &model.ChannelBillCostEvidence{}, &model.ChannelBillDay{}))
			before := upstreamCalls.Load()
			enqueued, diagnostic := newClient(server.Client())
			response, err := enqueued.Do(request)
			require.NoError(t, err)
			require.NoError(t, response.Body.Close())
			raw, _ := diagnostic.Get(channelBillTestDispatch)
			attempt := raw.([]model.ChannelBillAttempt)[0]
			var writes atomic.Int32
			callback := "fail_diagnostic_delivery"
			require.NoError(t, fixture.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
				if tx.Statement.Table == table {
					writes.Add(1)
					_ = tx.AddError(errors.New("injected write failure"))
				}
			}))
			cost := &model.ChannelBillCost{Source: "provider", Currency: "USD", Original: "0.012", Reference: "vendor-original"}
			FinishChannelBillTest(diagnostic, enqueued.Info, 99, time.Now(), false, 0, 0, cost)
			require.NoError(t, fixture.Callback().Create().Remove(callback))
			require.EqualValues(t, 1, writes.Load())
			var count int64
			require.NoError(t, fixture.Model(&model.ChannelBillAttempt{}).Where("id = ?", attempt.ID).Count(&count).Error)
			assert.Zero(t, count)
			dir := channelBillDiagnosticRetryDir()
			files, err := os.ReadDir(dir)
			require.NoError(t, err)
			require.Len(t, files, 1)
			assert.Equal(t, attempt.ID+".json", files[0].Name())

			replayChannelBillDiagnosticRetries(t.Context(), fixture, dir)
			replayChannelBillDiagnosticRetries(t.Context(), fixture, dir)
			assert.Equal(t, before+1, upstreamCalls.Load())
			files, err = os.ReadDir(dir)
			require.NoError(t, err)
			assert.Empty(t, files)
			var stored model.ChannelBillAttempt
			require.NoError(t, fixture.First(&stored, "id = ?", attempt.ID).Error)
			assert.Equal(t, "wire-attempt", stored.Upstream)
			assert.Equal(t, "upstream_error", stored.Outcome)
			assert.Equal(t, 1, stored.CostRevision)
			history, err := model.ReadChannelBillCostHistory(t.Context(), attempt.ID)
			require.NoError(t, err)
			require.Len(t, history, 1)
			assert.Contains(t, history[0].Payload, "vendor-original")
		})
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	actual, c = newClient(server.Client())
	_, err = actual.Do(request.WithContext(cancelled))
	require.ErrorIs(t, err, context.Canceled)
	_, exists := c.Get(channelBillTestDispatch)
	assert.False(t, exists)

	// Go can emit more than one successful write for the same Do call.
	replayed, c := newClient(channelBillFixtureClient(func(request *http.Request) (*http.Response, error) {
		trace := httptrace.ContextClientTrace(request.Context())
		trace.WroteRequest(httptrace.WroteRequestInfo{})
		trace.WroteRequest(httptrace.WroteRequestInfo{Err: errors.New("write failed")})
		trace.WroteRequest(httptrace.WroteRequestInfo{})
		return nil, context.DeadlineExceeded
	}))
	_, err = replayed.Do(request)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	raw, _ = c.Get(channelBillTestDispatch)
	recorded = raw.([]model.ChannelBillAttempt)
	require.Len(t, recorded, 2)
	assert.NotEqual(t, recorded[0].ID, recorded[1].ID)
	assert.Equal(t, "response_unknown", recorded[1].Outcome)

	client, c := newClient(channelBillFixtureClient(func(request *http.Request) (*http.Response, error) {
		response := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody}
		response.Header.Set("X-Request-Id", "settled-attempt")
		return response, nil
	}))
	c.Set(common.UpstreamRequestIdKey, "previous-attempt")
	_, err = client.Do(request)
	require.NoError(t, err)
	assert.Equal(t, "settled-attempt", c.GetString(common.UpstreamRequestIdKey))
	client.Client = channelBillFixtureClient(func(*http.Request) (*http.Response, error) {
		return nil, context.DeadlineExceeded
	})
	_, err = client.Do(request)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Empty(t, c.GetString(common.UpstreamRequestIdKey))

	var calls atomic.Int32
	bedrock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			w.Header().Set("X-Amzn-RequestId", "throttled-attempt")
			w.Header().Set("X-Amzn-Errortype", "ThrottlingException")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"message":"throttled"}`)
			return
		}
		w.Header().Set("X-Amzn-RequestId", "successful-attempt")
		_, _ = io.WriteString(w, `{}`)
	}))
	defer bedrock.Close()
	actual, c = newClient(bedrock.Client())
	sdk := bedrockruntime.New(bedrockruntime.Options{
		Region:       "us-east-1",
		BaseEndpoint: aws.String(bedrock.URL),
		Credentials:  credentials.NewStaticCredentialsProvider("fixture-key", "fixture-secret", ""),
		HTTPClient:   actual,
		Retryer: retry.NewStandard(func(options *retry.StandardOptions) {
			options.MaxAttempts = 2
			options.Backoff = retry.BackoffDelayerFunc(func(int, error) (time.Duration, error) { return 0, nil })
		}),
	})
	_, err = sdk.InvokeModel(t.Context(), &bedrockruntime.InvokeModelInput{
		ModelId: aws.String("example-model"), ContentType: aws.String("application/json"), Body: []byte(`{}`),
	})
	require.NoError(t, err)
	raw, _ = c.Get(channelBillTestDispatch)
	recorded = raw.([]model.ChannelBillAttempt)
	require.Len(t, recorded, 2)
	assert.Equal(t, "throttled-attempt", recorded[0].Upstream)
	assert.Equal(t, "upstream_error", recorded[0].Outcome)
	assert.Equal(t, "successful-attempt", recorded[1].Upstream)
	assert.Equal(t, "response", recorded[1].Outcome)
}

func TestChannelTestProviderCostUsesOriginalOpenRouterResponse(t *testing.T) {
	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeOpenRouter}}
	for _, tc := range []struct {
		name, host, payload, want string
		stream                    bool
	}{
		{name: "JSON decimals", host: "openrouter.ai", payload: `{"id":"gen-one","usage":{"cost":2.5e-8}}`, want: "0.000000025"},
		{name: "explicit zero", host: "openrouter.ai", payload: `{"id":"gen-one","usage":{"cost":0}}`, want: "0"},
		{name: "cost not supplied", host: "openrouter.ai", payload: `{"id":"gen-one","usage":{"cost":null}}`},
		{name: "other host rejected", host: "example.invalid", payload: `{"id":"gen-one","usage":{"cost":1}}`},
		{name: "unfinished stream is pending", host: "openrouter.ai", stream: true, payload: "data: {\"id\":\"gen-three\",\"usage\":{\"cost\":0.02}}\n\n"},
		{name: "chat stream final usage", host: "openrouter.ai", stream: true, payload: "data: {\"id\":\"gen-three\",\"usage\":{\"cost\":0.02}}\n\ndata: [DONE]\n\n", want: "0.02"},
		{name: "terminal response", host: "eu.openrouter.ai", stream: true, payload: "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"gen-two\",\"usage\":{\"cost\":0.015}}}\n\n", want: "0.015"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info.IsStream = tc.stream
			response := &http.Response{StatusCode: http.StatusOK, Request: &http.Request{URL: &url.URL{Scheme: "https", Host: tc.host}},
				Body: io.NopCloser(strings.NewReader(tc.payload))}
			read := ObserveChannelTestProviderCost(info, response)
			raw, err := io.ReadAll(response.Body)
			require.NoError(t, err)
			assert.Equal(t, tc.payload, string(raw))
			if read == nil {
				require.Empty(t, tc.want)
				return
			}
			got := read()
			if tc.want == "" {
				assert.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			assert.Equal(t, tc.want, got.Original)
			assert.Equal(t, "provider", got.Source)
			assert.Equal(t, "USD", got.Currency)
		})
	}
}
