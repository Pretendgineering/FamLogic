package chores

import (
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/rewards"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// A daily shared chore that pays stars; held for an adult when approval is on.
func (f *fx) paying(t *testing.T, title string, stars int, approval bool) string {
	t.Helper()
	f.c.Rewards = &rewards.Service{DB: f.db, Allow: f.c.Allow, Now: f.c.Now}
	task, err := f.t.Create(t.Context(), f.jules, tasks.CreateInput{Title: title, Recurrence: &tasks.Recurrence{Rule: "FREQ=DAILY"}, ChangeID: "c-" + title, Audience: &everyone})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Configure(t.Context(), f.jules, task.ID, Settings{Mode: ModeShared, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY", DueAfterMin: 14400, Stars: stars, RequiresApproval: approval}); err != nil {
		t.Fatal(err)
	}
	return task.ID
}

func (f *fx) stars(t *testing.T, a Actor, member string) int {
	t.Helper()
	_, b, err := f.c.Rewards.Balance(t.Context(), a, member)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestStarsPaidOnCompletionOnceAndReversedOnUndo(t *testing.T) {
	f, ctx := newFx(t)
	f.paying(t, "Dishes", 3, false)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.casey)[0]
	if _, err := f.c.Complete(ctx, f.casey, occ.ID, CompleteInput{ChangeID: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Complete(ctx, f.casey, occ.ID, CompleteInput{ChangeID: "b"}); err != nil { // second device
		t.Fatal(err)
	}
	if b := f.stars(t, f.casey, ""); b != 3 {
		t.Fatalf("balance %d, want 3", b)
	}
	if _, err := f.c.Undo(ctx, f.casey, occ.ID); err != nil {
		t.Fatal(err)
	}
	if b := f.stars(t, f.casey, ""); b != 0 {
		t.Fatalf("balance %d after undo, want 0", b)
	}
	// Doing it again after an undo pays again, once.
	if _, err := f.c.Complete(ctx, f.casey, occ.ID, CompleteInput{ChangeID: "c"}); err != nil {
		t.Fatal(err)
	}
	if b := f.stars(t, f.casey, ""); b != 3 {
		t.Fatalf("balance %d after redo, want 3", b)
	}
}

func TestApprovalHoldsStarsUntilAnAdultVerifies(t *testing.T) {
	f, ctx := newFx(t)
	f.paying(t, "Bins", 4, true)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.casey)[0]
	done, err := f.c.Complete(ctx, f.casey, occ.ID, CompleteInput{ChangeID: "a"})
	if err != nil || done.Completion.StarsState != "pending" {
		t.Fatalf("complete: %+v %v", done.Completion, err)
	}
	if f.stars(t, f.casey, "") != 0 {
		t.Fatal("stars paid before verification")
	}
	if _, err := f.c.Pending(ctx, f.casey); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child saw the queue: %v", err)
	}
	if _, err := f.c.ApproveCompletion(ctx, f.casey, occ.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child approved: %v", err)
	}
	if q, err := f.c.Pending(ctx, f.robin); err != nil || len(q) != 1 || q[0].Stars != 4 || !q[0].StarsPending {
		t.Fatalf("queue %+v %v", q, err)
	}
	for i := 0; i < 2; i++ {
		o, err := f.c.ApproveCompletion(ctx, f.robin, occ.ID)
		if err != nil || o.Completion.StarsState != "paid" {
			t.Fatalf("approve %d: %+v %v", i, o.Completion, err)
		}
	}
	if b := f.stars(t, f.casey, ""); b != 4 {
		t.Fatalf("balance %d, want 4 (paid once)", b)
	}
	if q, _ := f.c.Pending(ctx, f.robin); len(q) != 0 {
		t.Fatalf("queue not empty: %+v", q)
	}
}

func TestDeclinedCompletionPaysNothingAndAdultsCompleteVerified(t *testing.T) {
	f, ctx := newFx(t)
	f.paying(t, "Bins", 4, true)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.casey)[0]
	f.c.Complete(ctx, f.casey, occ.ID, CompleteInput{ChangeID: "a"})
	if _, err := f.c.DeclineCompletion(ctx, f.robin, occ.ID, ""); !errors.Is(err, ErrBad) {
		t.Fatalf("declined without reason: %v", err)
	}
	o, err := f.c.DeclineCompletion(ctx, f.robin, occ.ID, "bins are still full")
	if err != nil || o.Completion.StarsState != "declined" {
		t.Fatalf("decline: %+v %v", o.Completion, err)
	}
	if f.stars(t, f.casey, "") != 0 {
		t.Fatal("a declined chore paid")
	}
	// An adult doing it needs no one else to verify.
	f.tick(t, at(9, 30).AddDate(0, 0, 1))
	next := f.open(t, f.robin)
	var occ2 Occurrence
	for _, o := range next {
		if o.ID != occ.ID {
			occ2 = o
		}
	}
	done, err := f.c.Complete(ctx, f.robin, occ2.ID, CompleteInput{ChangeID: "r"})
	if err != nil || done.Completion.StarsState != "paid" || f.stars(t, f.robin, "") != 4 {
		t.Fatalf("adult completion: %+v %v", done.Completion, err)
	}
}

func TestStarsRange(t *testing.T) {
	f, ctx := newFx(t)
	task, _ := f.t.Create(ctx, f.jules, tasks.CreateInput{Title: "X", Recurrence: &tasks.Recurrence{Rule: "FREQ=DAILY"}, ChangeID: "x", Audience: &everyone})
	_, err := f.c.Configure(ctx, f.jules, task.ID, Settings{Mode: ModeShared, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY", Stars: 1001})
	if !errors.Is(err, ErrBad) {
		t.Fatalf("1001 stars allowed: %v", err)
	}
}
