package notify

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/settings"
)

// Outcome is what a notice does for its recipient in one group (03J).
type Outcome string

const (
	// Alert delivers it as an alert on the recipient's devices.
	Alert Outcome = "alert"
	// CountOnly raises the group's unread counter with no sound or push.
	CountOnly Outcome = "count"
	// Nothing neither alerts nor counts.
	Nothing Outcome = "nothing"
)

// Prefs are one member's notification settings for one group.
type Prefs struct {
	Mode         string // all, important, silent, muted
	MuteUntil    string // RFC 3339, empty when not set
	QuietEnabled bool
	QuietStart   string // HH:MM
	QuietEnd     string // HH:MM
	Timezone     string // IANA name
	PreviewLevel string
}

// Decide applies 03J. A temporary mute that is still running counts as muted,
// and one that has ended is ignored. Important-only mode alerts for important
// and urgent notices and counts the rest. Quiet hours turn an alert into a
// count. Urgent notices, such as an SOS, are never held: they alert through
// Silent, Muted, a temporary mute, Important only and quiet hours (Taylor,
// 21 December 2026).
func Decide(p Prefs, priority string, now time.Time) (Outcome, error) {
	mode := p.Mode
	if mode == "" {
		mode = "all"
	}
	if p.MuteUntil != "" {
		until, err := time.Parse(time.RFC3339, p.MuteUntil)
		if err != nil {
			return Nothing, fmt.Errorf("notify: bad mute time %q", p.MuteUntil)
		}
		if now.Before(until) {
			mode = "muted"
		}
	}
	switch mode {
	case "muted":
		if priority != Urgent {
			return Nothing, nil
		}
	case "silent":
		if priority != Urgent {
			return CountOnly, nil
		}
	case "important":
		if priority == Normal {
			return CountOnly, nil
		}
	case "all":
	default:
		return Nothing, fmt.Errorf("notify: unknown mode %q", mode)
	}
	if p.QuietEnabled && priority != Urgent {
		quiet, err := inQuiet(p, now)
		if err != nil {
			return Nothing, err
		}
		if quiet {
			return CountOnly, nil
		}
	}
	return Alert, nil
}

func clock(s string) (int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, fmt.Errorf("notify: bad time %q", s)
	}
	return t.Hour()*60 + t.Minute(), nil
}

// inQuiet reports whether now falls in the member's quiet window, which may
// cross midnight. Equal start and end mean no quiet time.
func inQuiet(p Prefs, now time.Time) (bool, error) {
	loc := time.UTC
	if p.Timezone != "" {
		l, err := time.LoadLocation(p.Timezone)
		if err != nil {
			return false, fmt.Errorf("notify: unknown time zone %q", p.Timezone)
		}
		loc = l
	}
	start, err := clock(p.QuietStart)
	if err != nil {
		return false, err
	}
	end, err := clock(p.QuietEnd)
	if err != nil {
		return false, err
	}
	local := now.In(loc)
	m := local.Hour()*60 + local.Minute()
	switch {
	case start == end:
		return false, nil
	case start < end:
		return m >= start && m < end, nil
	default:
		return m >= start || m < end, nil
	}
}

// PrefsFor reads one membership's settings.
func PrefsFor(ctx context.Context, st *settings.Service, groupID, membershipID string) (Prefs, error) {
	var p Prefs
	get := func(key string) (any, error) {
		r, err := st.Get(ctx, key, groupID, membershipID)
		return r.Value, err
	}
	str := func(key string, dst *string) error {
		v, err := get(key)
		if err != nil {
			return err
		}
		if s, ok := v.(string); ok {
			*dst = s
		}
		return nil
	}
	for _, f := range []struct {
		k string
		d *string
	}{{"notice.mode", &p.Mode}, {"notice.mute_until", &p.MuteUntil}, {"notice.quiet.start", &p.QuietStart}, {"notice.quiet.end", &p.QuietEnd}, {"notice.timezone", &p.Timezone}, {"notice.preview", &p.PreviewLevel}} {
		if err := str(f.k, f.d); err != nil {
			return p, err
		}
	}
	v, err := get("notice.quiet.enabled")
	if err != nil {
		return p, err
	}
	p.QuietEnabled, _ = v.(bool)
	return p, nil
}

// Notify applies the recipient's mode, mute and quiet hours for the notice's
// group, then either queues alerts (Alert), raises the unread counter
// (CountOnly) or does nothing. It returns the outcome and the number of device
// rows queued. A recipient who is not an active member gets Nothing.
func (s *Service) Notify(ctx context.Context, n Notice) (Outcome, int, error) {
	if n.GroupID == "" || n.AccountID == "" || n.Category == "" || n.RecordRef == "" {
		return Nothing, 0, ErrBadInput
	}
	if n.Priority == "" {
		n.Priority = Normal
	}
	now := s.now()
	var mem string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL
		AND NOT (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?))`, n.GroupID, n.AccountID, stamp(now)).Scan(&mem)
	if errors.Is(err, sql.ErrNoRows) {
		return Nothing, 0, nil
	}
	if err != nil {
		return Nothing, 0, err
	}
	out := Alert
	if s.Settings != nil {
		p, err := PrefsFor(ctx, s.Settings, n.GroupID, mem)
		if err != nil {
			return Nothing, 0, err
		}
		if n.Preview == "" {
			n.Preview = p.PreviewLevel
		}
		if out, err = Decide(p, n.Priority, now); err != nil {
			return Nothing, 0, err
		}
	}
	if out == Alert && n.Priority != Urgent && !n.Essential && s.Away != nil && s.Away(ctx, n.GroupID, mem, now) {
		out = CountOnly // away: held, but still counted so nothing is lost
	}
	switch out {
	case Alert:
		rows, err := s.Enqueue(ctx, n)
		return out, rows, err
	case CountOnly:
		_, err := s.DB.ExecContext(ctx, `INSERT INTO unread_counts (group_id, account_id, count) VALUES (?, ?, 1)
			ON CONFLICT (group_id, account_id) DO UPDATE SET count = count + 1`, n.GroupID, n.AccountID)
		return out, 0, err
	}
	return out, 0, nil
}

// Unread returns the account's unread counts by group, for the group switcher.
func (s *Service) Unread(ctx context.Context, accountID string) (map[string]int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT group_id, count FROM unread_counts WHERE account_id = ? AND count > 0`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var g string
		var c int
		if err := rows.Scan(&g, &c); err != nil {
			return nil, err
		}
		out[g] = c
	}
	return out, rows.Err()
}

// MarkOpened clears a group's counter when the member opens the group.
func (s *Service) MarkOpened(ctx context.Context, groupID, accountID string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM unread_counts WHERE group_id = ? AND account_id = ?`, groupID, accountID)
	return err
}
