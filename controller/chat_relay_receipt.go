package controller

import (
	"bytes"
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

const chatReceiptWriterKey = "chat_receipt_writer"

// GuardChatRelay holds HTTP success until this request's settlement is durable.
// Streaming content passes through immediately, except for the final [DONE].
func GuardChatRelay(c *gin.Context) {
	proof := &service.RelaySettlement{}
	writer := &chatReceiptWriter{
		ResponseWriter: c.Writer,
		header:         c.Writer.Header().Clone(),
		status:         c.Writer.Status(),
		size:           -1,
	}
	c.Request = c.Request.WithContext(service.WithRelaySettlement(c.Request.Context(), proof))
	c.Set(chatReceiptWriterKey, writer)
	helper.HoldOpenAIStreamDone(c, func() { writer.terminal = true })
	c.Writer = writer
	defer func() { c.Writer = writer.ResponseWriter }()
	c.Next()

	// A chargeable empty stream can have only a held [DONE]. It has no
	// earlier write to put the response writer into streaming mode.
	if proof.Durable && writer.terminal && (writer.stream || !writer.Written()) {
		helper.HoldOpenAIStreamDone(c, nil)
		helper.Done(c)
		return
	}
	if writer.stream {
		return
	}
	if !proof.Durable && writer.status >= 200 && writer.status < 300 {
		writer.discard()
		c.Writer = writer
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{
			"type": "new_api_error", "code": "billing_settlement_unavailable", "message": "Billing settlement is unavailable.",
		}})
	}
	writer.release()
}

// settleChatBeforeSuccess runs after the reply plugins have finished writing.
// A log delivery error after a durable settlement leaves the success intact.
func settleChatBeforeSuccess(c *gin.Context) *types.NewAPIError {
	proof := service.RelaySettlementFor(c.Request.Context())
	if proof == nil {
		return nil
	}
	raw, _ := c.Get(chatReceiptWriterKey)
	writer := raw.(*chatReceiptWriter)
	if proof.Commit != nil {
		if err := proof.Commit(); err != nil {
			logger.LogWarn(c, "relay settlement: "+err.Error())
		}
	}
	if proof.Durable {
		return nil
	}
	if !writer.stream {
		writer.discard()
	}
	c.Writer = writer
	return types.NewErrorWithStatusCode(errors.New("Billing settlement is unavailable"), types.ErrorCode("billing_settlement_unavailable"),
		http.StatusServiceUnavailable, types.ErrOptionWithSkipRetry())
}

type chatReceiptWriter struct {
	gin.ResponseWriter
	header   http.Header
	body     bytes.Buffer
	status   int
	size     int
	stream   bool
	terminal bool
}

func (w *chatReceiptWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *chatReceiptWriter) Header() http.Header { return w.header }
func (w *chatReceiptWriter) Status() int         { return w.status }
func (w *chatReceiptWriter) Size() int           { return w.size }
func (w *chatReceiptWriter) Written() bool       { return w.size >= 0 }

func (w *chatReceiptWriter) discard() {
	w.header = w.ResponseWriter.Header().Clone()
	w.status = w.ResponseWriter.Status()
	w.size = -1
	w.body.Reset()
}

func (w *chatReceiptWriter) WriteHeader(status int) {
	if status > 0 && !w.Written() {
		w.status = status
	}
}

func (w *chatReceiptWriter) WriteHeaderNow() {
	if w.Written() {
		return
	}
	w.size = 0
	if w.status == http.StatusOK && strings.HasPrefix(w.header.Get("Content-Type"), "text/event-stream") {
		w.stream = true
		w.copyHeaders()
		w.ResponseWriter.WriteHeader(w.status)
		w.ResponseWriter.WriteHeaderNow()
	}
}

func (w *chatReceiptWriter) Write(data []byte) (int, error) {
	w.WriteHeaderNow()
	if !w.stream {
		_, _ = w.body.Write(data)
	}
	w.size += len(data)
	if w.stream {
		return w.ResponseWriter.Write(data)
	}
	return len(data), nil
}

func (w *chatReceiptWriter) WriteString(data string) (int, error) {
	return w.Write([]byte(data))
}

func (w *chatReceiptWriter) Flush() {
	w.WriteHeaderNow()
	if w.stream {
		w.ResponseWriter.Flush()
	}
}

func (w *chatReceiptWriter) copyHeaders() {
	header := w.ResponseWriter.Header()
	clear(header)
	for name, values := range w.header {
		header[name] = values
	}
}

func (w *chatReceiptWriter) release() {
	w.copyHeaders()
	w.ResponseWriter.WriteHeader(w.status)
	_, _ = w.ResponseWriter.Write(w.body.Bytes())
}
