// Package wakeclock is the Wake Up Clock (spec 06AN): "can I get up yet?" for a
// child. An adult sets the times; the server says which of three states it is
// (stay in bed, nearly time, get up). Every state carries a symbol as well as a
// colour, and the home time zone is used unless travel mode is on.
package wakeclock

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area; Tool the Tools catalog id.
const (
	Area = "wakeclock"
	Tool = "wake"
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that wake schedule is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	ErrOff        = errors.New("The Wake Up Clock is switched off for this group.")
)

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Day is one weekday's times, in minutes after midnight.
type Day struct {
	Nearly  int `json:"nearly"`
	Wake    int `json:"wake"`
	Bedtime int `json:"bedtime"`
}

// Schedule is one child's wake clock.
type Schedule struct {
	ID         string         `json:"id"`
	SubjectID  string         `json:"subjectId"`
	Label      string         `json:"label"`
	Icon       string         `json:"icon"`
	Color      string         `json:"color"`
	HomeZone   string         `json:"homeZone"`
	TravelZone string         `json:"travelZone,omitempty"`
	Days       map[int]Day    `json:"days"`
	Exceptions map[string]Day `json:"exceptions,omitempty"`
	// KindDays are times for a kind of day, by profile id. Only people who can edit see them.
	KindDays map[string]Day `json:"kindDays,omitempty"`
	// Resolved are the times that apply on the next days because of a kind of day, by local date. It names no
	// kind, so any device that can read the clock can run it offline without learning what someone's day is.
	Resolved map[string]Day `json:"resolved,omitempty"`
	CanEdit  bool           `json:"canEdit"`
}

// Input saves a schedule.
type Input struct {
	ID         string
	SubjectID  string
	Label      string
	Icon       string
	Color      string
	HomeZone   string
	TravelZone string
	Days       map[int]Day
	// KindDays replaces the times for kinds of day; nil leaves them as they are, empty clears them.
	KindDays map[string]Day
}

// State is what the clock says at an instant.
type State struct {
	ScheduleID string `json:"scheduleId"`
	Label      string `json:"label"`
	Icon       string `json:"icon"`
	Color      string `json:"color"`
	// State is stay (stay in bed), nearly or up (time to get up).
	State string `json:"state"`
	// Symbol is a shape or word that does not rely on colour: a moon, a sun
	// rising, or a sun.
	Symbol string `json:"symbol"`
	// Words say it plainly for a screen reader or a small child's helper.
	Words    string `json:"words"`
	Zone     string `json:"zone"`
	Minute   int    `json:"minute"`
	ChangeAt string `json:"changeAt"`
}

func check(d Day) error {
	if d.Nearly < 0 || d.Nearly >= d.Wake || d.Wake >= d.Bedtime || d.Bedtime > 1439 {
		return fmt.Errorf("%w: each day needs nearly time, then wake time, then bedtime, within one day", ErrBad)
	}
	return nil
}

// Compute is the state of a schedule at an instant. It is pure, so clients
// that hold the last schedule can run the same rule offline.
func Compute(s Schedule, at time.Time) (State, error) {
	zone := s.HomeZone
	if s.TravelZone != "" {
		zone = s.TravelZone
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return State{}, ErrBad
	}
	local := at.In(loc)
	day := (int(local.Weekday()) + 6) % 7
	d, ok := s.Days[day]
	date := local.Format("2006-01-02")
	if x, has := s.Resolved[date]; has {
		d, ok = x, true
	}
	if x, has := s.Exceptions[date]; has {
		d, ok = x, true
	}
	if !ok {
		return State{}, ErrNotFound
	}
	min := local.Hour()*60 + local.Minute()
	st := State{ScheduleID: s.ID, Label: s.Label, Icon: s.Icon, Zone: zone, Minute: min, Color: s.Color}
	var next int
	switch {
	case min < d.Nearly:
		st.State, st.Symbol, st.Words, next = "stay", "moon", "Stay in bed", d.Nearly
	case min < d.Wake:
		st.State, st.Symbol, st.Words, next = "nearly", "sunrise", "Nearly time", d.Wake
	case min < d.Bedtime:
		st.State, st.Symbol, st.Words, next = "up", "sun", "Time to get up", d.Bedtime
	default:
		st.State, st.Symbol, st.Words, next = "stay", "moon", "Stay in bed", 1440
	}
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	st.ChangeAt = midnight.Add(time.Duration(next) * time.Minute).UTC().Format(time.RFC3339)
	return st, nil
}

// Service runs the Wake Up Clock.
type Service struct {
	DB      *sql.DB
	Allow   records.Authorize
	Enabled func(ctx context.Context, groupID, toolID string) (bool, error)
	Clock   func() time.Time
	// Kinds says which kind of day each of the next days is for a person (profile ids by date). Nil means no
	// day profiles: nothing is looked up and the clock runs from its weekday times.
	Kinds func(ctx context.Context, groupID, subject, from string, days int) (map[string]string, error)
}

// lookahead is how many days of kinds are resolved into a schedule.
const lookahead = 14

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func (s *Service) may(ctx context.Context, a records.Actor, action string) bool {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
	return err == nil && ok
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

// Save makes or changes a child's schedule. Needs create_shared.
func (s *Service) Save(ctx context.Context, a records.Actor, in Input) (Schedule, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return Schedule{}, err
	}
	if !s.may(ctx, a, "create_shared") {
		return Schedule{}, ErrNotAllowed
	}
	in.Label = strings.TrimSpace(in.Label)
	if in.Label == "" || len(in.Label) > 40 || in.Icon == "" || len(in.Icon) > 16 || !colorRe.MatchString(in.Color) {
		return Schedule{}, fmt.Errorf("%w: a label, an icon and a colour such as #3366aa are needed", ErrBad)
	}
	for _, z := range []string{in.HomeZone, in.TravelZone} {
		if z == "" {
			continue
		}
		if _, err := time.LoadLocation(z); err != nil {
			return Schedule{}, fmt.Errorf("%w: unknown time zone", ErrBad)
		}
	}
	if in.HomeZone == "" || len(in.Days) == 0 {
		return Schedule{}, fmt.Errorf("%w: a home time zone and at least one day are needed", ErrBad)
	}
	for wd, d := range in.Days {
		if wd < 0 || wd > 6 {
			return Schedule{}, fmt.Errorf("%w: days are 0 for Monday to 6 for Sunday", ErrBad)
		}
		if err := check(d); err != nil {
			return Schedule{}, err
		}
	}
	for pid, d := range in.KindDays {
		if err := check(d); err != nil {
			return Schedule{}, err
		}
		var k int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM day_profiles WHERE id = ? AND group_id = ? AND retired_at IS NULL`, pid, a.GroupID).Scan(&k); err != nil || k != 1 {
			return Schedule{}, fmt.Errorf("%w: that kind of day does not exist", ErrBad)
		}
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, in.SubjectID, a.GroupID).Scan(&n); err != nil || n != 1 {
		return Schedule{}, ErrNotFound
	}
	me, _ := s.gate(ctx, a)
	now := s.now()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Schedule{}, err
	}
	defer tx.Rollback()
	if in.ID == "" {
		in.ID = ids.New("wk", now)
		if _, err := tx.ExecContext(ctx, `INSERT INTO wake_schedules (id, group_id, subject_id, label, icon, color, home_zone, travel_zone, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			in.ID, a.GroupID, in.SubjectID, in.Label, in.Icon, in.Color, in.HomeZone, in.TravelZone, me, now.UTC().Format(time.RFC3339)); err != nil {
			return Schedule{}, err
		}
	} else {
		res, err := tx.ExecContext(ctx, `UPDATE wake_schedules SET subject_id = ?, label = ?, icon = ?, color = ?, home_zone = ?, travel_zone = ? WHERE id = ? AND group_id = ? AND retired_at IS NULL`,
			in.SubjectID, in.Label, in.Icon, in.Color, in.HomeZone, in.TravelZone, in.ID, a.GroupID)
		if err != nil {
			return Schedule{}, err
		}
		if k, _ := res.RowsAffected(); k != 1 {
			return Schedule{}, ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM wake_days WHERE schedule_id = ?`, in.ID); err != nil {
			return Schedule{}, err
		}
	}
	for wd, d := range in.Days {
		if _, err := tx.ExecContext(ctx, `INSERT INTO wake_days (schedule_id, weekday, nearly, wake, bedtime) VALUES (?, ?, ?, ?, ?)`, in.ID, wd, d.Nearly, d.Wake, d.Bedtime); err != nil {
			return Schedule{}, err
		}
	}
	if in.KindDays != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM wake_kind_days WHERE schedule_id = ?`, in.ID); err != nil {
			return Schedule{}, err
		}
		for pid, d := range in.KindDays {
			if _, err := tx.ExecContext(ctx, `INSERT INTO wake_kind_days (schedule_id, profile_id, nearly, wake, bedtime) VALUES (?, ?, ?, ?, ?)`, in.ID, pid, d.Nearly, d.Wake, d.Bedtime); err != nil {
				return Schedule{}, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return Schedule{}, err
	}
	return s.Get(ctx, a, in.ID)
}

func (s *Service) load(ctx context.Context, groupID, id string) (Schedule, error) {
	var sc Schedule
	var retired sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id, subject_id, label, icon, color, home_zone, travel_zone, retired_at FROM wake_schedules WHERE id = ? AND group_id = ?`, id, groupID).
		Scan(&sc.ID, &sc.SubjectID, &sc.Label, &sc.Icon, &sc.Color, &sc.HomeZone, &sc.TravelZone, &retired)
	if errors.Is(err, sql.ErrNoRows) || retired.Valid {
		return Schedule{}, ErrNotFound
	}
	if err != nil {
		return Schedule{}, err
	}
	sc.Days, sc.Exceptions = map[int]Day{}, map[string]Day{}
	rows, err := s.DB.QueryContext(ctx, `SELECT weekday, nearly, wake, bedtime FROM wake_days WHERE schedule_id = ?`, id)
	if err != nil {
		return Schedule{}, err
	}
	for rows.Next() {
		var wd int
		var d Day
		if err := rows.Scan(&wd, &d.Nearly, &d.Wake, &d.Bedtime); err != nil {
			rows.Close()
			return Schedule{}, err
		}
		sc.Days[wd] = d
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT day, nearly, wake, bedtime FROM wake_exceptions WHERE schedule_id = ?`, id)
	if err != nil {
		return Schedule{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var day string
		var d Day
		if err := rows.Scan(&day, &d.Nearly, &d.Wake, &d.Bedtime); err != nil {
			return Schedule{}, err
		}
		sc.Exceptions[day] = d
	}
	if err := rows.Err(); err != nil {
		return Schedule{}, err
	}
	return sc, s.applyKinds(ctx, groupID, &sc)
}

// applyKinds reads the times for kinds of day and works out which of the next days they apply to. With none
// set (every group that has not used day profiles) it does no more than one small read.
func (s *Service) applyKinds(ctx context.Context, groupID string, sc *Schedule) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT k.profile_id, k.nearly, k.wake, k.bedtime FROM wake_kind_days k
		JOIN day_profiles p ON p.id = k.profile_id AND p.retired_at IS NULL WHERE k.schedule_id = ?`, sc.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var pid string
		var d Day
		if err := rows.Scan(&pid, &d.Nearly, &d.Wake, &d.Bedtime); err != nil {
			return err
		}
		if sc.KindDays == nil {
			sc.KindDays = map[string]Day{}
		}
		sc.KindDays[pid] = d
	}
	if err := rows.Err(); err != nil || len(sc.KindDays) == 0 || s.Kinds == nil {
		return err
	}
	zone := sc.HomeZone
	if sc.TravelZone != "" {
		zone = sc.TravelZone
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil
	}
	from := s.now().In(loc).Format("2006-01-02")
	kinds, err := s.Kinds(ctx, groupID, sc.SubjectID, from, lookahead)
	if err != nil {
		return err
	}
	for date, pid := range kinds {
		if d, ok := sc.KindDays[pid]; ok {
			if sc.Resolved == nil {
				sc.Resolved = map[string]Day{}
			}
			sc.Resolved[date] = d
		}
	}
	return nil
}

// Get returns one schedule. A child sees only their own; editors see all.
func (s *Service) Get(ctx context.Context, a records.Actor, id string) (Schedule, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return Schedule{}, err
	}
	if !s.may(ctx, a, "view") {
		return Schedule{}, ErrNotAllowed
	}
	sc, err := s.load(ctx, a.GroupID, id)
	if err != nil {
		return Schedule{}, err
	}
	sc.CanEdit = s.may(ctx, a, "create_shared")
	if sc.SubjectID != me && !sc.CanEdit {
		return Schedule{}, ErrNotFound
	}
	if !sc.CanEdit {
		sc.KindDays = nil
	}
	return sc, nil
}

// List shows the schedules I may see.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Schedule, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM wake_schedules WHERE group_id = ? AND retired_at IS NULL ORDER BY created_at, id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	var idl []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idl = append(idl, id)
	}
	rows.Close()
	out := []Schedule{}
	for _, id := range idl {
		sc, err := s.Get(ctx, a, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, nil
}

// Retire removes a schedule from use. Needs create_shared.
func (s *Service) Retire(ctx context.Context, a records.Actor, id string) error {
	if _, err := s.gate(ctx, a); err != nil {
		return err
	}
	if !s.may(ctx, a, "create_shared") {
		return ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE wake_schedules SET retired_at = ? WHERE id = ? AND group_id = ? AND retired_at IS NULL`, s.now().UTC().Format(time.RFC3339), id, a.GroupID)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k != 1 {
		return ErrNotFound
	}
	return nil
}

// Override sets a one-day exception for a local date (YYYY-MM-DD, today or
// later). Needs edit_shared.
func (s *Service) Override(ctx context.Context, a records.Actor, id, day string, d Day) (Schedule, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return Schedule{}, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return Schedule{}, ErrNotAllowed
	}
	if err := check(d); err != nil {
		return Schedule{}, err
	}
	sc, err := s.load(ctx, a.GroupID, id)
	if err != nil {
		return Schedule{}, err
	}
	if _, err := time.Parse("2006-01-02", day); err != nil {
		return Schedule{}, fmt.Errorf("%w: the day is written 2026-12-25", ErrBad)
	}
	zone := sc.HomeZone
	if sc.TravelZone != "" {
		zone = sc.TravelZone
	}
	loc, _ := time.LoadLocation(zone)
	if day < s.now().In(loc).Format("2006-01-02") {
		return Schedule{}, fmt.Errorf("%w: an exception is for today or a later day", ErrBad)
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO wake_exceptions (schedule_id, day, nearly, wake, bedtime) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (schedule_id, day) DO UPDATE SET nearly = excluded.nearly, wake = excluded.wake, bedtime = excluded.bedtime`, id, day, d.Nearly, d.Wake, d.Bedtime); err != nil {
		return Schedule{}, err
	}
	return s.Get(ctx, a, id)
}

// Now says what the clock shows. A child may ask for their own; asking for
// another's needs create_shared.
func (s *Service) Now(ctx context.Context, a records.Actor, id string) (State, error) {
	sc, err := s.Get(ctx, a, id)
	if err != nil {
		return State{}, err
	}
	return Compute(sc, s.now())
}

// ScreenSchedules lists the wake clocks a shared screen shows. A wake clock is
// made to be seen on a wall, so every schedule of the group is listed, but the
// person it belongs to, its exceptions and its edit rights are left out. It runs
// with no account, so the caller must already have checked that the screen may
// show the Wake Up Clock.
func (s *Service) ScreenSchedules(ctx context.Context, groupID string) ([]Schedule, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM wake_schedules WHERE group_id = ? AND retired_at IS NULL ORDER BY created_at, id`, groupID)
	if err != nil {
		return nil, err
	}
	var idl []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idl = append(idl, id)
	}
	rows.Close()
	out := []Schedule{}
	for _, id := range idl {
		sc, err := s.load(ctx, groupID, id)
		if err != nil {
			return nil, err
		}
		sc.SubjectID, sc.Exceptions, sc.KindDays, sc.CanEdit = "", map[string]Day{}, nil, false
		out = append(out, sc)
	}
	return out, nil
}

// ScreenNow is what one wake clock says now, for a shared screen.
func (s *Service) ScreenNow(ctx context.Context, groupID, id string) (State, error) {
	sc, err := s.load(ctx, groupID, id)
	if err != nil {
		return State{}, err
	}
	return Compute(sc, s.now())
}
