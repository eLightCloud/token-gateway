package common

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

var ErrRequestPluginReplyStopped = errors.New("response stopped by request plugin")

type StreamEndReason string

type StreamUpstreamResult string

const (
	StreamEndReasonNone        StreamEndReason = ""
	StreamEndReasonDone        StreamEndReason = "done"
	StreamEndReasonTimeout     StreamEndReason = "timeout"
	StreamEndReasonClientGone  StreamEndReason = "client_gone"
	StreamEndReasonScannerErr  StreamEndReason = "scanner_error"
	StreamEndReasonHandlerStop StreamEndReason = "handler_stop"
	StreamEndReasonEOF         StreamEndReason = "eof"
	StreamEndReasonPanic       StreamEndReason = "panic"
	StreamEndReasonPingFail    StreamEndReason = "ping_fail"
)

const (
	StreamUpstreamResultNone            StreamUpstreamResult = ""
	StreamUpstreamResultUnobserved      StreamUpstreamResult = "unobserved"
	StreamUpstreamResultTerminalSuccess StreamUpstreamResult = "terminal_success"
	StreamUpstreamResultProtocolFailure StreamUpstreamResult = "protocol_failure"
	StreamUpstreamResultUsageMissing    StreamUpstreamResult = "usage_missing"
	StreamUpstreamResultIncompleteEOF   StreamUpstreamResult = "incomplete_eof"
	StreamUpstreamResultScannerError    StreamUpstreamResult = "scanner_error"
	StreamUpstreamResultHandlerError    StreamUpstreamResult = "handler_error"
	StreamUpstreamResultIdleTimeout     StreamUpstreamResult = "idle_timeout"
	StreamUpstreamResultDrainTimeout    StreamUpstreamResult = "drain_timeout"
)

// ResponseOutcome is the protocol-level result of one response, independent of
// how the transport ended. Adaptors mark it from the events they already parse.
type ResponseOutcome string

const (
	ResponseOutcomeUnknown    ResponseOutcome = ""
	ResponseOutcomeCompleted  ResponseOutcome = "completed"
	ResponseOutcomeFailed     ResponseOutcome = "failed"
	ResponseOutcomeIncomplete ResponseOutcome = "incomplete"
	ResponseOutcomeCancelled  ResponseOutcome = "cancelled"
)

const maxStreamErrorEntries = 20

type StreamErrorEntry struct {
	Message   string
	Timestamp time.Time
}

type StreamStatus struct {
	EndReason StreamEndReason
	EndError  error
	endOnce   sync.Once

	mu         sync.Mutex
	Errors     []StreamErrorEntry
	ErrorCount int

	upstreamMu       sync.RWMutex
	upstreamResult   StreamUpstreamResult
	upstreamError    error
	usageComplete    bool
	response         ResponseOutcome
	errorCode        string
	errorType        string
	errorStatus      int
	incompleteReason string
	expectsTerminal  bool

	// noEvent records that the upstream ended the stream without a single data
	// event; nonEventText keeps the start of what it sent instead, and
	// noEventWritten the size of the client response at that point.
	noEvent        bool
	nonEventText   string
	noEventWritten int
}

// StreamOutcome holds classification facts only; upstream messages never
// enter it because they may contain credentials or request content.
type StreamOutcome struct {
	EndReason        StreamEndReason
	HasErrors        bool
	ExpectsTerminal  bool
	Response         ResponseOutcome
	ErrorCode        string
	ErrorType        string
	ErrorStatus      int
	IncompleteReason string
}

func NewStreamStatus() *StreamStatus {
	return &StreamStatus{}
}

func (s *StreamStatus) SetEndReason(reason StreamEndReason, err error) {
	if s == nil {
		return
	}
	s.endOnce.Do(func() {
		s.EndReason = reason
		s.EndError = err
	})
}

func (s *StreamStatus) SetUpstreamResult(result StreamUpstreamResult, err error) {
	if s == nil || result == StreamUpstreamResultNone {
		return
	}
	s.upstreamMu.Lock()
	defer s.upstreamMu.Unlock()
	if s.upstreamResult != StreamUpstreamResultNone &&
		!(s.upstreamResult == StreamUpstreamResultTerminalSuccess && result == StreamUpstreamResultUsageMissing) {
		return
	}
	s.upstreamResult = result
	s.upstreamError = err
}

func (s *StreamStatus) GetUpstreamResult() (StreamUpstreamResult, error) {
	if s == nil {
		return StreamUpstreamResultNone, nil
	}
	s.upstreamMu.RLock()
	defer s.upstreamMu.RUnlock()
	return s.upstreamResult, s.upstreamError
}

func (s *StreamStatus) MarkUsageComplete() {
	if s == nil {
		return
	}
	s.upstreamMu.Lock()
	s.usageComplete = true
	s.upstreamMu.Unlock()
}

func (s *StreamStatus) IsUsageComplete() bool {
	if s == nil {
		return false
	}
	s.upstreamMu.RLock()
	defer s.upstreamMu.RUnlock()
	return s.usageComplete
}

// FinalizeUpstreamUsage is called after the upstream reader has stopped.
// Until then an empty result may still be replaced by a protocol terminal.
func (s *StreamStatus) FinalizeUpstreamUsage() StreamUpstreamResult {
	if s == nil {
		return StreamUpstreamResultNone
	}
	s.upstreamMu.Lock()
	defer s.upstreamMu.Unlock()
	switch {
	case s.upstreamResult == StreamUpstreamResultNone && s.EndReason == StreamEndReasonClientGone:
		s.upstreamResult = StreamUpstreamResultUnobserved
		s.upstreamError = errors.New("client disconnected without a recorded upstream stream outcome")
	case s.upstreamResult == StreamUpstreamResultTerminalSuccess && !s.usageComplete:
		s.upstreamResult = StreamUpstreamResultUsageMissing
		s.upstreamError = fmt.Errorf("terminal stream response did not contain complete upstream usage")
	}
	return s.upstreamResult
}

func (s *StreamStatus) RecordError(msg string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ErrorCount++
	if len(s.Errors) < maxStreamErrorEntries {
		s.Errors = append(s.Errors, StreamErrorEntry{
			Message:   msg,
			Timestamp: time.Now(),
		})
	}
}

// RequireTerminal declares that the protocol always ends with an explicit
// terminal event, so a stream that ends without one was cut short.
func (s *StreamStatus) RequireTerminal() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expectsTerminal = true
}

// MarkCompleted, MarkIncomplete and MarkCancelled keep the first terminal seen;
// MarkFailed always wins because an error after completion is still a failure.
func (s *StreamStatus) MarkCompleted() {
	s.markTerminal(ResponseOutcomeCompleted, "")
}

func (s *StreamStatus) MarkIncomplete(reason string) {
	s.markTerminal(ResponseOutcomeIncomplete, reason)
}

func (s *StreamStatus) MarkCancelled() {
	s.markTerminal(ResponseOutcomeCancelled, "")
}

func (s *StreamStatus) markTerminal(outcome ResponseOutcome, incompleteReason string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.response != ResponseOutcomeUnknown {
		return
	}
	s.response = outcome
	s.incompleteReason = incompleteReason
}

// MarkFailed records a protocol failure. Empty details never erase details
// recorded earlier, so a bare error envelope keeps the structured error.
func (s *StreamStatus) MarkFailed(code, errorType string, status int) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.response = ResponseOutcomeFailed
	if code != "" {
		s.errorCode = code
	}
	if errorType != "" {
		s.errorType = errorType
	}
	if status != 0 {
		s.errorStatus = status
	}
}

// MarkNoEvent records that the stream carried no data event, with the start
// of any other text the upstream sent, such as a JSON error body, and the
// size of the client response when the stream ended.
func (s *StreamStatus) MarkNoEvent(nonEventText string, written int) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.noEvent = true
	s.nonEventText = nonEventText
	s.noEventWritten = written
}

// WroteAfterNoEvent reports whether the client response grew after a stream
// without events ended, as when a converting handler closes the client's
// stream with its own final chunk.
func (s *StreamStatus) WroteAfterNoEvent(written int) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.noEvent && written > s.noEventWritten
}

// EndedWithoutEvent reports whether the upstream ended the stream before
// sending a single data event. A client that left first does not count,
// because the upstream may still have been working on the request.
func (s *StreamStatus) EndedWithoutEvent() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.noEvent && s.EndReason != StreamEndReasonClientGone && s.EndReason != StreamEndReasonPingFail
}

// NonEventText returns what the upstream sent outside SSE events in a stream
// that carried none.
func (s *StreamStatus) NonEventText() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.nonEventText
}

func (s *StreamStatus) ResponseOutcome() string {
	if s == nil {
		return ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return string(s.response)
}

func (s *StreamStatus) ResponseFailed() bool {
	return s.ResponseOutcome() == string(ResponseOutcomeFailed)
}

func (s *StreamStatus) OutcomeSnapshot() StreamOutcome {
	if s == nil {
		return StreamOutcome{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.outcomeLocked()
}

// TryOutcomeSnapshot lets optional observers skip a busy stream.
func (s *StreamStatus) TryOutcomeSnapshot() (StreamOutcome, bool) {
	if s == nil {
		return StreamOutcome{}, true
	}
	if !s.mu.TryLock() {
		return StreamOutcome{}, false
	}
	defer s.mu.Unlock()
	return s.outcomeLocked(), true
}

func (s *StreamStatus) outcomeLocked() StreamOutcome {
	return StreamOutcome{
		EndReason:        s.EndReason,
		HasErrors:        s.ErrorCount > 0,
		ExpectsTerminal:  s.expectsTerminal,
		Response:         s.response,
		ErrorCode:        s.errorCode,
		ErrorType:        s.errorType,
		ErrorStatus:      s.errorStatus,
		IncompleteReason: s.incompleteReason,
	}
}

func (s *StreamStatus) HasErrors() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ErrorCount > 0
}

func (s *StreamStatus) TotalErrorCount() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ErrorCount
}

func (s *StreamStatus) IsNormalEnd() bool {
	if s == nil {
		return true
	}
	return s.EndReason == StreamEndReasonDone ||
		s.EndReason == StreamEndReasonEOF ||
		s.EndReason == StreamEndReasonHandlerStop
}

func (s *StreamStatus) Summary() string {
	if s == nil {
		return "StreamStatus<nil>"
	}
	b := &strings.Builder{}
	fmt.Fprintf(b, "reason=%s", s.EndReason)
	if s.EndError != nil {
		fmt.Fprintf(b, " end_error=%q", s.EndError.Error())
	}
	upstreamResult, upstreamErr := s.GetUpstreamResult()
	if upstreamResult != StreamUpstreamResultNone {
		fmt.Fprintf(b, " upstream_result=%s", upstreamResult)
	}
	if upstreamErr != nil {
		fmt.Fprintf(b, " upstream_error=%q", upstreamErr.Error())
	}
	s.mu.Lock()
	if s.ErrorCount > 0 {
		fmt.Fprintf(b, " soft_errors=%d", s.ErrorCount)
	}
	s.mu.Unlock()
	return b.String()
}
