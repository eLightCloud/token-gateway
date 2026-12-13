package failurereport

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc64"
	"io"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/klauspost/compress/zstd"
	"golang.org/x/time/rate"
)

type CaptureMode string

const (
	CaptureOff        CaptureMode = "off"
	CaptureErrors     CaptureMode = "errors"
	CaptureAll        CaptureMode = "all"
	spoolSuffix                   = ".report"
	maxArchiveSize                = 8 + maxHeader + requestLimit
	maxCompressedSize             = maxArchiveSize + 64<<10
)

func (m CaptureMode) enabled() bool { return m == CaptureErrors || m == CaptureAll }

func (s Settings) acceptsNode(node string) bool {
	if strings.TrimSpace(s.Nodes) == "" {
		return true
	}
	for name := range strings.SplitSeq(s.Nodes, ",") {
		if strings.TrimSpace(name) == node {
			return true
		}
	}
	return false
}

type OSSSettings struct {
	Region                string `json:"region"`
	Endpoint              string `json:"endpoint"`
	Bucket                string `json:"bucket"`
	Prefix                string `json:"prefix"`
	AuthMode              string `json:"auth_mode,omitempty"`
	CredentialsConfigured bool   `json:"credentials_configured,omitempty"`
	accessKey             ossAccessKey
}

var regionName = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)+$`)
var bucketName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
var prefixName = regexp.MustCompile(`^[a-zA-Z0-9_-]+(?:/[a-zA-Z0-9_-]+)*$`)

func (s OSSSettings) valid() bool {
	if s == (OSSSettings{}) {
		return true
	}
	return len(s.Region) <= 64 && regionName.MatchString(s.Region) &&
		bucketName.MatchString(s.Bucket) && len(s.Prefix) <= 256 &&
		(s.Prefix == "" || prefixName.MatchString(s.Prefix)) &&
		s.validConnection()
}

func (s OSSSettings) key(id string) string {
	return path.Join(s.Prefix, "records", id[:8], id+".zst")
}

type archiveObjectStore interface {
	PutObject(context.Context, *oss.PutObjectRequest, ...func(*oss.Options)) (*oss.PutObjectResult, error)
	GetObject(context.Context, *oss.GetObjectRequest, ...func(*oss.Options)) (*oss.GetObjectResult, error)
}

type remoteArchive struct {
	settings      OSSSettings
	store         archiveObjectStore
	destinationID string
}

func newRemoteArchive(settings OSSSettings) *remoteArchive {
	if settings == (OSSSettings{}) {
		return nil
	}
	cfg := oss.LoadDefaultConfig().WithRegion(settings.Region).WithEndpoint(settings.Endpoint).
		WithCredentialsProvider(settings.credentialsProvider()).WithRetryMaxAttempts(1)
	return &remoteArchive{settings: settings, store: oss.NewClient(cfg), destinationID: settings.destinationID()}
}

var uploadCRC = crc64.MakeTable(crc64.ECMA)

func OpenRemote(ctx context.Context, id string) (io.ReaderAt, *Report, int64, error) {
	if !ValidID(id) {
		return nil, nil, 0, fs.ErrNotExist
	}
	cfg := configured.Load()
	if cfg == nil {
		return nil, nil, 0, fs.ErrNotExist
	}
	return cfg.openReport(ctx, id)
}

func (r *remoteArchive) open(ctx context.Context, id string) (io.ReaderAt, *Report, int64, error) {
	obj, err := r.store.GetObject(ctx, &oss.GetObjectRequest{Bucket: oss.Ptr(r.settings.Bucket), Key: oss.Ptr(r.settings.key(id))})
	if err != nil {
		var serviceError *oss.ServiceError
		if errors.As(err, &serviceError) && serviceError.Code == "NoSuchKey" {
			return nil, nil, 0, fs.ErrNotExist
		}
		return nil, nil, 0, ErrUnavailable
	}
	defer obj.Body.Close()
	if obj.ContentLength > maxCompressedSize {
		return nil, nil, 0, ErrUnavailable
	}
	encoded, err := io.ReadAll(io.LimitReader(obj.Body, maxCompressedSize+1))
	if err != nil || len(encoded) > maxCompressedSize {
		return nil, nil, 0, ErrUnavailable
	}
	decoder, err := zstd.NewReader(bytes.NewReader(encoded), zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(4<<20))
	if err != nil {
		return nil, nil, 0, ErrUnavailable
	}
	defer decoder.Close()
	data, err := io.ReadAll(io.LimitReader(decoder, maxArchiveSize+1))
	if err != nil || len(data) > maxArchiveSize {
		return nil, nil, 0, ErrUnavailable
	}
	file := bytes.NewReader(data)
	report, offset, err := DecodeArchive(file, int64(len(data)), id, time.Now())
	if err != nil {
		return nil, nil, 0, err
	}
	if report.Destination != "" && report.Destination != r.destinationID {
		return nil, nil, 0, fs.ErrNotExist
	}
	report.Destination = ""
	return file, report, offset, nil
}

type spoolFile struct {
	destination *destination
	name        string
}

type uploadJob struct {
	spoolFile
	remote   *remoteArchive
	attempts int
}

type uploadResult struct {
	job      uploadJob
	uploaded bool
	failed   bool
	corrupt  bool
	bytes    int64
}

var errCorruptSpool = errors.New("invalid local failure report archive")

func archiveEnd(file io.Reader) time.Time {
	var prefix [8]byte
	if _, err := io.ReadFull(file, prefix[:]); err != nil || string(prefix[:4]) != magic {
		return time.Time{}
	}
	size := binary.BigEndian.Uint32(prefix[4:])
	if size == 0 || size > maxHeader {
		return time.Time{}
	}
	data := make([]byte, size)
	var header struct{ Ended time.Time }
	if _, err := io.ReadFull(file, data); err != nil || common.Unmarshal(data, &header) != nil {
		return time.Time{}
	}
	return header.Ended
}

func (j *uploadJob) compress(encoder *zstd.Encoder, cfg *Settings) ([]byte, int64, time.Time, error) {
	root, err := j.destination.open(false)
	if err != nil {
		return nil, 0, time.Time{}, err
	}
	defer root.Close()
	file, err := openRegular(root, j.name)
	if err != nil {
		return nil, 0, time.Time{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, 0, time.Time{}, err
	}
	if info.Size() > maxArchiveSize {
		return nil, info.Size(), time.Time{}, errCorruptSpool
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := archiveIO.WaitN(ctx, int(info.Size())); err != nil {
		return nil, 0, time.Time{}, err
	}
	data, err := io.ReadAll(io.LimitReader(file, maxArchiveSize+1))
	if err != nil {
		return nil, 0, time.Time{}, err
	}
	if int64(len(data)) != info.Size() {
		return nil, 0, time.Time{}, io.ErrUnexpectedEOF
	}
	id, _ := strings.CutSuffix(filepath.Base(j.name), spoolSuffix)
	report, _, err := DecodeArchive(bytes.NewReader(data), info.Size(), id, time.Now())
	if errors.Is(err, ErrUnavailable) {
		return nil, info.Size(), time.Time{}, errCorruptSpool
	}
	if err != nil {
		return nil, info.Size(), time.Time{}, err
	}
	j.remote = cfg.archiveForSpool(report.Destination, time.Now())
	if j.remote == nil {
		return nil, info.Size(), time.Time{}, errCorruptSpool
	}
	return encoder.EncodeAll(data, nil), info.Size(), report.Ended.Add(retention), nil
}

func (j uploadJob) put(ctx context.Context, data []byte) error {
	id, _ := strings.CutSuffix(filepath.Base(j.name), spoolSuffix)
	result, err := j.remote.store.PutObject(ctx, &oss.PutObjectRequest{
		Bucket: oss.Ptr(j.remote.settings.Bucket), Key: oss.Ptr(j.remote.settings.key(id)),
		Body: bytes.NewReader(data), ContentType: oss.Ptr("application/zstd"),
	})
	if err != nil {
		return err
	}
	checksum := strconv.FormatUint(crc64.Checksum(data, uploadCRC), 10)
	if oss.ToString(result.HashCRC64) != checksum {
		return errors.New("failure report OSS upload CRC64 mismatch")
	}
	return nil
}

func runUploads(jobs <-chan uploadJob, results chan<- uploadResult) {
	encoder, _ := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithEncoderCRC(true), zstd.WithWindowSize(1<<20))
	defer encoder.Close()
	requests := rate.NewLimiter(20, 1)
	bandwidth := rate.NewLimiter(4<<20, maxCompressedSize)
	for job := range jobs {
		results <- uploadOnce(job, encoder, requests, bandwidth)
	}
}

func uploadOnce(job uploadJob, encoder *zstd.Encoder, requests, bandwidth *rate.Limiter) uploadResult {
	result := uploadResult{job: job}
	cfg := configured.Load()
	if cfg == nil || cfg.remote != job.remote || !cfg.maintainsSpool(job.destination.path) {
		return result
	}
	data, size, expires, err := job.compress(encoder, cfg)
	result.bytes = size
	if err != nil {
		result.corrupt = errors.Is(err, errCorruptSpool)
		return result
	}
	ctx, cancel := context.WithDeadline(context.Background(), expires)
	defer cancel()
	if err = requests.Wait(ctx); err != nil {
		return result
	}
	if err = bandwidth.WaitN(ctx, len(data)); err != nil {
		return result
	}
	if configured.Load() != cfg || cfg.archiveForSpool(job.remote.destinationID, time.Now()) != job.remote {
		return result
	}
	requestCtx, stop := context.WithTimeout(ctx, 15*time.Second)
	defer stop()
	result.job.attempts++
	if err = job.put(requestCtx, data); err != nil {
		uploadFailures.Add(1)
		result.failed = true
		return result
	}
	result.uploaded = true
	return result
}
