package failurereport

import (
	"bufio"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"golang.org/x/time/rate"
)

const (
	OptionKey    = "failure_report_setting.archive"
	bucketFormat = "200601021504"
	bucketWidth  = 15 * time.Minute
	retention    = 48 * time.Hour
	magic        = "FR01"
	maxHeader    = 128 << 10
	maxFiles     = 100000
)

type Settings struct {
	Enabled        bool        `json:"enabled,omitempty"`
	Mode           CaptureMode `json:"mode,omitempty"`
	OSS            OSSSettings `json:"oss"`
	Directory      string      `json:"directory"`
	MaxMiB         int64       `json:"max_mib"`
	Nodes          string      `json:"nodes"`
	Retired        []string    `json:"retired,omitempty"`
	ForgetRetired  string      `json:"forget_retired,omitempty"`
	OSSChangeAfter int64       `json:"oss_change_after,omitempty"`
	BoundSpoolOnly bool        `json:"bound_spool_only,omitempty"`
	remote         *remoteArchive
	prior          []priorArchive
	expiredHistory bool
	validUntil     *atomic.Int64
}

var configured atomic.Pointer[Settings]
var uploadFailures atomic.Int64
var uploadAbandoned atomic.Int64
var corruptSpools atomic.Int64
var configureMu sync.Mutex
var active atomic.Pointer[destination]
var wake = make(chan struct{}, 1)
var start sync.Once

// Keep a slice of the node's 16 MiB/s archive I/O budget available for maintenance.
var archiveIO = rate.NewLimiter(15<<20, 2<<20)
var maintenanceIO = rate.NewLimiter(1<<20, 1<<20)
var idPattern = regexp.MustCompile(`^[0-9]{23}[A-Za-z0-9]{16}(-ws-[0-9]+|-ws-rejected-[0-9]+)?$`)

func ValidID(id string) bool { return len(id) <= 80 && idPattern.MatchString(id) }

func ParseSettings(value string) (Settings, error) {
	var cfg Settings
	if err := common.UnmarshalJsonStr(value, &cfg); err != nil {
		return cfg, common.NewMessage("Invalid failure report settings")
	}
	if cfg.Mode == "" {
		cfg.Mode = CaptureOff
		if cfg.Enabled {
			cfg.Mode = CaptureErrors
		}
	}
	cfg.Enabled = false
	if cfg.Mode != CaptureOff && cfg.Mode != CaptureErrors && cfg.Mode != CaptureAll {
		return cfg, common.NewMessage("Invalid failure report capture mode")
	}
	cfg.OSS.CredentialsConfigured = false
	if cfg.OSS.AuthMode == "ecs" {
		cfg.OSS.AuthMode = ""
	}
	if !cfg.OSS.valid() {
		return cfg, common.NewMessage("Invalid failure report OSS configuration")
	}
	cfg.Directory = strings.TrimSpace(cfg.Directory)
	if cfg.Directory != "" && (!filepath.IsAbs(cfg.Directory) || filepath.Clean(cfg.Directory) == string(filepath.Separator) || strings.IndexByte(cfg.Directory, 0) >= 0) ||
		cfg.MaxMiB < 0 || cfg.MaxMiB > 1048576 || len(cfg.Nodes) > 1024 || len(cfg.Retired) > 16 ||
		cfg.Mode.enabled() && (cfg.Directory == "" || cfg.MaxMiB < 1) {
		return cfg, common.NewMessage("Use an absolute archive directory and a positive size limit")
	}
	if cfg.Directory != "" {
		cfg.Directory = filepath.Clean(cfg.Directory)
	}
	for i, path := range cfg.Retired {
		if !filepath.IsAbs(path) || filepath.Clean(path) == string(filepath.Separator) || strings.IndexByte(path, 0) >= 0 {
			return cfg, common.NewMessage("Invalid failure report settings")
		}
		cfg.Retired[i] = filepath.Clean(path)
	}
	return cfg, nil
}

func Configure(value string) {
	cfg, err := ParseStoredSettings(value)
	if err == nil {
		cfg.Publish(time.Now())
	}
}

// Publish refreshes capture authorization from the time the primary DB read began.
// Re-reading an unchanged option keeps the writer and its in-flight requests.
func (cfg Settings) Publish(verifiedAt time.Time) {
	configureMu.Lock()
	defer configureMu.Unlock()
	old := configured.Load()
	deadline := verifiedAt.Add(configValidity).UnixNano()
	if old != nil && old.Mode == cfg.Mode && old.OSS == cfg.OSS && cfg.samePriorArchives(old) && old.BoundSpoolOnly == cfg.BoundSpoolOnly && old.Directory == cfg.Directory &&
		old.MaxMiB == cfg.MaxMiB && old.Nodes == cfg.Nodes && slices.Equal(old.Retired, cfg.Retired) &&
		(old.validUntil == nil || time.Now().UnixNano() < old.validUntil.Load()) {
		if old.validUntil != nil {
			old.validUntil.Store(deadline)
		}
		return
	}
	if cfg.Mode.enabled() {
		cfg.validUntil = new(atomic.Int64)
		cfg.validUntil.Store(deadline)
	}
	if old != nil && old.OSS == cfg.OSS {
		cfg.remote = old.remote
	} else {
		cfg.remote = newRemoteArchive(cfg.OSS)
	}
	for i := range cfg.prior {
		cfg.prior[i].remote = newRemoteArchive(cfg.prior[i].OSS)
	}
	configured.Store(&cfg)
	active.Store(nil)
	select {
	case wake <- struct{}{}:
	default:
	}
}

func Start() { start.Do(func() { go work() }) }

type destination struct {
	path           string
	nodeDir        string
	healthyUntil   atomic.Int64
	bytes          int64
	files          int
	scanned        bool
	identity       fs.FileInfo
	needed         int64
	diskBudget     int64
	freeInodes     uint64
	claim          *os.File
	cursor         *os.File
	cursorBucket   string
	scannedThrough string
	uploadScan     spoolScan
	threshold      float64
	readSpace      func(string) (uint64, uint64, uint64)
}

func nodeDirectory(node string) string {
	if node == "" {
		return "local"
	}
	return fmt.Sprintf("node-%x", sha256.Sum256([]byte(node)))[:25]
}

func localNode() string {
	return common.GetNodeIdentity().Name
}

func openArchive(path string, create bool) (*os.Root, error) {
	parent, err := openArchiveDirectory(path)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	const name = "relay-failure-reports"
	if create {
		if err = mkdirArchive(parent, name); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	return privateDirectory(parent, name)
}

func privateDirectory(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fs.ErrPermission
	}
	dir, err := root.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	if err := checkArchivePrivacy(dir, ".", info); err != nil {
		_ = dir.Close()
		return nil, err
	}
	return dir, nil
}

func (d *destination) open(create bool) (*os.Root, error) {
	base, err := openArchive(d.path, create)
	if err != nil {
		return nil, err
	}
	defer base.Close()
	node := cmp.Or(d.nodeDir, "local")
	if create {
		if err = mkdirArchive(base, node); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	return privateDirectory(base, node)
}

func work() {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	destinations := map[spoolLocation]*destination{}
	nodeScans := map[string]*nodeSpoolScan{}
	register := func(key spoolLocation) {
		if destinations[key] == nil {
			destinations[key] = &destination{path: key.path, nodeDir: key.nodeDir}
		}
	}
	lastWarning := time.Time{}
	lastBacklogLog := time.Time{}
	partCounts := make(map[string]int)
	jobs := make(chan uploadJob, 128)
	results := make(chan uploadResult, 1)
	go runUploads(jobs, results)
	uploads := spoolUploads{jobs: jobs, pending: make(map[spoolFile]queuedUpload)}
	enqueue := func(d *destination, name string) {
		cfg := configured.Load()
		if cfg != nil && (cfg.remote != nil || len(cfg.prior) > 0) && cfg.maintainsSpool(d.path) {
			uploads.enqueue(spoolFile{destination: d, name: name}, cfg.remote)
		}
	}
	refresh := func() {
		cfg := configured.Load()
		if cfg == nil {
			return
		}
		uploads.retry(cfg, time.Now())
		node := localNode()
		ownDir := nodeDirectory(node)
		writer := spoolLocation{cfg.Directory, ownDir}
		writing := cfg.Directory != "" && cfg.Mode.enabled() && cfg.acceptsNode(node)
		if writing {
			// Check the writer first. Backlog discovery on a retired volume must
			// not consume its entire maintenance allowance before admission.
			register(writer)
			d := destinations[writer]
			ready := d.maintain(cfg, true, time.Now().UTC())
			if ready && configured.Load() == cfg {
				active.Store(d)
			} else {
				active.CompareAndSwap(d, nil)
			}
			if !ready && time.Since(lastWarning) >= time.Minute {
				common.SysLog("Failure report archive is paused because storage is unavailable or over budget")
				lastWarning = time.Now()
			}
		}
		for path, scan := range nodeScans {
			if !cfg.maintainsSpool(path) {
				scan.close()
				delete(nodeScans, path)
			}
		}
		for _, path := range append(slices.Clone(cfg.Retired), cfg.Directory) {
			if path == "" {
				continue
			}
			register(spoolLocation{path, ownDir})
			if nodeScans[path] == nil {
				nodeScans[path] = &nodeSpoolScan{}
			}
			nodeScans[path].discover(path, time.Now(), register)
		}
		for key, d := range destinations {
			path := key.path
			if !cfg.maintainsSpool(path) {
				active.CompareAndSwap(d, nil)
				d.resetDirectory()
				for file := range uploads.pending {
					if file.destination == d {
						delete(uploads.pending, file)
					}
				}
				delete(destinations, key)
				continue
			}
			if key != writer || !writing {
				d.maintain(cfg, false, time.Now().UTC())
				active.CompareAndSwap(d, nil)
			}
			if (cfg.remote != nil || len(cfg.prior) > 0) &&
				d.claim != nil && d.scanned && len(uploads.pending) < cap(jobs)/2 {
				if root, err := d.open(false); err == nil {
					d.uploadScan.discover(root, time.Now(), func(name string) { enqueue(d, name) })
					_ = root.Close()
				}
			}
			if key.nodeDir != ownDir && d.canReleaseRecovery(cfg, uploads, time.Now()) {
				d.resetDirectory()
				delete(destinations, key)
			}
		}
		now := time.Now()
		if now.Sub(lastBacklogLog) >= time.Minute {
			var files int
			var bytes int64
			for _, d := range destinations {
				files += d.files
				bytes += d.bytes
			}
			var oldest time.Time
			for file := range uploads.pending {
				bucket, err := bucketTime(filepath.Dir(file.name))
				if err == nil && (oldest.IsZero() || bucket.Before(oldest)) {
					oldest = bucket
				}
			}
			age := time.Duration(0)
			if !oldest.IsZero() {
				age = now.Sub(oldest).Round(time.Second)
			}
			if files > 0 {
				common.SysLog(fmt.Sprintf("Failure report spool: files=%d, bytes=%d, oldest upload queue bucket age=%s", files, bytes, age))
				lastBacklogLog = now
			}
		}
		admissions, contention, failures := admissionMisses.Swap(0), contentionDrops.Swap(0), dropped.Swap(0)
		cancelled, recovered, uploadErrors := cancelledRequests.Swap(0), recoveredRequests.Swap(0), uploadFailures.Swap(0)
		abandoned, corrupt, paused := uploadAbandoned.Swap(0), corruptSpools.Swap(0), storageMisses.Swap(0)
		if admissions+contention+failures+cancelled+recovered+uploadErrors+abandoned+corrupt+paused > 0 || len(partCounts) > 0 {
			common.SysLog(fmt.Sprintf("Failure reports: admission denied=%d, storage paused=%d, capture contention=%d, archives dropped=%d, client cancellations=%d, recovered retries=%d, upload failures=%d, uploads abandoned=%d, corrupt archives=%d, published parts=%v", admissions, paused, contention, failures, cancelled, recovered, uploadErrors, abandoned, corrupt, partCounts))
			clear(partCounts)
		}
	}
	for {
		select {
		case <-tick.C:
			refresh()
		case <-wake:
			refresh()
		case result := <-results:
			uploads.complete(result, time.Now())
		case c := <-queue:
			cfg := configured.Load()
			if cfg != c.config || active.Load() != c.root || !c.root.save(cfg, &c.report) {
				dropped.Add(1)
			} else {
				enqueue(c.root, filepath.Join(c.report.Ended.Truncate(bucketWidth).Format(bucketFormat), c.report.ID+spoolSuffix))
				for _, p := range c.report.Parts {
					switch p.Status {
					case "media_skipped", "unclassified", "truncated", "budget_exceeded", "not_observed":
						partCounts[p.Status]++
					}
				}
			}
			pending.Add(-int64(c.budget))
			retained.Add(-int64(c.budget))
		}
	}
}

func bucketTime(name string) (time.Time, error) {
	t, err := time.Parse(bucketFormat, name)
	if err == nil && !t.Equal(t.Truncate(bucketWidth)) {
		err = fs.ErrInvalid
	}
	return t, err
}

func entryKind(e fs.DirEntry) (published, temp bool) {
	if !e.Type().IsRegular() {
		return false, false
	}
	if base, ok := strings.CutSuffix(e.Name(), spoolSuffix); ok {
		return ValidID(base), false
	}
	base, ok := strings.CutSuffix(e.Name(), ".bin")
	if ok {
		return ValidID(base), false
	}
	if base, ok := strings.CutSuffix(e.Name(), ".replay"); ok {
		return ValidID(base), false
	}
	base, ok = strings.CutSuffix(e.Name(), ".tmp")
	return false, ok && ValidID(base)
}

func (d *destination) maintain(cfg *Settings, current bool, now time.Time) bool {
	sample, err := common.InspectDeploymentDisk(d.path)
	if err != nil {
		d.resetDirectory()
		return false
	}
	root, err := d.open(current)
	if err != nil {
		d.resetDirectory()
		return false
	}
	defer root.Close()
	identity, err := root.Stat(".")
	if err != nil {
		d.resetDirectory()
		return false
	}
	if d.identity == nil || !os.SameFile(d.identity, identity) {
		d.resetDirectory()
		d.identity = identity
	}
	if d.claim == nil {
		file, err := root.OpenFile(".owner", os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return false
		}
		if err := claimArchive(file); err != nil {
			_ = file.Close()
			return false
		}
		d.claim = file
	}

	d.threshold = 80
	business := common.GetPerformanceMonitorConfig()
	if business.Enabled && business.DiskPath != "" && business.DiskThreshold > 0 &&
		sample.MayShareFilesystem(common.GetSystemStatus().DeploymentDisk) {
		d.threshold = min(d.threshold, float64(business.DiskThreshold)-2)
	}
	deadline := time.Now().Add(25 * time.Millisecond)
	if !maintenanceIO.AllowN(time.Now(), 4096) {
		return false
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		d.resetDirectory()
		return false
	}
	limit := cfg.MaxMiB << 20
	headroom := max(int64(64<<10), d.needed)
	if current {
		d.sampleSpace(root.Name())
	}
	pressure := func() bool {
		return current && (d.diskBudget < headroom+(16<<10) || d.freeInodes <= 129 ||
			d.bytes+headroom > limit || d.files >= maxFiles)
	}
	remaining := 512
	for _, inventory := range []bool{true, false} {
		if inventory && d.scanned {
			continue
		}
		for _, bucket := range entries {
			name := bucket.Name()
			begin, err := bucketTime(name)
			if err != nil || !bucket.IsDir() {
				continue
			}
			if inventory && name <= d.scannedThrough {
				continue
			}
			if !inventory && now.Before(begin.Add(retention)) {
				break
			}
			for {
				batch := min(remaining, 32)
				// Reserve directory reads, stats and unlinks within the maintenance budget.
				if batch == 0 || time.Now().After(deadline) ||
					!maintenanceIO.AllowN(time.Now(), (1+2*batch)*4096) {
					if inventory {
						return false
					}
					break
				}
				done, err := d.scanBucket(root, name, batch, now)
				if err != nil {
					d.resetDirectory()
					return false
				}
				remaining -= batch
				if !inventory && current && (d.diskBudget < headroom+(16<<10) || d.freeInodes <= 129) {
					d.sampleSpace(root.Name())
				}
				if done {
					if inventory {
						d.scannedThrough = name
					}
					break
				}

			}
			if !inventory && (remaining == 0 || time.Now().After(deadline) || d.cursor != nil) {
				break
			}
		}
		if inventory {
			d.scanned = true
		}
	}
	if current && !pressure() {
		d.needed = 0
		d.healthyUntil.Store(now.Add(25 * time.Second).Unix())
		return true
	}
	d.healthyUntil.Store(0)
	return false
}

func (d *destination) resetDirectory() {
	d.closeCursor()
	d.uploadScan.close()
	if d.claim != nil {
		_ = d.claim.Close()
		d.claim = nil
	}
	d.identity = nil
	d.scanned, d.scannedThrough = false, ""
	d.bytes, d.files, d.needed = 0, 0, 0
	d.healthyUntil.Store(0)
}

func (d *destination) closeCursor() {
	if d.cursor != nil {
		_ = d.cursor.Close()
		d.cursor, d.cursorBucket = nil, ""
	}
}

// scanBucket resumes at the previous directory position. Inventory counts
// published files, while cleanup removes them after inventory is complete.
func (d *destination) scanBucket(root *os.Root, name string, limit int, now time.Time) (bool, error) {
	if d.cursorBucket != name {
		d.closeCursor()
		bucket, err := privateDirectory(root, name)
		if err != nil {
			return false, err
		}
		dir, err := bucket.Open(".")
		_ = bucket.Close()
		if err != nil {
			return false, err
		}
		d.cursor, d.cursorBucket = dir, name
	}
	entries, err := d.cursor.ReadDir(limit)
	for _, entry := range entries {
		published, temp := entryKind(entry)
		if !published && !temp {
			continue
		}
		info, statErr := entry.Info()
		if errors.Is(statErr, fs.ErrNotExist) {
			continue
		}
		if statErr != nil {
			return false, statErr
		}
		if !d.scanned && published {
			d.files++
			d.bytes += info.Size()
			continue
		}
		if published {
			begin, _ := bucketTime(name)
			if now.Before(begin.Add(bucketWidth + retention)) {
				file, openErr := openRegular(root, filepath.Join(name, entry.Name()))
				if openErr != nil {
					if errors.Is(openErr, fs.ErrNotExist) {
						continue
					}
					return false, openErr
				}
				ended := archiveEnd(file)
				_ = file.Close()
				if ended.IsZero() || now.Before(ended.Add(retention)) {
					continue
				}
			}
		}
		if removeErr := root.Remove(filepath.Join(name, entry.Name())); removeErr != nil {
			return false, removeErr
		}
		if published {
			d.files--
			d.bytes -= info.Size()
		}
	}
	if errors.Is(err, io.EOF) {
		d.closeCursor()
		if d.scanned {
			_ = root.Remove(name)
		}
		return true, nil
	}
	return false, err
}

func (d *destination) sampleSpace(path string) {
	read := d.readSpace
	if read == nil {
		read = archiveSpace
	}
	used, free, inodes := read(path)
	d.diskBudget = max(0, min(int64(free)-(16<<20), int64((float64(used)+float64(free))*d.threshold/100)-int64(used)))
	d.freeInodes = inodes
}

func (d *destination) save(cfg *Settings, r *Report) bool {
	now := time.Now()
	if !cfg.canCapture(now) || now.Unix() > d.healthyUntil.Load() || !now.Before(r.Ended.Add(retention)) {
		return false
	}
	if cfg.remote != nil && r.Destination != cfg.remote.destinationID {
		return false
	}
	for _, p := range r.Parts {
		p.seal()
	}
	offset := int64(0)
	for _, p := range r.Parts {
		p.Offset = offset
		offset += int64(p.Length)
	}
	header, err := common.Marshal(r)
	size := 8 + int64(len(header)) + offset
	if err != nil || len(header) > maxHeader || size > cfg.MaxMiB<<20 {
		return false
	}
	if err := archiveIO.WaitN(context.Background(), int(size)); err != nil {
		return false
	}
	root, err := d.open(false)
	if err != nil {
		d.healthyUntil.Store(0)
		return false
	}
	defer root.Close()
	if current, err := root.Stat("."); err != nil || d.identity == nil || !os.SameFile(d.identity, current) {
		d.healthyUntil.Store(0)
		return false
	}
	d.sampleSpace(root.Name())
	// Keep headroom for the filesystem allocation and a new bucket.
	diskCost := size + (16 << 10)
	if d.bytes+size > cfg.MaxMiB<<20 || d.files >= maxFiles || d.diskBudget <= diskCost || d.freeInodes <= 129 {
		d.needed = max(d.needed, size)
		d.healthyUntil.Store(0)
		return false
	}
	bucket := r.Ended.Truncate(bucketWidth).Format(bucketFormat)
	if err = mkdirArchive(root, bucket); err != nil && !errors.Is(err, fs.ErrExist) {
		d.healthyUntil.Store(0)
		return false
	}
	dir, err := privateDirectory(root, bucket)
	if err != nil {
		d.healthyUntil.Store(0)
		return false
	}
	defer dir.Close()
	tmp, final := r.ID+".tmp", r.ID+spoolSuffix
	if _, err = dir.Lstat(final); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	file, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		d.healthyUntil.Store(0)
		return false
	}
	published := false
	defer func() {
		if !published {
			if err := dir.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
				d.resetDirectory()
			}
		}
	}()
	if err = checkNewArchiveFile(file); err != nil {
		_ = file.Close()
		d.healthyUntil.Store(0)
		return false
	}
	w := bufio.NewWriterSize(file, 32<<10)
	_, _ = w.WriteString(magic)
	_, _ = w.Write(binary.BigEndian.AppendUint32(nil, uint32(len(header))))
	_, _ = w.Write(header)
	for _, p := range r.Parts {
		if p.Length == 0 {
			continue
		}
		_, _ = w.Write(p.head)
		_, _ = w.Write(p.tail[p.tailNext:])
		_, _ = w.Write(p.tail[:p.tailNext])
	}
	writeErr := w.Flush()
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil || configured.Load() != cfg || !cfg.canCapture(time.Now()) || r.Expired() || dir.Rename(tmp, final) != nil {
		d.healthyUntil.Store(0)
		return false
	}
	published = true
	d.bytes += size
	d.files++
	d.diskBudget -= diskCost
	d.freeInodes -= 2
	return true
}

func (p *Part) seal() {
	if p.tailNext > 0 {
		// Rotate the tail so its oldest retained byte comes first.
		slices.Reverse(p.tail[:p.tailNext])
		slices.Reverse(p.tail[p.tailNext:])
		slices.Reverse(p.tail)
		p.tailNext = 0
	}
	if p.messageRing {
		// Rotate the message ring to begin at the first retained frame.
		start := (p.messageCursor + len(p.head) - p.messageBytes) % len(p.head)
		slices.Reverse(p.head[:start])
		slices.Reverse(p.head[start:])
		slices.Reverse(p.head)
		p.head = p.head[:p.messageBytes]
	}
	if p.Status == "media_skipped" {
		p.head, p.tail, p.Messages = nil, nil, nil
	}
	p.Length = len(p.head) + len(p.tail)
	p.Omitted = max(0, p.Observed-int64(p.Length))
	if len(p.tail) > 0 && p.Omitted > 0 {
		p.Head = len(p.head)
	}
}

func (r *Report) Expired() bool { return !time.Now().Before(r.Ended.Add(retention)) }

var ErrUnavailable = errors.New("failure report archive unavailable")

func AcquireRead() (func(), bool) {
	select {
	case readSlots <- struct{}{}:
		return func() { <-readSlots }, true
	default:
		return nil, false
	}
}

func openRegular(dir *os.Root, name string) (*os.File, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrPermission
	}
	if err := checkArchivePrivacy(dir, name, info); err != nil {
		return nil, err
	}
	return dir.Open(name)
}

// DecodeArchive validates a bounded archive and returns its index and payload offset.
func DecodeArchive(f io.Reader, length int64, id string, now time.Time) (*Report, int64, error) {
	var prefix [8]byte
	if _, err := io.ReadFull(f, prefix[:]); err != nil || string(prefix[:4]) != magic {
		return nil, 0, ErrUnavailable
	}
	size := binary.BigEndian.Uint32(prefix[4:])
	if size == 0 || size > maxHeader {
		return nil, 0, ErrUnavailable
	}
	data := make([]byte, size)
	var r Report
	if _, err := io.ReadFull(f, data); err != nil || common.Unmarshal(data, &r) != nil || r.Ended.IsZero() || len(r.Parts) > maxParts+2 {
		return nil, 0, ErrUnavailable
	}
	if r.ID != id {
		return nil, 0, ErrUnavailable
	}
	if !now.Before(r.Ended.Add(retention)) {
		return nil, 0, fs.ErrNotExist
	}
	var offset int64
	for _, p := range r.Parts {
		if p == nil || p.Offset != offset || p.Length < 0 || p.Length > partLimit {
			return nil, 0, ErrUnavailable
		}
		offset += int64(p.Length)
	}
	start := int64(8) + int64(size)
	if start+offset != length {
		return nil, 0, ErrUnavailable
	}
	return &r, start, nil
}
