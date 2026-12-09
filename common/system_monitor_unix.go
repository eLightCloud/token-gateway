//go:build !windows

package common

import (
	"golang.org/x/sys/unix"
)

func diskSpaceAt(path string) DiskSpaceInfo {
	info := DiskSpaceInfo{}

	var stat unix.Statfs_t
	err := unix.Statfs(path, &stat)
	if err != nil {
		return info
	}

	// 计算磁盘空间 (显式转换以兼容 FreeBSD，其字段类型为 int64)
	bsize := uint64(stat.Bsize)
	info.Total = uint64(stat.Blocks) * bsize
	info.Free = uint64(stat.Bavail) * bsize
	info.Used = info.Total - uint64(stat.Bfree)*bsize

	if info.Total > 0 {
		info.UsedPercent = float64(info.Used) / float64(info.Total) * 100
	}

	return info
}
