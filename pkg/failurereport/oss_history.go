package failurereport

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"slices"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// Bound the number of remote lookups per request. Never evict an unexpired bucket.
const maxPriorArchives = 8

// History belongs to the locked database row. It is neither accepted from the
// settings form nor included in the public option cache.
type priorArchive struct {
	OSS          OSSSettings `json:"oss"`
	Until        int64       `json:"until"`
	EncryptedKey string      `json:"encrypted_oss_key,omitempty"`
	remote       *remoteArchive
}

func (s *Settings) retainArchives(previous Settings, now time.Time) error {
	s.prior = nil
	if previous.OSS.Bucket != "" && !s.OSS.sameDestination(previous.OSS) {
		until := previous.OSSChangeAfter
		if previous.Mode.enabled() || until == 0 {
			// Other nodes may briefly continue writing with their last valid snapshot.
			until = now.Add(configValidity+retention).Unix() + 1
		}
		if until > now.Unix() {
			s.prior = append(s.prior, priorArchive{OSS: previous.OSS, Until: until})
		}
	}
	for _, old := range previous.prior {
		if old.Until > now.Unix() && !old.OSS.sameDestination(s.OSS) {
			s.prior = append(s.prior, old)
		}
	}
	if len(s.prior) > maxPriorArchives {
		return common.NewMessage("Too many OSS destinations are still within the 48-hour report retention period")
	}
	return nil
}

func (s *Settings) restoreArchives(history []priorArchive) error {
	now := time.Now().Unix()
	for _, old := range history {
		if old.Until <= now {
			s.expiredHistory = true
			continue
		}
		if old.OSS.Bucket == "" || !old.OSS.valid() || s.OSS.sameDestination(old.OSS) {
			return common.NewMessage("Invalid failure report OSS configuration")
		}
		if err := old.OSS.restoreKey(old.EncryptedKey); err != nil {
			return err
		}
		old.EncryptedKey = ""
		s.prior = append(s.prior, old)
	}
	return nil
}

// Loading a stored row drops expired connections before attempting decryption.
// Signal the database owner to remove those encrypted keys as well.
func (s Settings) HasExpiredHistory() bool {
	return s.expiredHistory
}

func (s *Settings) samePriorArchives(previous *Settings) bool {
	return slices.EqualFunc(s.prior, previous.prior, func(a, b priorArchive) bool {
		return a.Until == b.Until && a.OSS == b.OSS
	})
}

// A file already on disk must only go to the destination recorded on admission.
func (s *Settings) archiveForSpool(destination string, now time.Time) *remoteArchive {
	if destination == "" {
		if s.BoundSpoolOnly {
			return nil
		}
		return s.remote
	}
	if s.remote != nil && destination == s.remote.destinationID {
		return s.remote
	}
	for _, old := range s.prior {
		if old.Until > now.Unix() && old.remote != nil && old.remote.destinationID == destination {
			return old.remote
		}
	}
	return nil
}

// Request IDs start with their UTC creation time. A retired destination cannot
// contain later requests. Share the caller's deadline if an endpoint is offline.
func (s *Settings) openReport(ctx context.Context, id string) (io.ReaderAt, *Report, int64, error) {
	if len(s.prior) == 0 && s.remote != nil {
		return s.remote.open(ctx, id)
	}
	started, _ := time.Parse("20060102150405", id[:14])
	now := time.Now().Unix()
	var candidates []*remoteArchive
	if s.remote != nil {
		candidates = append(candidates, s.remote)
	}
	for _, old := range s.prior {
		if old.remote != nil && old.Until > now && started.Unix() <= old.Until-int64(retention/time.Second) {
			candidates = append(candidates, old.remote)
		}
	}
	failure := fs.ErrNotExist
	for i, remote := range candidates {
		attempt := ctx
		var cancel context.CancelFunc
		if deadline, bounded := ctx.Deadline(); bounded {
			attempt, cancel = context.WithTimeout(ctx, time.Until(deadline)/time.Duration(len(candidates)-i))
		}
		file, report, offset, err := remote.open(attempt, id)
		if cancel != nil {
			cancel()
		}
		if err == nil {
			return file, report, offset, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			failure = ErrUnavailable
		}
	}
	return nil, nil, 0, failure
}
