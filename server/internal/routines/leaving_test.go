package routines

import (
	"testing"
	"time"
)

func TestARoutineEndsWhenItsPersonLeavesThePlaceAndNotForAnyoneElse(t *testing.T) {
	f, ctx := newFx(t)
	r := f.bedtime(t, func(r *Routine) { r.EndsOnLeaving = "pl_school" })
	if r.EndsOnLeaving != "pl_school" {
		t.Fatalf("the place is kept: %+v", r)
	}
	f.tick(t, time.Date(2026, 12, 20, 19, 1, 0, 0, time.UTC))
	run := mustOne(t, f)

	if err := f.c.Departed(ctx, f.group, f.caseyMem, "pl_elsewhere"); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.c.GetRun(ctx, f.casey, run.ID); got.ClosedAt != "" {
		t.Fatalf("leaving some other place closes nothing: %+v", got)
	}
	if err := f.c.Departed(ctx, f.group, f.robinMem, "pl_school"); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.c.GetRun(ctx, f.casey, run.ID); got.ClosedAt != "" {
		t.Fatalf("someone else leaving the place closes nothing: %+v", got)
	}
	if err := f.c.Departed(ctx, f.group, f.caseyMem, "pl_school"); err != nil {
		t.Fatal(err)
	}
	got, _ := f.c.GetRun(ctx, f.casey, run.ID)
	if got.ClosedAt == "" || got.CloseReason != "left_place" {
		t.Fatalf("their own departure closes it, with that reason: %+v", got)
	}
	closedAt := got.ClosedAt
	f.tick(t, time.Date(2026, 12, 20, 19, 30, 0, 0, time.UTC))
	f.c.Departed(ctx, f.group, f.caseyMem, "pl_school")
	if again, _ := f.c.GetRun(ctx, f.casey, run.ID); again.ClosedAt != closedAt {
		t.Fatalf("an already closed run stays as it was closed: %+v", again)
	}
}

func TestASaveThatSaysNothingKeepsThePlaceAndEmptyClearsIt(t *testing.T) {
	f, ctx := newFx(t)
	r := f.bedtime(t, func(r *Routine) { r.EndsOnLeaving = "pl_school" })
	in := r
	in.KeepLeaving = true
	in.EndsOnLeaving = ""
	kept, err := f.c.Save(ctx, f.robin, in)
	if err != nil || kept.EndsOnLeaving != "pl_school" {
		t.Fatalf("not said, kept: %+v %v", kept, err)
	}
	in.KeepLeaving = false
	cleared, err := f.c.Save(ctx, f.robin, in)
	if err != nil || cleared.EndsOnLeaving != "" {
		t.Fatalf("said empty, cleared: %+v %v", cleared, err)
	}
}
