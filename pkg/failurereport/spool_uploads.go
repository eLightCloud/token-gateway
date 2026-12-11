package failurereport

import "time"

const maxUploadAttempts = 3

type queuedUpload struct {
	job     uploadJob
	retryAt time.Time
	remove  bool
	bytes   int64
}

// spoolUploads is owned by the spool worker. A pending file has one entry, whether
// its upload is in flight, waiting to retry, or waiting for local removal.
type spoolUploads struct {
	jobs    chan uploadJob
	pending map[spoolFile]queuedUpload
}

func (u spoolUploads) enqueue(file spoolFile, remote *remoteArchive) {
	if _, exists := u.pending[file]; exists || len(u.pending) >= cap(u.jobs) {
		return
	}
	job := uploadJob{spoolFile: file, remote: remote}
	select {
	case u.jobs <- job:
		u.pending[file] = queuedUpload{job: job}
	default:
	}
}

func (u spoolUploads) complete(result uploadResult, now time.Time) {
	file := result.job.spoolFile
	entry, exists := u.pending[file]
	if !exists {
		return
	}
	entry.job = result.job
	entry.bytes = result.bytes
	if result.uploaded || result.corrupt || (result.failed && result.job.attempts >= maxUploadAttempts) {
		if result.corrupt {
			corruptSpools.Add(1)
		} else if !result.uploaded {
			uploadAbandoned.Add(1)
		}
		if file.destination.removeSpoolFile(file.name, result.bytes) {
			delete(u.pending, file)
			return
		}
		entry.remove = true
	} else if !result.failed {
		delete(u.pending, file)
		return
	}
	entry.retryAt = now.Add(time.Duration(max(1, result.job.attempts)) * time.Second)
	u.pending[file] = entry
}

func (u spoolUploads) retry(cfg *Settings, now time.Time) {
	for file, entry := range u.pending {
		if entry.retryAt.IsZero() || now.Before(entry.retryAt) {
			continue
		}
		if entry.remove {
			if file.destination.removeSpoolFile(file.name, entry.bytes) {
				delete(u.pending, file)
			} else {
				entry.retryAt = now.Add(10 * time.Second)
				u.pending[file] = entry
			}
			continue
		}
		if cfg.remote != entry.job.remote || !cfg.maintainsSpool(file.destination.path) {
			delete(u.pending, file)
			continue
		}
		select {
		case u.jobs <- entry.job:
			entry.retryAt = time.Time{}
			u.pending[file] = entry
		default:
			return
		}
	}
}
