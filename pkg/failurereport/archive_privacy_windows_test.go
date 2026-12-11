package failurereport

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestArchiveRejectsPublicWindowsACL(t *testing.T) {
	path, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	parent, err := os.OpenRoot(path)
	require.NoError(t, err)
	defer parent.Close()
	require.NoError(t, mkdirArchive(parent, "archive"))
	root, err := privateDirectory(parent, "archive")
	require.NoError(t, err)
	defer root.Close()
	require.NoError(t, root.WriteFile("record", []byte("fixture"), 0600))
	file, err := openRegular(root, "record")
	require.NoError(t, err)
	require.NoError(t, file.Close())

	public, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;WD)")
	require.NoError(t, err)
	acl, _, err := public.DACL()
	require.NoError(t, err)
	for _, name := range []string{filepath.Join(path, "archive", "record"), filepath.Join(path, "archive")} {
		require.NoError(t, windows.SetNamedSecurityInfo(name, windows.SE_FILE_OBJECT,
			windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil))
	}
	_, err = openRegular(root, "record")
	require.ErrorIs(t, err, os.ErrPermission)
	_, err = privateDirectory(parent, "archive")
	require.ErrorIs(t, err, os.ErrPermission)
}
