package failurereport

import (
	"os"
	"regexp"
	"slices"
	"time"
)

type spoolLocation struct{ path, nodeDir string }

func (s Settings) maintainsSpool(path string) bool {
	return path == s.Directory || slices.Contains(s.Retired, path)
}

var nodeSpoolName = regexp.MustCompile(`^node-[0-9a-f]{20}$`)

// A container may come back with a different hostname on the same volume.
// Discover existing node directories without guessing their original names.
// The per-directory owner lock still arbitrates all reads for upload and cleanup.
type nodeSpoolScan struct {
	cursor *os.File
	next   time.Time
}

func (s *nodeSpoolScan) close() {
	if s.cursor != nil {
		_ = s.cursor.Close()
		s.cursor = nil
	}
}

func (s *nodeSpoolScan) discover(path string, now time.Time, visit func(spoolLocation)) {
	if now.Before(s.next) || !maintenanceIO.AllowN(now, 32*4096) {
		return
	}
	if s.cursor == nil {
		base, err := openArchive(path, false)
		if err != nil {
			s.next = now.Add(time.Minute)
			return
		}
		s.cursor, err = base.Open(".")
		_ = base.Close()
		if err != nil {
			s.next = now.Add(time.Minute)
			return
		}
	}
	entries, err := s.cursor.ReadDir(32)
	for _, entry := range entries {
		if entry.IsDir() && (entry.Name() == "local" || nodeSpoolName.MatchString(entry.Name())) {
			visit(spoolLocation{path: path, nodeDir: entry.Name()})
		}
	}
	if err != nil {
		s.close()
		s.next = now.Add(time.Minute)
	}
}

// A borrowed lock belongs back to the original node when we have finished a
// discovery pass or have no work we can schedule. In-flight results still need
// the same lock for verified removal.
func (d *destination) canReleaseRecovery(cfg *Settings, uploads spoolUploads, now time.Time) bool {
	for file := range uploads.pending {
		if file.destination == d {
			return false
		}
	}
	return d.claim == nil || (d.scanned && (d.files == 0 || (cfg.remote == nil && len(cfg.prior) == 0) || now.Before(d.uploadScan.next) || len(uploads.pending) >= cap(uploads.jobs)/2))
}
