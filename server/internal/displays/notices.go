package displays

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// A message or quiet time sent to shared screens from a person's phone or browser (the
// prototype's "parents start quiet time or send a message to every display"). It lasts a
// few minutes, reaches every screen in the group or the ones named, and can be cancelled.
// Sending uses the same grant as changing a display profile (edit_shared); a screen only
// ever reads the notices addressed to it, and quiet time only asks the screen to show its
// quiet clock, it never reveals anything.
const (
	MaxNoticeMinutes = 120
	MaxNoticeText    = 200
)

// Notice is one active message or quiet time.
type Notice struct {
	ID         string
	Kind       string // message or quiet
	Text       string
	DisplayIDs []string // empty means every screen in the group
	SentBy     string   // first name only, for the sender's own list
	EndsAt     time.Time
}

func (s *Service) cleanScreens(ctx context.Context, groupID string, in []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, id := range in {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM displays WHERE id = ? AND group_id = ? AND retired_at IS NULL`, id, groupID).Scan(&n); err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, ErrNotFound
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

func (s *Service) addNotice(ctx context.Context, a records.Actor, kind, text string, screens []string, minutes int) (Notice, error) {
	if !s.may(ctx, a, "edit_shared") {
		return Notice{}, ErrNotAllowed
	}
	if minutes < 1 || minutes > MaxNoticeMinutes {
		return Notice{}, bad("a message or quiet time lasts 1 to %d minutes", MaxNoticeMinutes)
	}
	text = strings.TrimSpace(text)
	if kind == "message" && (text == "" || len([]rune(text)) > MaxNoticeText) {
		return Notice{}, bad("a message is 1 to %d characters", MaxNoticeText)
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Notice{}, err
	}
	ids2, err := s.cleanScreens(ctx, a.GroupID, screens)
	if err != nil {
		return Notice{}, err
	}
	now := s.now().UTC()
	n := Notice{ID: ids.New("sn", now), Kind: kind, Text: text, DisplayIDs: ids2, EndsAt: now.Add(time.Duration(minutes) * time.Minute)}
	list, _ := json.Marshal(ids2)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO screen_notices (id, group_id, kind, body, display_ids, created_by, created_at, ends_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		n.ID, a.GroupID, kind, text, string(list), me, now.Format(time.RFC3339), n.EndsAt.Format(time.RFC3339)); err != nil {
		return Notice{}, err
	}
	return n, nil
}

// SendMessage shows a short message on the named screens, or every screen, for some minutes.
func (s *Service) SendMessage(ctx context.Context, a records.Actor, text string, screens []string, minutes int) (Notice, error) {
	return s.addNotice(ctx, a, "message", text, screens, minutes)
}

// StartQuiet puts the named screens, or every screen, into their quiet clock for some minutes.
func (s *Service) StartQuiet(ctx context.Context, a records.Actor, screens []string, minutes int) (Notice, error) {
	return s.addNotice(ctx, a, "quiet", "", screens, minutes)
}

// CancelNotice ends a message or quiet time at once.
func (s *Service) CancelNotice(ctx context.Context, a records.Actor, id string) error {
	if !s.may(ctx, a, "edit_shared") {
		return ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE screen_notices SET cancelled_at = ? WHERE id = ? AND group_id = ? AND cancelled_at IS NULL AND ends_at > ?`,
		s.now().UTC().Format(time.RFC3339), id, a.GroupID, s.now().UTC().Format(time.RFC3339))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) active(ctx context.Context, groupID string) ([]Notice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT n.id, n.kind, n.body, n.display_ids, COALESCE(m.display_name, ''), n.ends_at FROM screen_notices n
		LEFT JOIN memberships m ON m.id = n.created_by
		WHERE n.group_id = ? AND n.cancelled_at IS NULL AND n.ends_at > ? ORDER BY n.created_at, n.id`, groupID, s.now().UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Notice
	for rows.Next() {
		var n Notice
		var list, by, ends string
		if err := rows.Scan(&n.ID, &n.Kind, &n.Text, &list, &by, &ends); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(list), &n.DisplayIDs)
		n.SentBy = strings.Fields(by + " ")[0]
		n.EndsAt, _ = time.Parse(time.RFC3339, ends)
		out = append(out, n)
	}
	return out, rows.Err()
}

// ActiveNotices lists what is on now, for the person who sends them.
func (s *Service) ActiveNotices(ctx context.Context, a records.Actor) ([]Notice, error) {
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	return s.active(ctx, a.GroupID)
}

// ScreenNotices is what one screen shows now: the messages and the quiet time addressed to
// it or to every screen. It carries no names and nothing about who sent it.
func (s *Service) ScreenNotices(ctx context.Context, groupID, displayID string) ([]Notice, error) {
	all, err := s.active(ctx, groupID)
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, n := range all {
		if len(n.DisplayIDs) == 0 {
			out = append(out, n)
			continue
		}
		for _, id := range n.DisplayIDs {
			if id == displayID {
				out = append(out, n)
				break
			}
		}
	}
	for i := range out {
		out[i].SentBy = ""
	}
	return out, nil
}

