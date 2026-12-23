package routines

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
)

// MaxScheduleSpan bounds one schedule read (the calendar asks for a day).
const MaxScheduleSpan = 62 * 24 * time.Hour

// Slot is one time a routine is due to start, for the calendar's Routines
// overlay (06P). It only reads the schedule: nothing is started, and a routine
// without a schedule has no slots.
type Slot struct {
	RoutineID string
	Title     string
	Emoji     string
	Members   []string
	Zone      string
	Key       string // the wall-clock start, as the routine's own occurrence key
	Start     time.Time
	End       time.Time // Start plus the routine's time limit; equal to Start when it has none
}

// Schedule lists when the group's routines are due to start between from and
// to, for people who may view routines, soonest first.
func (s *Service) Schedule(ctx context.Context, a Actor, from, to time.Time) ([]Slot, error) {
	if !to.After(from) || to.Sub(from) > MaxScheduleSpan {
		return nil, ErrBad
	}
	list, err := s.List(ctx, a, false)
	if err != nil {
		return nil, err
	}
	out := []Slot{}
	for _, r := range list {
		if strings.TrimSpace(r.Start) == "" {
			continue
		}
		loc, err := jobs.LoadZone(r.Zone)
		if err != nil {
			continue
		}
		start, err := jobs.ParseLocal(r.Start)
		if err != nil {
			continue
		}
		sc := jobs.Schedule{Start: start, Zone: loc}
		if strings.TrimSpace(r.Rule) != "" {
			if sc.Rule, err = jobs.ParseRule(r.Rule); err != nil {
				continue
			}
		}
		occ, err := sc.Occurrences(from.Add(-time.Second), to, 400)
		if err != nil {
			continue
		}
		for _, o := range occ {
			if !o.Start.Before(to) {
				continue
			}
			end := o.Start
			if r.EndsAfterMin > 0 {
				end = o.Start.Add(time.Duration(r.EndsAfterMin) * time.Minute)
			}
			out = append(out, Slot{RoutineID: r.ID, Title: r.Title, Emoji: r.Emoji, Members: r.Members, Zone: r.Zone, Key: o.Key, Start: o.Start, End: end})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
	return out, nil
}

// Slots adapts Schedule for the calendar's conflict hints.
func (s *Service) Slots(ctx context.Context, a Actor, from, to time.Time) ([]calendar.RoutineSlot, error) {
	list, err := s.Schedule(ctx, a, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]calendar.RoutineSlot, 0, len(list))
	for _, x := range list {
		out = append(out, calendar.RoutineSlot{RoutineID: x.RoutineID, Title: x.Title, Members: x.Members, Start: x.Start})
	}
	return out, nil
}
