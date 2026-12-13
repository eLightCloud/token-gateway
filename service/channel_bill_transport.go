package service

import (
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/failurereport"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

// ChannelBillHTTPClient wraps one invocation's client without changing its
// transport, redirect policy or retry configuration. SDK retries return here
// individually. net/http retries may call WroteRequest more than once.
type ChannelBillHTTPClient struct {
	Context *gin.Context
	Info    *relaycommon.RelayInfo
	Client  interface {
		Do(*http.Request) (*http.Response, error)
	}
}

func (client ChannelBillHTTPClient) Do(req *http.Request) (*http.Response, error) {
	record := model.DB != nil && client.Info != nil && client.Info.ChannelMeta != nil && (client.Info.IsChannelTest || model.ChannelBillSnapshotEnabled())
	var writes atomic.Int32
	at := time.Now()
	if record {
		trace := &httptrace.ClientTrace{WroteRequest: func(attempt httptrace.WroteRequestInfo) {
			if attempt.Err == nil {
				writes.Add(1)
			}
		}}
		req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	}
	resp, err := failurereport.FromGin(client.Context).DoUpstream(req, client.Client.Do)
	if client.Context != nil {
		// Replace an earlier attempt's identifier even when this attempt has none.
		client.Context.Set(common.UpstreamRequestIdKey, channelBillUpstreamRequestID(resp))
	}
	if !record {
		return resp, err
	}
	count := int(writes.Load())
	if count == 0 && resp != nil {
		count = 1
	}
	for range max(0, count-1) {
		CaptureChannelBillHTTPDispatch(client.Context, client.Info, at, nil, nil)
	}
	if count > 0 {
		CaptureChannelBillHTTPDispatch(client.Context, client.Info, at, resp, err)
	}
	return resp, err
}

func channelBillUpstreamRequestID(response *http.Response) string {
	if response == nil {
		return ""
	}
	for _, header := range []string{common.RequestIdKey, "X-Request-ID", "X-Amzn-RequestId"} {
		if value := common.BoundedUpstreamRequestID(response.Header.Get(header)); value != "" {
			return value
		}
	}
	return ""
}
