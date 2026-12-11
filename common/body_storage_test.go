package common

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReplayableBodiesOverOneStorageKeepOwnCursors(t *testing.T) {
	previous := GetDiskCacheConfig()
	t.Cleanup(func() { SetDiskCacheConfig(previous) })
	payload := []byte(`{"model":"test-model","input":"` + strings.Repeat("x", 4<<10) + `"}`)
	for _, disk := range []bool{false, true} {
		t.Run(map[bool]string{false: "memory", true: "file"}[disk], func(t *testing.T) {
			SetDiskCacheConfig(DiskCacheConfig{Enabled: disk, ThresholdMB: 0, MaxSizeMB: 16, Path: t.TempDir()})
			storage, err := CreateBodyStorage(payload)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, storage.Close()) })
			require.Equal(t, disk, storage.IsDisk())

			// The transport may still be writing attempt 1 when the retry loop
			// seeks the shared cursor and attempt 2 forwards the same body.
			first, err := http.NewRequest(http.MethodPost, "https://example.com", NewReplayableBodyReader(storage))
			require.NoError(t, err)
			head := make([]byte, len(payload)/2)
			_, err = io.ReadFull(first.Body, head)
			require.NoError(t, err)
			_, err = storage.Seek(0, io.SeekStart)
			require.NoError(t, err)
			secondBody := NewReplayableBodyReader(storage)
			second, err := http.NewRequest(http.MethodPost, "https://example.com", secondBody)
			require.NoError(t, err)
			sent, err := io.ReadAll(second.Body)
			require.NoError(t, err)
			assert.Equal(t, payload, sent)
			rest, err := io.ReadAll(first.Body)
			require.NoError(t, err)
			assert.Equal(t, payload, append(head, rest...))

			// Closing request bodies, as net/http does, keeps the storage for
			// GetBody replays and later attempts.
			require.NoError(t, first.Body.Close())
			require.NoError(t, second.Body.Close())
			_, err = first.Body.Read(make([]byte, 1))
			assert.ErrorIs(t, err, http.ErrBodyReadAfterClose)
			replay, err := secondBody.NewReader()
			require.NoError(t, err)
			replayed, err := io.ReadAll(replay)
			require.NoError(t, err)
			require.NoError(t, replay.Close())
			assert.Equal(t, payload, replayed)

			require.NoError(t, storage.Close())
			_, err = io.ReadAll(NewReplayableBodyReader(storage))
			assert.ErrorIs(t, err, ErrStorageClosed)
		})
	}
}

func TestUnmarshalBodyReusableNoCopySurvivesBodyReplacement(t *testing.T) {
	previous := GetDiskCacheConfig()
	t.Cleanup(func() { SetDiskCacheConfig(previous) })
	input := strings.Repeat("image-data", 32<<10)
	payload := []byte(`{"model":"first","input":"` + input + `","metadata":{"count":0,"enabled":false}}`)
	for _, disk := range []bool{false, true} {
		name := "memory"
		if disk {
			name = "file"
		}
		t.Run(name, func(t *testing.T) {
			SetDiskCacheConfig(DiskCacheConfig{Enabled: disk, ThresholdMB: 0, MaxSizeMB: 16, Path: t.TempDir()})
			storage, err := CreateBodyStorage(payload)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, storage.Close()) })
			require.Equal(t, disk, storage.IsDisk())
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(payload))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set(KeyBodyStorage, storage)
			var decoded struct {
				Model    string          `json:"model"`
				Input    string          `json:"input"`
				Metadata json.RawMessage `json:"metadata"`
			}
			require.NoError(t, UnmarshalBodyReusableNoCopy(c, &decoded))
			assert.Equal(t, "first", decoded.Model)
			assert.Equal(t, input, decoded.Input)
			assert.Equal(t, `{"count":0,"enabled":false}`, string(decoded.Metadata))
			replayed, err := io.ReadAll(c.Request.Body)
			require.NoError(t, err)
			assert.Equal(t, payload, replayed)
			replacement, err := CreateBodyStorage([]byte(`{"model":"second"}`))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, replacement.Close()) })
			c.Set(KeyBodyStorage, replacement)
			require.NoError(t, storage.Close())
			var next map[string]any
			require.NoError(t, UnmarshalBodyReusableNoCopy(c, &next))
			assert.Equal(t, "second", next["model"])
			assert.Equal(t, "first", decoded.Model)
			assert.Equal(t, input, decoded.Input)
			assert.Equal(t, `{"count":0,"enabled":false}`, string(decoded.Metadata))
		})
	}
}

func TestMultipartBodyStorageReplaysFilesAndFields(t *testing.T) {
	previous := GetDiskCacheConfig()
	previousLimit := constant.MaxFileDownloadMB
	t.Cleanup(func() { SetDiskCacheConfig(previous); constant.MaxFileDownloadMB = previousLimit })
	constant.MaxFileDownloadMB = 1
	fileContents := bytes.Repeat([]byte("image"), 300000)
	var payload bytes.Buffer
	writer := multipart.NewWriter(&payload)
	require.NoError(t, writer.WriteField("tag", "one"))
	require.NoError(t, writer.WriteField("tag", "two"))
	part, err := writer.CreateFormFile("image", "image.png")
	require.NoError(t, err)
	_, err = part.Write(fileContents)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	for _, disk := range []bool{false, true} {
		t.Run(map[bool]string{false: "memory", true: "file"}[disk], func(t *testing.T) {
			SetDiskCacheConfig(DiskCacheConfig{Enabled: disk, ThresholdMB: 0, MaxSizeMB: 16, Path: t.TempDir()})
			storage, err := CreateBodyStorage(payload.Bytes())
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, storage.Close()) })
			require.Equal(t, disk, storage.IsDisk())
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", bytes.NewReader(payload.Bytes()))
			c.Request.Header.Set("Content-Type", writer.FormDataContentType())
			c.Set(KeyBodyStorage, storage)
			form, err := ParseMultipartFormReusable(c)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, form.RemoveAll()) })
			assert.Equal(t, []string{"one", "two"}, form.Value["tag"])
			require.Len(t, form.File["image"], 1)
			file, err := form.File["image"][0].Open()
			require.NoError(t, err)
			actual, err := io.ReadAll(file)
			require.NoError(t, err)
			require.NoError(t, file.Close())
			assert.Equal(t, fileContents, actual)
			// Upstream rebuilding may have replaced the multipart boundary.
			c.Request.Header.Set("Content-Type", "multipart/form-data; boundary=outbound")
			var fields map[string]any
			require.NoError(t, UnmarshalBodyReusableNoCopy(c, &fields))
			assert.Equal(t, map[string]any{"tag": []any{"one", "two"}}, fields)
			replay, err := io.ReadAll(c.Request.Body)
			require.NoError(t, err)
			assert.Equal(t, payload.Bytes(), replay)
		})
	}
}

func TestReusableJSONBodyRequiresOneCompleteValue(t *testing.T) {
	previous := GetDiskCacheConfig()
	t.Cleanup(func() { SetDiskCacheConfig(previous) })
	for _, contentType := range []string{"application/json", "multipart/form-data"} {
		for _, disk := range []bool{false, true} {
			for _, suffix := range []string{" \n\t", " {}", " null", " garbage"} {
				t.Run(contentType+"/"+map[bool]string{false: "memory", true: "file"}[disk]+"/"+suffix, func(t *testing.T) {
					SetDiskCacheConfig(DiskCacheConfig{Enabled: disk, ThresholdMB: 0, MaxSizeMB: 16, Path: t.TempDir()})
					body := `{"ignored":"` + strings.Repeat("a", 256<<10) + `","n":0}` + suffix
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/body", strings.NewReader(body))
					c.Request.Header.Set("Content-Type", contentType)
					t.Cleanup(func() { CleanupBodyStorage(c) })
					var decoded struct {
						N *uint `json:"n"`
					}
					err := UnmarshalBodyReusableNoCopy(c, &decoded)
					if strings.TrimSpace(suffix) != "" {
						require.Error(t, err)
						return
					}
					require.NoError(t, err)
					require.NotNil(t, decoded.N)
					assert.Zero(t, *decoded.N)
				})
			}
		}
	}
}

func BenchmarkUnmarshalBodyReusableImageRequest(b *testing.B) {
	previous := GetDiskCacheConfig()
	SetDiskCacheConfig(DiskCacheConfig{Path: b.TempDir()})
	b.Cleanup(func() { SetDiskCacheConfig(previous) })
	payload := []byte(`{"model":"image-model","messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,` + strings.Repeat("A", 1<<20) + `"}}]}]}`)
	for _, mode := range []string{"memory_copy", "memory_no_copy", "file_read_all", "file_stream"} {
		b.Run(mode, func(b *testing.B) {
			var storage BodyStorage
			if strings.HasPrefix(mode, "file") {
				var err error
				storage, err = newDiskStorage(payload, GetDiskCacheDir())
				require.NoError(b, err)
			} else {
				storage = newMemoryStorage(payload)
			}
			b.Cleanup(func() { require.NoError(b, storage.Close()) })
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(payload))
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set(KeyBodyStorage, storage)
			b.SetBytes(int64(len(payload)))
			b.ReportAllocs()
			for b.Loop() {
				var request dto.GeneralOpenAIRequest
				var err error
				switch mode {
				case "memory_no_copy":
					err = UnmarshalBodyReusableNoCopy(c, &request)
				case "file_read_all":
					var data []byte
					data, err = storage.Bytes()
					if err == nil {
						err = Unmarshal(data, &request)
					}
				default:
					err = UnmarshalBodyReusable(c, &request)
				}
				require.NoError(b, err)
			}
		})
	}
}

func BenchmarkMultipartBodyStorage(b *testing.B) {
	previous := GetDiskCacheConfig()
	previousLimit := constant.MaxFileDownloadMB
	SetDiskCacheConfig(DiskCacheConfig{Path: b.TempDir()})
	constant.MaxFileDownloadMB = 1
	b.Cleanup(func() { SetDiskCacheConfig(previous); constant.MaxFileDownloadMB = previousLimit })
	var payload bytes.Buffer
	writer := multipart.NewWriter(&payload)
	require.NoError(b, writer.WriteField("model", "image-model"))
	part, err := writer.CreateFormFile("image", "image.png")
	require.NoError(b, err)
	_, err = io.Copy(part, strings.NewReader(strings.Repeat("A", 8<<20)))
	require.NoError(b, err)
	require.NoError(b, writer.Close())
	storage, err := newDiskStorage(payload.Bytes(), GetDiskCacheDir())
	require.NoError(b, err)
	b.Cleanup(func() { require.NoError(b, storage.Close()) })
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/images/edits", nil)
	c.Request.Header.Set("Content-Type", writer.FormDataContentType())
	c.Set(KeyBodyStorage, storage)
	for _, mode := range []string{"file_read_all", "file_stream"} {
		b.Run(mode, func(b *testing.B) {
			b.SetBytes(storage.Size())
			b.ReportAllocs()
			for b.Loop() {
				var form *multipart.Form
				if mode == "file_read_all" {
					body, err := storage.Bytes()
					require.NoError(b, err)
					form, err = multipart.NewReader(bytes.NewReader(body), writer.Boundary()).ReadForm(multipartMemoryLimit())
					require.NoError(b, err)
				} else {
					var err error
					form, err = ParseMultipartFormReusable(c)
					require.NoError(b, err)
				}
				require.NoError(b, form.RemoveAll())
			}
		})
	}
}

func TestFileDiskCacheReservationAccountsForInFlightWrites(t *testing.T) {
	previous := GetDiskCacheConfig()
	t.Cleanup(func() { SetDiskCacheConfig(previous) })
	SetDiskCacheConfig(DiskCacheConfig{Enabled: true, MaxSizeMB: 1, Path: t.TempDir()})
	dir, reserved := reserveDiskCache(768 << 10)
	require.True(t, reserved)
	t.Cleanup(func() { releaseDiskCacheReservation(dir, 768<<10) })
	assert.Equal(t, GetDiskCacheDir(), dir)

	_, err := WriteDiskCacheFileString(DiskCacheTypeFile, strings.Repeat("x", 512<<10))
	require.ErrorIs(t, err, ErrDiskCacheUnavailable)
}

func TestBodyStorageFallsBackWhenCacheBudgetIsAlreadyUsed(t *testing.T) {
	previous := GetDiskCacheConfig()
	t.Cleanup(func() { SetDiskCacheConfig(previous) })
	SetDiskCacheConfig(DiskCacheConfig{Enabled: true, MaxSizeMB: 1, Path: t.TempDir()})

	first, err := CreateBodyStorage(make([]byte, 768<<10))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, first.Close()) })
	require.True(t, first.IsDisk())

	payload := bytes.Repeat([]byte("a"), 512<<10)
	storage, err := CreateBodyStorageFromReader(bytes.NewReader(payload), int64(len(payload)), 2<<20)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, storage.Close()) })
	assert.False(t, storage.IsDisk())
	decoded, err := storage.Bytes()
	require.NoError(t, err)
	assert.True(t, bytes.Equal(payload, decoded))
}

func TestDiskCacheDirectoryChangeDoesNotCarryOldUseIntoNewBudget(t *testing.T) {
	previous := GetDiskCacheConfig()
	t.Cleanup(func() { SetDiskCacheConfig(previous) })
	config := DiskCacheConfig{Enabled: true, MaxSizeMB: 1, Path: t.TempDir()}
	SetDiskCacheConfig(config)
	const size = 768 << 10
	first, err := CreateBodyStorage(make([]byte, size))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, first.Close()) })
	require.True(t, first.IsDisk())

	config.Path = t.TempDir()
	SetDiskCacheConfig(config)
	second, err := CreateBodyStorage(make([]byte, size))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, second.Close()) })
	require.True(t, second.IsDisk())
	require.NoError(t, first.Close())
	assert.EqualValues(t, size, GetDiskCacheStats().CurrentDiskUsageBytes)
}

func TestDiskCacheStatsReleaseCapacityAfterExternalRemoval(t *testing.T) {
	previous := GetDiskCacheConfig()
	t.Cleanup(func() { SetDiskCacheConfig(previous) })
	SetDiskCacheConfig(DiskCacheConfig{Enabled: true, MaxSizeMB: 1, Path: t.TempDir()})
	body := strings.Repeat("x", 768<<10)
	path, err := WriteDiskCacheFileString(DiskCacheTypeFile, body)
	require.NoError(t, err)
	require.NoError(t, os.Remove(path))
	assert.Zero(t, GetDiskCacheStats().CurrentDiskUsageBytes)

	_, err = WriteDiskCacheFileString(DiskCacheTypeFile, body)
	assert.NoError(t, err)
}

func TestBodyCacheAdmissionRechecksFilesRemovedOutsideGateway(t *testing.T) {
	previous := GetDiskCacheConfig()
	t.Cleanup(func() { SetDiskCacheConfig(previous) })
	SetDiskCacheConfig(DiskCacheConfig{Enabled: true, MaxSizeMB: 1, Path: t.TempDir()})
	payload := bytes.Repeat([]byte("x"), 768<<10)
	path, err := WriteDiskCacheFile(DiskCacheTypeFile, payload)
	require.NoError(t, err)
	require.NoError(t, os.Remove(path))
	next, err := CreateBodyStorageFromReader(bytes.NewReader(payload), int64(len(payload)), 2<<20)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, next.Close()) })
	assert.True(t, next.IsDisk())
}

func TestBodyCacheRemovalFailureKeepsBudgetUntilRemovalSucceeds(t *testing.T) {
	previous := GetDiskCacheConfig()
	t.Cleanup(func() { SetDiskCacheConfig(previous) })
	SetDiskCacheConfig(DiskCacheConfig{Enabled: true, MaxSizeMB: 1, Path: t.TempDir()})
	dir := GetDiskCacheDir()
	require.NoError(t, os.MkdirAll(dir, 0700))
	// A nonempty directory gives a deterministic unlink failure, including as root.
	path := filepath.Join(dir, "body-abcdef12-123.tmp")
	require.NoError(t, os.Mkdir(path, 0700))
	held := filepath.Join(path, "held")
	file, err := os.Create(held)
	require.NoError(t, err)
	recordDiskCacheFile(path, 768<<10)
	body := &diskStorage{file: file, filePath: path}
	require.Error(t, body.Close())
	next, err := CreateBodyStorage(make([]byte, 512<<10))
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, next.Close()) })
	assert.False(t, next.IsDisk())
	require.NoError(t, os.Remove(held))
	require.NoError(t, os.Remove(path))
	require.NoError(t, body.Close())
	assert.Zero(t, GetDiskCacheStats().CurrentDiskUsageBytes)
}

func TestDiskCacheCleanupPreservesUnrelatedFilesOnMountedDirectory(t *testing.T) {
	previous := GetDiskCacheConfig()
	t.Cleanup(func() { SetDiskCacheConfig(previous) })
	SetDiskCacheConfig(DiskCacheConfig{Enabled: true, MaxSizeMB: 1, Path: t.TempDir()})
	old := time.Now().Add(-time.Hour)
	for _, kind := range []DiskCacheType{DiskCacheTypeBody, DiskCacheTypeFile} {
		path, err := WriteDiskCacheFileString(kind, "cached")
		require.NoError(t, err)
		require.NoError(t, os.Chtimes(path, old, old))
	}
	dir := GetDiskCacheDir()
	for _, name := range []string{"backup.tar", "body-notes.tmp", "file-abcdef12-12.tmp.bak"} {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, []byte("keep"), 0600))
		require.NoError(t, os.Chtimes(path, old, old))
	}
	ownedLookingDir := "body-abcdef12-12.tmp"
	require.NoError(t, os.Mkdir(filepath.Join(dir, ownedLookingDir), 0700))
	require.NoError(t, os.Chtimes(filepath.Join(dir, ownedLookingDir), old, old))
	fresh, err := WriteDiskCacheFileString(DiskCacheTypeBody, "fresh")
	require.NoError(t, err)
	require.NoError(t, CleanupOldDiskCacheFiles(5*time.Minute))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var kept []string
	for _, entry := range entries {
		kept = append(kept, entry.Name())
	}
	assert.ElementsMatch(t, []string{"backup.tar", "body-notes.tmp", "file-abcdef12-12.tmp.bak", ownedLookingDir, filepath.Base(fresh)}, kept)
}

func TestFileCacheCloseRetriesRemovalAndReleasesBudgetOnce(t *testing.T) {
	previous := GetDiskCacheConfig()
	t.Cleanup(func() { SetDiskCacheConfig(previous) })
	for _, outcome := range []string{"retry removes file", "file removed externally"} {
		t.Run(outcome, func(t *testing.T) {
			SetDiskCacheConfig(DiskCacheConfig{Enabled: true, MaxSizeMB: 1, Path: t.TempDir()})
			const contents = "Y2FjaGU="
			path, err := WriteDiskCacheFileString(DiskCacheTypeFile, contents)
			require.NoError(t, err)
			cache := types.NewDiskCachedData(path, "text/plain", 5)
			cache.DiskSize = int64(len(contents))
			var released int64
			cache.OnClose = func(size int64) {
				ForgetDiskCacheFile(path)
				released += size
			}
			// A nonempty directory at the cache path makes removal fail on every platform.
			require.NoError(t, os.Remove(path))
			require.NoError(t, os.Mkdir(path, 0700))
			blocker := filepath.Join(path, "held")
			require.NoError(t, os.WriteFile(blocker, nil, 0600))
			require.Error(t, cache.Close())
			assert.Zero(t, released)
			assert.Equal(t, cache.DiskSize, GetDiskCacheStats().CurrentDiskUsageBytes)
			require.NoError(t, os.Remove(blocker))
			require.NoError(t, os.Remove(path))
			if outcome == "retry removes file" {
				require.NoError(t, os.WriteFile(path, []byte(contents), 0600))
			}
			_, err = cache.GetBase64Data()
			require.ErrorContains(t, err, "disk cache already closed")
			require.NoError(t, cache.Close())
			require.NoFileExists(t, path)
			require.NoError(t, cache.Close())
			assert.Equal(t, cache.DiskSize, released)
			assert.Zero(t, GetDiskCacheStats().CurrentDiskUsageBytes)
		})
	}
}
