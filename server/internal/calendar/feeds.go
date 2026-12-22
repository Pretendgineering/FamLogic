package calendar

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// MaxFeeds bounds the live feeds one person can have (proposed).
const MaxFeeds = 10

// FeedPrefix starts every feed secret, so a leaked one is recognisable.
const FeedPrefix = "cf_"

// Feed is a private subscription link, without its secret.
type Feed struct {
	ID         string
	Name       string
	CalendarID string // empty: everything the person can read
	CreatedAt  time.Time
	LastUsedAt time.Time
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// CreateFeed makes a read-only feed of the calendars the actor can read, or of
// one of them. It returns the secret, which is never available again.
func (s *Service) CreateFeed(ctx context.Context, a Actor, name, calendarID string) (Feed, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || !validText(name, 80) {
		return Feed{}, "", fmt.Errorf("%w: name the feed, up to 80 characters (for example, the app it is for)", ErrBad)
	}
	if calendarID != "" {
		if _, err := s.GetCalendar(ctx, a, calendarID); err != nil {
			return Feed{}, "", err
		}
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Feed{}, "", err
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM calendar_feeds WHERE membership_id = ? AND revoked_at IS NULL`, me).Scan(&n); err != nil {
		return Feed{}, "", err
	}
	if n >= MaxFeeds {
		return Feed{}, "", fmt.Errorf("%w: up to %d feeds; revoke one you no longer use", ErrBad, MaxFeeds)
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return Feed{}, "", err
	}
	token := FeedPrefix + base64.RawURLEncoding.EncodeToString(raw)
	now := s.now()
	f := Feed{ID: ids.New("cfd", now), Name: name, CalendarID: calendarID, CreatedAt: now}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO calendar_feeds (id, group_id, membership_id, name, calendar_id, token_hash, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		f.ID, a.GroupID, me, name, calendarID, hashToken(token), now.Format(time.RFC3339Nano)); err != nil {
		return Feed{}, "", err
	}
	return f, token, nil
}

// Feeds lists the actor's own live feeds.
func (s *Service) Feeds(ctx context.Context, a Actor) ([]Feed, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, calendar_id, created_at, last_used_at FROM calendar_feeds WHERE membership_id = ? AND revoked_at IS NULL ORDER BY created_at, id`, me)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Feed{}
	for rows.Next() {
		var f Feed
		var created string
		var used sql.NullString
		if err := rows.Scan(&f.ID, &f.Name, &f.CalendarID, &created, &used); err != nil {
			return nil, err
		}
		f.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		if used.Valid {
			f.LastUsedAt, _ = time.Parse(time.RFC3339Nano, used.String)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// RevokeFeed ends one of the actor's feeds at once; its link stops working.
func (s *Service) RevokeFeed(ctx context.Context, a Actor, id string) error {
	me, err := s.membership(ctx, a)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE calendar_feeds SET revoked_at = ? WHERE id = ? AND membership_id = ? AND revoked_at IS NULL`, s.now().Format(time.RFC3339Nano), id, me)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// FeedICS returns the file for a feed's secret, read as its member right now,
// so what they can no longer see, or leaving the group, ends it. Every
// failure looks the same to the caller.
func (s *Service) FeedICS(ctx context.Context, token string) (string, error) {
	if !strings.HasPrefix(token, FeedPrefix) || len(token) > 100 {
		return "", ErrNotFound
	}
	var id, group, member, account, calID string
	err := s.DB.QueryRowContext(ctx, `SELECT f.id, f.group_id, f.membership_id, m.account_id, f.calendar_id
		FROM calendar_feeds f JOIN memberships m ON m.id = f.membership_id
		WHERE f.token_hash = ? AND f.revoked_at IS NULL AND m.removed_at IS NULL
		  AND NOT (m.suspended_at IS NOT NULL AND (m.suspended_until IS NULL OR m.suspended_until > ?))`, hashToken(token), s.now().Format(time.RFC3339Nano)).
		Scan(&id, &group, &member, &account, &calID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	a := Actor{AccountID: account, GroupID: group}
	out, err := s.icsFor(ctx, a, calID)
	if err != nil {
		return "", err
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE calendar_feeds SET last_used_at = ? WHERE id = ?`, s.now().Format(time.RFC3339Nano), id)
	return out, nil
}

// icsFor writes what the actor can read: one calendar's events, or all of them.
func (s *Service) icsFor(ctx context.Context, a Actor, calendarID string) (string, error) {
	name := "FamLogic"
	if calendarID != "" {
		c, err := s.GetCalendar(ctx, a, calendarID)
		if err != nil {
			return "", err
		}
		name = c.Name
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return "", err
	}
	var evs []Event
	for i := len(recs) - 1; i >= 0; i-- {
		if str(recs[i].Payload, "kind") != kindEvent {
			continue
		}
		e := eventOf(recs[i])
		if calendarID == "" || e.CalendarID == calendarID {
			evs = append(evs, e)
		}
	}
	return ICS(name, evs, s.now()), nil
}

// CalendarICS is a download of one calendar's events the actor can read.
func (s *Service) CalendarICS(ctx context.Context, a Actor, calendarID string) (string, error) {
	return s.icsFor(ctx, a, calendarID)
}

// EventICS is a download of one event the actor can read.
func (s *Service) EventICS(ctx context.Context, a Actor, eventID string) (string, error) {
	e, err := s.GetEvent(ctx, a, eventID)
	if err != nil {
		return "", err
	}
	return ICS("", []Event{e}, s.now()), nil
}
