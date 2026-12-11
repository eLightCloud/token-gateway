package failurereport

import (
	"io/fs"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var archiveUser = sync.OnceValues(func() (*windows.Tokenuser, error) {
	return windows.GetCurrentProcessToken().GetTokenUser()
})

var archiveDACL = sync.OnceValues(func() (*windows.SECURITY_DESCRIPTOR, error) {
	user, err := archiveUser()
	if err != nil {
		return nil, err
	}
	// Protect the directory from a public parent and let new spool files inherit.
	return windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
})

func mkdirArchive(root *os.Root, name string) error {
	sd, err := archiveDACL()
	if err != nil {
		return err
	}
	parent, err := root.Open(".")
	if err != nil {
		return err
	}
	defer parent.Close()
	child, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return err
	}
	// Use the opened parent handle just as os.Root.Mkdir does. The restricted
	// DACL must be present at creation, including for the top-level directory.
	attrs := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(parent.Fd()), ObjectName: child,
		Attributes: windows.OBJ_CASE_INSENSITIVE, SecurityDescriptor: sd}
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	var handle windows.Handle
	var status windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&handle, windows.FILE_READ_ATTRIBUTES, &attrs, &status, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_CREATE,
		windows.FILE_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT, 0, 0)
	if err == windows.STATUS_OBJECT_NAME_COLLISION {
		return fs.ErrExist
	}
	if err != nil {
		return err
	}
	return windows.CloseHandle(handle)
}

func checkArchivePrivacy(root *os.Root, name string, info fs.FileInfo) error {
	file, err := root.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil || !os.SameFile(info, current) {
		return fs.ErrPermission
	}
	return checkNewArchiveFile(file)
}

// Check a newly inherited ACL before writing customer data. Existing private
// directories may have been provisioned with different inheritance flags.
func checkNewArchiveFile(file *os.File) error {
	sd, err := windows.GetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	user, err := archiveUser()
	if err != nil {
		return err
	}
	trusted := func(sid *windows.SID) bool {
		return sid != nil && (sid.Equals(user.User.Sid) || sid.IsWellKnown(windows.WinLocalSystemSid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid))
	}
	owner, _, err := sd.Owner()
	if err != nil || !trusted(owner) {
		return fs.ErrPermission
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		return fs.ErrPermission
	}
	for i := range acl.AceCount {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, uint32(i), &ace); err != nil {
			return err
		}
		if ace.Header.AceType == windows.ACCESS_DENIED_ACE_TYPE {
			continue
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE || !trusted((*windows.SID)(unsafe.Pointer(&ace.SidStart))) {
			return fs.ErrPermission
		}
	}
	return nil
}
