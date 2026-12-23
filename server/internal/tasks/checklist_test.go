package tasks

import (
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

func TestChecklistTicksAreAttributedAndShared(t *testing.T) {
	f, ctx := newFx(t)
	tk, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Groceries", Items: []string{"Milk", "Eggs"}, Audience: everyone(), ChangeID: "c1"})
	if err != nil || tk.Kind != KindChecklist || len(tk.Items) != 2 {
		t.Fatalf("create: %v %+v", err, tk)
	}
	milk := tk.Items[0].ID
	got, err := f.t.SetItem(ctx, f.casey, tk.ID, tk.Revision, milk, true, "c2")
	if err != nil || !got.Items[0].Done || got.Items[0].By != f.caseyMem || got.Items[0].At == "" {
		t.Fatalf("a viewer with the complete grant could not tick, or it was not attributed: %v %+v", err, got.Items)
	}
	seen, _ := f.t.Get(ctx, f.jules, tk.ID)
	if !seen.Items[0].Done {
		t.Fatal("everyone should see the same tick")
	}
	if _, err := f.t.SetItem(ctx, f.casey, tk.ID, got.Revision, "nope", true, "c3"); !errors.Is(err, ErrBad) {
		t.Fatalf("unknown item: %v", err)
	}
	// Editing the text of another item keeps who ticked milk.
	items := []Item{{ID: got.Items[0].ID, Text: "Milk", Done: true}, {ID: got.Items[1].ID, Text: "Free-range eggs"}}
	e, err := f.t.Edit(ctx, f.robin, tk.ID, got.Revision, EditInput{Items: &items}, "c4")
	if err != nil || e.Items[0].By != f.caseyMem {
		t.Fatalf("editing changed who ticked: %v %+v", err, e.Items)
	}
	u, err := f.t.UncheckAll(ctx, f.robin, tk.ID, e.Revision, "c5")
	if err != nil || u.Items[0].Done || u.Items[0].By != "" {
		t.Fatalf("uncheck all: %v %+v", err, u.Items)
	}
	if _, err := f.t.UncheckAll(ctx, f.casey, tk.ID, u.Revision, "c6"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child unchecked everything: %v", err)
	}
}

// 06T: adding a weekly schedule to a Task makes it a Chore; steps make it a
// Routine; removing the repeat leaves a Checklist. Identity and history stay.
func TestConvertPreviewConfirmAndKeepIdentity(t *testing.T) {
	f, ctx := newFx(t)
	tk, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Bins", Assignees: []string{f.caseyMem}, ChangeID: "c1"})
	if _, _, _, err := f.t.Convert(ctx, f.robin, tk.ID, tk.Revision, KindChore, nil, nil, false, "c2"); !errors.Is(err, ErrBad) {
		t.Fatalf("a chore with no repeat: %v", err)
	}
	plan, _, applied, err := f.t.Convert(ctx, f.robin, tk.ID, tk.Revision, KindChore, &Recurrence{Rule: "FREQ=WEEKLY"}, nil, false, "c3")
	if err != nil || !applied || plan.To != KindChore || plan.NeedsConfirmation {
		t.Fatalf("task to chore: %v %+v applied=%v", err, plan, applied)
	}
	c, _ := f.t.Get(ctx, f.robin, tk.ID)
	if c.Kind != KindChore || c.ID != tk.ID || len(c.Assignees) != 1 || c.Owner != tk.Owner || c.History[len(c.History)-1].Action != "converted" {
		t.Fatalf("conversion lost identity or history: %+v", c)
	}
	_, r, applied, err := f.t.Convert(ctx, f.robin, tk.ID, c.Revision, KindRoutine, nil, []string{"Take out", "Bring in"}, false, "c4")
	if err != nil || !applied || r.Kind != KindRoutine || len(r.Items) != 2 {
		t.Fatalf("chore to routine: %v %+v", err, r)
	}
	// Going back to a task would drop the steps and the repeat: preview first.
	plan, same, applied, err := f.t.Convert(ctx, f.robin, tk.ID, r.Revision, KindSingle, nil, nil, false, "c5")
	if err != nil || applied || !plan.NeedsConfirmation || len(plan.Loses) != 2 || same.Kind != KindRoutine {
		t.Fatalf("expected a preview that changes nothing: %v %+v applied=%v", err, plan, applied)
	}
	if again, _ := f.t.Get(ctx, f.robin, tk.ID); again.Revision != r.Revision {
		t.Fatal("a preview changed the task")
	}
	_, back, applied, err := f.t.Convert(ctx, f.robin, tk.ID, r.Revision, KindSingle, nil, nil, true, "c6")
	if err != nil || !applied || back.Kind != KindSingle || len(back.Items) != 0 || back.Recurrence != nil {
		t.Fatalf("confirmed conversion: %v %+v", err, back)
	}
	// Reverse it from history: the structure comes back, the history stays and grows.
	vs, _ := f.t.Versions(ctx, f.robin, tk.ID)
	var routineRev int
	for _, v := range vs {
		if v.Revision == r.Revision {
			routineRev = v.Revision
		}
	}
	rest, err := f.t.RestoreVersion(ctx, f.robin, tk.ID, routineRev, "c7")
	if err != nil || rest.Kind != KindRoutine || len(rest.Items) != 2 {
		t.Fatalf("restore: %v %+v", err, rest)
	}
	acts := ""
	for _, e := range rest.History {
		acts += e.Action + ","
	}
	if acts != "created,converted,converted,converted,restored," {
		t.Fatalf("history was erased or reordered: %s", acts)
	}
	if _, _, _, err := f.t.Convert(ctx, f.casey, tk.ID, rest.Revision, KindChecklist, nil, nil, true, "c8"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child converted: %v", err)
	}
}

func TestRestoreKeepsCompletionAndDoesNotAwardTwice(t *testing.T) {
	f, ctx := newFx(t)
	tk, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Chore", Recurrence: &Recurrence{Rule: "FREQ=DAILY"}, ChangeID: "c1"})
	d, _ := f.t.Complete(ctx, f.robin, tk.ID, tk.Revision, "c2")
	e, _ := f.t.Edit(ctx, f.robin, tk.ID, d.Revision, EditInput{Title: ptr("Renamed")}, "c3")
	r, err := f.t.RestoreVersion(ctx, f.robin, tk.ID, tk.Revision, "c4")
	if err != nil || r.Title != "Chore" || r.Status != StatusDone || r.CompletedBy != f.robinMem {
		t.Fatalf("restore changed completion state: %v %+v", err, r)
	}
	n := 0
	for _, h := range r.History {
		if h.Action == "completed" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the completion was erased or duplicated: %d", n)
	}
	_ = e
}

func TestAScreenSeesSharedChecklistsWithoutWhoTickedOrOwnsThem(t *testing.T) {
	f, ctx := newFx(t)
	shared, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Groceries", Notes: "the good brand", Items: []string{"Milk", "Eggs"}, Audience: everyone(), ChangeID: "c1"})
	if _, err := f.t.SetItem(ctx, f.casey, shared.ID, shared.Revision, shared.Items[0].ID, true, "c2"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Gift list", Items: []string{"Bike"}, ChangeID: "c3"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Bins", Assignees: []string{f.caseyMem}, ChangeID: "c4"}); err != nil {
		t.Fatal(err)
	}
	got, err := f.t.ScreenChecklists(ctx, f.group)
	if err != nil || len(got) != 1 || got[0].Title != "Groceries" || len(got[0].Items) != 2 || !got[0].Items[0].Done {
		t.Fatalf("only the shared checklist, with its ticks: %+v %v", got, err)
	}
	if g := got[0]; g.Owner != "" || g.Notes != "" || len(g.Assignees) != 0 || len(g.History) != 0 || g.Items[0].By != "" || g.CompletedBy != "" {
		t.Fatalf("owner, notes, history and who ticked stay off the wall: %+v", g)
	}
	if other, _ := f.t.ScreenChecklists(ctx, "grp_other"); len(other) != 0 {
		t.Fatalf("another group's lists are never shown: %+v", other)
	}
}

// An offline untick made against an older version must either apply or be
// refused with a reason; it may never return success while the task stays done.
func TestStaleUntickIsRefusedNotLost(t *testing.T) {
	f, ctx := newFx(t)
	tk, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Water plants", Audience: everyone(), ChangeID: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	done, err := f.t.Complete(ctx, f.robin, tk.ID, tk.Revision, "u2")
	if err != nil || done.Status != StatusDone {
		t.Fatalf("complete: %v %+v", err, done)
	}
	// Robin, offline, saw the task done at this revision and unticks it later.
	seen := done.Revision
	// Meanwhile Jules reopens it and Robin's housemate completes it again.
	re, err := f.t.Reopen(ctx, f.jules, tk.ID, done.Revision, "u3")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.Complete(ctx, f.jules, tk.ID, re.Revision, "u4"); err != nil {
		t.Fatal(err)
	}
	_, err = f.t.Reopen(ctx, f.robin, tk.ID, seen, "u5")
	var cf *records.ConflictError
	if !errors.As(err, &cf) || len(cf.Fields) == 0 {
		t.Fatalf("a stale untick must be refused with the fields that changed, got %v", err)
	}
	now, _ := f.t.Get(ctx, f.robin, tk.ID)
	if now.Status != StatusDone {
		t.Fatal("a refused untick must leave the task as it was")
	}
	// Retrying against the current version applies.
	if again, err := f.t.Reopen(ctx, f.robin, tk.ID, now.Revision, "u6"); err != nil || again.Status != StatusOpen {
		t.Fatalf("retry on the current version: %v %+v", err, again)
	}
}

func TestStaleChecklistUntickIsRefusedNotLost(t *testing.T) {
	f, ctx := newFx(t)
	tk, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Groceries", Items: []string{"Milk"}, Audience: everyone(), ChangeID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	milk := tk.Items[0].ID
	ticked, err := f.t.SetItem(ctx, f.robin, tk.ID, tk.Revision, milk, true, "k2")
	if err != nil {
		t.Fatal(err)
	}
	seen := ticked.Revision
	un, _ := f.t.SetItem(ctx, f.jules, tk.ID, ticked.Revision, milk, false, "k3")
	if _, err := f.t.SetItem(ctx, f.jules, tk.ID, un.Revision, milk, true, "k4"); err != nil {
		t.Fatal(err)
	}
	_, err = f.t.SetItem(ctx, f.robin, tk.ID, seen, milk, false, "k5")
	var cf *records.ConflictError
	if !errors.As(err, &cf) {
		t.Fatalf("a stale item untick must be refused, got %v", err)
	}
	now, _ := f.t.Get(ctx, f.robin, tk.ID)
	if !now.Items[0].Done {
		t.Fatal("a refused untick must leave the item as it was")
	}
}
