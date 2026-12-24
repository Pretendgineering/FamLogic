package routines

import (
	"context"
	"testing"
	"time"
)

func (f *fx) openRuns(t *testing.T, who Actor) []Run {
	t.Helper()
	runs, err := f.c.Runs(t.Context(), who, false, true)
	if err != nil {
		t.Fatal(err)
	}
	return runs
}

func TestARoutineStartsWhenItsPersonArrivesAndNotForAnyoneElseOrTwice(t *testing.T) {
	f, ctx := newFx(t)
	r := f.bedtime(t, func(r *Routine) {
		r.Start, r.Zone, r.Rule, r.EndsAfterMin = "", "", "", 0
		r.StartsOnArriving = "pl_school"
	})
	if r.StartsOnArriving != "pl_school" {
		t.Fatalf("the place is kept: %+v", r)
	}
	if err := f.c.Arrived(ctx, f.group, f.caseyMem, "pl_elsewhere"); err != nil {
		t.Fatal(err)
	}
	if err := f.c.Arrived(ctx, f.group, f.robinMem, "pl_school"); err != nil {
		t.Fatal(err)
	}
	if got := f.openRuns(t, f.casey); len(got) != 0 {
		t.Fatalf("another place, or someone it is not for, starts nothing: %+v", got)
	}
	if err := f.c.Arrived(ctx, f.group, f.caseyMem, "pl_school"); err != nil {
		t.Fatal(err)
	}
	got := f.openRuns(t, f.casey)
	if len(got) != 1 || got[0].Source != SourceOnce || len(got[0].Steps) != 3 {
		t.Fatalf("their arrival starts one run of its own: %+v", got)
	}
	// Standing at the edge: a run is already going, and then a finished one still holds off for half an hour.
	*f.now = f.now.Add(5 * time.Minute)
	if err := f.c.Arrived(ctx, f.group, f.caseyMem, "pl_school"); err != nil {
		t.Fatal(err)
	}
	if again := f.openRuns(t, f.casey); len(again) != 1 {
		t.Fatalf("not started while one is going: %+v", again)
	}
	if _, err := f.c.End(ctx, f.casey, got[0].ID); err != nil {
		t.Fatal(err)
	}
	f.c.Arrived(ctx, f.group, f.caseyMem, "pl_school")
	if again := f.openRuns(t, f.casey); len(again) != 0 {
		t.Fatalf("not again within half an hour: %+v", again)
	}
	*f.now = f.now.Add(40 * time.Minute)
	f.c.Arrived(ctx, f.group, f.caseyMem, "pl_school")
	if again := f.openRuns(t, f.casey); len(again) != 1 {
		t.Fatalf("again after that: %+v", again)
	}
}

func TestArrivingStartsNothingWhileAwayUnlessEssentialAndFollowsTheKindOfDay(t *testing.T) {
	f, ctx := newFx(t)
	f.bedtime(t, func(r *Routine) {
		r.Start, r.Zone, r.Rule, r.EndsAfterMin = "", "", "", 0
		r.StartsOnArriving = "pl_school"
	})
	f.c.Away = func(context.Context, string, string, time.Time) bool { return true }
	f.c.Arrived(ctx, f.group, f.caseyMem, "pl_school")
	if got := f.openRuns(t, f.casey); len(got) != 0 {
		t.Fatalf("away: nothing starts: %+v", got)
	}
	f.c.Away = nil
	for _, id := range []string{"dp_school", "dp_holiday"} {
		if _, err := f.db.Exec(`INSERT INTO day_profiles (id, group_id, name, name_key, color, created_by, created_at) VALUES (?, ?, ?, ?, 'blue', ?, '2026-12-20T00:00:00Z')`, id, f.group, id, id, f.julesMem); err != nil {
			t.Fatal(err)
		}
	}
	f.bedtime(t, func(r *Routine) {
		r.Title = "School drop-off"
		r.Start, r.Zone, r.Rule, r.EndsAfterMin = "", "", "", 0
		r.StartsOnArriving = "pl_school"
		r.OnlyKinds = []string{"dp_school"}
	})
	f.c.Kind = func(context.Context, string, string, string) (string, string, error) { return "dp_holiday", f.julesMem, nil }
	f.c.Arrived(ctx, f.group, f.caseyMem, "pl_school")
	got := f.openRuns(t, f.casey)
	if len(got) != 1 || got[0].Title != "Bedtime" {
		t.Fatalf("only the routine with no kind of day starts on a holiday: %+v", got)
	}
}

func TestASaveThatSaysNothingKeepsTheArrivalPlace(t *testing.T) {
	f, ctx := newFx(t)
	r := f.bedtime(t, func(r *Routine) { r.StartsOnArriving = "pl_school" })
	in := r
	in.KeepArriving = true
	in.StartsOnArriving = ""
	if kept, err := f.c.Save(ctx, f.robin, in); err != nil || kept.StartsOnArriving != "pl_school" {
		t.Fatalf("not said, kept: %+v %v", kept, err)
	}
	in.KeepArriving = false
	if cleared, err := f.c.Save(ctx, f.robin, in); err != nil || cleared.StartsOnArriving != "" {
		t.Fatalf("said empty, cleared: %+v %v", cleared, err)
	}
}
