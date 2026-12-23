package dayprofiles

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// SchoolSource marks overrides made by importing a school calendar.
const SchoolSource = "school"

// MaxSchoolRanges bounds the stretches one import may make.
const MaxSchoolRanges = 400

// Span is a run of days, first and last inclusive.
type Span struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// SchoolImport is what reading a school calendar found, and what saving it did.
type SchoolImport struct {
	Spans    []Span `json:"spans"`
	Skipped  int    `json:"skipped"`
	Replaced int    `json:"replaced"`
	Saved    bool   `json:"saved"`
}

// SchoolSpans reads the days a school calendar marks off: each all-day event that does not repeat becomes a
// stretch of days (its end day is the day after the last, as in iCalendar), and touching or overlapping
// stretches are joined. Timed events and repeating events are not school-closed days and are counted as
// skipped. Days before from are left out.
func SchoolSpans(ics []byte, zone, from string) ([]Span, int, error) {
	res, err := calendar.ParseICS(ics, zone)
	if err != nil {
		return nil, 0, err
	}
	skipped := res.Skipped
	var spans []Span
	for _, ev := range res.Events {
		if len(ev.Start) != 10 || ev.Rule != "" {
			skipped++
			continue
		}
		first := ev.Start
		last := ev.Start
		if ev.End != "" && len(ev.End) == 10 && ev.End > ev.Start {
			t, err := time.Parse("2006-01-02", ev.End)
			if err != nil {
				skipped++
				continue
			}
			last = t.AddDate(0, 0, -1).Format("2006-01-02")
		}
		if last < from {
			continue
		}
		if first < from {
			first = from
		}
		spans = append(spans, Span{From: first, To: last})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].From < spans[j].From })
	var out []Span
	for _, sp := range spans {
		if n := len(out); n > 0 {
			next, _ := time.Parse("2006-01-02", out[n-1].To)
			if sp.From <= next.AddDate(0, 0, 1).Format("2006-01-02") {
				if sp.To > out[n-1].To {
					out[n-1].To = sp.To
				}
				continue
			}
		}
		out = append(out, sp)
	}
	return out, skipped, nil
}

// ImportSchool turns a school calendar file into overrides for one person (a child): every day it marks off
// gets the chosen kind of day, above that person's weekly rules, which are left as they are. With apply false
// it only says what would be made. Saving replaces the person's earlier school import and nothing else, so
// the dates always follow the newest file. It needs the same permission as setting a day for that person.
func (s *Service) ImportSchool(ctx context.Context, a records.Actor, subject, kindID, zone string, ics []byte, apply bool) (SchoolImport, error) {
	if subject == "" {
		return SchoolImport{}, fmt.Errorf("%w: a school calendar is for one person", ErrBad)
	}
	me, err := s.checkSubject(ctx, a, subject)
	if err != nil {
		return SchoolImport{}, err
	}
	if !s.profileOK(ctx, a.GroupID, kindID) {
		return SchoolImport{}, ErrNotFound
	}
	today := s.now().UTC().Format("2006-01-02")
	spans, skipped, err := SchoolSpans(ics, zone, today)
	if err != nil {
		return SchoolImport{}, err
	}
	if len(spans) > MaxSchoolRanges {
		return SchoolImport{}, fmt.Errorf("%w: that calendar marks off more than %d stretches of days; import a shorter span", ErrBad, MaxSchoolRanges)
	}
	out := SchoolImport{Spans: spans, Skipped: skipped}
	if out.Spans == nil {
		out.Spans = []Span{}
	}
	var before int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM day_profile_overrides WHERE group_id = ? AND subject_id = ? AND source = ?`, a.GroupID, subject, SchoolSource).Scan(&before)
	out.Replaced = before
	if !apply {
		return out, nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return SchoolImport{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM day_profile_overrides WHERE group_id = ? AND subject_id = ? AND source = ?`, a.GroupID, subject, SchoolSource); err != nil {
		return SchoolImport{}, err
	}
	now := s.now().UTC().Format(time.RFC3339Nano)
	for _, sp := range spans {
		if _, err := tx.ExecContext(ctx, `INSERT INTO day_profile_overrides (id, group_id, subject_id, profile_id, from_day, to_day, created_by, created_at, source) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			ids.New("do", s.now()), a.GroupID, subject, kindID, sp.From, sp.To, me, now, SchoolSource); err != nil {
			return SchoolImport{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return SchoolImport{}, err
	}
	out.Saved = true
	return out, nil
}

// Shown is one day, for one person, that a viewer may see on the calendar.
type Shown struct {
	Date, Person, Subject, Kind string
}

// ShownKinds lists, for the calendar layer, the days in [from, to) that have a kind set by a dated override for
// the people the viewer may read: themselves, or everyone with the assign grant. Plain weekly rules are left
// out, so ordinary school days do not fill the calendar; holidays, sick days and swaps do. Nothing is shown
// to a person who could not read the day on the Day profiles screen.
func (s *Service) ShownKinds(ctx context.Context, a records.Actor, from, to time.Time) ([]Shown, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "view") {
		return nil, nil
	}
	days := int(to.Sub(from).Hours() / 24)
	if days < 1 {
		return nil, nil
	}
	if days > maxDays {
		days = maxDays
	}
	people := map[string]string{}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, display_name FROM memberships WHERE group_id = ? AND removed_at IS NULL ORDER BY id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	var order []string
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return nil, err
		}
		people[id] = name
		order = append(order, id)
	}
	rows.Close()
	kinds, err := s.Profiles(ctx, a)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, k := range kinds {
		names[k.ID] = k.Name
	}
	var out []Shown
	for _, subject := range order {
		if !s.canRead(ctx, a, me, subject) {
			continue
		}
		res, err := s.Days(ctx, a, subject, from.UTC().Format(day), days)
		if err != nil {
			return nil, err
		}
		for _, r := range res {
			if r.ProfileID == "" || r.Source != "override" || names[r.ProfileID] == "" {
				continue
			}
			out = append(out, Shown{Date: r.Date, Person: people[subject], Subject: subject, Kind: names[r.ProfileID]})
		}
	}
	return out, nil
}
