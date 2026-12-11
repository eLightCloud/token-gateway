package common

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

type cacheDirectoryUsage struct {
	files   map[string]int64
	stored  int64
	pending int64
}

var cacheDirectoryUsages = struct {
	sync.Mutex
	byPath map[string]*cacheDirectoryUsage
}{byPath: make(map[string]*cacheDirectoryUsage)}

// Matches the filenames issued by createDiskCacheFile, including before directory accounting.
var diskCacheFilename = regexp.MustCompile(`^(body|file)-[0-9a-f]{8}-[0-9]+\.tmp$`)

func isDiskCacheFile(entry fs.DirEntry) bool {
	return entry.Type().IsRegular() && diskCacheFilename.MatchString(entry.Name())
}

// The caller holds cacheDirectoryUsages. Initialize once so retained files also use the budget.
func diskCacheUsageLocked(dir string) *cacheDirectoryUsage {
	if usage := cacheDirectoryUsages.byPath[dir]; usage != nil {
		return usage
	}
	usage := &cacheDirectoryUsage{files: make(map[string]int64)}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		name := entry.Name()
		if !isDiskCacheFile(entry) {
			continue
		}
		if info, err := entry.Info(); err == nil {
			usage.files[filepath.Join(dir, name)] = info.Size()
			usage.stored += info.Size()
		}
	}
	cacheDirectoryUsages.byPath[dir] = usage
	return usage
}

// Body storage uses the existing cache budget as an admission check, without
// treating the wire Content-Length as a bound on decoded bytes.
func bodyDiskCacheTarget(size int64) (string, bool) {
	config := GetDiskCacheConfig()
	if !config.Enabled || size < int64(config.ThresholdMB)<<20 {
		return "", false
	}
	dir := filepath.Join(diskCacheBasePath(config.Path), diskCacheDir)
	budget := int64(config.MaxSizeMB) << 20
	if size > budget {
		return "", false
	}
	cacheDirectoryUsages.Lock()
	defer cacheDirectoryUsages.Unlock()
	usage := diskCacheUsageLocked(dir)
	if size > budget-usage.stored {
		usage.forgetMissingFiles()
	}
	return dir, size <= budget-usage.stored
}

// reserveDiskCache reserves capacity until the write fails or is counted as a stored file.
func reserveDiskCache(size int64) (string, bool) {
	config := GetDiskCacheConfig()
	if !config.Enabled || size <= 0 {
		return "", false
	}
	budget := int64(config.MaxSizeMB) << 20
	if size > budget {
		return "", false
	}
	dir := filepath.Join(diskCacheBasePath(config.Path), diskCacheDir)
	cacheDirectoryUsages.Lock()
	defer cacheDirectoryUsages.Unlock()
	usage := diskCacheUsageLocked(dir)
	if size > budget-usage.stored-usage.pending {
		usage.forgetMissingFiles()
		if size > budget-usage.stored-usage.pending {
			return "", false
		}
	}
	space := cacheDiskSpace(dir)
	if space.Total == 0 || uint64(size)+uint64(usage.pending) > space.Free {
		return "", false
	}
	usage.pending += size
	return dir, true
}

// Operators can remove files outside the application while the process stays up.
func (usage *cacheDirectoryUsage) forgetMissingFiles() {
	for path, bytes := range usage.files {
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			delete(usage.files, path)
			usage.stored -= bytes
		}
	}
}

func releaseDiskCacheReservation(dir string, size int64) {
	cacheDirectoryUsages.Lock()
	defer cacheDirectoryUsages.Unlock()
	cacheDirectoryUsages.byPath[dir].pending -= size
}

func recordDiskCacheFile(path string, size int64) {
	cacheDirectoryUsages.Lock()
	defer cacheDirectoryUsages.Unlock()
	usage := diskCacheUsageLocked(filepath.Dir(path))
	usage.stored += size - usage.files[path]
	usage.files[path] = size
}

func ForgetDiskCacheFile(path string) {
	cacheDirectoryUsages.Lock()
	defer cacheDirectoryUsages.Unlock()
	if usage := cacheDirectoryUsages.byPath[filepath.Dir(path)]; usage != nil {
		usage.stored -= usage.files[path]
		delete(usage.files, path)
	}
}
