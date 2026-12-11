package failurereport

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type spoolScan struct {
	buckets []string
	bucket  string
	cursor  *os.File
	next    time.Time
}

func (s *spoolScan) close() {
	if s.cursor != nil {
		_ = s.cursor.Close()
	}
	*s = spoolScan{}
}

// discover resumes a bounded scan after restart or overflow of the publication queue.
func (s *spoolScan) discover(root *os.Root, now time.Time, enqueue func(string)) {
	if now.Before(s.next) || !maintenanceIO.AllowN(time.Now(), 33*4096) {
		return
	}
	if s.buckets == nil && s.cursor == nil {
		entries, err := fs.ReadDir(root.FS(), ".")
		if err != nil {
			return
		}
		for _, entry := range entries {
			begin, err := bucketTime(entry.Name())
			if err == nil && entry.IsDir() && now.Before(begin.Add(bucketWidth+retention)) {
				s.buckets = append(s.buckets, entry.Name())
			}
		}
	}
	if s.cursor == nil {
		if len(s.buckets) == 0 {
			s.close()
			s.next = now.Add(time.Minute)
			return
		}
		s.bucket = s.buckets[0]
		s.buckets = s.buckets[1:]
		bucket, err := privateDirectory(root, s.bucket)
		if err != nil {
			return
		}
		s.cursor, err = bucket.Open(".")
		_ = bucket.Close()
		if err != nil {
			return
		}
	}
	files, err := s.cursor.ReadDir(32)
	for _, file := range files {
		id, ok := strings.CutSuffix(file.Name(), spoolSuffix)
		if ok && file.Type().IsRegular() && ValidID(id) {
			enqueue(filepath.Join(s.bucket, file.Name()))
		}
	}
	if err != nil {
		_ = s.cursor.Close()
		s.cursor = nil
		if len(s.buckets) == 0 || !errors.Is(err, io.EOF) {
			s.close()
			s.next = now.Add(time.Minute)
		}
	}
}

func (d *destination) removeSpoolFile(name string, size int64) bool {
	if d.claim == nil {
		return false
	}
	root, err := d.open(false)
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	defer root.Close()
	if current, err := root.Stat("."); err != nil || d.identity == nil || !os.SameFile(d.identity, current) {
		return false
	}
	if err := root.Remove(name); err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	d.files = max(0, d.files-1)
	d.bytes = max(0, d.bytes-size)
	return true
}
