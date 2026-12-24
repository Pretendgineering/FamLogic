// Package notify holds the notification outbox (spec 12.7, 03J). Enqueue adds
// one row per recipient device. Next hands a device only the rows that are
// still allowed at that moment: a revoked device, a removed or suspended
// member, or a permission taken away since the row was queued all stop
// delivery.
package notify

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/settings"
)

// Priorities.
const (
	Normal    = "normal"
	Important = "important"
	Urgent    = "urgent"
)

// Lifetime is how long an undelivered alert waits (spec: two days).
const Lifetime = 48 * time.Hour

// ErrBadInput is returned for a missing field or an unknown priority or preview.
var ErrBadInput = errors.New("notify: incomplete or unknown notice")

// Notice is one thing to tell one person. Category is the area it came from,
// such as "chores", and is what permission is rechecked against.
type Notice struct {
	GroupID, AccountID, Category, RecordRef string
	Priority, Preview                       string
	// Essential says the notice is about something that must not wait for someone to be back (a medication
	// or animal-care routine, a safety check). It alerts even while the person is away.
	Essential bool
}

// Allow answers whether an account holds an action in a group's area.
type Allow func(ctx context.Context, accountID, groupID, area, action string) (bool, error)

// Item is a row ready to deliver. Count is only set for a chat alert: how many messages in that conversation
// the person has not read when the device asks, so one notification can say "3 new messages".
type Item struct {
	ID, GroupID, Category, RecordRef, Preview, Priority string
	CreatedAt                                           time.Time
	Count                                               int
}

// PreviewOf is the preview level a row is shown at. An urgent SOS is always shown as one, whatever the person's
// preview level: a hidden level would otherwise turn it into an unnamed alert that cannot open its page or be
// answered (Taylor, 24 December 2026). It reveals the kind and the SOS's own id and nothing about who or where.
func PreviewOf(category, priority, preview string) string {
	if category == "sos" && priority == Urgent {
		return "full"
	}
	return preview
}

// Chat alerts come in bursts, so they are gathered: while one is still waiting for a device, the next message in
// the same conversation joins it; once a person has more than BurstAfter unread, further messages stay quiet for
// BurstQuiet after the last alert. Urgent and important notices are never gathered or held.
const (
	BurstAfter = 5
	BurstQuiet = 10 * time.Minute
)

// Service is the outbox.
type Service struct {
	DB       *sql.DB
	Allow    Allow
	Settings *settings.Service // when set, Notify applies each member's modes
	Now      func() time.Time
	// Away says whether a member is away on the date of a time. Nil means nobody is. Someone who is away
	// is not alerted for anything but an urgent notice (an SOS); the rest is only counted.
	Away func(ctx context.Context, group, member string, at time.Time) bool
	// ChatUnread says how many messages in a chat conversation (the notice's record) a person has not read. Nil means
	// chat alerts are neither gathered nor dropped once read. It carries no message text.
	ChatUnread func(ctx context.Context, group, account, conversation string) (int, error)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// Enqueue adds a row for each live device of the recipient and returns how
// many. A recipient who is not an active member of the group gets none.
func (s *Service) Enqueue(ctx context.Context, n Notice) (int, error) {
	if n.GroupID == "" || n.AccountID == "" || n.Category == "" || n.RecordRef == "" {
		return 0, ErrBadInput
	}
	if n.Priority == "" {
		n.Priority = Normal
	}
	if n.Preview == "" {
		n.Preview = "full"
	}
	if n.Priority != Normal && n.Priority != Important && n.Priority != Urgent {
		return 0, ErrBadInput
	}
	now := s.now()
	if ok, err := s.activeMember(ctx, s.DB, n.GroupID, n.AccountID, now); err != nil || !ok {
		return 0, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id FROM devices WHERE account_id = ? AND revoked_at IS NULL`, n.AccountID)
	if err != nil {
		return 0, err
	}
	var devs []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			rows.Close()
			return 0, err
		}
		devs = append(devs, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	gather := n.Category == "chat" && n.Priority == Normal && s.ChatUnread != nil
	unread := 0
	if gather {
		u, err := s.ChatUnread(ctx, n.GroupID, n.AccountID, n.RecordRef)
		if err != nil {
			gather = false
		}
		unread = u
	}
	for _, d := range devs {
		if gather {
			var waiting, recent int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox WHERE device_id = ? AND group_id = ? AND category = 'chat' AND record_ref = ? AND state = 'pending'`, d, n.GroupID, n.RecordRef).Scan(&waiting); err != nil {
				return 0, err
			}
			if waiting > 0 {
				continue // joins the alert still waiting; its count is read when the device asks
			}
			if unread > BurstAfter {
				if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox WHERE device_id = ? AND group_id = ? AND category = 'chat' AND record_ref = ? AND created_at > ?`, d, n.GroupID, n.RecordRef, stamp(now.Add(-BurstQuiet))).Scan(&recent); err != nil {
					return 0, err
				}
				if recent > 0 {
					continue // a burst: quiet until the pause
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO outbox (id, group_id, account_id, device_id, category, record_ref, preview, priority, created_at, expires_at, state)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending')`,
			ids.New("ntf", now), n.GroupID, n.AccountID, d, n.Category, n.RecordRef, n.Preview, n.Priority, stamp(now), stamp(now.Add(Lifetime))); err != nil {
			return 0, err
		}
	}
	return len(devs), tx.Commit()
}

type queryer interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

func (s *Service) activeMember(ctx context.Context, q queryer, group, account string, now time.Time) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL
		AND NOT (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?))`, group, account, stamp(now)).Scan(&n)
	return n > 0, err
}

// Next returns the rows a device may be told about now, oldest first. Rows that
// are no longer allowed are settled as suppressed, and rows past their
// lifetime as expired; a revoked or unknown device gets nothing.
func (s *Service) Next(ctx context.Context, deviceID string, limit int) ([]Item, error) {
	now := s.now()
	var revoked sql.NullString
	if err := s.DB.QueryRowContext(ctx, `SELECT revoked_at FROM devices WHERE id = ?`, deviceID).Scan(&revoked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if revoked.Valid {
		if _, err := s.DB.ExecContext(ctx, `UPDATE outbox SET state = 'suppressed', reason = 'device revoked', settled_at = ? WHERE device_id = ? AND state = 'pending'`, stamp(now), deviceID); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE outbox SET state = 'expired', settled_at = ? WHERE device_id = ? AND state = 'pending' AND expires_at <= ?`, stamp(now), deviceID, stamp(now)); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, group_id, account_id, category, record_ref, preview, priority, created_at FROM outbox
		WHERE device_id = ? AND state = 'pending' ORDER BY created_at, id LIMIT ?`, deviceID, limit)
	if err != nil {
		return nil, err
	}
	type cand struct {
		Item
		account string
	}
	var cands []cand
	for rows.Next() {
		var c cand
		var at string
		if err := rows.Scan(&c.ID, &c.GroupID, &c.account, &c.Category, &c.RecordRef, &c.Preview, &c.Priority, &at); err != nil {
			rows.Close()
			return nil, err
		}
		c.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
		cands = append(cands, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []Item
	for _, c := range cands {
		reason := ""
		if ok, err := s.activeMember(ctx, s.DB, c.GroupID, c.account, now); err != nil {
			return nil, err
		} else if !ok {
			reason = "no longer an active member"
		} else if s.Allow != nil {
			ok, err := s.Allow(ctx, c.account, c.GroupID, c.Category, "view")
			if err != nil {
				return nil, err
			}
			if !ok {
				reason = "no longer allowed to see this"
			}
		}
		if reason == "" && c.Category == "chat" && c.Priority == Normal && s.ChatUnread != nil {
			if n, err := s.ChatUnread(ctx, c.GroupID, c.account, c.RecordRef); err == nil {
				if n == 0 {
					reason = "already read"
				}
				c.Count = n
			}
		}
		if reason != "" {
			if _, err := s.DB.ExecContext(ctx, `UPDATE outbox SET state = 'suppressed', reason = ?, settled_at = ? WHERE id = ? AND state = 'pending'`, reason, stamp(now), c.ID); err != nil {
				return nil, err
			}
			continue
		}
		out = append(out, c.Item)
	}
	return out, nil
}

// Confirm marks rows as delivered once the device has them. A row settles only
// once, and only for the device it was queued for.
func (s *Service) Confirm(ctx context.Context, deviceID string, idList []string) (int, error) {
	n := 0
	for _, id := range idList {
		r, err := s.DB.ExecContext(ctx, `UPDATE outbox SET state = 'delivered', settled_at = ? WHERE id = ? AND device_id = ? AND state = 'pending'`, stamp(s.now()), id, deviceID)
		if err != nil {
			return n, err
		}
		c, _ := r.RowsAffected()
		n += int(c)
	}
	return n, nil
}

// Pending counts the alerts waiting for a device that have not run out. It does not recheck permission; the
// list does that when the device reads it, so the number is only a prompt to look.
func (s *Service) Pending(ctx context.Context, deviceID string) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox WHERE device_id = ? AND state = 'pending' AND expires_at > ?`, deviceID, stamp(s.now())).Scan(&n)
	return n, err
}
