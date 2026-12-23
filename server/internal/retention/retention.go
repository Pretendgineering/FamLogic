// Package retention holds the Server Admin retention settings and the purge
// that applies them (02N). Unresolved editing conflicts are never purged.
package retention

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/pretendgineering/famlogic/server/internal/audit"
	"time"
)

// Categories and their defaults in days (02N).
const (
	DeletedRecords = "deleted_records"
	Versions       = "versions"
	Audit          = "audit"
)

var defaults = map[string]int{DeletedRecords: 30, Versions: 90, Audit: 365}

// ErrBadInput is returned for an unknown category or a day count outside 1 to 3650.
var ErrBadInput = errors.New("retention: unknown category or days out of range")

// Service reads, changes and applies the settings. The caller has already
// checked that the actor is an elevated Server Admin.
type Service struct {
	DB  *sql.DB
	Now func() time.Time
	// Audit, when set, has its oldest entries removed past the audit period too.
	Audit *audit.Service
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Settings returns the days kept for every category.
func (s *Service) Settings(ctx context.Context) (map[string]int, error) {
	out := map[string]int{}
	for k, v := range defaults {
		out[k] = v
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT category, days FROM retention_settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var c string
		var d int
		if err := rows.Scan(&c, &d); err != nil {
			return nil, err
		}
		out[c] = d
	}
	return out, rows.Err()
}

// Set changes one category.
func (s *Service) Set(ctx context.Context, accountID, category string, days int) error {
	if _, ok := defaults[category]; !ok || days < 1 || days > 3650 {
		return ErrBadInput
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO retention_settings (category, days, changed_by, changed_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (category) DO UPDATE SET days = excluded.days, changed_by = excluded.changed_by, changed_at = excluded.changed_at`,
		category, days, accountID, s.now().UTC().Format(time.RFC3339Nano))
	return err
}

// Result counts what one purge removed.
type Result struct{ Records, Versions, Audit int }

func cutoff(now time.Time, days int) string {
	return now.UTC().AddDate(0, 0, -days).Format(time.RFC3339Nano)
}

// Purge applies the settings once. It removes records deleted longer ago than
// the deleted-records period (with their versions and conflicts), versions
// older than the versions period except each record's current one, resolved
// conflicts past the same period, and audit rows past the audit period.
func (s *Service) Purge(ctx context.Context) (Result, error) {
	set, err := s.Settings(ctx)
	if err != nil {
		return Result{}, err
	}
	now := s.now()
	var res Result
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	exec := func(q string, args ...any) (int, error) {
		r, err := tx.ExecContext(ctx, q, args...)
		if err != nil {
			return 0, err
		}
		n, _ := r.RowsAffected()
		return int(n), nil
	}
	dead := `SELECT id FROM records WHERE deleted_at IS NOT NULL AND deleted_at < ?`
	dc := cutoff(now, set[DeletedRecords])
	for _, q := range []string{
		`DELETE FROM record_conflicts WHERE record_id IN (` + dead + `)`,
		`DELETE FROM record_changes WHERE record_id IN (` + dead + `)`,
		`DELETE FROM record_revisions WHERE record_id IN (` + dead + `)`,
	} {
		if _, err := exec(q, dc); err != nil {
			return res, err
		}
	}
	if res.Records, err = exec(`DELETE FROM records WHERE deleted_at IS NOT NULL AND deleted_at < ?`, dc); err != nil {
		return res, err
	}
	vc := cutoff(now, set[Versions])
	if res.Versions, err = exec(`DELETE FROM record_revisions WHERE changed_at < ?
		AND revision < (SELECT r.revision FROM records r WHERE r.id = record_revisions.record_id)`, vc); err != nil {
		return res, err
	}
	if _, err = exec(`DELETE FROM record_conflicts WHERE resolved_at IS NOT NULL AND resolved_at < ?`, vc); err != nil {
		return res, err
	}
	ac := cutoff(now, set[Audit])
	for _, q := range []string{
		`DELETE FROM private_access_audit WHERE at < ?`,
		`DELETE FROM elevation_events WHERE at < ?`,
	} {
		n, err := exec(q, ac)
		if err != nil {
			return res, err
		}
		res.Audit += n
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	if s.Audit != nil {
		n, err := s.Audit.Purge(ctx, now, set[Audit])
		res.Audit += n
		if err == nil && res.Records+res.Versions+res.Audit > 0 {
			// The purge itself is on the record: how many of each, never what they were.
			s.Audit.RecordLater(ctx, audit.Entry{At: now, Action: "retention.purged", Detail: fmt.Sprintf("records %d, versions %d, audit %d", res.Records, res.Versions, res.Audit)})
		}
		return res, err
	}
	return res, nil
}
