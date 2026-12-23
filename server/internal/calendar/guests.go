package calendar

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Guest links (spec 06R): a private page for one event that a person without
// an account opens from a link to answer, see what the organiser chose to
// show, and add the event to their own calendar. One link per guest, so each
// can be stopped on its own.
//
// What the page shows is chosen on purpose: the title and time always; the
// notes and the place only if ticked. It never shows who else is coming, other
// events, the group, or anyone's account. The page reads the event as the
// person who made the link, each time, so it stops when the event is deleted,
// when they can no longer see it, or when they leave.
const (
	GuestPrefix = "gl_"
	// MaxGuestLinks bounds the links on one event (proposed).
	MaxGuestLinks = 100
	// MaxGuestExtra bounds the extra guests one link may bring (proposed).
	MaxGuestExtra = 10
	// GuestDays are the lifetimes offered, in days (proposed).
	maxGuestDays = 365
	maxAnswer    = 500
)

// GuestInput describes a new guest link.
type GuestInput struct {
	// Label names the guest for the organiser ("Aunt May"); the guest never sees it.
	Label     string
	Days      int // lifetime, 1 to 365
	ShowNotes bool
	ShowPlace bool
	ExtraMax  int    // extra guests allowed, 0 to MaxGuestExtra
	Ask       string // an optional question, such as "Any dietary needs?"
}

// GuestLink is a link as its organiser sees it.
type GuestLink struct {
	ID          string
	EventID     string
	Label       string
	CreatedAt   time.Time
	ExpiresAt   time.Time
	ShowNotes   bool
	ShowPlace   bool
	ExtraMax    int
	Ask         string
	Response    string
	Extra       int
	Answer      string
	RespondedAt *time.Time
	OpenedAt    *time.Time
	Expired     bool
}

func (s *Service) guestEvent(ctx context.Context, a Actor, eventID string) (Event, error) {
	ev, err := s.GetEvent(ctx, a, eventID)
	if err != nil {
		return Event{}, err
	}
	if err := s.eventCan(ctx, a, ev, "edit_items"); err != nil {
		return Event{}, err
	}
	return ev, nil
}

// CreateGuestLink makes a link for one guest and returns its secret, once.
// Only someone who may change the event can make one.
func (s *Service) CreateGuestLink(ctx context.Context, a Actor, eventID string, in GuestInput) (GuestLink, string, error) {
	label := strings.TrimSpace(in.Label)
	if label == "" || !validText(label, 80) {
		return GuestLink{}, "", fmt.Errorf("%w: name the guest, up to 80 characters", ErrBad)
	}
	if in.Days < 1 || in.Days > maxGuestDays {
		return GuestLink{}, "", fmt.Errorf("%w: choose how long the link works, from 1 to %d days", ErrBad, maxGuestDays)
	}
	if in.ExtraMax < 0 || in.ExtraMax > MaxGuestExtra {
		return GuestLink{}, "", fmt.Errorf("%w: up to %d extra guests", ErrBad, MaxGuestExtra)
	}
	ask := strings.TrimSpace(in.Ask)
	if !validText(ask, 200) {
		return GuestLink{}, "", fmt.Errorf("%w: the question can be up to 200 characters", ErrBad)
	}
	ev, err := s.guestEvent(ctx, a, eventID)
	if err != nil {
		return GuestLink{}, "", err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return GuestLink{}, "", err
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM event_guest_links WHERE event_id = ? AND revoked_at IS NULL`, ev.ID).Scan(&n); err != nil {
		return GuestLink{}, "", err
	}
	if n >= MaxGuestLinks {
		return GuestLink{}, "", fmt.Errorf("%w: up to %d guest links on one event; stop one you no longer need", ErrBad, MaxGuestLinks)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return GuestLink{}, "", err
	}
	token := GuestPrefix + base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	l := GuestLink{ID: ids.New("gst", now), EventID: ev.ID, Label: label, CreatedAt: now, ExpiresAt: now.Add(time.Duration(in.Days) * 24 * time.Hour),
		ShowNotes: in.ShowNotes, ShowPlace: in.ShowPlace, ExtraMax: in.ExtraMax, Ask: ask}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO event_guest_links (id, group_id, event_id, creator_membership, label, token_hash, created_at, expires_at, show_notes, show_place, extra_max, ask)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.ID, a.GroupID, ev.ID, me, label, hashToken(token), now.Format(time.RFC3339Nano), l.ExpiresAt.Format(time.RFC3339Nano), b2i(in.ShowNotes), b2i(in.ShowPlace), in.ExtraMax, ask); err != nil {
		return GuestLink{}, "", err
	}
	return l, token, nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// GuestLinks lists the live links on an event, with what each guest answered.
func (s *Service) GuestLinks(ctx context.Context, a Actor, eventID string) ([]GuestLink, error) {
	if _, err := s.guestEvent(ctx, a, eventID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, label, created_at, expires_at, show_notes, show_place, extra_max, ask, response, extra, answer, responded_at, last_opened_at
		FROM event_guest_links WHERE event_id = ? AND group_id = ? AND revoked_at IS NULL ORDER BY created_at, id`, eventID, a.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GuestLink{}
	now := s.now()
	for rows.Next() {
		l := GuestLink{EventID: eventID}
		var created, expires string
		var notes, place int
		var resp, opened sql.NullString
		if err := rows.Scan(&l.ID, &l.Label, &created, &expires, &notes, &place, &l.ExtraMax, &l.Ask, &l.Response, &l.Extra, &l.Answer, &resp, &opened); err != nil {
			return nil, err
		}
		l.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		l.ExpiresAt, _ = time.Parse(time.RFC3339Nano, expires)
		l.ShowNotes, l.ShowPlace = notes == 1, place == 1
		l.RespondedAt, l.OpenedAt = parseTime(resp), parseTime(opened)
		l.Expired = !l.ExpiresAt.After(now)
		out = append(out, l)
	}
	return out, rows.Err()
}

// RevokeGuestLink stops one link at once.
func (s *Service) RevokeGuestLink(ctx context.Context, a Actor, eventID, linkID string) error {
	if _, err := s.guestEvent(ctx, a, eventID); err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE event_guest_links SET revoked_at = ? WHERE id = ? AND event_id = ? AND group_id = ? AND revoked_at IS NULL`,
		s.now().Format(time.RFC3339Nano), linkID, eventID, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// GuestView is what the guest's page shows: only what the organiser chose.
type GuestView struct {
	Title     string
	Start     time.Time
	End       time.Time
	HasEnd    bool
	Zone      string
	AllDay    bool
	Recurring bool
	Notes     string // empty unless the organiser chose to show them
	Place     string // empty unless the organiser chose to show it
	Ask       string
	ExtraMax  int
	Response  string
	Extra     int
	Answer    string
	ExpiresAt time.Time
}

type guestRow struct {
	id, group, event, account string
	showNotes, showPlace      bool
	extraMax                  int
	ask, response, answer     string
	extra                     int
	expires                   time.Time
}

// guest finds a live link. Every failure (unknown, expired, stopped, the
// organiser gone) is the same ErrNotFound, so a guess learns nothing.
func (s *Service) guest(ctx context.Context, token string) (guestRow, Actor, error) {
	if !strings.HasPrefix(token, GuestPrefix) || len(token) > 100 {
		return guestRow{}, Actor{}, ErrNotFound
	}
	var g guestRow
	var expires string
	var notes, place int
	now := s.now().Format(time.RFC3339Nano)
	err := s.DB.QueryRowContext(ctx, `SELECT l.id, l.group_id, l.event_id, m.account_id, l.show_notes, l.show_place, l.extra_max, l.ask, l.response, l.extra, l.answer, l.expires_at
		FROM event_guest_links l JOIN memberships m ON m.id = l.creator_membership
		WHERE l.token_hash = ? AND l.revoked_at IS NULL AND l.expires_at > ? AND m.removed_at IS NULL
		  AND NOT (m.suspended_at IS NOT NULL AND (m.suspended_until IS NULL OR m.suspended_until > ?))`, hashToken(token), now, now).
		Scan(&g.id, &g.group, &g.event, &g.account, &notes, &place, &g.extraMax, &g.ask, &g.response, &g.extra, &g.answer, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return guestRow{}, Actor{}, ErrNotFound
	}
	if err != nil {
		return guestRow{}, Actor{}, err
	}
	g.showNotes, g.showPlace = notes == 1, place == 1
	g.expires, _ = time.Parse(time.RFC3339Nano, expires)
	return g, Actor{AccountID: g.account, GroupID: g.group}, nil
}

// GuestView is the page for a guest link.
func (s *Service) GuestView(ctx context.Context, token string) (GuestView, error) {
	g, a, err := s.guest(ctx, token)
	if err != nil {
		return GuestView{}, err
	}
	ev, err := s.GetEvent(ctx, a, g.event)
	if err != nil {
		return GuestView{}, ErrNotFound
	}
	v := GuestView{Title: ev.Title, Zone: ev.Zone, AllDay: ev.AllDay, Recurring: ev.Rule != "", Ask: g.ask, ExtraMax: g.extraMax,
		Response: g.response, Extra: g.extra, Answer: g.answer, ExpiresAt: g.expires}
	if g.showNotes {
		v.Notes = ev.Notes
	}
	if g.showPlace {
		v.Place = ev.Location
	}
	// A repeating event shows its next date.
	now := s.now()
	from, to := now.Add(-24*time.Hour), now.Add(MaxWindow-24*time.Hour)
	insts, err := s.Occurrences(ctx, a, from, to)
	if err != nil {
		return GuestView{}, err
	}
	picked := false
	for _, in := range insts {
		if in.EventID != ev.ID {
			continue
		}
		// The first date that has not finished, else the last one there is.
		v.Start, v.End, v.HasEnd = in.Start, in.End, !in.End.Equal(in.Start)
		v.Title = in.Title
		if g.showNotes {
			v.Notes = in.Notes
		}
		if g.showPlace {
			v.Place = in.Location
		}
		picked = true
		if in.End.After(now) {
			break
		}
	}
	if !picked {
		return GuestView{}, ErrNotFound
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE event_guest_links SET last_opened_at = ? WHERE id = ?`, now.Format(time.RFC3339Nano), g.id)
	return v, nil
}

// GuestRSVP records a guest's answer. extra is how many more people they bring.
func (s *Service) GuestRSVP(ctx context.Context, token, response string, extra int, answer string) error {
	g, a, err := s.guest(ctx, token)
	if err != nil {
		return err
	}
	if response != Attending && response != NotAttending && response != Maybe {
		return fmt.Errorf("%w: answer yes, no or maybe", ErrBad)
	}
	if response == NotAttending {
		extra = 0
	}
	if extra < 0 || extra > g.extraMax {
		return fmt.Errorf("%w: you can bring up to %d more", ErrBad, g.extraMax)
	}
	answer = strings.TrimSpace(answer)
	if g.ask == "" {
		answer = ""
	}
	if len([]rune(answer)) > maxAnswer || !validText(answer, maxAnswer) {
		return fmt.Errorf("%w: keep your answer under %d characters", ErrBad, maxAnswer)
	}
	if _, err := s.GetEvent(ctx, a, g.event); err != nil {
		return ErrNotFound
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE event_guest_links SET response = ?, extra = ?, answer = ?, responded_at = ? WHERE id = ?`,
		response, extra, answer, s.now().Format(time.RFC3339Nano), g.id)
	return err
}

// GuestICS is a download for the guest: the event with only what they may see.
func (s *Service) GuestICS(ctx context.Context, token string) (string, error) {
	g, a, err := s.guest(ctx, token)
	if err != nil {
		return "", err
	}
	ev, err := s.GetEvent(ctx, a, g.event)
	if err != nil {
		return "", ErrNotFound
	}
	if !g.showNotes {
		ev.Notes = ""
	}
	if !g.showPlace {
		ev.Location = ""
	}
	ev.Extra, ev.Reminders, ev.OnlyKinds, ev.ExceptKinds = nil, nil, nil, nil
	ov := map[string]Override{}
	for k, o := range ev.Overrides {
		if !g.showNotes {
			o.Notes = ""
		}
		if !g.showPlace {
			o.Location = ""
		}
		ov[k] = o
	}
	ev.Overrides = ov
	return ICS("", []Event{ev}, s.now()), nil
}

// LastDay is the last day of an event ("2026-12-25"), for someone who may change
// it. A temporary dietary note for a guest ends on that day.
func (s *Service) LastDay(ctx context.Context, a Actor, eventID string) (string, error) {
	ev, err := s.guestEvent(ctx, a, eventID)
	if err != nil {
		return "", err
	}
	end := ev.End
	if len(end) < 10 {
		end = ev.Start
	}
	if len(end) < 10 {
		return "", ErrNotFound
	}
	day := end[:10]
	if len(ev.End) == 10 { // an all-day End is the day after the last day
		t, err := time.Parse("2006-01-02", day)
		if err != nil {
			return "", ErrNotFound
		}
		day = t.AddDate(0, 0, -1).Format("2006-01-02")
	}
	return day, nil
}
