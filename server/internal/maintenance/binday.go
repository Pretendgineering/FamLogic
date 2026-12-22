package maintenance

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

const typeBinDay = "binday"

// EventMaker puts a repeating all-day entry on a calendar and takes it off
// again, as the person asking, so maintenance never imports the calendar. The
// calendar owns the entry afterwards: a holiday week is skipped there, with the
// calendar's own exception, and the reminder is the calendar's reminder.
type EventMaker interface {
	MakeEvent(ctx context.Context, a Actor, calendarID, title, notes, start, zone, rule string, reminders []int, changeID string) (eventID string, err error)
	RemoveEvent(ctx context.Context, a Actor, eventID string) error
}

// BinDay is a repeating collection day for a home: trash, recycling, garden
// waste. It keeps which calendar entry it made so retiring it takes that entry off.
type BinDay struct {
	ID         string
	Revision   int
	Asset      string
	Name       string
	Start      string // the next collection day (a date); its weekday is the collection day
	EveryWeeks int    // 1 to 8
	Calendar   string
	Event      string
	Reminder   int // minutes before the day begins; 0 means none
}

// BinDayInput adds a collection day.
type BinDayInput struct {
	Asset, Name, Start string
	EveryWeeks         int
	Calendar, Zone     string
	ReminderMinutes    int
	ChangeID           string
}

func binDayOf(r recordLike) BinDay {
	return BinDay{ID: r.id, Revision: r.rev, Asset: str(r.p, "asset"), Name: str(r.p, "name"), Start: str(r.p, "start"), EveryWeeks: int(num(r.p, "everyWeeks")),
		Calendar: str(r.p, "calendar"), Event: str(r.p, "event"), Reminder: int(num(r.p, "reminder"))}
}

type recordLike struct {
	id  string
	rev int
	p   map[string]any
}

var weekdays = map[time.Weekday]string{time.Monday: "MO", time.Tuesday: "TU", time.Wednesday: "WE", time.Thursday: "TH", time.Friday: "FR", time.Saturday: "SA", time.Sunday: "SU"}

// binRule is the calendar rule for a collection day: every N weeks on the
// weekday of the start date, so a fortnightly day stays on the right fortnight.
func binRule(start time.Time, every int) string {
	r := "FREQ=WEEKLY;BYDAY=" + weekdays[start.Weekday()]
	if every > 1 {
		r = fmt.Sprintf("FREQ=WEEKLY;INTERVAL=%d;BYDAY=%s", every, weekdays[start.Weekday()])
	}
	return r
}

// AddBinDay puts a repeating collection day on a calendar and keeps the link.
// The person needs both maintenance rights and the calendar's. If the record
// cannot be kept the calendar entry is taken off again.
func (s *Service) AddBinDay(ctx context.Context, a Actor, in BinDayInput) (BinDay, error) {
	if s.Events == nil {
		return BinDay{}, fmt.Errorf("%w: the calendar is not available here", ErrBad)
	}
	ast, err := s.asset(ctx, a, in.Asset)
	if err != nil {
		return BinDay{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.EveryWeeks == 0 {
		in.EveryWeeks = 1
	}
	start, ok := day(in.Start)
	switch {
	case ast.Kind != "home":
		return BinDay{}, fmt.Errorf("%w: collection days belong to a home", ErrBad)
	case in.Name == "" || !validText(in.Name, 60):
		return BinDay{}, fmt.Errorf("%w: name the collection, such as Trash or Recycling", ErrBad)
	case !ok || in.EveryWeeks < 1 || in.EveryWeeks > 8:
		return BinDay{}, fmt.Errorf("%w: give the next collection date, and every 1 to 8 weeks", ErrBad)
	case in.Calendar == "" || in.ChangeID == "":
		return BinDay{}, fmt.Errorf("%w: choose a calendar", ErrBad)
	case in.ReminderMinutes < 0 || in.ReminderMinutes > 10080:
		return BinDay{}, fmt.Errorf("%w: a reminder is up to a week before", ErrBad)
	}
	if _, err := jobs.LoadZone(in.Zone); err != nil || in.Zone == "" {
		return BinDay{}, fmt.Errorf("%w: choose a time zone by name, such as Europe/London", ErrBad)
	}
	// Check the right to keep the record before touching the calendar, so a refused request makes no entry.
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, "create_shared"); err != nil || !ok {
		if err != nil {
			return BinDay{}, err
		}
		return BinDay{}, records.ErrNotAllowed
	}
	rule := binRule(start, in.EveryWeeks)
	var rem []int
	if in.ReminderMinutes > 0 {
		rem = []int{in.ReminderMinutes}
	}
	ev, err := s.Events.MakeEvent(ctx, a, in.Calendar, in.Name+" collection", ast.Name, in.Start, in.Zone, rule, rem, "bin:"+in.ChangeID)
	if err != nil {
		return BinDay{}, err
	}
	r, err := s.create(ctx, a, Family, map[string]any{"type": typeBinDay, "asset": in.Asset, "name": in.Name, "start": in.Start, "everyWeeks": in.EveryWeeks,
		"calendar": in.Calendar, "event": ev, "reminder": in.ReminderMinutes, "retired": false}, in.ChangeID)
	if err != nil {
		_ = s.Events.RemoveEvent(ctx, a, ev)
		return BinDay{}, err
	}
	return binDayOf(recordLike{r.ID, r.Revision, r.Payload}), nil
}

// BinDays lists a home's collection days that are still running.
func (s *Service) BinDays(ctx context.Context, a Actor, asset string) ([]BinDay, error) {
	if _, err := s.asset(ctx, a, asset); err != nil {
		return nil, err
	}
	rs, err := s.rows(ctx, a, typeBinDay)
	if err != nil {
		return nil, err
	}
	out := []BinDay{}
	for _, r := range rs {
		if r.Payload["retired"] == true {
			continue
		}
		if b := binDayOf(recordLike{r.ID, r.Revision, r.Payload}); b.Asset == asset {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// RetireBinDay stops a collection day: its calendar entry is taken off, and the
// record stays, marked retired, so nothing referring to it breaks. Entries that
// already passed stay in the calendar's history as the calendar keeps them.
func (s *Service) RetireBinDay(ctx context.Context, a Actor, asset, id string, base int, changeID string) error {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || str(r.Payload, "type") != typeBinDay || str(r.Payload, "asset") != asset || r.Payload["retired"] == true {
		return ErrNotFound
	}
	if _, err := s.Records.Update(ctx, a, id, base, map[string]any{"retired": true}, changeID); err != nil {
		return err
	}
	if ev := str(r.Payload, "event"); ev != "" && s.Events != nil {
		_ = s.Events.RemoveEvent(ctx, a, ev) // already gone is fine
	}
	return nil
}
