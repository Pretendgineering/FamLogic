package tasks

import (
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

func everyone() *policy.Audience { return &policy.Audience{Kind: policy.AudienceEveryone} }

// QA-SINGLE, IDEA-108: one person completes the last prerequisite and the next
// assignee sees the ready task.
func TestNextAssigneeSeesTheTaskWhenReady(t *testing.T) {
	f, ctx := newFx(t)
	a, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Buy paint", Assignees: []string{f.julesMem}, Audience: everyone(), ChangeID: "a"})
	b, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Paint the fence", Assignees: []string{f.caseyMem}, Audience: everyone(), ChangeID: "b"})
	b, err := f.t.SetPrerequisites(ctx, f.robin, b.ID, b.Revision, []string{a.ID}, "c")
	if err != nil {
		t.Fatal(err)
	}
	w, _ := f.t.Waiting(ctx, f.casey, b)
	if !w.Blocked || len(w.Visible) != 1 || w.Visible[0].Title != "Buy paint" {
		t.Fatalf("the child should see why it is blocked: %+v", w)
	}
	if _, err := f.t.Complete(ctx, f.casey, b.ID, b.Revision, "d"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("a blocked task was completed: %v", err)
	}
	if _, err := f.t.Complete(ctx, f.jules, a.ID, a.Revision, "e"); err != nil {
		t.Fatal(err)
	}
	b2, _ := f.t.Get(ctx, f.casey, b.ID)
	if w, _ := f.t.Waiting(ctx, f.casey, b2); w.Blocked {
		t.Fatalf("still blocked after the last prerequisite was done: %+v", w)
	}
	if _, err := f.t.Complete(ctx, f.casey, b.ID, b2.Revision, "f"); err != nil {
		t.Fatalf("a ready task could not be completed: %v", err)
	}
}

func TestLoopsAreBlockedEvenThroughHiddenTasks(t *testing.T) {
	f, ctx := newFx(t)
	x, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "X", Audience: everyone(), ChangeID: "x"})
	if _, err := f.t.SetPrerequisites(ctx, f.robin, x.ID, x.Revision, []string{x.ID}, "self"); !errors.Is(err, ErrBad) {
		t.Fatalf("a task waited on itself: %v", err)
	}
	y, _ := f.t.Create(ctx, f.jules, CreateInput{Title: "Y (Jules and Robin only)", Audience: &policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.julesMem}}, ChangeID: "y"})
	z, _ := f.t.Create(ctx, f.jules, CreateInput{Title: "Z", Audience: everyone(), ChangeID: "z"})
	// Jules, who sees both, makes Z wait on Y and Y wait on X.
	if _, err := f.t.SetPrerequisites(ctx, f.jules, y.ID, y.Revision, []string{x.ID}, "yx"); err != nil {
		t.Fatal(err)
	}
	z, err := f.t.SetPrerequisites(ctx, f.jules, z.ID, z.Revision, []string{y.ID}, "zy")
	if err != nil {
		t.Fatal(err)
	}
	// Robin cannot see Y, but making X wait on Z would loop through it.
	if _, err := f.t.SetPrerequisites(ctx, f.robin, x.ID, x.Revision, []string{z.ID}, "xz"); !errors.Is(err, ErrBad) {
		t.Fatalf("a loop through a hidden task was accepted: %v", err)
	}
	// Robin cannot name Y at all.
	if _, err := f.t.SetPrerequisites(ctx, f.robin, x.ID, x.Revision, []string{y.ID}, "xy"); !errors.Is(err, ErrBad) {
		t.Fatalf("a task the actor cannot see was accepted as a prerequisite: %v", err)
	}
	// What Robin is told about Z never names Y.
	rz, _ := f.t.Get(ctx, f.robin, z.ID)
	w, _ := f.t.Waiting(ctx, f.robin, rz)
	if !w.Blocked || len(w.Visible) != 0 || w.Hidden != 1 {
		t.Fatalf("a hidden prerequisite was named or lost: %+v", w)
	}
	jz, _ := f.t.Waiting(ctx, f.jules, z)
	if len(jz.Visible) != 1 || jz.Hidden != 0 {
		t.Fatalf("the person who can see it should be told: %+v", jz)
	}
}

func TestOverrideNeedsAuthorityAndCompletesNothingElse(t *testing.T) {
	f, ctx := newFx(t)
	a, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "A", Audience: everyone(), ChangeID: "a"})
	b, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "B", Assignees: []string{f.caseyMem}, Audience: everyone(), ChangeID: "b"})
	b, _ = f.t.SetPrerequisites(ctx, f.robin, b.ID, b.Revision, []string{a.ID}, "c")
	if _, err := f.t.CompleteOverride(ctx, f.casey, b.ID, b.Revision, "d", "I need it"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child overrode: %v", err)
	}
	if _, err := f.t.CompleteOverride(ctx, f.robin, b.ID, b.Revision, "e", " "); !errors.Is(err, ErrBad) {
		t.Fatalf("an override with no reason: %v", err)
	}
	done, err := f.t.CompleteOverride(ctx, f.robin, b.ID, b.Revision, "f", "Paint was donated")
	if err != nil || done.Status != StatusDone {
		t.Fatalf("override: %v", err)
	}
	last := done.History[len(done.History)-1]
	if last.Action != "overridden" || last.Note != "Paint was donated" {
		t.Fatalf("the override was not recorded: %+v", done.History)
	}
	ga, _ := f.t.Get(ctx, f.robin, a.ID)
	if ga.Status != StatusOpen {
		t.Fatal("overriding marked a prerequisite complete")
	}
}

func TestDeletedPrerequisiteStopsBlockingUntilRestored(t *testing.T) {
	f, ctx := newFx(t)
	a, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "A", Audience: everyone(), ChangeID: "a"})
	b, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "B", Audience: everyone(), ChangeID: "b"})
	b, _ = f.t.SetPrerequisites(ctx, f.robin, b.ID, b.Revision, []string{a.ID}, "c")
	_ = f.t.Delete(ctx, f.robin, a.ID)
	if w, _ := f.t.Waiting(ctx, f.robin, b); w.Blocked {
		t.Fatal("a deleted prerequisite still blocks")
	}
	_ = f.t.Restore(ctx, f.robin, a.ID)
	if w, _ := f.t.Waiting(ctx, f.robin, b); !w.Blocked {
		t.Fatal("a restored prerequisite does not block again")
	}
}
