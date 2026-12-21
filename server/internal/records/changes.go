package records

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/journal"
)

// Change is one thing that happened to a record the reader may see. It names
// the record and the kind of change, never the contents; the reader fetches
// the record itself, where permissions apply again.
type Change struct {
	Seq      int64
	Kind     string
	RecordID string
	At       time.Time
}

// Changes returns the group's journal after a sequence, limited to records the
// actor may read now, and the sequence to ask from next time. The next
// sequence moves past entries that were left out, so a reader is not held up
// by changes they cannot see, and their existence is not revealed. Entries
// that are not about records (membership changes) are not in this feed.
func (s *Service) Changes(ctx context.Context, a Actor, after int64, limit int) ([]Change, int64, error) {
	m, err := s.member(ctx, s.DB, a)
	if err != nil {
		return nil, after, ErrNotFound
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	entries, err := journal.After(ctx, s.DB, a.GroupID, after, limit)
	if err != nil {
		return nil, after, err
	}
	next := after
	var out []Change
	for _, e := range entries {
		next = e.Seq
		if strings.HasPrefix(e.Kind, "membership.") {
			continue
		}
		r, err := s.loadRow(ctx, s.DB, e.RecordRef)
		if errors.Is(err, ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, after, err
		}
		if r.group != a.GroupID {
			continue
		}
		if ok, err := s.canRead(ctx, s.DB, m, r); err != nil {
			return nil, after, err
		} else if !ok {
			continue
		}
		if ok, err := s.allowed(ctx, a, r.family, "view"); err != nil {
			return nil, after, err
		} else if !ok {
			continue
		}
		out = append(out, Change{Seq: e.Seq, Kind: e.Kind, RecordID: e.RecordRef, At: e.At})
	}
	return out, next, nil
}
