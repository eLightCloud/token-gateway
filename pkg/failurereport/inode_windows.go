package failurereport

import (
	"os"

	"golang.org/x/sys/windows"
	"unsafe"
)

var archiveDiskSpace = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

func archiveSpace(path string) (used, free, inodes uint64) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, 0
	}
	var total, available uint64
	ok, _, _ := archiveDiskSpace.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&free)),
		uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&available)))
	if ok == 0 {
		return 0, 0, 0
	}
	return total - available, free, ^uint64(0)
}

func claimArchive(file *os.File) error {
	var lock windows.Overlapped
	return windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &lock)
}
