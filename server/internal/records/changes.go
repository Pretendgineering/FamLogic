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
		c, ok, err := s.visibleChange(ctx, a, m, e)
		if err != nil {
			return nil, after, err
		}
		if ok {
			out = append(out, c)
		}
	}
	return out, next, nil
}

// ChangesBefore is Changes read backwards: up to limit visible changes with a
// sequence below before (the newest when before is 0), newest first, and the
// sequence to ask from next time (0 when the journal is used up). Looking
// stops after a bounded number of entries, so a reader who can see little of a
// busy journal is not made to wait; the returned cursor then lets them go on.
func (s *Service) ChangesBefore(ctx context.Context, a Actor, before int64, limit int) ([]Change, int64, error) {
	m, err := s.member(ctx, s.DB, a)
	if err != nil {
		return nil, before, ErrNotFound
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var out []Change
	for scanned := 0; scanned < 1000 && len(out) < limit; {
		entries, err := journal.Before(ctx, s.DB, a.GroupID, before, 100)
		if err != nil {
			return nil, before, err
		}
		if len(entries) == 0 {
			return out, 0, nil
		}
		for i, e := range entries {
			before = e.Seq
			scanned++
			c, ok, err := s.visibleChange(ctx, a, m, e)
			if err != nil {
				return nil, before, err
			}
			if ok {
				out = append(out, c)
				if len(out) == limit {
					if i == len(entries)-1 && len(entries) < 100 {
						return out, 0, nil
					}
					return out, before, nil
				}
			}
		}
		if len(entries) < 100 {
			return out, 0, nil
		}
	}
	return out, before, nil
}

// visibleChange says whether a journal entry is about a record this member
// may read now, with the same rules for both directions.
func (s *Service) visibleChange(ctx context.Context, a Actor, m member, e journal.Entry) (Change, bool, error) {
	if strings.HasPrefix(e.Kind, "membership.") {
		return Change{}, false, nil
	}
	r, err := s.loadRow(ctx, s.DB, e.RecordRef)
	if errors.Is(err, ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
		return Change{}, false, nil
	}
	if err != nil {
		return Change{}, false, err
	}
	if r.group != a.GroupID {
		return Change{}, false, nil
	}
	if ok, err := s.canRead(ctx, s.DB, m, r); err != nil || !ok {
		return Change{}, false, err
	}
	if ok, err := s.allowed(ctx, a, r.family, "view"); err != nil || !ok {
		return Change{}, false, err
	}
	return Change{Seq: e.Seq, Kind: e.Kind, RecordID: e.RecordRef, At: e.At}, true, nil
}
