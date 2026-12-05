package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Leave time for asynchronous TTL deletion before the two-year limit.
func googleHistoryExpiry() time.Time { return time.Now().UTC().AddDate(2, 0, -7) }

// Save only the answer text, outside the timeline, and only while the parent
// entry exists. Deletion and a late search response cannot revive each other.
func (s *Store) SaveGoogleSearchText(ctx context.Context, id, text string) error {
	path, err := s.recordPath(RecordGoogleHistory, id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, exists := s.timelineRefs[id]; !exists {
		return ErrEntryMissing
	}
	data, err := json.Marshal(text)
	if err != nil {
		return err
	}
	return writeJSON(path, fileRecord{Data: data, ExpireAt: googleHistoryExpiry()})
}

func (w *FirestoreWorkspace) SaveGoogleSearchText(ctx context.Context, id, text string) error {
	ref, err := w.recordRef(RecordGoogleHistory, id)
	if err != nil {
		return err
	}
	data, err := json.Marshal(text)
	if err != nil {
		return err
	}
	return w.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		if _, err := tx.Get(w.timeline().Doc(id)); status.Code(err) == codes.NotFound {
			return ErrEntryMissing
		} else if err != nil {
			return err
		}
		return tx.Set(ref, recordDoc{Data: data, ExpireAt: googleHistoryExpiry()})
	})
}

// Local workspaces have no Firestore TTL sweeper.
func (s *Store) PruneGoogleSearchHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	paths, err := filepath.Glob(s.path("runtime", RecordGoogleHistory, "*.json"))
	if err != nil {
		return err
	}
	for _, path := range paths {
		_, live, err := s.readRecord(path)
		if err != nil {
			return err
		}
		if !live {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}
