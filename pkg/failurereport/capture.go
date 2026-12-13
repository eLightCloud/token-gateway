package failurereport

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/constant"
	"github.com/gin-gonic/gin"
)

const (
	Incoming     = "client_request"
	Delivered    = "client_response"
	partLimit    = 256 << 10
	requestLimit = 1 << 20
	memoryLimit  = 128 << 20
	queueLimit   = 64 << 20
	maxParts     = 64
)

type Message struct {
	Kind   int `json:"kind"`
	Length int `json:"length"`
}

type Part struct {
	Direction     string    `json:"direction"`
	Attempt       int       `json:"attempt,omitempty"`
	Channel       int       `json:"channel,omitempty"`
	Status        string    `json:"status"`
	MediaType     string    `json:"media_type,omitempty"`
	HTTPStatus    int       `json:"http_status,omitempty"`
	Observed      int64     `json:"observed"`
	Omitted       int64     `json:"omitted,omitempty"`
	Offset        int64     `json:"offset"`
	Length        int       `json:"length"`
	Head          int       `json:"head,omitempty"`
	Messages      []Message `json:"messages,omitempty"`
	head, tail    []byte
	tailNext      int
	stream        bool
	owner         *Capture
	messageCursor int
	messageBytes  int
	messageRing   bool
}

type AttemptResult struct {
	Number    int    `json:"number"`
	Channel   int    `json:"channel"`
	ErrorCode string `json:"error_code,omitempty"`
}

type Report struct {
	ID          string          `json:"id"`
	Destination string          `json:"destination,omitempty"`
	OperationID string          `json:"operation_id,omitempty"`
	Ended       time.Time       `json:"ended"`
	Failed      bool            `json:"failed"`
	Reasons     []string        `json:"reasons,omitempty"`
	TaskID      string          `json:"task_id,omitempty"`
	Parts       []*Part         `json:"parts"`
	Attempts    []AttemptResult `json:"attempts,omitempty"`
}

const (
	captureIdle int32 = iota
	captureBusy
	captureFinished
)

type Capture struct {
	abandoned                atomic.Bool
	state                    atomic.Int32
	report                   Report
	root                     *destination
	clientIn, clientOut      *Part
	attempt, channel, budget int
	config                   *Settings
	cancelled                bool
	queriedCancelledTask     bool
}

var retained atomic.Int64
var pending atomic.Int64
var dropped atomic.Int64
var admissionMisses atomic.Int64
var storageMisses atomic.Int64
var contentionDrops atomic.Int64
var cancelledRequests atomic.Int64
var recoveredRequests atomic.Int64
var queue = make(chan *Capture, 256)
var readSlots = make(chan struct{}, 4)

type contextKey struct{}

func Attach(ctx context.Context, capture *Capture) context.Context {
	if capture == nil {
		return ctx
	}
	return context.WithValue(ctx, contextKey{}, capture)
}

func From(ctx context.Context) *Capture {
	c, _ := ctx.Value(contextKey{}).(*Capture)
	return c
}

func FromGin(c *gin.Context) *Capture {
	if c == nil || c.Request == nil {
		return nil
	}
	return From(c.Request.Context())
}

func reserve(counter *atomic.Int64, size, limit int64) bool {
	current := counter.Load()
	return current+size <= limit && counter.CompareAndSwap(current, current+size)
}

func Begin(id string) *Capture {
	cfg := configured.Load()
	if cfg == nil || !cfg.canCapture(time.Now()) || !cfg.acceptsNode(localNode()) {
		return nil
	}
	root := active.Load()
	if root == nil || root.path != cfg.Directory || time.Now().Unix() > root.healthyUntil.Load() {
		if ValidID(id) {
			storageMisses.Add(1)
		}
		return nil
	}
	if !ValidID(id) {
		return nil
	}
	if !reserve(&retained, 4096, memoryLimit) {
		admissionMisses.Add(1)
		return nil
	}
	c := &Capture{report: Report{ID: id}, root: root, budget: 4096, config: cfg}
	if cfg.remote != nil {
		c.report.Destination = cfg.remote.destinationID
	}
	c.clientIn = c.part(Incoming)
	return c
}

// tryObserve drops the capture on contention. Combining chunks across an
// unknown gap could misrepresent the text or lose the marker for a media part.
func (c *Capture) tryObserve() bool {
	if c == nil || c.abandoned.Load() || c.config != nil && c.config != configured.Load() {
		return false
	}
	if c.state.CompareAndSwap(captureIdle, captureBusy) {
		return true
	}
	if c.state.Load() == captureBusy && !c.abandoned.Swap(true) {
		contentionDrops.Add(1)
	}
	return false
}

func (c *Capture) endObservation() {
	// Finish can hand the final budget release to the active observer.
	if !c.state.CompareAndSwap(captureBusy, captureIdle) {
		retained.Add(-int64(c.budget))
	}
}

// Replay associates this attempt with the original customer-visible operation.
func (c *Capture) Replay(operationID string) {
	if c.tryObserve() {
		c.report.OperationID = operationID
		c.endObservation()
	}
}

// The caller owns the observation, or is constructing the request before it is shared.
func (c *Capture) part(direction string) *Part {
	p := &Part{Direction: direction, Status: "not_observed", owner: c}
	if c.budget+512 <= requestLimit && len(c.report.Parts) < maxParts && reserve(&retained, 512, memoryLimit) {
		c.budget += 512
		c.report.Parts = append(c.report.Parts, p)
	} else {
		c.report.addReason("capture_limit")
		p.owner = nil
	}
	return p
}

func (r *Report) addReason(reason string) {
	for _, existing := range r.Reasons {
		if existing == reason {
			return
		}
	}
	if len(r.Reasons) < 16 {
		r.Reasons = append(r.Reasons, reason)
	}
}

func (c *Capture) Attempt(index, channel int) {
	if !c.tryObserve() {
		return
	}
	defer c.endObservation()
	c.attempt, c.channel = index+1, channel
}

// EndAttempt records the outcome before a retry can replace the active channel.
func (c *Capture) EndAttempt(code string) {
	if !c.tryObserve() {
		return
	}
	defer c.endObservation()
	if len(code) > 128 {
		code = "upstream_error"
	}
	if c.attempt == 0 {
		return
	}
	attempts := c.report.Attempts
	if n := len(attempts); n > 0 && attempts[n-1].Number == c.attempt {
		if attempts[n-1].ErrorCode == "" && code != "" {
			attempts[n-1].ErrorCode = strings.Clone(code)
		}
		return
	}
	if len(attempts) < 32 {
		c.report.Attempts = append(attempts, AttemptResult{Number: c.attempt, Channel: c.channel, ErrorCode: strings.Clone(code)})
	}
}

func (c *Capture) Failure(reason string) {
	if !c.tryObserve() {
		return
	}
	defer c.endObservation()
	c.report.Failed = true
	c.report.addReason(reason)
}

// Cancelled records an explicit caller cancellation without clearing real failures.
func (c *Capture) Cancelled() {
	if c.tryObserve() {
		c.cancelled = true
		c.endObservation()
	}
}

// Task records a persisted task outcome. Collection queries omit the ID.
func (c *Capture) Task(id string, failed bool, failReason string) {
	if !c.tryObserve() {
		return
	}
	if id != "" && len(id) <= 128 {
		c.report.TaskID = strings.Clone(id)
	}
	if failed && failReason == constant.TaskCancelledFailReason {
		c.queriedCancelledTask = true
	} else if failed {
		c.report.Failed = true
		c.report.addReason("task_failed")
	}
	c.endObservation()
}

func (c *Capture) Finish() {
	c.finish(0, false, false)
}

func (c *Capture) finish(status int, written, cancelled bool) {
	if c == nil {
		return
	}
	switch c.state.Swap(captureFinished) {
	case captureFinished:
		return
	case captureBusy:
		if !c.abandoned.Swap(true) {
			contentionDrops.Add(1)
		}
		return
	}
	cancelled = cancelled || c.cancelled
	if status != 0 {
		c.clientOut.HTTPStatus = status
		if !written && !cancelled {
			c.clientOut.Status = "not_written"
		}
		if status >= 400 && !c.cancelled && !(cancelled && status == http.StatusRequestTimeout) {
			c.report.Failed = true
			c.report.addReason("http_error")
		}
	}
	if (cancelled || c.queriedCancelledTask) && !c.report.Failed {
		cancelledRequests.Add(1)
	}
	c.report.Ended = time.Now().UTC()
	keep := c.config != nil && (c.report.Failed || c.config.Mode == CaptureAll)
	if !c.report.Failed && len(c.report.Attempts) > 1 && c.report.Attempts[0].ErrorCode != "" {
		recoveredRequests.Add(1)
	}
	if keep && !c.abandoned.Load() && configured.Load() == c.config && active.Load() == c.root && reserve(&pending, int64(c.budget), queueLimit) {
		select {
		case queue <- c:
			return
		default:
			pending.Add(-int64(c.budget))
		}
	}
	if keep && !c.abandoned.Load() {
		dropped.Add(1)
	}
	retained.Add(-int64(c.budget))
}

func (p *Part) append(data []byte, contentType string, stream bool, kind int) {
	if len(data) == 0 || !p.owner.tryObserve() {
		return
	}
	p.appendLocked(data, contentType, stream, kind)
	p.owner.endObservation()
}

func (p *Part) appendLocked(data []byte, contentType string, stream bool, kind int) {
	c := p.owner
	if c == nil || len(data) == 0 {
		return
	}
	if p.Observed == 0 {
		p.stream = stream
	}
	p.Observed += int64(len(data))
	if p.MediaType == "" && len(contentType) > 0 && len(contentType) <= 256 {
		p.MediaType, _, _ = mime.ParseMediaType(contentType)
	}
	if kind > 1 || mediaType(p.MediaType) {
		p.Status = "media_skipped"
		return
	}
	if p.Status == "media_skipped" || p.Status == "budget_exceeded" {
		return
	}
	if kind > 0 {
		p.appendMessage(data, kind)
		return
	}
	p.Status = "captured"
	headLimit := partLimit
	if p.stream {
		headLimit = 16 << 10
	}
	take := min(len(data), max(0, headLimit-len(p.head)))
	if !c.grow(&p.head, take, headLimit) {
		p.Status = "budget_exceeded"
		return
	}
	p.head = append(p.head, data[:take]...)
	data = data[take:]
	if len(data) == 0 {
		if p.Observed > int64(len(p.head)+len(p.tail)) {
			p.Status = "truncated"
		}
		return
	}
	if !p.stream || p.Observed > int64(headLimit+64<<10) {
		p.Status = "truncated"
	}
	if !p.stream {
		return
	}
	const tailLimit = 64 << 10
	if !c.grow(&p.tail, min(len(data), tailLimit-len(p.tail)), tailLimit) {
		p.Status = "budget_exceeded"
		return
	}
	if len(data) >= tailLimit {
		p.tail = append(p.tail[:0], data[len(data)-tailLimit:]...)
		p.tailNext = 0
		return
	}
	initial := min(len(data), tailLimit-len(p.tail))
	p.tail = append(p.tail, data[:initial]...)
	data = data[initial:]
	if len(data) > 0 {
		written := copy(p.tail[p.tailNext:], data)
		copy(p.tail, data[written:])
		p.tailNext = (p.tailNext + len(data)) % tailLimit
	}
}

// Keep whole recent socket messages, so a long response still shows its terminal event.
func (p *Part) appendMessage(data []byte, kind int) {
	limit := 64 << 10
	if p.Direction == Incoming {
		limit = partLimit
	}
	if len(data) > limit {
		p.Status = "truncated"
		return
	}
	c := p.owner
	if len(p.Messages) == cap(p.Messages) && len(p.Messages) < 256 && !c.growMessages(p) {
		p.Status = "budget_exceeded"
		return
	}
	if !p.messageRing && (p.messageBytes+len(data) > limit || len(p.Messages) >= 256) {
		if !c.grow(&p.head, limit-len(p.head), limit) {
			p.Status = "budget_exceeded"
			return
		}
		p.head = p.head[:limit]
		p.messageRing = true
	}
	if p.messageRing {
		drop := 0
		for p.messageBytes+len(data) > limit || len(p.Messages)-drop >= 256 {
			p.messageBytes -= p.Messages[drop].Length
			drop++
		}
		p.Messages = p.Messages[:copy(p.Messages, p.Messages[drop:])]
		position := p.messageCursor % limit
		written := copy(p.head[position:], data)
		copy(p.head, data[written:])
	} else {
		if !c.grow(&p.head, len(data), limit) {
			p.Status = "budget_exceeded"
			return
		}
		p.head = append(p.head, data...)
	}
	p.messageCursor = (p.messageCursor + len(data)) % limit
	p.messageBytes += len(data)
	p.Messages = append(p.Messages, Message{Kind: kind, Length: len(data)})
	p.Status = "captured"
	if int64(p.messageBytes) != p.Observed {
		p.Status = "truncated"
	}
}

func (c *Capture) grow(buffer *[]byte, add, limit int) bool {
	needed := len(*buffer) + add
	old := cap(*buffer)
	if needed <= old {
		return true
	}
	size := min(limit, max(4096, old*2, needed))
	// A sizeable SSE frame will fill the small head in a few writes. Avoid
	// growing and recopying that buffer on each flush.
	if old == 0 && limit == 16<<10 && needed >= limit/4 {
		size = limit
	}
	if c.budget+size > requestLimit || !reserve(&retained, int64(size), memoryLimit) {
		return false
	}
	next := make([]byte, len(*buffer), size)
	copy(next, *buffer)
	*buffer = next
	c.budget += size - old
	retained.Add(-int64(old))
	return true
}

func (c *Capture) growMessages(p *Part) bool {
	old := cap(p.Messages)
	size := max(8, old*2)
	if c.budget+size*16 > requestLimit || !reserve(&retained, int64(size*16), memoryLimit) {
		return false
	}
	next := make([]Message, len(p.Messages), size)
	copy(next, p.Messages)
	p.Messages = next
	c.budget += (size - old) * 16
	retained.Add(-int64(old * 16))
	return true
}

func mediaType(kind string) bool {
	return strings.HasPrefix(kind, "image/") || strings.HasPrefix(kind, "audio/") ||
		strings.HasPrefix(kind, "video/") || strings.HasPrefix(kind, "multipart/") ||
		kind == "application/octet-stream" || kind == "application/vnd.amazon.eventstream"
}

type observedBody struct {
	io.ReadCloser
	part        *Part
	contentType string
	stream      bool
}

func (b observedBody) Read(buf []byte) (int, error) {
	n, err := b.ReadCloser.Read(buf)
	if n > 0 {
		b.part.append(buf[:n], b.contentType, b.stream, 0)
	}
	if err != nil {
		b.finishRead(err)
	}
	return n, err
}

// A body can be present on the transport but return no bytes when read.
func (b observedBody) finishRead(err error) {
	p := b.part
	c := p.owner
	if !c.tryObserve() {
		return
	}
	defer c.endObservation()
	if errors.Is(err, io.EOF) {
		if p.Observed == 0 {
			p.Status = "no_body"
		}
		return
	}
	// An upstream read error may be recovered by a subsequent relay attempt.
	// Only the final relay outcome decides whether to keep those exchanges.
	if p.Direction == Incoming && !errors.Is(err, context.Canceled) {
		c.report.Failed = true
		c.report.addReason(p.Direction + "_read_failed")
	}
	if p.Observed == 0 {
		p.Status = "read_failed"
	} else if p.Status == "captured" {
		p.Status = "truncated"
	}
}

func (c *Capture) Message(direction string, kind int, data []byte) {
	if !c.tryObserve() {
		return
	}
	var chosen *Part
	for i := len(c.report.Parts) - 1; i >= 0; i-- {
		p := c.report.Parts[i]
		if p.Direction == direction {
			chosen = p
			break
		}
	}
	if chosen == nil {
		chosen = c.part(direction)
		chosen.Attempt, chosen.Channel = c.attempt, c.channel
	}
	chosen.appendLocked(data, "application/json", true, kind)
	c.endObservation()
}

type responseWriter struct {
	gin.ResponseWriter
	c *Capture
}

func (w *responseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *responseWriter) Write(data []byte) (int, error) {
	n, err := w.ResponseWriter.Write(data)
	w.observe(data[:n], err)
	return n, err
}

func (w *responseWriter) WriteString(data string) (int, error) {
	n, err := w.ResponseWriter.WriteString(data)
	w.observe([]byte(data[:n]), err)
	return n, err
}

func (w *responseWriter) observe(data []byte, err error) {
	if !w.c.tryObserve() {
		return
	}
	defer w.c.endObservation()
	part := w.c.clientOut
	kind := part.MediaType
	if kind == "" {
		kind = w.Header().Get("Content-Type")
	}
	part.appendLocked(data, kind, strings.HasPrefix(kind, "text/event-stream"), 0)
	if err != nil && !errors.Is(err, context.Canceled) {
		w.c.report.Failed = true
		w.c.report.addReason("client_write_failed")
	}
}

func ObserveHTTP(ctx *gin.Context, id string) {
	if From(ctx.Request.Context()) != nil {
		ctx.Next()
		return
	}
	c := Begin(id)
	if c == nil {
		ctx.Next()
		return
	}
	c.clientOut = c.part(Delivered)
	ctx.Request = ctx.Request.WithContext(Attach(ctx.Request.Context(), c))
	body := ctx.Request.Body
	if body == nil || body == http.NoBody {
		c.clientIn.Status = "no_body"
	} else {
		c.clientIn.Status = "not_read"
		ctx.Request.Body = observedBody{body, c.clientIn, ctx.GetHeader("Content-Type"), false}
	}
	w := &responseWriter{ResponseWriter: ctx.Writer, c: c}
	ctx.Writer = w
	ctx.Set(httpReportWriterKey, w)
	completed := false
	defer func() {
		if !completed {
			// Existing recovery renders the response before it seals the report.
			c.Failure("gateway_panic")
			return
		}
		FinishHTTP(ctx)
	}()
	ctx.Next()
	completed = true
}

const httpReportWriterKey = "failure_report_http_writer"

// FinishHTTP seals only the capture owned by this Gin context, after the
// final response or an existing recovery handler has written it.
func FinishHTTP(ctx *gin.Context) {
	value, exists := ctx.Get(httpReportWriterKey)
	w, _ := value.(*responseWriter)
	if !exists || w == nil {
		return
	}
	ctx.Set(httpReportWriterKey, nil)
	w.c.finish(w.Status(), w.Written(), errors.Is(ctx.Request.Context().Err(), context.Canceled))
}
