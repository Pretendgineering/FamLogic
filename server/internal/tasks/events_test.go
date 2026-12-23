package tasks

import (
	"context"
	"testing"
)

type heard struct{ got []string }

func (h *heard) Emit(_ context.Context, group, kind, id string) { h.got = append(h.got, kind+" "+id) }

// A task made or finished is announced by kind and id only, once, and a replayed change
// is not announced again.
func TestTaskEventsAreIdsAndKindsOnly(t *testing.T) {
	f, ctx := newFx(t)
	h := &heard{}
	f.t.Events = h
	tk, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Water the ferns", Audience: everyone(), ChangeID: "e1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Water the ferns", Audience: everyone(), ChangeID: "e1"}); err != nil {
		t.Fatal(err)
	}
	done, err := f.t.Complete(ctx, f.robin, tk.ID, tk.Revision, "e2")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.Complete(ctx, f.robin, tk.ID, tk.Revision, "e2"); err != nil {
		t.Fatal(err)
	}
	_ = done
	want := []string{"task.created " + tk.ID, "task.completed " + tk.ID}
	if len(h.got) != 2 || h.got[0] != want[0] || h.got[1] != want[1] {
		t.Fatalf("heard %v, want %v", h.got, want)
	}
}
