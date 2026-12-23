package calendar

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Outside calendar limits and timing (proposed): each is checked about every
// three hours, a person may follow up to 20, and a failing one is tried again
// at the next check while the last good copy stays.
const (
	SourceName       = "ics"
	SourceEvery      = 3 * time.Hour
	MaxSources       = 20
	SourceJobKind    = "calendar.sources"
	SourceJobKey     = "calendar:sources"
	maxSyncPerSweep  = 25
	sourceSweepEvery = 30 // minutes
)

// SourceInfo is how an outside calendar is doing.
type SourceInfo struct {
	CalendarID string
	// URL is the full address, given only to people who manage the calendar;
	// Host is always safe to show.
	URL, Host     string
	LastCheckedAt *time.Time
	LastOKAt      *time.Time
	LastError     string
	Events        int
	Skipped       int
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// SubscribeInput names an outside calendar to follow.
type SubscribeInput struct {
	Name, Color, URL string
	// Zone is the time zone for times the file gives no zone for; empty is UTC.
	// A zone the file states for itself (X-WR-TIMEZONE) wins.
	Zone     string
	ChangeID string
}

// Subscribe follows an outside calendar: it reads the address once to make
// sure it works, makes a private read-only calendar the person owns, and
// stores what it found. They can then share it like any calendar.
func (s *Service) Subscribe(ctx context.Context, a Actor, in SubscribeInput) (Calendar, SourceInfo, error) {
	if s.Fetch == nil {
		return Calendar{}, SourceInfo{}, fmt.Errorf("%w: following outside calendars is turned off on this server", ErrBad)
	}
	if in.ChangeID == "" {
		return Calendar{}, SourceInfo{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	if err := (CalendarInput{Name: in.Name, Color: in.Color}).check(); err != nil {
		return Calendar{}, SourceInfo{}, err
	}
	u, err := s.Fetch.Check(in.URL)
	if err != nil {
		return Calendar{}, SourceInfo{}, fmt.Errorf("%w: %v", ErrBad, err)
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Calendar{}, SourceInfo{}, err
	}
	if ok, err := s.Records.Allowed(ctx, a, Family, "create_personal"); err != nil {
		return Calendar{}, SourceInfo{}, err
	} else if !ok {
		return Calendar{}, SourceInfo{}, ErrNotAllowed
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM calendar_sources WHERE group_id = ? AND account_id = ?`, a.GroupID, a.AccountID).Scan(&n); err != nil {
		return Calendar{}, SourceInfo{}, err
	}
	if n >= MaxSources {
		return Calendar{}, SourceInfo{}, fmt.Errorf("%w: up to %d outside calendars each", ErrBad, MaxSources)
	}
	body, etag, mod, _, err := s.Fetch.Get(ctx, u.String(), MaxImportBytes, "", "")
	if err != nil {
		return Calendar{}, SourceInfo{}, fmt.Errorf("%w: %v", ErrBad, err)
	}
	zone := in.Zone
	if zone == "" {
		zone = s.homeZone(ctx, me)
	} else if _, err := jobs.LoadZone(zone); err != nil {
		return Calendar{}, SourceInfo{}, fmt.Errorf("%w: choose a time zone by name, such as Europe/London", ErrBad)
	}
	parsed, err := ParseICS(body, zone)
	if err != nil {
		return Calendar{}, SourceInfo{}, err
	}
	color := in.Color
	if color == "" {
		color = "teal"
	}
	cal, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: "private", ChangeID: in.ChangeID,
		Payload: map[string]any{"kind": kindCalendar, "name": strings.TrimSpace(in.Name), "color": color, "icon": "", "description": "From " + hostOf(u.String()), "source": SourceName, "readonly": true}})
	if err != nil {
		return Calendar{}, SourceInfo{}, err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO calendar_sources (calendar_id, group_id, account_id, url, etag, modified, created_at, zone) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		cal.Record.ID, a.GroupID, a.AccountID, u.String(), etag, mod, now, zone); err != nil {
		return Calendar{}, SourceInfo{}, err
	}
	if err := s.apply(ctx, a, cal.Record.ID, parsed); err != nil {
		return Calendar{}, SourceInfo{}, err
	}
	if err := s.noteSync(ctx, cal.Record.ID, nil, len(parsed.Events), parsed.Skipped); err != nil {
		return Calendar{}, SourceInfo{}, err
	}
	c, err := s.GetCalendar(ctx, a, cal.Record.ID)
	if err != nil {
		return Calendar{}, SourceInfo{}, err
	}
	info, err := s.SourceOf(ctx, a, c.ID)
	return c, info, err
}

// homeZone is the zone for times an outside file gives with no zone, when the
// person did not choose one. The spec says a person's home location sets it,
// a place marked as home with a zone, else UTC.
func (s *Service) homeZone(ctx context.Context, membershipID string) string {
	if s.Zone != nil {
		var group string
		if err := s.DB.QueryRowContext(ctx, `SELECT group_id FROM memberships WHERE id = ?`, membershipID).Scan(&group); err == nil {
			if z := s.Zone(ctx, group, membershipID); z != "" {
				return z
			}
		}
	}
	return "UTC"
}

// SourceOf describes an outside calendar the actor can read. The address
// itself is given only to people who manage the calendar.
func (s *Service) SourceOf(ctx context.Context, a Actor, calendarID string) (SourceInfo, error) {
	if _, err := s.GetCalendar(ctx, a, calendarID); err != nil {
		return SourceInfo{}, err
	}
	var info SourceInfo
	var raw, checked, ok sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT url, last_checked_at, last_ok_at, last_error, event_count, skipped FROM calendar_sources WHERE calendar_id = ? AND group_id = ?`,
		calendarID, a.GroupID).Scan(&raw, &checked, &ok, &info.LastError, &info.Events, &info.Skipped)
	if errors.Is(err, sql.ErrNoRows) {
		return SourceInfo{}, ErrNotFound
	}
	if err != nil {
		return SourceInfo{}, err
	}
	info.CalendarID = calendarID
	info.Host = hostOf(raw.String)
	if s.calendarCan(ctx, a, calendarID, "change_sharing") == nil {
		info.URL = raw.String
	}
	info.LastCheckedAt = parseTime(checked)
	info.LastOKAt = parseTime(ok)
	return info, nil
}

func parseTime(n sql.NullString) *time.Time {
	if !n.Valid || n.String == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, n.String)
	if err != nil {
		return nil
	}
	return &t
}

// RefreshSource checks an outside calendar now, for someone who manages it.
func (s *Service) RefreshSource(ctx context.Context, a Actor, calendarID string) (SourceInfo, error) {
	if _, err := s.GetCalendar(ctx, a, calendarID); err != nil {
		return SourceInfo{}, err
	}
	if err := s.calendarCan(ctx, a, calendarID, "change_sharing"); err != nil {
		return SourceInfo{}, err
	}
	if err := s.syncOne(ctx, calendarID, true); err != nil && !errors.Is(err, ErrNotFound) {
		return SourceInfo{}, err
	}
	return s.SourceOf(ctx, a, calendarID)
}

func (s *Service) noteSync(ctx context.Context, calendarID string, syncErr error, events, skipped int) error {
	now := s.now().UTC().Format(time.RFC3339Nano)
	if syncErr != nil {
		_, err := s.DB.ExecContext(ctx, `UPDATE calendar_sources SET last_checked_at = ?, last_error = ? WHERE calendar_id = ?`, now, syncErr.Error(), calendarID)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE calendar_sources SET last_checked_at = ?, last_ok_at = ?, last_error = '', event_count = ?, skipped = ? WHERE calendar_id = ?`, now, now, events, skipped, calendarID)
	return err
}

// syncOne reads one outside calendar as the person who follows it. Any
// failure keeps the last good copy and is recorded for them to see.
func (s *Service) syncOne(ctx context.Context, calendarID string, force bool) error {
	var group, account, raw, etag, mod, zone string
	err := s.DB.QueryRowContext(ctx, `SELECT group_id, account_id, url, etag, modified, zone FROM calendar_sources WHERE calendar_id = ?`, calendarID).Scan(&group, &account, &raw, &etag, &mod, &zone)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	a := Actor{AccountID: account, GroupID: group}
	me, err := s.membership(ctx, a)
	if err != nil {
		return ErrNotFound
	}
	if s.suspended(ctx, me) {
		return ErrNotFound
	}
	if _, err := s.GetCalendar(ctx, a, calendarID); err != nil {
		return ErrNotFound // deleted, or no longer theirs
	}
	if s.Fetch == nil {
		return nil
	}
	body, newTag, newMod, same, err := s.Fetch.Get(ctx, raw, MaxImportBytes, etag, mod)
	if err != nil {
		_ = s.noteSync(ctx, calendarID, err, 0, 0)
		return nil
	}
	if same {
		var n, sk int
		_ = s.DB.QueryRowContext(ctx, `SELECT event_count, skipped FROM calendar_sources WHERE calendar_id = ?`, calendarID).Scan(&n, &sk)
		return s.noteSync(ctx, calendarID, nil, n, sk)
	}
	if zone == "" {
		zone = s.homeZone(ctx, me)
	}
	parsed, err := ParseICS(body, zone)
	if err != nil {
		_ = s.noteSync(ctx, calendarID, err, 0, 0)
		return nil
	}
	if err := s.apply(ctx, a, calendarID, parsed); err != nil {
		_ = s.noteSync(ctx, calendarID, fmt.Errorf("could not save the events"), 0, 0)
		return nil
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE calendar_sources SET etag = ?, modified = ? WHERE calendar_id = ?`, newTag, newMod, calendarID); err != nil {
		return err
	}
	return s.noteSync(ctx, calendarID, nil, len(parsed.Events), parsed.Skipped)
}

func (s *Service) suspended(ctx context.Context, membershipID string) bool {
	var n int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?)`,
		membershipID, s.now().Format(time.RFC3339Nano)).Scan(&n)
	return n > 0
}

func nonNilOv(m map[string]Override) map[string]Override {
	if m == nil {
		return map[string]Override{}
	}
	return m
}

func withOverrides(p map[string]any, ov map[string]Override) map[string]any {
	p["overrides"] = overridesAny(ov)
	return p
}

func same(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	x, y := append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}

// apply makes the calendar's events match the parsed file: new ones added,
// changed ones updated, and ones the file no longer has removed.
func (s *Service) apply(ctx context.Context, a Actor, calendarID string, parsed ParseResult) error {
	cal, err := s.GetCalendar(ctx, a, calendarID)
	if err != nil {
		return err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return err
	}
	all, err := s.Records.ListUnfiltered(ctx, a.GroupID, Family)
	if err != nil {
		return err
	}
	have := map[string]Event{}
	for _, r := range all {
		if r.Deleted || str(r.Payload, "kind") != kindEvent || str(r.Payload, "calendar") != calendarID {
			continue
		}
		ev := eventOf(r)
		have[ev.UID] = ev
	}
	class, aud := records.FollowAudience(cal.Owner, calClass(cal), cal.Audience, me)
	stamp := s.now().UTC().Format("20060102T150405")
	seen := map[string]bool{}
	for i, im := range parsed.Events {
		if seen[im.UID] {
			continue
		}
		seen[im.UID] = true
		in := EventInput{CalendarID: calendarID, Title: im.Title, Notes: im.Notes, Location: im.Location, Start: im.Start, End: im.End, Zone: im.Zone, Rule: im.Rule, ExDates: im.ExDates, RDates: im.RDates}
		allDay, err := in.check()
		if err != nil {
			continue
		}
		if cur, ok := have[im.UID]; ok {
			if cur.Title == im.Title && cur.Notes == im.Notes && cur.Location == im.Location && cur.Start == im.Start && cur.End == im.End && cur.Zone == im.Zone &&
				cur.Rule == im.Rule && same(cur.ExDates, im.ExDates) && same(cur.RDates, im.RDates) && reflect.DeepEqual(nonNilOv(cur.Overrides), nonNilOv(im.Overrides)) {
				continue
			}
			p := eventPayload(in, allDay, im.UID)
			p["overrides"] = overridesAny(im.Overrides)
			if _, err := s.Records.Update(ctx, a, cur.ID, cur.Revision, p, fmt.Sprintf("src:%s:%s:%d", calendarID, stamp, i)); err != nil {
				return err
			}
			continue
		}
		if _, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: class, Audience: aud, ChangeID: fmt.Sprintf("src:%s:%s:%d", calendarID, stamp, i),
			Payload: withOverrides(eventPayload(in, allDay, im.UID), im.Overrides)}); err != nil {
			return err
		}
	}
	for uid, cur := range have {
		if !seen[uid] {
			if err := s.Records.Delete(ctx, a, cur.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// SyncDue checks the outside calendars that have waited long enough, a few at
// a time, so one sweep stays short.
func (s *Service) SyncDue(ctx context.Context, now time.Time) (int, error) {
	cutoff := now.Add(-SourceEvery).UTC().Format(time.RFC3339Nano)
	rows, err := s.DB.QueryContext(ctx, `SELECT calendar_id FROM calendar_sources WHERE last_checked_at IS NULL OR last_checked_at <= ? ORDER BY COALESCE(last_checked_at, '') LIMIT ?`, cutoff, maxSyncPerSweep)
	if err != nil {
		return 0, err
	}
	var due []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		due = append(due, id)
	}
	rows.Close()
	done := 0
	for _, id := range due {
		if err := s.syncOne(ctx, id, false); err != nil {
			if errors.Is(err, ErrNotFound) {
				// The calendar or its follower is gone: stop checking it.
				_, _ = s.DB.ExecContext(ctx, `DELETE FROM calendar_sources WHERE calendar_id = ?`, id)
				continue
			}
			return done, err
		}
		done++
	}
	return done, nil
}

// EnsureSourceSweep keeps the outside-calendar sweep on the job engine.
func (s *Service) EnsureSourceSweep(ctx context.Context, e *jobs.Engine) error {
	var minutes, hours string
	for m := 0; m < 60; m += sourceSweepEvery {
		if minutes != "" {
			minutes += ","
		}
		minutes += fmt.Sprint(m)
	}
	for h := 0; h < 24; h++ {
		if hours != "" {
			hours += ","
		}
		hours += fmt.Sprint(h)
	}
	return e.Put(ctx, jobs.Source{Key: SourceJobKey, Kind: SourceJobKind, Start: "2026-01-01T00:00:00", Zone: "UTC",
		Rule: "FREQ=DAILY;BYHOUR=" + hours + ";BYMINUTE=" + minutes, CatchUp: jobs.RunOnce, Grace: time.Hour})
}
