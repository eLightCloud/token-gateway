package failurereport

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/QuantumNous/new-api/common"
)

// ValidateLocalDirectory checks the directory on the node handling the settings update.
// Other nodes check the same path when their workers apply the settings.
func (s Settings) ValidateLocalDirectory() error {
	if !s.Mode.enabled() || s.ForgetRetired != "" || !s.acceptsNode(localNode()) {
		return nil
	}
	root, err := openArchiveDirectory(s.Directory)
	if err == fs.ErrPermission {
		return common.NewMessage("Archive directory must not contain symbolic links")
	}
	if err != nil {
		return common.NewMessage("Archive directory is unavailable on this node")
	}
	return root.Close()
}

func openArchiveDirectory(path string) (*os.Root, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	if resolved != path {
		return nil, fs.ErrPermission
	}
	return os.OpenRoot(path)
}
