// Package live gives each device one stream of "something changed" hints
// (spec 12.7): the group and the latest journal sequence, never record
// contents. A client that sees a newer sequence asks for the changes through
// the normal API, where permissions apply.
package live

import (
	"context"
	"database/sql"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/journal"
)

// Source reads the heads of the groups an account belongs to.
type Source struct {
	DB  *sql.DB
	Now func() time.Time
}

// Heads returns the latest journal sequence of every group the account is an
// active member of. A suspended or removed membership is left out, so the
// stream stops hinting about a group the person has lost.
func (s Source) Heads(ctx context.Context, accountID string) (map[string]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT group_id FROM memberships WHERE account_id = ? AND removed_at IS NULL
		AND NOT (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?))`, accountID, s.now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	var gs []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			rows.Close()
			return nil, err
		}
		gs = append(gs, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(gs))
	for _, g := range gs {
		h, err := journal.Head(ctx, s.DB, g)
		if err != nil {
			return nil, err
		}
		out[g] = h
	}
	return out, nil
}

func (s Source) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
