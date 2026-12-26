package relay

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const recoveryHistory = `{"model":"claude-opus-5-5","max_tokens":1024,"metadata":{"user_id":"cli-1"},"system":"stay on task","tools":[{"name":"read","input_schema":{"type":"object"}}],"messages":[
{"role":"user","content":"remember 123"},
{"role":"assistant","content":[{"type":"thinking","thinking":"","signature":"old"},{"type":"redacted_thinking","data":"opaque"},{"type":"text","text":"noted"}]},
{"role":"user","content":[{"type":"text","text":"continue","cache_control":{"type":"ephemeral"}}]}`

const recoveryError = "{\"error\":{\"type\":\"invalid_request_error\",\"message\":\"Bedrock Runtime: ValidationException: messages.1.content.0: Invalid `signature` in `thinking` block (request id: example)\"}}"

type claudeRecoveryFixture struct {
	c       *gin.Context
	info    *relaycommon.RelayInfo
	request *dto.ClaudeRequest
	body    common.ReplayableBody
}

func recoveryFixture(t *testing.T, payload string) claudeRecoveryFixture {
	t.Helper()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(payload))
	c.Request.Header.Set("Content-Type", "application/json")
	req := &dto.ClaudeRequest{}
	require.NoError(t, common.UnmarshalJsonStr(payload, req))
	info := &relaycommon.RelayInfo{
		UserId: 5, TokenId: 2, UsingGroup: "test", RelayFormat: types.RelayFormatClaude,
		OriginModelName: req.Model, Request: req,
		ChannelMeta: &relaycommon.ChannelMeta{ChannelType: constant.ChannelTypeAnthropic, ChannelId: 175},
	}
	body, closer, err := relaycommon.NewOutboundJSONBody([]byte(payload))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closer.Close()) })
	return claudeRecoveryFixture{c, info, req, body}
}

func TestClaudeRecoveryPreservesVisibleHistoryAndResumesOnlyMatchingPrefix(t *testing.T) {
	requests := make(chan string, 16)
	var attempts atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		requests <- string(body)
		w.Header().Set("Content-Type", "application/json")
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, recoveryError)
			return
		}
		_, _ = io.WriteString(w, `{"type":"message","role":"assistant","content":[{"type":"text","text":"123"}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":2}}`)
	}))
	defer upstream.Close()
	adapter := GetAdaptor(constant.APITypeAnthropic)
	f := recoveryFixture(t, recoveryHistory+"]}")
	f.info.ChannelBaseUrl = upstream.URL
	rec := claudeRecoveryForHistory(f.info, f.request)
	t.Cleanup(func() { _, _ = claudeRecoveryCache().DeleteMany([]string{rec.key}) })
	resp, err := rec.send(f.c, f.info, adapter, f.body)
	require.Nil(t, err)
	require.Len(t, requests, 2)
	original, retried := <-requests, <-requests
	assert.Equal(t, recoveryHistory+"]}", original)
	assert.JSONEq(t, `[{"type":"text","text":"noted"}]`, gjson.Get(retried, "messages.1.content").Raw)
	for _, field := range []string{"system", "tools", "max_tokens", "metadata", "messages.0", "messages.2"} {
		assert.Equal(t, gjson.Get(original, field).Raw, gjson.Get(retried, field).Raw)
	}
	assert.False(t, f.c.Writer.Written())
	_, err = adapter.DoResponse(f.c, resp, f.info)
	require.Nil(t, err)
	assert.True(t, f.c.Writer.Written())
	rec.stage(f.c)
	CommitClaudeRecovery(f.c, f.info)
	events := service.RequestPolicy(f.c).Events()
	require.Len(t, events, 3)
	assert.Equal(t, "failure", events[0].Decision.Action)
	assert.Equal(t, "claude_recovery_retry", events[1].Decision.Reason)
	assert.Equal(t, "attempt", events[2].Decision.Action)
	next := recoveryHistory + `,{"role":"assistant","content":[{"type":"thinking","signature":"new","thinking":""},{"type":"tool_use","name":"read","input":{},"id":"t1"}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"42"}]}]}`
	for _, scenario := range []string{"same session", "other token", "other history", "other branch", "other session", "other system", "other tools", "disabled"} {
		t.Run(scenario, func(t *testing.T) {
			payload := next
			if scenario == "other history" {
				payload = strings.Replace(payload, "noted", "different", 1)
			}
			if scenario == "other branch" {
				payload = strings.Replace(payload, "continue", "other question", 1)
			}
			if scenario == "other session" {
				payload = strings.Replace(payload, "cli-1", "cli-2", 1)
			}
			if scenario == "other system" {
				payload = strings.Replace(payload, "stay on task", "new instructions", 1)
			}
			if scenario == "other tools" {
				payload = strings.Replace(payload, "read", "other", 1)
			}
			f := recoveryFixture(t, payload)
			f.info.ChannelBaseUrl = upstream.URL
			if scenario == "other token" {
				f.info.TokenId++
			}
			rec := claudeRecoveryForHistory(f.info, f.request)
			if scenario == "disabled" {
				rec = nil
			}
			resp, apiErr := rec.send(f.c, f.info, adapter, f.body)
			require.Nil(t, apiErr)
			defer resp.Body.Close()
			require.Len(t, requests, 1)
			sent := <-requests
			if scenario == "same session" {
				rec.stage(f.c)
				CommitClaudeRecovery(f.c, f.info)
				assert.Equal(t, "claude_recovery_resume", service.RequestPolicy(f.c).Events()[0].Decision.Reason)
				assert.NotContains(t, sent, "old")
				assert.Equal(t, "new", gjson.Get(sent, "messages.3.content.0.signature").Str)
				assert.Equal(t, "42", gjson.Get(sent, "messages.4.content.0.content").Str)
			} else {
				assert.Equal(t, payload, sent)
			}
		})
	}
}

func TestClaudeRecoverySlidingExpiration(t *testing.T) {
	db := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: db.Addr()})
	t.Cleanup(func() { require.NoError(t, client.Close()) })
	store := newClaudeRecoveryStore(client)
	var attempts atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, recoveryError)
			return
		}
		_, _ = io.WriteString(w, `{"type":"message","role":"assistant","content":[{"type":"text","text":"123"}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":2}}`)
	}))
	defer upstream.Close()
	send := func(t *testing.T, payload string) (claudeRecoveryFixture, string) {
		t.Helper()
		f := recoveryFixture(t, payload)
		f.info.ChannelBaseUrl = upstream.URL
		rec := claudeRecoveryForHistory(f.info, f.request)
		rec.store = store
		adapter := GetAdaptor(constant.APITypeAnthropic)
		resp, err := rec.send(f.c, f.info, adapter, f.body)
		require.Nil(t, err)
		_, err = adapter.DoResponse(f.c, resp, f.info)
		require.Nil(t, err)
		rec.stage(f.c)
		return f, store.FullKey(rec.key)
	}

	initial, key := send(t, recoveryHistory+"]}")
	require.False(t, db.Exists(key))
	CommitClaudeRecovery(initial.c, initial.info)
	require.Equal(t, 72*time.Hour, db.TTL(key))
	marker, err := db.Get(key)
	require.NoError(t, err)
	next := recoveryHistory + `,{"role":"assistant","content":"123"},{"role":"user","content":"again"}]}`
	db.FastForward(71 * time.Hour)
	require.Equal(t, time.Hour, db.TTL(key))
	for _, kind := range []string{"different history", "non-success status", "cancelled mid-write", "closed after flush", "incomplete stream", "failed stream", "complete stream", "normal success", "replaced", "expired"} {
		t.Run(kind, func(t *testing.T) {
			require.NoError(t, db.Set(key, marker))
			db.SetTTL(key, time.Hour)
			payload := next
			if kind == "different history" {
				payload = strings.Replace(next, "noted", "changed", 1)
			}
			f, _ := send(t, payload)
			require.Equal(t, time.Hour, db.TTL(key), "reading the record must not renew it")
			wantTTL, wantMarker := time.Hour, marker
			switch kind {
			case "non-success status":
				failed, _ := gin.CreateTestContext(httptest.NewRecorder())
				failed.Status(http.StatusBadGateway)
				f.c.Writer = failed.Writer
			case "cancelled mid-write", "closed after flush":
				ctx, cancel := context.WithCancel(f.c.Request.Context())
				cancel()
				f.c.Request = f.c.Request.WithContext(ctx)
				if kind == "cancelled mid-write" {
					f.c.Writer.Header().Set("Content-Length", "8192")
				} else {
					wantTTL = 72 * time.Hour
				}
			case "incomplete stream", "failed stream", "complete stream":
				f.info.IsStream = true
				s := relaycommon.NewStreamStatus()
				f.info.StreamStatus = s
				s.SetEndReason(relaycommon.StreamEndReasonEOF, nil)
				if kind == "complete stream" {
					s.MarkCompleted()
					wantTTL = 72 * time.Hour
				} else if kind == "failed stream" {
					s.MarkFailed("failed", "stream_error", 500)
				}
			case "normal success":
				wantTTL = 72 * time.Hour
			case "replaced":
				wantMarker = "4:newer"
				require.NoError(t, db.Set(key, wantMarker))
				db.SetTTL(key, time.Hour)
			case "expired":
				db.FastForward(time.Hour)
			}
			CommitClaudeRecovery(f.c, f.info)
			if kind == "expired" {
				assert.False(t, db.Exists(key))
				return
			}
			got, err := db.Get(key)
			require.NoError(t, err)
			assert.Equal(t, wantMarker, got)
			assert.Equal(t, wantTTL, db.TTL(key))
		})
	}
}

func TestClaudeRecoveryWithReturnedToolResults(t *testing.T) {
	const tools = `{"type":"tool_use","id":"t1","name":"read","input":{"ticket":1}},{"type":"tool_use","id":"t2","name":"read","input":{"ticket":2}}`
	const results = `{"type":"tool_result","tool_use_id":"t2","content":"second"},{"type":"tool_result","tool_use_id":"t1","content":"first"}`
	payload := recoveryHistory + `,{"role":"assistant","content":[{"type":"thinking","signature":"opaque"},` + tools + `]}, {"role":"user","content":[` + results + `]}]}`
	f := recoveryFixture(t, payload)
	visible, checkpoint := visibleClaudeHistory(f.body, "", 3, 0)
	require.NotEmpty(t, visible)
	assert.JSONEq(t, "["+tools+"]", gjson.GetBytes(visible, "messages.3.content").Raw)
	assert.JSONEq(t, "["+results+"]", gjson.GetBytes(visible, "messages.4.content").Raw)
	assert.NotContains(t, string(visible), "thinking")
	followUp := strings.TrimSuffix(payload, "]}") + `,{"role":"assistant","content":[{"type":"thinking","signature":"new"},{"type":"text","text":"completed"}]},{"role":"user","content":"what happened?"}]}`
	next := recoveryFixture(t, followUp)
	resumed, _ := visibleClaudeHistory(next.body, checkpoint, 0, 0)
	assert.Equal(t, "new", gjson.GetBytes(resumed, "messages.5.content.0.signature").Str)
	for _, invalid := range []string{
		strings.Replace(payload, results, `{"type":"tool_result","tool_use_id":"t1","content":"only one"}`, 1),
		strings.Replace(payload, `"tool_use_id":"t1"`, `"tool_use_id":"t2"`, 1),
		strings.Replace(payload, `"id":"t2"`, `"id":"t1"`, 1),
	} {
		unsafe := recoveryFixture(t, invalid)
		data, _ := visibleClaudeHistory(unsafe.body, "", 3, 0)
		assert.Nil(t, data)
	}
}

type claudeRecoveryRetryAdaptor struct {
	channel.Adaptor
	attempts int
}

func (a *claudeRecoveryRetryAdaptor) DoRequest(c *gin.Context, _ *relaycommon.RelayInfo, _ io.Reader) (any, error) {
	a.attempts++
	if a.attempts == 1 {
		c.Set(common.UpstreamRequestIdKey, "rejected-attempt")
		return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(recoveryError))}, nil
	}
	return nil, io.ErrClosedPipe
}

func TestClaudeRecoveryRetryUpstreamRequestID(t *testing.T) {
	f := recoveryFixture(t, recoveryHistory+"]}")
	rec := claudeRecoveryForHistory(f.info, f.request)
	adapter := &claudeRecoveryRetryAdaptor{}
	_, apiErr := rec.send(f.c, f.info, adapter, f.body)
	require.NotNil(t, apiErr)
	require.Equal(t, 2, adapter.attempts)
	assert.Empty(t, f.c.GetString(common.UpstreamRequestIdKey))
}

func TestClaudeRecoveryLimits(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		message string
		want    int
	}{
		{"only once", 400, recoveryError, 2},
		{"wrapped Bedrock", 400, strings.Replace(recoveryError, "invalid_request_error", "<nil>", 1), 2},
		{"off", 400, recoveryError, 1},
		{"after stream starts", 400, recoveryError, 1},
		{"HTTP 403", 403, recoveryError, 1},
		{"AWS authorization", 400, `{"error":{"message":"SignatureDoesNotMatch"}}`, 1},
		{"unrelated validation", 400, `{"error":{"message":"invalid max_tokens"}}`, 1},
		{"wrong path", 400, strings.Replace(recoveryError, "messages.1", "messages.9", 1), 1},
		{"no historical thinking", 400, strings.Replace(recoveryError, "content.0", "content.2", 1), 1},
		{"tool loop", 400, recoveryError, 2},
		{"incomplete tool results", 400, recoveryError, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.message)
			}))
			defer upstream.Close()
			payload := recoveryHistory + "]}"
			if tc.name == "tool loop" || tc.name == "incomplete tool results" {
				payload = `{"model":"claude-opus-5-5","messages":[{"role":"user","content":"read"},{"role":"assistant","content":[{"type":"thinking","signature":"opaque"},{"type":"tool_use","id":"t","name":"read","input":{}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"t","content":"done"}]}]}`
				if tc.name == "incomplete tool results" {
					payload = strings.Replace(payload, `"tool_use_id":"t"`, `"tool_use_id":"other"`, 1)
				}
			}
			f := recoveryFixture(t, payload)
			f.info.ChannelBaseUrl = upstream.URL
			if tc.name == "after stream starts" {
				f.info.IsStream = true
				f.info.SendResponseCount = 1
			}
			rec := claudeRecoveryForHistory(f.info, f.request)
			if tc.name == "off" {
				rec = nil
			}
			resp, apiErr := rec.send(f.c, f.info, GetAdaptor(constant.APITypeAnthropic), f.body)
			assert.Nil(t, resp)
			require.NotNil(t, apiErr)
			assert.Equal(t, tc.status, apiErr.StatusCode)
			assert.Equal(t, tc.want, int(calls.Load()))
			if tc.want == 2 {
				assert.Equal(t, "stop", service.DecideRelayRetry(f.c, types.NewOpenAIError(io.EOF, types.ErrorCodeDoRequestFailed, 503), 2).Action)
			}
			assert.False(t, f.c.Writer.Written())
		})
	}
}
