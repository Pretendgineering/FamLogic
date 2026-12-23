package identity

import (
	"context"
	"database/sql"
	"errors"
	"github.com/pretendgineering/famlogic/server/internal/audit"
	"strings"
	"sync"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// ElevationIdle is how long an elevation lasts without being used. Proposed
// (spec 12.4); each audited access renews it.
const ElevationIdle = 15 * time.Minute

// Elevation errors.
var (
	ErrNotServerAdmin  = errors.New("only a Server Admin can do that")
	ErrBadDevice       = errors.New("this device cannot elevate")
	ErrNotElevated     = errors.New("not elevated, or the elevation has expired")
	ErrNeedReason      = errors.New("say why the record is being opened")
	ErrWrongPassword   = errors.New("that password is wrong")
	ErrTooManyElevates = errors.New("too many wrong passwords; wait and try again")
)

// refusedKinds can never hold an elevation: displays, agent keys and Steward
// act without a person at the keyboard (spec 12.4).
var refusedKinds = map[string]bool{"display": true, "tv": true, "agent": true, "steward": true}

// Elevation is a live elevation.
type Elevation struct {
	GroupID   string
	ExpiresAt time.Time
}

// PrivateAccess is one audited open of a private record.
type PrivateAccess struct {
	Actor    string
	GroupID  string
	RecordID string
	Reason   string
	At       time.Time
}

type elevationLimiter struct {
	mu    sync.Mutex
	fails map[string][]time.Time
}

func (l *elevationLimiter) blocked(session string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	keep := l.fails[session][:0]
	for _, t := range l.fails[session] {
		if now.Sub(t) < 10*time.Minute {
			keep = append(keep, t)
		}
	}
	if l.fails == nil {
		l.fails = map[string][]time.Time{}
	}
	l.fails[session] = keep
	return len(keep) >= 5
}

func (l *elevationLimiter) fail(session string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fails == nil {
		l.fails = map[string][]time.Time{}
	}
	l.fails[session] = append(l.fails[session], now)
}

var elevLimit elevationLimiter

func (s *Service) event(ctx context.Context, db execer, p Principal, group, event string) {
	now := s.Now().UTC()
	if s.Audit != nil {
		// Ending, expiring and refusing are written to the audit log only; starting is written by Elevate, which refuses if it cannot.
		_ = s.Audit.Record(ctx, audit.Entry{At: now, Group: group, Actor: p.AccountID, DeviceID: p.DeviceID, Action: "elevation." + event})
		return
	}
	db.ExecContext(ctx, `INSERT INTO elevation_events (id, account_id, device_id, group_id, event, at) VALUES (?, ?, ?, ?, ?, ?)`,
		ids.New("evt", now), p.AccountID, p.DeviceID, group, event, now.Format(time.RFC3339Nano))
}

// Elevate switches on Server Admin Mode for this session after the password
// is entered again. It is tied to one group, to this session and device, and
// is refused from displays, agents and Steward.
func (s *Service) Elevate(ctx context.Context, p Principal, password, groupID, code string) (Elevation, error) {
	now := s.Now().UTC()
	if elevLimit.blocked(p.SessionID, now) {
		return Elevation{}, ErrTooManyElevates
	}
	var kind string
	if err := s.DB.QueryRowContext(ctx, `SELECT kind FROM devices WHERE id = ?`, p.DeviceID).Scan(&kind); err != nil {
		return Elevation{}, err
	}
	if refusedKinds[strings.ToLower(kind)] {
		s.event(ctx, s.DB, p, groupID, "refused")
		return Elevation{}, ErrBadDevice
	}
	var admin int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM server_admins WHERE account_id = ? AND removed_at IS NULL`, p.AccountID).Scan(&admin); err != nil {
		return Elevation{}, err
	}
	if admin == 0 {
		s.event(ctx, s.DB, p, groupID, "refused")
		return Elevation{}, ErrNotServerAdmin
	}
	if _, err := s.Verify(ctx, p.Username, password); err != nil {
		if errors.Is(err, ErrBadCredentials) {
			elevLimit.fail(p.SessionID, now)
			s.event(ctx, s.DB, p, groupID, "refused")
			return Elevation{}, ErrWrongPassword
		}
		return Elevation{}, err
	}
	// Optional authenticator-app step: only for admins who turned it on.
	if err := s.checkSecondFactor(ctx, p.AccountID, code); err != nil {
		if errors.Is(err, ErrBadCode) || errors.Is(err, ErrNeedCode) {
			if errors.Is(err, ErrBadCode) {
				elevLimit.fail(p.SessionID, now)
			}
			s.event(ctx, s.DB, p, groupID, "refused")
		}
		return Elevation{}, err
	}
	stamp := now.Format(time.RFC3339Nano)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO elevations (session_id, account_id, group_id, started_at, last_used_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (session_id) DO UPDATE SET group_id = excluded.group_id, started_at = excluded.started_at, last_used_at = excluded.last_used_at`,
		p.SessionID, p.AccountID, groupID, stamp, stamp); err != nil {
		return Elevation{}, err
	}
	if s.Audit != nil {
		// Server Admin Mode only starts if its start is on the record.
		if err := s.Audit.Record(ctx, audit.Entry{At: now, Group: groupID, Actor: p.AccountID, DeviceID: p.DeviceID, Action: audit.ElevationStarted}); err != nil {
			_, _ = s.DB.ExecContext(ctx, `DELETE FROM elevations WHERE session_id = ?`, p.SessionID)
			return Elevation{}, err
		}
	} else {
		s.event(ctx, s.DB, p, groupID, "started")
	}
	return Elevation{GroupID: groupID, ExpiresAt: now.Add(ElevationIdle)}, nil
}

// Elevated reports the live elevation of this session, if any. It does not
// renew it; only an audited access does.
func (s *Service) Elevated(ctx context.Context, p Principal) (Elevation, bool, error) {
	var group, last string
	err := s.DB.QueryRowContext(ctx, `SELECT group_id, last_used_at FROM elevations WHERE session_id = ?`, p.SessionID).Scan(&group, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return Elevation{}, false, nil
	}
	if err != nil {
		return Elevation{}, false, err
	}
	t, _ := time.Parse(time.RFC3339Nano, last)
	if !s.Now().Before(t.Add(ElevationIdle)) {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM elevations WHERE session_id = ?`, p.SessionID); err != nil {
			return Elevation{}, false, err
		}
		s.event(ctx, s.DB, p, group, "expired")
		return Elevation{}, false, nil
	}
	return Elevation{GroupID: group, ExpiresAt: t.Add(ElevationIdle)}, true, nil
}

// EndElevation turns elevation off. It is safe to call when not elevated.
func (s *Service) EndElevation(ctx context.Context, p Principal) error {
	var group string
	err := s.DB.QueryRowContext(ctx, `DELETE FROM elevations WHERE session_id = ? RETURNING group_id`, p.SessionID).Scan(&group)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err == nil {
		s.event(ctx, s.DB, p, group, "ended")
	}
	return err
}

// OnGroupSwitch ends an elevation that was for a different group, so
// switching groups never carries admin power along.
func (s *Service) OnGroupSwitch(ctx context.Context, p Principal, newGroupID string) error {
	e, ok, err := s.Elevated(ctx, p)
	if err != nil || !ok || e.GroupID == newGroupID {
		return err
	}
	return s.EndElevation(ctx, p)
}

// AuditPrivateAccess must be called before any private record is opened under
// elevation. It refuses unless the session is elevated for that group and a
// reason is given, writes the audit row, and renews the elevation.
func (s *Service) AuditPrivateAccess(ctx context.Context, p Principal, groupID, recordID, subjectAccountID, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ErrNeedReason
	}
	e, ok, err := s.Elevated(ctx, p)
	if err != nil {
		return err
	}
	if !ok || e.GroupID != groupID {
		return ErrNotElevated
	}
	now := s.Now().UTC()
	stamp := now.Format(time.RFC3339Nano)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO private_access_audit (id, actor_account_id, subject_account_id, group_id, record_id, reason, device_id, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		ids.New("pax", now), p.AccountID, subjectAccountID, groupID, recordID, reason, p.DeviceID, stamp); err != nil {
		return err
	}
	// The same fact goes into the audit log in the same transaction, so a private record is never opened without it.
	if err := audit.Append(ctx, tx, audit.Entry{At: now, Group: groupID, Actor: p.AccountID, Subject: subjectAccountID, DeviceID: p.DeviceID, Action: audit.PrivateOpened, Target: recordID, Detail: reason}); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE elevations SET last_used_at = ? WHERE session_id = ?`, stamp, p.SessionID); err != nil {
		return err
	}
	return tx.Commit()
}

// PrivateAccessLog is what a person sees about audited opens of their own
// private records (disclosure under 02A). Wording and placement are proposed.
func (s *Service) PrivateAccessLog(ctx context.Context, subjectAccountID string) ([]PrivateAccess, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT a.username, p.group_id, p.record_id, p.reason, p.at
		FROM private_access_audit p JOIN accounts a ON a.id = p.actor_account_id
		WHERE p.subject_account_id = ? ORDER BY p.at DESC, p.id DESC`, subjectAccountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PrivateAccess{}
	for rows.Next() {
		var x PrivateAccess
		var at string
		if err := rows.Scan(&x.Actor, &x.GroupID, &x.RecordID, &x.Reason, &at); err != nil {
			return nil, err
		}
		x.At, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, x)
	}
	return out, rows.Err()
}

// RecordElevatedUse writes one entry for something done with Server Admin Mode, before the action answers. If it cannot be written the
// caller refuses the action. The detail is the route pattern, never a body or a result.
func (s *Service) RecordElevatedUse(ctx context.Context, p Principal, group, action, detail string) error {
	if s.Audit == nil {
		return nil
	}
	return s.Audit.Record(ctx, audit.Entry{At: s.Now().UTC(), Group: group, Actor: p.AccountID, DeviceID: p.DeviceID, Action: action, Detail: detail})
}

// IsServerAdmin reports whether the account is a Server Admin. It only says
// which screens to offer; every server action still needs Server Admin Mode.
func (s *Service) IsServerAdmin(ctx context.Context, accountID string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM server_admins WHERE account_id = ? AND removed_at IS NULL`, accountID).Scan(&n)
	return n > 0, err
}
