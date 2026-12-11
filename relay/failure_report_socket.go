package relay

import (
	"fmt"

	"github.com/QuantumNous/new-api/pkg/failurereport"
	"github.com/QuantumNous/new-api/relaykit/types"
)

func (s *responsesWSSession) writeBusinessClient(state *responsesWSCallState, kind int, message []byte) error {
	err := s.writeClient(kind, message)
	if err == nil {
		state.report.Message(failurereport.Delivered, kind, message)
	} else {
		state.report.Failure("client_write_failed")
	}
	return err
}

func (s *responsesWSSession) rejectBusinessMessage(kind int, message []byte, eventID, streamID string, apiErr *types.NewAPIError) {
	s.rejectedSequence++
	requestID := fmt.Sprintf("%s-ws-rejected-%d", s.requestID, s.rejectedSequence)
	report := failurereport.Begin(requestID)
	defer report.Finish()
	report.Message(failurereport.Incoming, kind, message)
	report.Failure("websocket_rejected")
	s.sendObservedError(report, requestID, eventID, streamID, apiErr)
}
