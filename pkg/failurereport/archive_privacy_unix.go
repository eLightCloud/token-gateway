//go:build !windows

package failurereport

import (
	"io/fs"
	"os"
)

func mkdirArchive(root *os.Root, name string) error {
	return root.Mkdir(name, 0700)
}

func checkArchivePrivacy(_ *os.Root, _ string, info fs.FileInfo) error {
	if info.Mode().Perm()&0077 != 0 {
		return fs.ErrPermission
	}
	return nil
}

// The exclusively created temporary file already has mode 0600.
func checkNewArchiveFile(_ *os.File) error { return nil }
