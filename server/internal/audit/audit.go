// Package audit is the append-only, hash-chained audit log (spec 02A, 02N, 12.5).
//
// It records who did what with exceptional authority: the action, who did it, whom it was about, and a few plain facts. It never holds
// the contents of a record, a message or a name of something private. Each row's hash covers the row and the hash before it, so editing or
// removing a row in the middle shows when the chain is checked. That shows tampering; it cannot stop someone who controls the server's
// own files from rewriting the whole chain, and the app says so.
//
// A person sees entries about themselves only through the private-access list (02A); nothing else in the log is shown to the person it is
// about, because an entry such as a report about someone, or who made it, would tell them something they could not otherwise know.
//
// An action that uses exceptional authority calls Append inside its own transaction, or Record before it answers, and fails if the row
// cannot be written. Safety never waits on the log: RecordLater tries once, then keeps the row and writes it later, marked late.
package audit

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Actions. The list is fixed so a person reading the log meets the same words every time.
const (
	ElevationStarted   = "elevation.started"
	ElevationEnded     = "elevation.ended"
	ElevationExpired   = "elevation.expired"
	ElevationRefused   = "elevation.refused"
	PrivateOpened      = "private.opened"
	ServerRead         = "server.read"
	ServerChange       = "server.change"
	ImportedAccess     = "private.opened.earlier"
	ImportedAgentEvent = "agent.credential.earlier"
)

// RetentionDays is how long entries are kept unless the server's retention setting says otherwise (spec 02N).
const RetentionDays = 365

// Entry is one thing to record.
type Entry struct {
	At       time.Time
	Group    string
	Actor    string
	Subject  string
	DeviceID string
	Action   string
	Target   string // an id, never a name
	Detail   string // a few plain facts; never contents
	Late     bool
}

// Row is one stored entry.
type Row struct {
	Seq                       int64
	ID, Group, Actor, Subject string
	DeviceID, Action, Target  string
	Detail                    string
	At                        time.Time
	Late                      bool
	ActorName, SubjectName    string
}

type execer interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z") }

func rowHash(prev, id, at, group, actor, subject, device, action, target, detail string, late int) string {
	h := sha256.New()
	for _, s := range []string{prev, id, at, group, actor, subject, device, action, target, detail, fmt.Sprint(late)} {
		fmt.Fprintf(h, "%d:%s|", len(s), s)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Append adds an entry inside the caller's transaction, so the action and its record stand or fall together.
func Append(ctx context.Context, tx execer, e Entry) error {
	if e.Action == "" {
		return errors.New("audit: no action")
	}
	if e.At.IsZero() {
		e.At = time.Now()
	}
	var prev string
	err := tx.QueryRowContext(ctx, `SELECT hash FROM audit_log ORDER BY seq DESC LIMIT 1`).Scan(&prev)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `SELECT hash FROM audit_anchor WHERE one = 1`).Scan(&prev)
	}
	if err != nil {
		return err
	}
	id := ids.New("aud", e.At)
	late := 0
	if e.Late {
		late = 1
	}
	at := stamp(e.At)
	hash := rowHash(prev, id, at, e.Group, e.Actor, e.Subject, e.DeviceID, e.Action, e.Target, e.Detail, late)
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_log (id, at, group_id, actor, subject, device_id, action, target, detail, late, prev_hash, hash)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, at, e.Group, e.Actor, e.Subject, e.DeviceID, e.Action, e.Target, e.Detail, late, prev, hash)
	return err
}

// Service writes entries on its own and reads them back.
type Service struct {
	DB  *sql.DB
	Now func() time.Time

	mu    sync.Mutex
	later []Entry
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Record writes one entry and returns the error if it cannot, so the caller refuses the action. Two writers racing for the same place in
// the chain are told apart by the unique link, and the loser tries again.
func (s *Service) Record(ctx context.Context, e Entry) error {
	if e.At.IsZero() {
		e.At = s.now()
	}
	var err error
	for try := 0; try < 5; try++ {
		var tx *sql.Tx
		if tx, err = s.DB.BeginTx(ctx, nil); err != nil {
			return err
		}
		if err = Append(ctx, tx, e); err == nil {
			if err = tx.Commit(); err == nil {
				return nil
			}
		} else {
			tx.Rollback()
		}
		if !strings.Contains(err.Error(), "UNIQUE") && !strings.Contains(err.Error(), "BUSY") && !strings.Contains(err.Error(), "locked") {
			return err
		}
	}
	return err
}

// RecordLater is for actions that must never wait on the log (an SOS, opening an emergency card). It tries once; if that fails the entry is
// kept in memory and Flush writes it later, marked late, with the time it really happened.
func (s *Service) RecordLater(ctx context.Context, e Entry) {
	if e.At.IsZero() {
		e.At = s.now()
	}
	if err := s.Record(ctx, e); err != nil {
		e.Late = true
		s.mu.Lock()
		if len(s.later) < 1000 {
			s.later = append(s.later, e)
		}
		s.mu.Unlock()
	}
}

// Flush writes the entries kept by RecordLater. It returns how many are still waiting.
func (s *Service) Flush(ctx context.Context) int {
	s.mu.Lock()
	list := s.later
	s.later = nil
	s.mu.Unlock()
	var left []Entry
	for _, e := range list {
		e.Late = true
		if err := s.Record(ctx, e); err != nil {
			left = append(left, e)
		}
	}
	s.mu.Lock()
	s.later = append(left, s.later...)
	n := len(s.later)
	s.mu.Unlock()
	return n
}

// Filter narrows a listing.
type Filter struct {
	Actor, Subject, Action string
	Limit                  int
}

const cols = `l.seq, l.id, l.at, l.group_id, l.actor, l.subject, l.device_id, l.action, l.target, l.detail, l.late,
	COALESCE(NULLIF(a.username, ''), ''), COALESCE(NULLIF(b.username, ''), '')`

func scan(rows *sql.Rows) ([]Row, error) {
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var r Row
		var at string
		var late int
		var an, bn string
		if err := rows.Scan(&r.Seq, &r.ID, &at, &r.Group, &r.Actor, &r.Subject, &r.DeviceID, &r.Action, &r.Target, &r.Detail, &late, &an, &bn); err != nil {
			return nil, err
		}
		r.At, _ = time.Parse(time.RFC3339Nano, at)
		r.Late = late == 1
		r.ActorName, r.SubjectName = an, bn
		if r.Actor != "" && an == "" {
			r.ActorName = "Deleted user"
		}
		if r.Subject != "" && bn == "" {
			r.SubjectName = "Deleted user"
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// List gives entries newest first, for an elevated Server Admin. A deleted account still shows, as "Deleted user"; its id stays in the row, so
// the chain never changes when someone leaves.
func (s *Service) List(ctx context.Context, f Filter) ([]Row, error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 200
	}
	q := `SELECT ` + cols + ` FROM audit_log l LEFT JOIN accounts a ON a.id = l.actor LEFT JOIN accounts b ON b.id = l.subject WHERE 1 = 1`
	var args []any
	if f.Actor != "" {
		q += ` AND l.actor = ?`
		args = append(args, f.Actor)
	}
	if f.Subject != "" {
		q += ` AND l.subject = ?`
		args = append(args, f.Subject)
	}
	if f.Action != "" {
		q += ` AND l.action = ?`
		args = append(args, f.Action)
	}
	q += ` ORDER BY l.seq DESC LIMIT ?`
	args = append(args, f.Limit)
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return scan(rows)
}

// Check says whether the chain is whole. It returns how many rows it read and, when it is not whole, the row where it first breaks.
func (s *Service) Check(ctx context.Context) (rows int, brokenAt string, err error) {
	var prev string
	if err = s.DB.QueryRowContext(ctx, `SELECT hash FROM audit_anchor WHERE one = 1`).Scan(&prev); err != nil {
		return 0, "", err
	}
	cur, err := s.DB.QueryContext(ctx, `SELECT id, at, group_id, actor, subject, device_id, action, target, detail, late, prev_hash, hash FROM audit_log ORDER BY seq`)
	if err != nil {
		return 0, "", err
	}
	defer cur.Close()
	for cur.Next() {
		var id, at, group, actor, subject, device, action, target, detail, p, h string
		var late int
		if err = cur.Scan(&id, &at, &group, &actor, &subject, &device, &action, &target, &detail, &late, &p, &h); err != nil {
			return rows, "", err
		}
		rows++
		if p != prev || h != rowHash(p, id, at, group, actor, subject, device, action, target, detail, late) {
			return rows, id, nil
		}
		prev = h
	}
	return rows, "", cur.Err()
}

// Purge removes entries older than the given number of days, oldest first, and moves the anchor so the rest still checks. Nothing else
// can remove a row: the delete trigger refuses unless this transaction has opened the purge.
func (s *Service) Purge(ctx context.Context, now time.Time, days int) (int, error) {
	if days <= 0 {
		days = RetentionDays
	}
	cut := stamp(now.AddDate(0, 0, -days))
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var lastSeq int64
	var lastHash string
	err = tx.QueryRowContext(ctx, `SELECT seq, hash FROM audit_log WHERE at < ? AND seq < COALESCE((SELECT MIN(seq) FROM audit_log WHERE at >= ?), 9223372036854775807)
		ORDER BY seq DESC LIMIT 1`, cut, cut).Scan(&lastSeq, &lastHash)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO audit_purge_open (one) VALUES (1)`); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM audit_log WHERE seq <= ?`, lastSeq)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE audit_anchor SET hash = ?, purged_to = ? WHERE one = 1`, lastHash, cut); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM audit_purge_open`); err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), tx.Commit()
}

// ImportEarlier copies the older partial logs into the chain once, in time order, each with its original time, so no history is lost on
// upgrade. The older tables stay where they are.
func (s *Service) ImportEarlier(ctx context.Context) error {
	type src struct {
		name, query string
		build       func(rows *sql.Rows) (Entry, error)
	}
	srcs := []src{
		{"elevation_events", `SELECT account_id, device_id, group_id, event, at FROM elevation_events ORDER BY at, id`, func(r *sql.Rows) (Entry, error) {
			var acc, dev, grp, ev, at string
			if err := r.Scan(&acc, &dev, &grp, &ev, &at); err != nil {
				return Entry{}, err
			}
			t, _ := time.Parse(time.RFC3339Nano, at)
			return Entry{At: t, Group: grp, Actor: acc, DeviceID: dev, Action: "elevation." + ev}, nil
		}},
		{"private_access_audit", `SELECT actor_account_id, subject_account_id, group_id, record_id, reason, device_id, at FROM private_access_audit ORDER BY at, id`, func(r *sql.Rows) (Entry, error) {
			var actor, subj, grp, rec, reason, dev, at string
			if err := r.Scan(&actor, &subj, &grp, &rec, &reason, &dev, &at); err != nil {
				return Entry{}, err
			}
			t, _ := time.Parse(time.RFC3339Nano, at)
			return Entry{At: t, Group: grp, Actor: actor, Subject: subj, DeviceID: dev, Action: PrivateOpened, Target: rec, Detail: reason}, nil
		}},
		{"agent_credential_events", `SELECT by_account, credential_id, kind, at FROM agent_credential_events ORDER BY at, id`, func(r *sql.Rows) (Entry, error) {
			var by, cred, kind, at string
			if err := r.Scan(&by, &cred, &kind, &at); err != nil {
				return Entry{}, err
			}
			t, _ := time.Parse(time.RFC3339Nano, at)
			return Entry{At: t, Actor: by, Action: "agent.credential." + kind, Target: cred}, nil
		}},
	}
	for _, sc := range srcs {
		var done int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_imported WHERE source = ?`, sc.name).Scan(&done); err != nil {
			return err
		}
		if done > 0 {
			continue
		}
		tx, err := s.DB.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, sc.query)
		if err != nil {
			tx.Rollback()
			return err
		}
		var list []Entry
		for rows.Next() {
			e, err := sc.build(rows)
			if err != nil {
				rows.Close()
				tx.Rollback()
				return err
			}
			list = append(list, e)
		}
		rows.Close()
		for _, e := range list {
			if err := Append(ctx, tx, e); err != nil {
				tx.Rollback()
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO audit_imported (source, at) VALUES (?, ?)`, sc.name, stamp(s.now())); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}
