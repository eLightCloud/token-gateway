package common

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	DeploymentDiskPathOption = "performance_setting.monitor_disk_path"
	DiskCachePathOption      = "performance_setting.disk_cache_path"
)

type DeploymentDisk struct {
	Path       string         `json:"path"`
	Space      *DiskSpaceInfo `json:"space,omitempty"`
	MountPoint string         `json:"mount_point,omitempty"`
	FSType     string         `json:"fs_type,omitempty"`
	Failure    *Message       `json:"failure,omitempty"`
	mountID    string
	filesystem string
}

type deploymentMount struct {
	point      string
	kind       string
	id         string
	filesystem string
}

// InspectDeploymentDisk samples the selected directory without substituting another path.
func InspectDeploymentDisk(path string) (DeploymentDisk, error) {
	path = strings.TrimSpace(path)
	sample := DeploymentDisk{Path: path}
	if path == "" {
		sample.Failure = NewMessage("Choose a deployment disk path")
		return sample, sample.Failure
	}
	if !filepath.IsAbs(path) || strings.IndexByte(path, 0) >= 0 {
		sample.Failure = NewMessage("Enter an absolute path on the gateway")
		return sample, sample.Failure
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		sample.Failure = NewMessage("Deployment disk directory is unavailable")
		return sample, sample.Failure
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		sample.Failure = NewMessage("Deployment disk directory is unavailable")
		return sample, sample.Failure
	}
	space := diskSpaceAt(resolved)
	if space.Total == 0 {
		sample.Failure = NewMessage("Deployment disk space could not be read")
		return sample, sample.Failure
	}
	mount, err := deploymentMountAt(resolved)
	if err != nil {
		sample.Failure = NewMessage("Deployment disk space could not be read")
		return sample, sample.Failure
	}
	sample.MountPoint, sample.FSType, sample.mountID = mount.point, mount.kind, mount.id
	sample.filesystem = mount.filesystem
	// A missing bind mount can leave a directory in Docker's root layer.
	if runtime.GOOS == "linux" && sample.MountPoint == "/" && sample.FSType == "overlay" && resolved != "/" && IsRunningInContainer() {
		sample.Failure = NewMessage("Mount the deployment disk into the gateway container")
		return sample, sample.Failure
	}
	space.UsedPercent = deploymentDiskUsedPercent(space)
	sample.Space = &space
	return sample, nil
}

// MayShareFilesystem compares the backing filesystem, including bind mounts.
func (d DeploymentDisk) MayShareFilesystem(other DeploymentDisk) bool {
	return d.filesystem == "" || other.filesystem == "" || d.filesystem == other.filesystem
}

// Use the capacity available to ordinary writes, excluding reserved blocks.
func deploymentDiskUsedPercent(space DiskSpaceInfo) float64 {
	if space.Free == 0 {
		return 100
	}
	return 100 * float64(space.Used) / (float64(space.Used) + float64(space.Free))
}

func ValidatePerformanceDiskPath(key, value string) error {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	switch key {
	case DeploymentDiskPathOption:
		_, err := InspectDeploymentDisk(value)
		return err
	case DiskCachePathOption:
		path := strings.TrimSpace(value)
		if !filepath.IsAbs(path) || strings.IndexByte(path, 0) >= 0 {
			return NewMessage("Enter an absolute path on the gateway")
		}
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() || cacheDiskSpace(filepath.Join(path, diskCacheDir)).Total == 0 {
			return NewMessage("Cache directory is unavailable")
		}
		target := filepath.Join(path, diskCacheDir)
		if _, err := os.Stat(target); errors.Is(err, fs.ErrNotExist) {
			target = path
		}
		file, err := os.CreateTemp(target, ".cache-write-check-*")
		if err != nil {
			return NewMessage("The gateway cannot write to the cache directory")
		}
		closeErr := file.Close()
		removeErr := os.Remove(file.Name())
		if closeErr != nil || removeErr != nil {
			return NewMessage("The gateway cannot write to the cache directory")
		}
	}
	return nil
}

// GetDiskSpaceInfo reports the filesystem backing the actual cache directory, including a mount
// attached directly to that directory. Before the directory is created, it will use its parent.
func GetDiskSpaceInfo() DiskSpaceInfo {
	return cacheDiskSpace(GetDiskCacheDir())
}

func cacheDiskSpace(dir string) DiskSpaceInfo {
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		// A dangling symlink is a broken cache path, not a directory we can create.
		if _, linkErr := os.Lstat(dir); !errors.Is(linkErr, fs.ErrNotExist) {
			return DiskSpaceInfo{}
		}
		return diskSpaceAt(filepath.Dir(dir))
	}
	if err != nil || !info.IsDir() {
		return DiskSpaceInfo{}
	}
	return diskSpaceAt(dir)
}
