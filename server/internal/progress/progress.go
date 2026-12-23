// Package progress is the Progress Tracker (spec 06AL): follow a number over time without forcing
// every goal into one scoring system. A count adds up toward a target (minutes read); a level is
// compared with a target (a score). Streaks are gentle: a day without an entry never shows a
// penalty or a "broken" message, it just starts a new run. A private tracker is only its owner's.
package progress

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area; Tool is the id in the Tools catalog.
const (
	Area = "progress"
	Tool = "progress"
)

// Kinds and directions.
const (
	KindCount = "count"
	KindLevel = "level"
	Up        = "up"
	Down      = "down"
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that tracker is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	ErrOff        = errors.New("The progress tracker is switched off for this group.")
)

// Tracker is a tracker as its reader sees it.
type Tracker struct {
	ID        string   `json:"id"`
	OwnerID   string   `json:"ownerId"`
	Name      string   `json:"name"`
	Unit      string   `json:"unit"`
	Kind      string   `json:"kind"`
	Target    *float64 `json:"target,omitempty"`
	Direction string   `json:"direction"`
	Deadline  string   `json:"deadline,omitempty"`
	Audience  string   `json:"audience"`
	CanAdd    bool     `json:"canAdd"`
	CanEdit   bool     `json:"canEdit"`
	// Summary: the current value (the sum of a count, the latest of a level), how far to the
	// target as a fraction from 0 to 1 when there is a target, the run of days with an entry
	// ending today or yesterday, and the entries newest last for a chart.
	Current  float64  `json:"current"`
	Fraction *float64 `json:"fraction,omitempty"`
	Reached  bool     `json:"reached"`
	Streak   int      `json:"streak"`
	Entries  []Entry  `json:"entries"`
}

// Entry is one dated value.
type Entry struct {
	ID    string  `json:"id"`
	Day   string  `json:"day"`
	Value float64 `json:"value"`
	Note  string  `json:"note,omitempty"`
	By    string  `json:"by"`
}

// Input makes or changes a tracker.
type Input struct {
	Name      string
	Unit      string
	Kind      string
	Target    *float64
	Direction string
	Deadline  string
	Shared    bool
}

// Service runs the tracker.
type Service struct {
	DB      *sql.DB
	Allow   records.Authorize
	Enabled func(ctx context.Context, groupID, toolID string) (bool, error)
	Clock   func() time.Time
	// Away says whether a member is away on a date. Nil means nobody is: streaks run as before.
	Away func(ctx context.Context, group, member string, at time.Time) bool
	// Zone is a person's home time zone, used to work out their today; nil means UTC.
	Zone func(ctx context.Context, group, member string) string
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func (s *Service) may(ctx context.Context, a records.Actor, action string) (bool, error) {
	return s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
}

func (s *Service) gate(ctx context.Context, a records.Actor) (string, error) {
	if s.Enabled != nil {
		on, err := s.Enabled(ctx, a.GroupID, Tool)
		if err != nil {
			return "", err
		}
		if !on {
			return "", ErrOff
		}
	}
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func validDay(d string) bool {
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}

func (in *Input) check() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Unit = strings.TrimSpace(in.Unit)
	if in.Name == "" || len(in.Name) > 80 || len(in.Unit) > 20 {
		return fmt.Errorf("%w: a name of up to 80 characters and a unit of up to 20", ErrBad)
	}
	if in.Kind != KindCount && in.Kind != KindLevel {
		return fmt.Errorf("%w: choose count or level", ErrBad)
	}
	if in.Direction == "" {
		in.Direction = Up
	}
	if in.Direction != Up && in.Direction != Down {
		return fmt.Errorf("%w: direction is up or down", ErrBad)
	}
	if in.Kind == KindCount && in.Direction == Down {
		return fmt.Errorf("%w: a count only grows; use a level to come down to a target", ErrBad)
	}
	if in.Target != nil && (math.IsNaN(*in.Target) || math.IsInf(*in.Target, 0) || *in.Target < 0 || *in.Target > 1e9) {
		return fmt.Errorf("%w: the target is a number from 0 up", ErrBad)
	}
	if in.Kind == KindCount && in.Target != nil && *in.Target == 0 {
		return fmt.Errorf("%w: a count target is above zero", ErrBad)
	}
	if in.Deadline != "" && !validDay(in.Deadline) {
		return fmt.Errorf("%w: the deadline is a date", ErrBad)
	}
	return nil
}

// Create makes a tracker. A private one needs create_personal; a group one create_shared.
func (s *Service) Create(ctx context.Context, a records.Actor, in Input) (Tracker, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return Tracker{}, err
	}
	need := "create_personal"
	aud := "private"
	if in.Shared {
		need, aud = "create_shared", "group"
	}
	if ok, err := s.may(ctx, a, need); err != nil {
		return Tracker{}, err
	} else if !ok {
		return Tracker{}, ErrNotAllowed
	}
	if err := in.check(); err != nil {
		return Tracker{}, err
	}
	id := ids.New("pt", s.now())
	var target any
	if in.Target != nil {
		target = *in.Target
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO progress_trackers (id, group_id, owner_id, name, unit, kind, target, direction, deadline, audience, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, me, in.Name, in.Unit, in.Kind, target, in.Direction, in.Deadline, aud, s.now().UTC().Format(time.RFC3339)); err != nil {
		return Tracker{}, err
	}
	return s.Get(ctx, a, id)
}

func (s *Service) load(ctx context.Context, a records.Actor, me, id string) (Tracker, error) {
	var t Tracker
	var target sql.NullFloat64
	err := s.DB.QueryRowContext(ctx, `SELECT id, owner_id, name, unit, kind, target, direction, deadline, audience FROM progress_trackers WHERE id = ? AND group_id = ? AND archived_at IS NULL`, id, a.GroupID).
		Scan(&t.ID, &t.OwnerID, &t.Name, &t.Unit, &t.Kind, &target, &t.Direction, &t.Deadline, &t.Audience)
	if errors.Is(err, sql.ErrNoRows) {
		return Tracker{}, ErrNotFound
	}
	if err != nil {
		return Tracker{}, err
	}
	if t.Audience == "private" && t.OwnerID != me {
		return Tracker{}, ErrNotFound // a private tracker does not exist for anyone else
	}
	if target.Valid {
		v := target.Float64
		t.Target = &v
	}
	return t, nil
}

// fill adds the summary and the permissions.
func (s *Service) fill(ctx context.Context, a records.Actor, me string, t *Tracker) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, day, value, note, by_member FROM progress_entries WHERE tracker_id = ? ORDER BY day, at`, t.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	t.Entries = []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.Day, &e.Value, &e.Note, &e.By); err != nil {
			return err
		}
		t.Entries = append(t.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	t.Current, t.Fraction, t.Reached = summarize(*t)
	today := s.today(ctx, a.GroupID, me)
	t.Streak = streak(t.Entries, today, func(day string) bool {
		d, err := time.Parse("2006-01-02", day)
		return err == nil && s.Away != nil && s.Away(ctx, a.GroupID, t.OwnerID, d)
	})
	view, err := s.may(ctx, a, "view")
	if err != nil {
		return err
	}
	if !view {
		return ErrNotFound
	}
	if t.Audience == "private" {
		t.CanAdd, t.CanEdit = true, true
		return nil
	}
	cs, err := s.may(ctx, a, "create_shared")
	if err != nil {
		return err
	}
	t.CanAdd, t.CanEdit = cs || t.OwnerID == me, cs || t.OwnerID == me
	return nil
}

// summarize works out the current value and the progress to the target.
func summarize(t Tracker) (float64, *float64, bool) {
	var cur float64
	switch t.Kind {
	case KindCount:
		for _, e := range t.Entries {
			cur += e.Value
		}
	default:
		if n := len(t.Entries); n > 0 {
			cur = t.Entries[n-1].Value
		}
	}
	if t.Target == nil {
		return cur, nil, false
	}
	target := *t.Target
	var f float64
	reached := false
	switch {
	case t.Kind == KindCount:
		f = cur / target
		reached = cur >= target
	case t.Direction == Up:
		if target > 0 {
			f = cur / target
		}
		reached = cur >= target
	default: // a level that should come down: measured from the first entry
		if len(t.Entries) == 0 {
			break
		}
		start := t.Entries[0].Value
		if start > target {
			f = (start - cur) / (start - target)
		} else if cur <= target {
			f = 1
		}
		reached = cur <= target
	}
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return cur, &f, reached
}

// streak counts the run of consecutive days with an entry that ends today or yesterday. A day
// with no entry yet does not end the run until the day after, and nothing here ever reports a
// loss: when the run has ended the number is simply 0. A day the owner was away (away says so) neither
// counts nor breaks the run, so a trip does not cost anyone their streak.
func streak(entries []Entry, today string, away func(day string) bool) int {
	days := map[string]bool{}
	for _, e := range entries {
		days[e.Day] = true
	}
	t, err := time.Parse("2006-01-02", today)
	if err != nil {
		return 0
	}
	excused := func(d time.Time) bool { return away != nil && away(d.Format("2006-01-02")) }
	d := t
	if !days[d.Format("2006-01-02")] && !excused(d) {
		d = d.AddDate(0, 0, -1)
	}
	n := 0
	for i := 0; i < 3660; i++ {
		switch {
		case days[d.Format("2006-01-02")]:
			n++
		case excused(d):
		default:
			return n
		}
		d = d.AddDate(0, 0, -1)
	}
	return n
}

// Get returns one tracker the actor can see.
func (s *Service) Get(ctx context.Context, a records.Actor, id string) (Tracker, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return Tracker{}, err
	}
	t, err := s.load(ctx, a, me, id)
	if err != nil {
		return Tracker{}, err
	}
	if err := s.fill(ctx, a, me, &t); err != nil {
		return Tracker{}, err
	}
	return t, nil
}

// List returns the trackers the actor can see: their own private ones and the group's.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Tracker, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return nil, err
	}
	if ok, err := s.may(ctx, a, "view"); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotAllowed
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM progress_trackers WHERE group_id = ? AND archived_at IS NULL AND (audience = 'group' OR owner_id = ?) ORDER BY created_at`, a.GroupID, me)
	if err != nil {
		return nil, err
	}
	var idsList []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idsList = append(idsList, id)
	}
	rows.Close()
	out := []Tracker{}
	for _, id := range idsList {
		t, err := s.load(ctx, a, me, id)
		if err != nil {
			continue
		}
		if err := s.fill(ctx, a, me, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Audience > out[j].Audience })
	return out, nil
}

// canAdd says whether the actor may add entries to a tracker they can already see.
func (s *Service) editable(ctx context.Context, a records.Actor, id string) (string, Tracker, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return "", Tracker{}, err
	}
	t, err := s.load(ctx, a, me, id)
	if err != nil {
		return "", Tracker{}, err
	}
	if err := s.fill(ctx, a, me, &t); err != nil {
		return "", Tracker{}, err
	}
	if !t.CanAdd {
		return "", Tracker{}, ErrNotAllowed
	}
	return me, t, nil
}

// Update changes a tracker's words and target. Needs the right to edit it.
func (s *Service) Update(ctx context.Context, a records.Actor, id string, in Input) (Tracker, error) {
	_, t, err := s.editable(ctx, a, id)
	if err != nil {
		return Tracker{}, err
	}
	in.Shared = t.Audience == "group"
	if err := in.check(); err != nil {
		return Tracker{}, err
	}
	var target any
	if in.Target != nil {
		target = *in.Target
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE progress_trackers SET name = ?, unit = ?, kind = ?, target = ?, direction = ?, deadline = ? WHERE id = ?`, in.Name, in.Unit, in.Kind, target, in.Direction, in.Deadline, id); err != nil {
		return Tracker{}, err
	}
	return s.Get(ctx, a, id)
}

// Archive stops showing a tracker without losing its entries.
func (s *Service) Archive(ctx context.Context, a records.Actor, id string) error {
	if _, _, err := s.editable(ctx, a, id); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE progress_trackers SET archived_at = ? WHERE id = ?`, s.now().UTC().Format(time.RFC3339), id)
	return err
}

// AddEntry records a value for a day (today when empty). A day never in the future.
func (s *Service) AddEntry(ctx context.Context, a records.Actor, id, day string, value float64, note string) (Tracker, error) {
	me, t, err := s.editable(ctx, a, id)
	if err != nil {
		return Tracker{}, err
	}
	today := s.today(ctx, a.GroupID, me)
	if day == "" {
		day = today
	}
	note = strings.TrimSpace(note)
	if !validDay(day) || day > today || math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > 1e9 || len(note) > 200 {
		return Tracker{}, fmt.Errorf("%w: a day that is not in the future, a number, and a note of up to 200 characters", ErrBad)
	}
	if t.Kind == KindCount && value < 0 {
		return Tracker{}, fmt.Errorf("%w: a count adds; take one away by removing the entry", ErrBad)
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO progress_entries (id, tracker_id, day, value, note, by_member, at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ids.New("pe", s.now()), id, day, value, note, me, s.now().UTC().Format(time.RFC3339)); err != nil {
		return Tracker{}, err
	}
	return s.Get(ctx, a, id)
}

// RemoveEntry deletes an entry from a tracker the actor can edit.
func (s *Service) RemoveEntry(ctx context.Context, a records.Actor, id, entryID string) (Tracker, error) {
	if _, _, err := s.editable(ctx, a, id); err != nil {
		return Tracker{}, err
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM progress_entries WHERE id = ? AND tracker_id = ?`, entryID, id)
	if err != nil {
		return Tracker{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Tracker{}, ErrNotFound
	}
	return s.Get(ctx, a, id)
}

// today is the person's own date in their home time zone, UTC when unknown.
func (s *Service) today(ctx context.Context, group, member string) string {
	loc := time.UTC
	if s.Zone != nil {
		if z := s.Zone(ctx, group, member); z != "" {
			if l, err := time.LoadLocation(z); err == nil {
				loc = l
			}
		}
	}
	return s.now().In(loc).Format("2006-01-02")
}
