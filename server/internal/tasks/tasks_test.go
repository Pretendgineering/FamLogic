package tasks

import (
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

func TestKindIsDerived(t *testing.T) {
	for _, c := range []struct {
		rec   bool
		items int
		want  string
	}{{false, 0, KindSingle}, {false, 3, KindChecklist}, {true, 0, KindChore}, {true, 2, KindRoutine}} {
		if got := KindOf(c.rec, c.items); got != c.want {
			t.Errorf("KindOf(%v,%d) = %s, want %s", c.rec, c.items, got, c.want)
		}
	}
}

func TestTitleOnlyTaskIsPrivateWithNothingElse(t *testing.T) {
	f, ctx := newFx(t)
	tk, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Buy batteries", ChangeID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	if !tk.Private || tk.Kind != KindSingle || tk.Status != StatusOpen || tk.Due != "" || tk.Recurrence != nil || len(tk.Assignees) != 0 || tk.Priority != "normal" {
		t.Fatalf("a title-only task should be a private, open, single task with no deadline: %+v", tk)
	}
	if got, _ := f.t.List(ctx, f.jules, "tasks"); len(got) != 0 {
		t.Fatalf("a private task showed in someone else's list: %+v", got)
	}
	if _, err := f.t.Get(ctx, f.jules, tk.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else reached a private task: %v", err)
	}
	if got, _ := f.t.List(ctx, f.robin, "tasks"); len(got) != 1 {
		t.Fatalf("the owner should see it: %d", len(got))
	}
	if again, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Buy batteries", ChangeID: "c1"}); err != nil || again.ID != tk.ID {
		t.Fatalf("the same change id made a second task: %v", err)
	}
}

func TestTitleRules(t *testing.T) {
	f, ctx := newFx(t)
	for _, in := range []CreateInput{{Title: "  ", ChangeID: "a"}, {Title: string(make([]byte, 0)), ChangeID: "b"}, {Title: "x", Priority: "huge", ChangeID: "c"}, {Title: "x", Due: "tomorrow", ChangeID: "d"}, {Title: "x", Items: []string{""}, ChangeID: "e"}, {Title: "x", Recurrence: &Recurrence{}, ChangeID: "f"}} {
		if _, err := f.t.Create(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Errorf("%+v was accepted: %v", in, err)
		}
	}
}

// QA-SINGLE: assign to someone who can complete but not create; completing must
// not let them create a second task.
func TestAssignedChildCompletesButCannotCreate(t *testing.T) {
	f, ctx := newFx(t)
	tk, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Feed the cat", Assignees: []string{f.caseyMem}, ChangeID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	if tk.Private || tk.Audience.Kind != policy.AudienceSelected {
		t.Fatalf("an assigned task should be shared with the assignee: %+v", tk)
	}
	got, err := f.t.List(ctx, f.casey, "tasks")
	if err != nil || len(got) != 1 {
		t.Fatalf("the child should see the assigned task: %v %d", err, len(got))
	}
	done, err := f.t.Complete(ctx, f.casey, tk.ID, tk.Revision, "c2")
	if err != nil || done.Status != StatusDone || done.CompletedBy != f.caseyMem {
		t.Fatalf("the assignee could not complete: %v %+v", err, done)
	}
	if _, err := f.t.Create(ctx, f.casey, CreateInput{Title: "A second task", ChangeID: "c3"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("completing gave creation rights: %v", err)
	}
	if _, err := f.t.Edit(ctx, f.casey, tk.ID, done.Revision, EditInput{Title: ptr("Renamed")}, "c4"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("the assignee could edit: %v", err)
	}
	if len(done.History) != 2 || done.History[1].Action != "completed" {
		t.Fatalf("history missing the completion: %+v", done.History)
	}
}

func TestAssigningNeedsTheGrantAndNeverFallsBackToPrivate(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.t.Create(ctx, f.casey, CreateInput{Title: "Make Robin do it", Assignees: []string{f.robinMem}, ChangeID: "c1"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a member without assign created an assigned task: %v", err)
	}
	if got, _ := f.t.List(ctx, f.casey, "tasks"); len(got) != 0 {
		t.Fatal("a failed assignment left a private task behind")
	}
	if _, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Nobody", Assignees: []string{"mem_nobody"}, ChangeID: "c2"}); err == nil {
		t.Fatal("an unknown assignee was accepted")
	}
}

func TestAnotherMemberCannotCompleteSomeoneElsesAssignment(t *testing.T) {
	f, ctx := newFx(t)
	tk, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Robin's job", Assignees: []string{f.robinMem, f.julesMem}, Audience: &policy.Audience{Kind: policy.AudienceEveryone}, ChangeID: "c1"})
	if _, err := f.t.Complete(ctx, f.casey, tk.ID, tk.Revision, "c2"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a non-assignee completed it: %v", err)
	}
	if _, err := f.t.Complete(ctx, f.jules, tk.ID, tk.Revision, "c3"); err != nil {
		t.Fatalf("an assignee could not complete: %v", err)
	}
}

func TestReopenKeepsHistory(t *testing.T) {
	f, ctx := newFx(t)
	tk, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Water plants", ChangeID: "c1"})
	d, err := f.t.Complete(ctx, f.robin, tk.ID, tk.Revision, "c2")
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.t.Reopen(ctx, f.robin, tk.ID, d.Revision, "c3")
	if err != nil || r.Status != StatusOpen || r.CompletedAt != "" {
		t.Fatalf("reopen: %v %+v", err, r)
	}
	if len(r.History) != 3 || r.History[1].Action != "completed" || r.History[2].Action != "reopened" {
		t.Fatalf("history lost the completion: %+v", r.History)
	}
}

func TestAssignOnlyToThoseWhoCanSee(t *testing.T) {
	f, ctx := newFx(t)
	priv, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Private", ChangeID: "c1"})
	if _, err := f.t.Assign(ctx, f.robin, priv.ID, priv.Revision, []string{f.caseyMem}, "c2"); !errors.Is(err, ErrBad) {
		t.Fatalf("a private task was assigned to someone who cannot see it: %v", err)
	}
	sel, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Selected", Audience: &policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.robinMem, f.julesMem}}, ChangeID: "c3"})
	if _, err := f.t.Assign(ctx, f.robin, sel.ID, sel.Revision, []string{f.caseyMem}, "c4"); !errors.Is(err, ErrBad) {
		t.Fatalf("assigning widened the audience: %v", err)
	}
	if got, err := f.t.Assign(ctx, f.robin, sel.ID, sel.Revision, []string{f.julesMem}, "c5"); err != nil || len(got.Assignees) != 1 {
		t.Fatalf("assigning to a viewer failed: %v", err)
	}
	if _, err := f.t.Assign(ctx, f.casey, sel.ID, sel.Revision, []string{f.julesMem}, "c6"); !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a member without the grant assigned: %v", err)
	}
}

func TestEditAndKindFollowStructure(t *testing.T) {
	f, ctx := newFx(t)
	tk, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Weekly bins", ChangeID: "c1"})
	e, err := f.t.Edit(ctx, f.robin, tk.ID, tk.Revision, EditInput{Items: &[]Item{{Text: "Kitchen"}, {Text: "Bathroom"}}}, "c2")
	if err != nil || e.Kind != KindChecklist || len(e.Items) != 2 || e.Items[0].ID == "" {
		t.Fatalf("items did not make a checklist: %v %+v", err, e)
	}
	rec := &Recurrence{Rule: "FREQ=WEEKLY"}
	e, err = f.t.Edit(ctx, f.robin, tk.ID, e.Revision, EditInput{Recurrence: &rec}, "c3")
	if err != nil || e.Kind != KindRoutine {
		t.Fatalf("a repeat with steps should be a routine: %v %+v", err, e)
	}
	var none *Recurrence
	e, err = f.t.Edit(ctx, f.robin, tk.ID, e.Revision, EditInput{Recurrence: &none}, "c4")
	if err != nil || e.Kind != KindChecklist || e.Recurrence != nil {
		t.Fatalf("removing the repeat should leave a checklist: %v %+v", err, e)
	}
	if _, err := f.t.Edit(ctx, f.robin, tk.ID, e.Revision, EditInput{}, "c5"); !errors.Is(err, ErrBad) {
		t.Fatalf("an empty edit was accepted: %v", err)
	}
	for tab, want := range map[string]int{"tasks": 0, "checklists": 1, "chores": 0, "routines": 0} {
		got, err := f.t.List(ctx, f.robin, tab)
		if err != nil || len(got) != want {
			t.Errorf("tab %s: %v %d, want %d", tab, err, len(got), want)
		}
	}
	if _, err := f.t.List(ctx, f.robin, "nope"); !errors.Is(err, ErrBad) {
		t.Fatalf("unknown tab: %v", err)
	}
}

func TestDeleteAndRestore(t *testing.T) {
	f, ctx := newFx(t)
	tk, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Old", ChangeID: "c1"})
	if err := f.t.Delete(ctx, f.robin, tk.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.t.List(ctx, f.robin, "tasks"); len(got) != 0 {
		t.Fatal("a deleted task is still listed")
	}
	if err := f.t.Restore(ctx, f.robin, tk.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.t.List(ctx, f.robin, "tasks"); len(got) != 1 {
		t.Fatal("a restored task is missing")
	}
}

func ptr[T any](v T) *T { return &v }
