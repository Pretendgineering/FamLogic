package routines

import (
	"errors"
	"testing"
	"time"
)

func TestTheScheduleListsWhenRoutinesAreDueWithoutStartingAnything(t *testing.T) {
	f, ctx := newFx(t)
	f.bedtime(t, nil)
	f.bedtime(t, func(r *Routine) {
		r.Title = "Once"
		r.Rule = ""
		r.Start = "2026-12-23T07:30:00"
		r.EndsAfterMin = 0
		r.EndWhenDone = false
	})
	f.bedtime(t, func(r *Routine) { r.Title = "On demand"; r.Start = ""; r.Rule = ""; r.Zone = ""; r.EndsAfterMin = 0 })
	day := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	slots, err := f.c.Schedule(ctx, f.casey, day, day.Add(24*time.Hour))
	if err != nil || len(slots) != 2 {
		t.Fatalf("%+v %v", slots, err)
	}
	if slots[0].Title != "Once" || slots[0].End != slots[0].Start || slots[1].Title != "Bedtime" || slots[1].End.Sub(slots[1].Start) != 2*time.Hour || slots[1].Key != "2026-12-23T19:00:00" {
		t.Fatalf("%+v", slots)
	}
	if runs, _ := f.c.Runs(ctx, f.casey, false, true); len(runs) != 0 {
		t.Fatalf("reading the schedule started a run: %+v", runs)
	}
	if _, err := f.c.Schedule(ctx, f.casey, day, day); !errors.Is(err, ErrBad) {
		t.Fatalf("empty range: %v", err)
	}
	if _, err := f.c.Schedule(ctx, f.casey, day, day.Add(MaxScheduleSpan+time.Hour)); !errors.Is(err, ErrBad) {
		t.Fatalf("too long: %v", err)
	}
}
