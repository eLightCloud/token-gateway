package relay

import (
	"github.com/QuantumNous/new-api/pkg/failurereport"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

// EndFailureReportAttempt consumes the protocol outcome before another attempt replaces it.
func EndFailureReportAttempt(capture *failurereport.Capture, stream *relaycommon.StreamStatus, code string) {
	if capture == nil {
		return
	}
	if code != "" {
		capture.EndAttempt(code)
		return
	}
	state, ok := stream.TryOutcomeSnapshot()
	if !ok {
		return
	}
	reason := ""
	switch {
	case state.HasErrors || state.Response == relaycommon.ResponseOutcomeFailed || state.Response == relaycommon.ResponseOutcomeIncomplete:
		reason, code = "stream_failed", state.ErrorCode
	default:
		switch state.EndReason {
		case relaycommon.StreamEndReasonScannerErr,
			relaycommon.StreamEndReasonTimeout, relaycommon.StreamEndReasonPanic, relaycommon.StreamEndReasonPingFail:
			reason = string(state.EndReason)
		case relaycommon.StreamEndReasonEOF, relaycommon.StreamEndReasonHandlerStop:
			if state.ExpectsTerminal && state.Response == relaycommon.ResponseOutcomeUnknown {
				reason = "stream_incomplete"
			}
		}
	}
	if reason != "" {
		// An established stream can fail even if the handler returns nil.
		capture.Failure(reason)
		if code == "" {
			code = reason
		}
	}
	capture.EndAttempt(code)
}
