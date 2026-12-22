// Package journal is the durable per-group change journal. Each group has its
// own gap-free, increasing sequence, and an entry is written in the same
// transaction as the change it describes (spec 12.1 FLOW-01, 12.6).
package journal

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Entry is one journal row. It names the change and the record, and carries
// no record contents.
type Entry struct {
	Group     string
	Seq       int64
	Kind      string // for example "task.created"
	RecordRef string // for example "t_01J..."
	At        time.Time
}

// Execer is the part of *sql.Tx that Append needs.
type Execer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Append adds an entry for group inside the caller's transaction and returns
// its sequence number. If the transaction rolls back, so does the entry.
func Append(ctx context.Context, tx Execer, group, kind, recordRef string, at time.Time) (int64, error) {
	if group == "" || kind == "" {
		return 0, errors.New("journal: group and kind are required")
	}
	var seq int64
	err := tx.QueryRowContext(ctx,
		`INSERT INTO journal_heads (group_id, seq) VALUES (?, 1)
		 ON CONFLICT (group_id) DO UPDATE SET seq = seq + 1
		 RETURNING seq`, group).Scan(&seq)
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO journal (group_id, seq, kind, record_ref, created_at) VALUES (?, ?, ?, ?, ?)`,
		group, seq, kind, recordRef, at.UTC().Format(time.RFC3339Nano))
	return seq, err
}

// Querier is the read side, satisfied by *sql.DB and *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Head returns the latest sequence for group (0 when it has no entries).
func Head(ctx context.Context, q Querier, group string) (int64, error) {
	var seq int64
	err := q.QueryRowContext(ctx, `SELECT seq FROM journal_heads WHERE group_id = ?`, group).Scan(&seq)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return seq, err
}

// After returns up to limit entries of group with a sequence greater than
// after, oldest first.
func After(ctx context.Context, q Querier, group string, after int64, limit int) ([]Entry, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := q.QueryContext(ctx,
		`SELECT group_id, seq, kind, record_ref, created_at FROM journal
		 WHERE group_id = ? AND seq > ? ORDER BY seq LIMIT ?`, group, after, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		var at string
		if err := rows.Scan(&e.Group, &e.Seq, &e.Kind, &e.RecordRef, &at); err != nil {
			return nil, err
		}
		e.At, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// Before returns up to limit entries of group with a sequence below before
// (the newest entries when before is 0), newest first.
func Before(ctx context.Context, q Querier, group string, before int64, limit int) ([]Entry, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := q.QueryContext(ctx,
		`SELECT group_id, seq, kind, record_ref, created_at FROM journal
		 WHERE group_id = ? AND (? = 0 OR seq < ?) ORDER BY seq DESC LIMIT ?`, group, before, before, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		var e Entry
		var at string
		if err := rows.Scan(&e.Group, &e.Seq, &e.Kind, &e.RecordRef, &at); err != nil {
			return nil, err
		}
		e.At, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, e)
	}
	return out, rows.Err()
}
