// Package failurereporttest inspects the spool created by gateway integration tests.
package failurereporttest

import (
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/QuantumNous/new-api/pkg/failurereport"
)

func OpenSpool(dir, id string) (*os.File, *failurereport.Report, int64, error) {
	if !failurereport.ValidID(id) {
		return nil, nil, 0, fs.ErrNotExist
	}
	names, err := filepath.Glob(filepath.Join(dir, "relay-failure-reports", "*", "*", id+".report"))
	if err != nil {
		return nil, nil, 0, err
	}
	if len(names) == 0 {
		return nil, nil, 0, fs.ErrNotExist
	}
	file, err := os.Open(names[0])
	if err != nil {
		return nil, nil, 0, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, 0, err
	}
	report, offset, err := failurereport.DecodeArchive(file, info.Size(), id, time.Now())
	if err != nil {
		_ = file.Close()
		return nil, nil, 0, err
	}
	return file, report, offset, nil
}
