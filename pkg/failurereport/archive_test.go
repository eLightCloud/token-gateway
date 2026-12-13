package failurereport

import (
	"bufio"
	"bytes"
	"context"
	"hash/crc64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
	"github.com/gin-gonic/gin"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

func isolateArchiveIO(t *testing.T) {
	t.Helper()
	body, maintenance := archiveIO, maintenanceIO
	archiveIO, maintenanceIO = rate.NewLimiter(rate.Inf, 0), rate.NewLimiter(rate.Inf, 0)
	t.Cleanup(func() { archiveIO, maintenanceIO = body, maintenance })
}

func testArchiveSpace(string) (used, free, inodes uint64) {
	return 1 << 30, 7 << 30, 10000
}

func TestFailureReportCaptureAndExpiry(t *testing.T) {
	isolateArchiveIO(t)
	path, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	cfg := &Settings{Mode: CaptureErrors, Directory: path, MaxMiB: 4}
	dest := &destination{path: path, readSpace: testArchiveSpace}
	require.True(t, dest.maintain(cfg, true, time.Now().UTC()))
	configured.Store(cfg)
	active.Store(dest)
	t.Cleanup(func() { active.Store(nil); configured.Store(nil); dest.resetDirectory() })

	id := common.NewRequestId()
	operationID := common.NewRequestId()
	original := `{ "prompt": "hello", "response_format": "b64_json" }`
	forwarded := `{"model":"provider-model","prompt":"hello"}`
	rejected := `{"error":{"message":"invalid model"}}`
	final := "gateway failure\n"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		payload, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Equal(t, forwarded, string(payload))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, rejected)
	}))
	defer upstream.Close()
	engine := gin.New()
	engine.POST("/relay", func(c *gin.Context) { ObserveHTTP(c, id) }, func(c *gin.Context) {
		storage, err := common.GetBodyStorage(c)
		require.NoError(t, err)
		body, err := storage.Bytes()
		require.NoError(t, err)
		assert.Equal(t, original, string(body))
		copy(body, `{"rewritten":true}`) // A later handler can edit the same storage in place.
		common.CleanupBodyStorage(c)
		capture := FromGin(c)
		capture.Replay(operationID)
		capture.Attempt(0, 17)
		req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, upstream.URL, strings.NewReader(forwarded))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		resp, err := capture.DoUpstream(req, upstream.Client().Do)
		require.NoError(t, err)
		payload, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		assert.Equal(t, rejected, string(payload))
		capture.EndAttempt("bad_response")
		c.String(503, final)
	})
	request := httptest.NewRequest(http.MethodPost, "/relay", strings.NewReader(original))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	assert.Equal(t, 503, recorder.Code)
	assert.Equal(t, final, recorder.Body.String())
	var capture *Capture
	select {
	case capture = <-queue:
	default:
		t.Fatal("failure was not queued")
	}
	t.Cleanup(func() { retained.Add(-int64(capture.budget)); pending.Add(-int64(capture.budget)) })
	require.True(t, dest.save(cfg, &capture.report))
	f, report, start, err := openTestSpool(dest, id, capture.report.Ended)
	require.NoError(t, err)
	defer f.Close()
	assert.Equal(t, []AttemptResult{{Number: 1, Channel: 17, ErrorCode: "bad_response"}}, report.Attempts)
	expected := map[string]string{Incoming: original, UpstreamRequest: forwarded, UpstreamResponse: rejected, Delivered: final}
	require.Len(t, report.Parts, len(expected))
	for _, part := range report.Parts {
		got, err := io.ReadAll(io.NewSectionReader(f, start+part.Offset, int64(part.Length)))
		require.NoError(t, err)
		assert.Equal(t, expected[part.Direction], string(got), part.Direction)
		assert.Equal(t, "captured", part.Status)
		if part.Direction == UpstreamRequest || part.Direction == UpstreamResponse {
			assert.Equal(t, 1, part.Attempt)
			assert.Equal(t, 17, part.Channel)
		}
		if part.Direction == UpstreamResponse {
			assert.Equal(t, http.StatusBadRequest, part.HTTPStatus)
		}
		delete(expected, part.Direction)
	}
	assert.Empty(t, expected)
	_, _, err = readHeaderAtStart(f, id, report.Ended.Add(retention))
	require.ErrorIs(t, err, os.ErrNotExist)
	require.NoError(t, f.Close())
	assert.Equal(t, operationID, report.OperationID)
	archiveIO = rate.NewLimiter(0, 0) // A saturated data I/O budget must still permit expiry maintenance.
	_, _, _, err = openTestSpool(dest, operationID, report.Ended)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.True(t, dest.maintain(cfg, true, report.Ended.Add(retention-time.Nanosecond)))
	require.FileExists(t, f.Name())
	require.True(t, dest.maintain(cfg, true, report.Ended.Add(retention)))
	_, err = os.Stat(f.Name())
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.Zero(t, dest.files)
}

func TestFailureReportUpstreamRetryKeepsBodiesSeparate(t *testing.T) {
	capture := &Capture{}
	t.Cleanup(func() { retained.Add(-int64(capture.budget)) })
	capture.Attempt(0, 17)
	req, err := http.NewRequest(http.MethodPost, "https://example.invalid", strings.NewReader("first"))
	require.NoError(t, err)
	resp, err := capture.DoUpstream(req, func(r *http.Request) (*http.Response, error) {
		assert.EqualValues(t, 5, r.ContentLength)
		require.NotNil(t, r.GetBody)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		assert.Equal(t, "first", string(body))
		require.NoError(t, r.Body.Close())
		return &http.Response{StatusCode: 502, Body: io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))}, nil
	})
	require.NoError(t, err)
	_, err = io.ReadAll(resp.Body)
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.NoError(t, resp.Body.Close())
	capture.EndAttempt("bad_response")

	capture.Attempt(1, 21)
	next, err := http.NewRequest(http.MethodGet, "https://example.invalid", http.NoBody)
	require.NoError(t, err)
	resp, err = capture.DoUpstream(next, func(r *http.Request) (*http.Response, error) {
		assert.Equal(t, http.NoBody, r.Body)
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": {"text/event-stream; charset=utf-8"}},
			Body:       io.NopCloser(strings.NewReader("data: [DONE]\n\n")),
		}, nil
	})
	require.NoError(t, err)
	_, err = io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	capture.EndAttempt("")
	assert.False(t, capture.report.Failed)
	parts := capture.report.Parts
	require.Len(t, parts, 4)
	assert.Equal(t, "first", string(parts[0].head))
	assert.Equal(t, "read_failed", parts[1].Status)
	assert.Equal(t, 17, parts[1].Channel)
	assert.Equal(t, "no_body", parts[2].Status)
	assert.Equal(t, 2, parts[3].Attempt)
	assert.Equal(t, 21, parts[3].Channel)
	assert.Equal(t, "data: [DONE]\n\n", string(parts[3].head))
}

func openTestSpool(dest *destination, id string, ended time.Time) (*os.File, *Report, int64, error) {
	root, err := dest.open(false)
	if err != nil {
		return nil, nil, 0, err
	}
	defer root.Close()
	name := filepath.Join(ended.Truncate(bucketWidth).Format(bucketFormat), id+spoolSuffix)
	file, err := openRegular(root, name)
	if err != nil {
		return nil, nil, 0, err
	}
	report, offset, err := readHeaderAtStart(file, id, time.Now())
	if err != nil {
		_ = file.Close()
		return nil, nil, 0, err
	}
	return file, report, offset, nil
}

func readHeaderAtStart(f *os.File, id string, now time.Time) (*Report, int64, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	return DecodeArchive(f, info.Size(), id, now)
}

func TestFailureReportDistinguishesEmptyUnreadAndInterruptedBodies(t *testing.T) {
	for _, tc := range []struct {
		name, status, text string
		read               bool
		body               io.Reader
		readErr            error
	}{
		{name: "unread", status: "not_read"},
		{name: "empty EOF", status: "no_body", read: true},
		{name: "read error", status: "read_failed", read: true, body: iotest.ErrReader(io.ErrUnexpectedEOF), readErr: io.ErrUnexpectedEOF},
		{name: "partial read", status: "truncated", read: true, body: io.MultiReader(strings.NewReader("client fragment"), iotest.ErrReader(io.ErrUnexpectedEOF)), text: "client fragment", readErr: io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &Capture{}
			t.Cleanup(func() { retained.Add(-int64(c.budget)) })
			part := c.part(Incoming)
			part.Status = "not_read"
			source := tc.body
			if source == nil {
				source = strings.NewReader("")
			}
			body := observedBody{ReadCloser: io.NopCloser(source), part: part, contentType: "text/plain"}
			if tc.read {
				data, err := io.ReadAll(body)
				require.ErrorIs(t, err, tc.readErr)
				assert.Equal(t, tc.text, string(data))
			}
			assert.Equal(t, tc.status, part.Status)
			assert.Equal(t, tc.text, string(part.head))
		})
	}
}

func TestFailureReportKeepsSocketTerminalAndSkipsMedia(t *testing.T) {
	capture := &Capture{}
	for range 350 {
		capture.Message(Delivered, 1, bytes.Repeat([]byte("a"), 1024))
	}
	terminal := []byte(`{"type":"response.failed"}`)
	capture.Message(Delivered, 1, terminal)
	capture.Message(Incoming, 2, []byte{0, 1})
	t.Cleanup(func() { retained.Add(-int64(capture.budget)) })
	require.Len(t, capture.report.Parts, 2)
	stream, media := capture.report.Parts[0], capture.report.Parts[1]
	stream.seal()
	media.seal()
	assert.Equal(t, "truncated", stream.Status)
	assert.True(t, bytes.HasSuffix(stream.head, terminal))
	require.NotEmpty(t, stream.Messages)
	assert.Equal(t, len(terminal), stream.Messages[len(stream.Messages)-1].Length)
	assert.Equal(t, "media_skipped", media.Status)
	assert.Zero(t, media.Length)
}

func TestFailureReportQuotaPausesAndKeepsUnexpiredRecords(t *testing.T) {
	isolateArchiveIO(t)
	path, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	cfg := &Settings{Mode: CaptureErrors, Directory: path, MaxMiB: 1}
	dest := &destination{path: path, readSpace: testArchiveSpace}
	t.Cleanup(dest.resetDirectory)
	root, err := dest.open(true)
	require.NoError(t, err)
	defer root.Close()
	now := time.Now().UTC()
	oldBucket := now.Add(-time.Hour).Truncate(bucketWidth).Format(bucketFormat)
	newBucket := now.Truncate(bucketWidth).Format(bucketFormat)
	oldFile := filepath.Join(oldBucket, common.NewRequestId()+".bin")
	newFile := filepath.Join(newBucket, common.NewRequestId()+".bin")
	require.NoError(t, root.Mkdir(oldBucket, 0700))
	require.NoError(t, root.Mkdir(newBucket, 0700))
	payload := make([]byte, 512<<10)
	require.NoError(t, root.WriteFile(oldFile, payload, 0600))
	require.NoError(t, root.WriteFile(newFile, payload, 0600))
	require.False(t, dest.maintain(cfg, true, now))
	_, err = root.Stat(oldFile)
	require.NoError(t, err)
	_, err = root.Stat(newFile)
	require.NoError(t, err)
	assert.Equal(t, int64(2*len(payload)), dest.bytes)
}

func TestFailureReportPreservesTruncatedUTF8Stream(t *testing.T) {
	capture := &Capture{}
	part := capture.part(Delivered)
	payload := []byte(strings.Repeat("中文", 28000) + "\nevent: error\n")
	for start := 0; start < len(payload); start += 809 {
		part.append(payload[start:min(start+809, len(payload))], "text/event-stream", true, 0)
	}
	t.Cleanup(func() { retained.Add(-int64(capture.budget)) })
	part.seal()
	assert.Equal(t, "truncated", part.Status)
	assert.Equal(t, payload[:16<<10], part.head)
	assert.Equal(t, payload[len(payload)-(64<<10):], part.tail)
	assert.Positive(t, part.Omitted)
}

func TestFailureReportChangingResponseTypePreservesWrites(t *testing.T) {
	for _, length := range []int{(16 << 10) - 1, 16 << 10, (16 << 10) + 1} {
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		c := &Capture{}
		c.clientOut = c.part(Delivered)
		writer := &responseWriter{ResponseWriter: ctx.Writer, c: c}
		initial := strings.Repeat("text ", length/5) + strings.Repeat("x", length%5)
		writer.Header().Set("Content-Type", "text/plain")
		_, err := writer.WriteString(initial)
		require.NoError(t, err)
		writer.Header().Set("Content-Type", "text/event-stream")
		_, err = writer.WriteString("data: next\n\n")
		require.NoError(t, err)
		writer.Flush()
		writer.Header().Set("Content-Type", "application/json")
		_, err = writer.Write([]byte("last"))
		require.NoError(t, err)
		assert.True(t, recorder.Flushed)
		assert.Equal(t, initial+"data: next\n\nlast", recorder.Body.String())
		assert.Equal(t, recorder.Body.Bytes(), c.clientOut.head)
		retained.Add(-int64(c.budget))
	}
}

func TestFailureReportKeepsOriginalJSONButSkipsKnownBinary(t *testing.T) {
	c := &Capture{}
	t.Cleanup(func() { retained.Add(-int64(c.budget)) })
	body := `{"image_url":"data:image/png;base64,YQ=="}`
	text := c.part(Incoming)
	text.append([]byte(body), "application/json", false, 0)
	text.seal()
	assert.Equal(t, body, string(text.head))
	binary := c.part(Delivered)
	binary.append([]byte{0, 1, 2}, "image/png", false, 0)
	binary.seal()
	assert.Equal(t, "media_skipped", binary.Status)
	assert.Zero(t, binary.Length)
}

func TestFailureReportDirectoryHasOneWriter(t *testing.T) {
	isolateArchiveIO(t)
	path, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	cfg := &Settings{Mode: CaptureErrors, Directory: path, MaxMiB: 1}
	owner := &destination{path: path, readSpace: testArchiveSpace}
	other := &destination{path: path, readSpace: testArchiveSpace}
	t.Cleanup(owner.resetDirectory)
	t.Cleanup(other.resetDirectory)
	require.True(t, owner.maintain(cfg, true, time.Now().UTC()))
	require.False(t, other.maintain(cfg, true, time.Now().UTC()))
	owner.resetDirectory()
	require.True(t, other.maintain(cfg, true, time.Now().UTC()))
}

func TestFailureReportSharedArchiveSeparatesNodes(t *testing.T) {
	isolateArchiveIO(t)
	path, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	cfg := &Settings{Mode: CaptureErrors, Directory: path, MaxMiB: 8, Nodes: "edge-a, edge-b"}
	configured.Store(cfg)
	t.Cleanup(func() { configured.Store(nil) })
	for _, name := range []string{"edge-a", "edge-b", ""} {
		d := &destination{path: path, nodeDir: nodeDirectory(name), readSpace: testArchiveSpace}
		t.Cleanup(d.resetDirectory)
		now := time.Now().UTC()
		require.True(t, d.maintain(cfg, true, now))
		r := Report{ID: common.NewRequestId(), Ended: now, Failed: true}
		require.True(t, d.save(cfg, &r))
		file, _, _, err := openTestSpool(d, r.ID, now)
		require.NoError(t, err)
		require.NoError(t, file.Close())
	}
}

func TestFailureReportStorageRejectsSymlinksAndLowInodes(t *testing.T) {
	isolateArchiveIO(t)
	path, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	now := time.Now().UTC()
	cfg := &Settings{Mode: CaptureErrors, Directory: path, MaxMiB: 8}
	d := &destination{path: path, readSpace: testArchiveSpace}
	require.True(t, d.maintain(cfg, true, now))
	configured.Store(cfg)
	t.Cleanup(func() { configured.Store(nil); d.resetDirectory() })
	r := Report{ID: common.NewRequestId(), Ended: now, Failed: true}
	require.True(t, d.save(cfg, &r))
	file, _, _, err := openTestSpool(d, r.ID, now)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	outside := filepath.Join(t.TempDir(), "unrelated")
	require.NoError(t, os.Rename(file.Name(), outside))
	require.NoError(t, os.Symlink(outside, file.Name()))
	_, _, _, err = openTestSpool(d, r.ID, now)
	require.ErrorIs(t, err, os.ErrPermission)
	d.readSpace = func(string) (uint64, uint64, uint64) { return 10 << 20, 100 << 20, 129 }
	r.ID = common.NewRequestId()
	assert.False(t, d.save(cfg, &r))
	assert.FileExists(t, outside)
}

func TestFailureReportQueueFullPreservesForwarding(t *testing.T) {
	isolateArchiveIO(t)
	path, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	cfg := &Settings{Mode: CaptureErrors, Directory: path, MaxMiB: 8}
	d := &destination{path: path, readSpace: testArchiveSpace}
	require.True(t, d.maintain(cfg, true, time.Now().UTC()))
	configured.Store(cfg)
	active.Store(d)
	before := dropped.Load()
	t.Cleanup(func() {
		for len(queue) > 0 {
			c := <-queue
			retained.Add(-int64(c.budget))
			pending.Add(-int64(c.budget))
		}
		dropped.Store(before)
		active.Store(nil)
		configured.Store(nil)
		d.resetDirectory()
	})
	engine := gin.New()
	engine.Use(func(c *gin.Context) { ObserveHTTP(c, common.NewRequestId()) })
	engine.GET("/failed", func(c *gin.Context) { c.String(http.StatusBadGateway, "upstream failure") })
	engine.GET("/stream", func(c *gin.Context) {
		c.Header("Content-Type", "text/event-stream")
		_, _ = c.Writer.WriteString("data: ready\n\n")
		c.Writer.Flush()
		_, _ = c.Writer.WriteString("data: [DONE]\n\n")
	})
	for range cap(queue) + 1 {
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/failed", nil))
		assert.Equal(t, http.StatusBadGateway, recorder.Code)
		assert.Equal(t, "upstream failure", recorder.Body.String())
	}
	assert.Equal(t, before+1, dropped.Load())
	for _, enabled := range []bool{true, false} {
		if !enabled {
			active.Store(nil)
		}
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/stream", nil))
		assert.True(t, recorder.Flushed)
		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, "data: ready\n\ndata: [DONE]\n\n", recorder.Body.String())
	}
}

func TestFailureReportContentionPreservesFlushAndReleasesBudget(t *testing.T) {
	before := retained.Load()
	c := &Capture{}
	c.clientOut = c.part(Delivered)
	c.Failure("stream_failed")
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	writer := &responseWriter{ResponseWriter: ctx.Writer, c: c}
	require.True(t, c.tryObserve())
	// Hold the capture lock across the actual write and flush. The client
	// must still get the complete SSE frame before the lock is released.
	written := make(chan error, 1)
	go func() {
		_, err := writer.WriteString("data: ready\n\n")
		writer.Flush()
		c.Finish()
		written <- err
	}()
	var err error
	select {
	case err = <-written:
		c.endObservation()
	case <-time.After(time.Second):
		c.endObservation()
		<-written
		t.Fatal("the archive lock blocked an SSE flush")
	}
	require.NoError(t, err)
	assert.True(t, recorder.Flushed)
	assert.Equal(t, "data: ready\n\n", recorder.Body.String())
	c.Finish()
	assert.Empty(t, queue)
	assert.Equal(t, before, retained.Load())
}

func TestFailureReportCaptureModesAndDiskWatermark(t *testing.T) {
	isolateArchiveIO(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	const volume = 1 << 30
	used := uint64(volume / 2)
	dest := &destination{path: dir, readSpace: func(string) (uint64, uint64, uint64) { return used, volume - used, 1024 }}
	now := time.Now().UTC()
	cfg := &Settings{Mode: CaptureErrors, Directory: dir, MaxMiB: 8}
	configured.Store(cfg)
	active.Store(dest)
	require.True(t, dest.maintain(cfg, true, now))
	t.Cleanup(func() { active.Store(nil); configured.Store(nil); dest.resetDirectory() })

	for _, tc := range []struct {
		mode                           CaptureMode
		status                         int
		cancelled, priorFailure, store bool
		queryCancelledTask             bool
	}{
		{mode: CaptureOff, status: 503},
		{mode: CaptureErrors, status: 200},
		{mode: CaptureErrors, status: 503, store: true},
		{mode: CaptureErrors, status: 408, store: true},
		{mode: CaptureErrors, status: 408, cancelled: true},
		{mode: CaptureErrors, status: 408, cancelled: true, priorFailure: true, store: true},
		{mode: CaptureErrors, status: 200, queryCancelledTask: true},
		{mode: CaptureErrors, status: 200, queryCancelledTask: true, priorFailure: true, store: true},
		{mode: CaptureErrors, status: 500, queryCancelledTask: true, store: true},
		{mode: CaptureAll, status: 200, store: true},
		{mode: CaptureAll, status: 503, store: true},
	} {
		cfg.Mode = tc.mode
		engine := gin.New()
		id := common.NewRequestId()
		ctx, cancel := context.WithCancel(context.Background())
		engine.GET("/", func(c *gin.Context) { ObserveHTTP(c, id) }, func(c *gin.Context) {
			if tc.priorFailure {
				FromGin(c).Failure("stream_failed")
			}
			if tc.queryCancelledTask {
				FromGin(c).Task("", true, "cancelled")
			}
			if tc.cancelled {
				cancel()
			}
			c.String(tc.status, "fixture")
		})
		before := cancelledRequests.Load()
		out := httptest.NewRecorder()
		engine.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx))
		cancel()
		assert.Equal(t, tc.status, out.Code)
		if !tc.store {
			assert.Empty(t, queue)
			if tc.cancelled || tc.queryCancelledTask {
				assert.Equal(t, before+1, cancelledRequests.Load())
			}
			continue
		}
		require.Len(t, queue, 1)
		captured := <-queue
		pending.Add(-int64(captured.budget))
		retained.Add(-int64(captured.budget))
		assert.Equal(t, tc.status >= 400 || tc.priorFailure, captured.report.Failed)
		if tc.queryCancelledTask {
			assert.NotContains(t, captured.report.Reasons, "task_failed")
		}
	}
	cfg.Mode = CaptureErrors
	// A write must notice external disk growth even before the next directory scan.
	used = 4 * volume / 5
	r := &Report{ID: common.NewRequestId(), Ended: now, Failed: true}
	misses := storageMisses.Load()
	require.False(t, dest.save(cfg, r))
	assert.Nil(t, Begin(r.ID))
	assert.Equal(t, misses+1, storageMisses.Load())
	assert.Zero(t, dest.files)
	assert.False(t, dest.maintain(cfg, true, now))
	active.Store(nil)
	require.Nil(t, Begin(common.NewRequestId()))
	assert.Equal(t, misses+2, storageMisses.Load())
	cfg.Mode = CaptureOff
	require.Nil(t, Begin(r.ID))
	cfg.Mode, cfg.Nodes = CaptureErrors, "non-participating-node"
	require.Nil(t, Begin(r.ID))
	assert.Equal(t, misses+2, storageMisses.Load())
	cfg.Nodes = ""
	active.Store(dest)
	used = volume / 2
	require.True(t, dest.maintain(cfg, true, now))
	require.True(t, dest.save(cfg, r))
	file, _, _, err := openTestSpool(dest, r.ID, now)
	require.NoError(t, err)
	require.NoError(t, file.Close())
}

func TestDisconnectedCaptureNodeStopsBeforeOSSCanChange(t *testing.T) {
	isolateArchiveIO(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	original := Settings{Mode: CaptureErrors, Directory: dir, MaxMiB: 4, OSS: OSSSettings{
		Region: "cn-hangzhou", Endpoint: "https://oss-cn-hangzhou-internal.aliyuncs.com", Bucket: "original-bucket",
	}}
	now := time.Now()
	lastRead := now.Add(-configValidity)
	original.Publish(lastRead)
	snapshot := configured.Load()
	dest := &destination{path: dir, readSpace: testArchiveSpace}
	require.True(t, dest.maintain(snapshot, true, now))
	active.Store(dest)
	t.Cleanup(func() { active.Store(nil); configured.Store(nil); dest.resetDirectory() })

	id := common.NewRequestId()
	assert.Nil(t, Begin(id))
	assert.True(t, NeedsConfigRefresh(now))
	report := &Report{ID: id, Ended: now.UTC(), Destination: snapshot.remote.destinationID}
	assert.False(t, dest.save(snapshot, report))
	stopped := original
	stopped.Mode = CaptureOff
	require.NoError(t, stopped.ApplyStorageTransition(original, lastRead))
	assert.GreaterOrEqual(t, stopped.OSSChangeAfter, now.Add(retention).Unix())

	original.Publish(now)
	require.NotSame(t, snapshot, configured.Load())
	snapshot = configured.Load()
	active.Store(dest)
	original.Publish(now)
	require.Same(t, snapshot, configured.Load())
	assert.False(t, NeedsConfigRefresh(now))
	c := Begin(id)
	require.NotNil(t, c)
	c.Failure("stream_failed")
	stopped.Publish(now)
	original.Publish(now)
	active.Store(dest)
	c.Finish()
	assert.Empty(t, queue)
	assert.True(t, dest.save(configured.Load(), report))
}

func BenchmarkFailureReportStream(b *testing.B) {
	input := strings.Repeat("request ", 2<<10)
	event := "data: " + strings.Repeat("answer ", 1<<10) + "\n\n"
	for _, mode := range []string{"disabled", "enabled"} {
		b.Run(mode, func(b *testing.B) {
			if mode == "enabled" {
				path, err := filepath.EvalSymlinks(b.TempDir())
				require.NoError(b, err)
				cfg := &Settings{Mode: CaptureErrors, Directory: path, MaxMiB: 8}
				d := &destination{path: path}
				require.True(b, d.maintain(cfg, true, time.Now().UTC()))
				configured.Store(cfg)
				active.Store(d)
				b.Cleanup(func() { active.Store(nil); configured.Store(nil); d.resetDirectory() })
			}
			engine := gin.New()
			id := common.NewRequestId()
			engine.POST("/stream", func(c *gin.Context) { ObserveHTTP(c, id) }, func(c *gin.Context) {
				_, _ = common.GetBodyStorage(c)
				common.CleanupBodyStorage(c)
				c.Header("Content-Type", "text/event-stream")
				for range 4 {
					_, _ = c.Writer.WriteString(event)
					c.Writer.Flush()
				}
			})
			b.ReportAllocs()
			for b.Loop() {
				engine.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/stream", strings.NewReader(input)))
			}
		})
	}
}

// BenchmarkFailureReportConcurrentSSE measures client-visible flushes over
// loopback while one in sixteen requests also queues a failed attempt.
func BenchmarkFailureReportConcurrentSSE(b *testing.B) {
	frame := "data: " + strings.Repeat("x", 4096) + "\n\n"
	for _, mode := range []string{"disabled", "enabled"} {
		b.Run(mode, func(b *testing.B) {
			if mode == "enabled" {
				path, err := filepath.EvalSymlinks(b.TempDir())
				require.NoError(b, err)
				settings, err := common.Marshal(Settings{Mode: CaptureErrors, Directory: path, MaxMiB: 64})
				require.NoError(b, err)
				Start()
				Configure(string(settings))
				b.Cleanup(func() { Configure(`{"enabled":false}`) })
				require.Eventually(b, func() bool {
					c := Begin(common.NewRequestId())
					c.Finish()
					return c != nil
				}, 5*time.Second, 10*time.Millisecond)
			}
			engine := gin.New()
			engine.Use(func(c *gin.Context) { ObserveHTTP(c, common.NewRequestId()) })
			var served atomic.Uint64
			engine.GET("/stream", func(c *gin.Context) {
				report := FromGin(c)
				if served.Add(1)%16 == 0 {
					report.Attempt(0, 1)
					report.Failure("stream_failed")
				}
				c.Header("Content-Type", "text/event-stream")
				for range 4 {
					_, _ = c.Writer.WriteString(frame)
					c.Writer.Flush()
				}
			})
			server := httptest.NewServer(engine)
			defer server.Close()
			client := server.Client()
			client.Timeout = 5 * time.Second
			var index atomic.Int64
			first, gap, total := make([]time.Duration, b.N), make([]time.Duration, b.N), make([]time.Duration, b.N)
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					i := index.Add(1) - 1
					start := time.Now()
					resp, err := client.Get(server.URL + "/stream")
					if err != nil {
						b.Error(err)
						return
					}
					reader := bufio.NewReader(resp.Body)
					previous := start
					for n := range 4 {
						line, err := reader.ReadString('\n')
						separator, sepErr := reader.ReadByte()
						if err != nil || sepErr != nil || line != frame[:len(frame)-1] || separator != '\n' || resp.StatusCode != http.StatusOK {
							_ = resp.Body.Close()
							b.Errorf("incomplete SSE frame %d, status %d", n, resp.StatusCode)
							return
						}
						now := time.Now()
						if n == 0 {
							first[i] = now.Sub(start)
						} else {
							gap[i] = max(gap[i], now.Sub(previous))
						}
						previous = now
					}
					total[i] = previous.Sub(start)
					_, err = io.Copy(io.Discard, resp.Body)
					_ = resp.Body.Close()
					if err != nil {
						b.Error(err)
						return
					}
				}
			})
			b.StopTimer()
			if mode == "enabled" {
				require.Eventually(b, func() bool { return pending.Load() == 0 }, 5*time.Second, time.Millisecond)
			}
			for name, samples := range map[string][]time.Duration{"first": first, "gap": gap, "total": total} {
				slices.Sort(samples)
				b.ReportMetric(float64(samples[(len(samples)*95-1)/100])/1e3, name+"-p95-us")
				b.ReportMetric(float64(samples[(len(samples)*99-1)/100])/1e3, name+"-p99-us")
			}
		})
	}
}

func TestFailureReportRecoversSpoolAndDeletesOnlyAfterVerifiedUpload(t *testing.T) {
	isolateArchiveIO(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	cfg := &Settings{Mode: CaptureErrors, Directory: dir, MaxMiB: 8}
	writer := &destination{path: dir, nodeDir: nodeDirectory("old-container-name"), readSpace: testArchiveSpace}
	now := time.Now().UTC()
	require.True(t, writer.maintain(cfg, true, now))
	oldConfig := configured.Swap(cfg)
	t.Cleanup(func() { configured.Store(oldConfig); writer.resetDirectory() })
	rejectID, id := common.NewRequestId(), common.NewRequestId()
	require.True(t, writer.save(cfg, &Report{ID: rejectID, Ended: now, Failed: true}))
	body := []byte(`{"stream":true,"prompt":"customer original"}`)
	report := &Report{ID: id, Ended: now, Failed: true, Parts: []*Part{
		{Direction: Incoming, Status: "captured", MediaType: "application/json", head: body, Observed: int64(len(body))},
	}}
	require.True(t, writer.save(cfg, report))
	damagedID := common.NewRequestId()
	bucket := now.Truncate(bucketWidth).Format(bucketFormat)
	staging, err := writer.open(false)
	require.NoError(t, err)
	require.NoError(t, staging.WriteFile(filepath.Join(bucket, damagedID+spoolSuffix), []byte("damaged"), 0600))
	temp := filepath.Join(bucket, common.NewRequestId()+".tmp")
	require.NoError(t, staging.WriteFile(temp, []byte("unfinished"), 0600))
	require.NoError(t, staging.Close())
	// A replacement process can find the hashed directory without knowing the
	// old hostname, but cannot recover its sensitive files while it is owned.
	var locations []spoolLocation
	var nodes nodeSpoolScan
	defer nodes.close()
	nodes.discover(dir, now, func(key spoolLocation) { locations = append(locations, key) })
	require.Equal(t, []spoolLocation{{dir, writer.nodeDir}}, locations)
	recovered := &destination{path: locations[0].path, nodeDir: locations[0].nodeDir}
	t.Cleanup(recovered.resetDirectory)
	require.False(t, recovered.maintain(cfg, false, now))
	require.Nil(t, recovered.claim)
	writer.resetDirectory()
	// Retiring a directory must still drain its records to the original OSS.
	cfg.Directory, cfg.Retired = filepath.Join(dir, "next"), []string{dir}
	require.False(t, recovered.maintain(cfg, false, now))
	require.NotNil(t, recovered.claim)
	root, err := recovered.open(false)
	require.NoError(t, err)
	defer root.Close()
	_, err = root.Stat(temp)
	require.ErrorIs(t, err, os.ErrNotExist)
	discovered := map[string]string{}
	recovered.uploadScan.discover(root, now, func(name string) {
		discovered[strings.TrimSuffix(filepath.Base(name), spoolSuffix)] = name
	})
	require.Len(t, discovered, 3)
	local, err := root.Stat(discovered[id])
	require.NoError(t, err)
	require.Positive(t, local.Size())

	var stored atomic.Pointer[[]byte]
	var rejectedAttempts atomic.Int32
	var acceptedAttempts atomic.Int32
	var key atomic.Pointer[string]
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			data, err := io.ReadAll(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			requestPath := r.URL.Path
			w.Header().Set("ETag", `"test"`)
			if strings.HasSuffix(requestPath, rejectID+".zst") {
				rejectedAttempts.Add(1)
				w.Header().Set("x-oss-hash-crc64ecma", "0")
				w.WriteHeader(http.StatusOK)
				return
			}
			key.Store(&requestPath)
			if acceptedAttempts.Add(1) == 1 {
				w.Header().Set("x-oss-hash-crc64ecma", "0")
				w.WriteHeader(http.StatusOK)
				return
			}
			stored.Store(&data)
			w.Header().Set("x-oss-hash-crc64ecma", strconv.FormatUint(crc64.Checksum(data, uploadCRC), 10))
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			published := stored.Load()
			if published == nil {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("x-oss-hash-crc64ecma", strconv.FormatUint(crc64.Checksum(*published, uploadCRC), 10))
			_, _ = w.Write(*published)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()
	client := oss.NewClient(oss.LoadDefaultConfig().WithRegion("cn-hangzhou").WithEndpoint(server.URL).
		WithUsePathStyle(true).WithCredentialsProvider(credentials.NewAnonymousCredentialsProvider()).WithRetryMaxAttempts(1))
	remote := &remoteArchive{settings: OSSSettings{Region: "cn-hangzhou", Bucket: "fixture", Prefix: "archive"}, store: client}
	cfg.remote = remote
	jobs := make(chan uploadJob, 3)
	uploads := spoolUploads{jobs: jobs, pending: make(map[spoolFile]queuedUpload)}
	bad := spoolFile{destination: recovered, name: discovered[rejectID]}
	good := spoolFile{destination: recovered, name: discovered[id]}
	uploads.enqueue(spoolFile{destination: recovered, name: discovered[damagedID]}, remote)
	uploads.enqueue(bad, remote)
	uploads.enqueue(good, remote)
	encoder, err := zstd.NewWriter(nil)
	require.NoError(t, err)
	defer encoder.Close()
	limit := rate.NewLimiter(rate.Inf, 0)
	attempt := func(at time.Time) uploadResult {
		t.Helper()
		require.NotEmpty(t, jobs)
		result := uploadOnce(<-jobs, encoder, limit, limit)
		uploads.complete(result, at)
		return result
	}
	corruptBefore := corruptSpools.Load()
	result := attempt(now)
	require.True(t, result.corrupt)
	assert.Equal(t, corruptBefore+1, corruptSpools.Load())
	_, err = root.Stat(discovered[damagedID])
	require.ErrorIs(t, err, os.ErrNotExist)
	result = attempt(now)
	assert.Equal(t, bad, result.job.spoolFile)
	assert.True(t, result.failed)
	_, err = root.Stat(bad.name)
	require.NoError(t, err, "an unverified upload stays on disk until its retry limit")
	result = attempt(now)
	assert.Equal(t, good, result.job.spoolFile)
	assert.True(t, result.failed)
	uploads.retry(cfg, now.Add(time.Second))
	for range 2 {
		attempt(now.Add(time.Second))
	}
	_, err = root.Stat(good.name)
	require.ErrorIs(t, err, os.ErrNotExist, "a later file is uploaded even when its predecessor keeps failing")
	_, err = root.Stat(bad.name)
	require.NoError(t, err)
	uploads.retry(cfg, now.Add(3*time.Second))
	result = attempt(now.Add(3 * time.Second))
	assert.Equal(t, bad, result.job.spoolFile)
	assert.True(t, result.failed)
	_, err = root.Stat(bad.name)
	require.ErrorIs(t, err, os.ErrNotExist)
	uploads.retry(cfg, now.Add(time.Minute))
	assert.Empty(t, jobs)
	assert.EqualValues(t, 3, rejectedAttempts.Load())
	assert.EqualValues(t, 2, acceptedAttempts.Load())

	assert.Zero(t, recovered.files)
	assert.Zero(t, recovered.bytes)
	require.NotNil(t, key.Load())
	assert.Equal(t, "/fixture/archive/records/"+id[:8]+"/"+id+".zst", *key.Load())

	reader, metadata, offset, err := remote.open(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, metadata.Parts, 1)
	part := metadata.Parts[0]
	section := func() *io.SectionReader {
		return io.NewSectionReader(reader, offset+part.Offset, int64(part.Length))
	}
	raw, err := io.ReadAll(section())
	require.NoError(t, err)
	assert.Equal(t, body, raw)
	preview, ok := Preview(part, section())
	require.True(t, ok)
	assert.JSONEq(t, `{"stream":true}`, string(preview))
	assert.NotContains(t, string(preview), "customer original")
	part.Status = "truncated"
	_, ok = Preview(part, section())
	assert.False(t, ok)
}

func TestFailureReportUploadsOnlyToOriginalOSSDestination(t *testing.T) {
	isolateArchiveIO(t)
	t.Setenv("CRYPTO_SECRET", "report-storage-test-secret-32-bytes")
	const public = `{"mode":"off","oss":{"auth_mode":"access_key","region":"cn-hongkong","bucket":"original","prefix":"archive","endpoint":"https://oss-cn-hongkong.aliyuncs.com","access_key_id":"fixture-access-id","access_key_secret":"fixture-secret"}}`
	request, err := ParseSettings(public)
	require.NoError(t, err)
	require.NoError(t, request.OSS.ResolveCredentials(public, OSSSettings{}))
	stored, err := request.StoredValue()
	require.NoError(t, err)
	restored, err := ParseStoredSettings(stored)
	require.NoError(t, err)
	_, err = ParseStoredSettings(strings.Replace(stored, "original", "other-bucket", 1))
	require.ErrorContains(t, err, "decrypt")
	internal := OSSSettings{Region: "cn-hongkong", Bucket: "original", Prefix: "archive", Endpoint: "https://oss-cn-hongkong-internal.aliyuncs.com"}
	assert.Equal(t, internal.destinationID(), restored.OSS.destinationID())
	for _, invalid := range []string{"http://oss-cn-hongkong.aliyuncs.com", "https://oss-cn-beijing.aliyuncs.com", "https://oss-cn-hongkong.aliyuncs.com.example.org", internal.Endpoint} {
		_, err := ParseSettings(strings.Replace(public, request.OSS.Endpoint, invalid, 1))
		require.ErrorContains(t, err, "Invalid failure report OSS configuration")
	}
	var objects sync.Map
	var putCount atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Authorization"), "fixture-access-id") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch r.Method {
		case http.MethodPut:
			putCount.Add(1)
			data, err := io.ReadAll(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			objects.Store(r.URL.Path, data)
			w.Header().Set("ETag", `"stored"`)
			w.Header().Set("x-oss-hash-crc64ecma", strconv.FormatUint(crc64.Checksum(data, uploadCRC), 10))
		case http.MethodGet:
			data, ok := objects.Load(r.URL.Path)
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(data.([]byte))
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()
	client := oss.NewClient(oss.LoadDefaultConfig().WithRegion(restored.OSS.Region).WithEndpoint(server.URL).
		WithUsePathStyle(true).WithCredentialsProvider(restored.OSS.credentialsProvider()).WithRetryMaxAttempts(1))

	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	legacy := Settings{Mode: CaptureAll, Directory: dir, MaxMiB: 8}
	dest := &destination{path: dir, readSpace: testArchiveSpace}
	now := time.Now().UTC()
	require.True(t, dest.maintain(&legacy, true, now))
	previousCfg, previousActive := configured.Swap(&legacy), active.Swap(dest)
	t.Cleanup(func() { configured.Store(previousCfg); active.Store(previousActive); dest.resetDirectory() })
	// The previous archive format did not include a destination in its header.
	unbound := &Report{ID: common.NewRequestId(), Ended: now}
	require.True(t, dest.save(&legacy, unbound))

	original := legacy
	original.Mode = CaptureErrors
	original.OSS = restored.OSS
	original.remote = newRemoteArchive(original.OSS)
	original.remote.store = client
	configured.Store(&original)
	const incoming = `{"messages":[{"role":"invalid-test-role","content":"archive-marker"}]}`
	const delivered = `{"error":{"message":"invalid role"}}`
	captureReport := func(cfg *Settings) *Report {
		t.Helper()
		id := common.NewRequestId()
		engine := gin.New()
		engine.POST("/relay", func(c *gin.Context) { ObserveHTTP(c, id) }, func(c *gin.Context) {
			_, err := io.ReadAll(c.Request.Body)
			require.NoError(t, err)
			c.Data(http.StatusBadRequest, "application/json", []byte(delivered))
		})
		req := httptest.NewRequest(http.MethodPost, "/relay", strings.NewReader(incoming))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		engine.ServeHTTP(res, req)
		require.Equal(t, http.StatusBadRequest, res.Code)
		require.NotEmpty(t, queue)
		staged := <-queue
		t.Cleanup(func() { retained.Add(-int64(staged.budget)); pending.Add(-int64(staged.budget)) })
		require.Equal(t, id, staged.report.ID)
		require.True(t, staged.report.Failed)
		require.True(t, dest.save(cfg, &staged.report))
		return &staged.report
	}
	bound := captureReport(&original)

	encoder, err := zstd.NewWriter(nil)
	require.NoError(t, err)
	defer encoder.Close()
	limit := rate.NewLimiter(rate.Inf, 0)
	upload := func(r *Report, remote *remoteArchive) uploadResult {
		name := filepath.Join(r.Ended.Truncate(bucketWidth).Format(bucketFormat), r.ID+spoolSuffix)
		job := uploadJob{spoolFile: spoolFile{destination: dest, name: name}, remote: remote}
		return uploadOnce(job, encoder, limit, limit)
	}
	for _, r := range []*Report{unbound, bound} {
		require.True(t, upload(r, original.remote).uploaded)
		_, metadata, _, err := OpenRemote(t.Context(), r.ID)
		require.NoError(t, err)
		assert.Equal(t, r.ID, metadata.ID)
		assert.Empty(t, metadata.Destination)
	}
	require.EqualValues(t, 2, putCount.Load())

	// Change a live destination, reload its encrypted history as a restart
	// would, and drain a pending file only to its original object prefix.
	moved := original
	moved.OSS.Prefix = "changed"
	require.NoError(t, moved.ApplyStorageTransition(original, now))
	encoded, err := moved.StoredValue()
	require.NoError(t, err)
	assert.NotContains(t, encoded, "fixture-secret")
	reloaded, err := ParseStoredSettings(encoded)
	require.NoError(t, err)
	require.Len(t, reloaded.prior, 1)
	reloaded.Publish(now)
	snapshot := configured.Load()
	snapshot.remote.store = client
	snapshot.prior[0].remote.store = client
	require.True(t, upload(bound, snapshot.remote).uploaded)
	_, wrongLocation := objects.Load("/original/" + moved.OSS.key(bound.ID))
	assert.False(t, wrongLocation)
	file, archived, offset, err := OpenRemote(t.Context(), bound.ID)
	require.NoError(t, err)
	require.Len(t, archived.Parts, 2)
	expected := map[string]string{Incoming: incoming, Delivered: delivered}
	for _, part := range archived.Parts {
		content, err := io.ReadAll(io.NewSectionReader(file, offset+part.Offset, int64(part.Length)))
		require.NoError(t, err)
		assert.Equal(t, expected[part.Direction], string(content))
		delete(expected, part.Direction)
	}
	assert.Empty(t, expected)
	snapshot.prior[0].Until = now.Add(-time.Second).Unix()
	_, _, _, err = OpenRemote(t.Context(), bound.ID)
	require.Error(t, err)

	disabled := original
	disabled.Mode = CaptureOff
	require.NoError(t, disabled.ApplyStorageTransition(original, now.Add(-72*time.Hour)))
	next := disabled
	next.OSS.Bucket = "replacement"
	require.NoError(t, next.ApplyStorageTransition(disabled, now))
	next.remote = newRemoteArchive(next.OSS)
	next.remote.store = client
	configured.Store(&next)
	for _, r := range []*Report{unbound, bound} {
		result := upload(r, next.remote)
		assert.False(t, result.uploaded)
		assert.True(t, result.corrupt)
	}
	assert.EqualValues(t, 3, putCount.Load(), "neither stale spool may issue a PUT to the new bucket")
	active.Store(dest)
	next.Mode = CaptureAll
	fresh := captureReport(&next)
	require.True(t, upload(fresh, next.remote).uploaded)
	_, metadata, _, err := OpenRemote(t.Context(), fresh.ID)
	require.NoError(t, err)
	assert.Equal(t, fresh.ID, metadata.ID)
	assert.EqualValues(t, 4, putCount.Load())
}

func TestFailureReportECSCredentialsRequireMetadataToken(t *testing.T) {
	expiration := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch r.URL.Path {
		case "/latest/api/token":
			if r.Method != http.MethodPut || r.Header.Get("X-aliyun-ecs-metadata-token-ttl-seconds") != "60" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = io.WriteString(w, "metadata-token")
		case "/latest/meta-data/ram/security-credentials/", "/latest/meta-data/ram/security-credentials/fixture":
			if r.Method != http.MethodGet || r.Header.Get(metadataTokenHeader) != "metadata-token" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if strings.HasSuffix(r.URL.Path, "/") {
				_, _ = io.WriteString(w, "fixture")
				return
			}
			_, _ = io.WriteString(w, `{"AccessKeyId":"fixture-id","AccessKeySecret":"fixture-key","SecurityToken":"sts","Expiration":"`+
				expiration.Format(time.RFC3339)+`","Code":"Success"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	metadata := ecsRoleCredentials{endpoint: server.URL + "/latest", client: server.Client()}
	creds, err := metadata.fetch(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "fixture-id", creds.AccessKeyID)
	assert.Equal(t, "sts", creds.SecurityToken)
	require.NotNil(t, creds.Expires)
	assert.Equal(t, expiration, *creds.Expires)
	assert.EqualValues(t, 3, calls.Load())
}
