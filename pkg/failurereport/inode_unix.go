//go:build !windows

package failurereport

import (
	"golang.org/x/sys/unix"
	"os"
)

func archiveSpace(path string) (used, free, inodes uint64) {
	var stat unix.Statfs_t
	if unix.Statfs(path, &stat) != nil {
		return 0, 0, 0
	}
	used = (uint64(stat.Blocks) - uint64(stat.Bfree)) * uint64(stat.Bsize)
	free = uint64(stat.Bavail) * uint64(stat.Bsize)
	inodes = uint64(stat.Ffree)
	if stat.Files == 0 {
		inodes = ^uint64(0)
	}
	return
}

func claimArchive(file *os.File) error { return unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB) }
