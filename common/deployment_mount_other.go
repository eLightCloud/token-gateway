//go:build !linux

package common

import (
	"path/filepath"
	"strings"

	"github.com/shirou/gopsutil/disk"
)

func deploymentMountAt(path string) (deploymentMount, error) {
	partitions, err := disk.Partitions(true)
	if err != nil {
		// Mount metadata is optional on platforms whose partition APIs do not
		// expose directory mounts. The caller still checks the selected path.
		return deploymentMount{}, nil
	}
	var mount deploymentMount
	for _, partition := range partitions {
		relative, err := filepath.Rel(partition.Mountpoint, path)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) &&
			len(partition.Mountpoint) >= len(mount.point) {
			mount = deploymentMount{point: partition.Mountpoint, kind: partition.Fstype, id: partition.Device, filesystem: partition.Device}
		}
	}
	return mount, nil
}
