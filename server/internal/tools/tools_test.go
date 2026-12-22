package tools

import (
	"context"
	"errors"
	"testing"
)

func built(t *testing.T) {
	t.Helper()
	Catalog[0].Available = true
	t.Cleanup(func() { Catalog[0].Available = false })
}

func find(t *testing.T, list []Tool, id string) Tool {
	t.Helper()
	for _, x := range list {
		if x.ID == id {
			return x
		}
	}
	t.Fatalf("no tool %s", id)
	return Tool{}
}

func TestOnlyAGroupAdminSwitchesAToolAndNothingUnbuiltCanBeOn(t *testing.T) {
	f, ctx := newFx(t)
	built(t)
	list, err := f.c.List(ctx, f.casey)
	if err != nil || len(list) != len(Catalog) || find(t, list, "timers").Enabled {
		t.Fatalf("a new group starts with tools off: %v %v", list, err)
	}
	if err := f.c.SetEnabled(ctx, f.robin, "timers", true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an adult who is not a Group Admin switched a tool: %v", err)
	}
	if err := f.c.SetEnabled(ctx, f.jules, "timelines", true); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("an unbuilt tool was switched on: %v", err)
	}
	if err := f.c.SetEnabled(ctx, f.jules, "nothing", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown tool: %v", err)
	}
	var told []bool
	f.c.OnChange = func(_ context.Context, g, tool string, on bool) error { told = append(told, on); return nil }
	for _, on := range []bool{true, true, false, false} {
		if err := f.c.SetEnabled(ctx, f.jules, "timers", on); err != nil {
			t.Fatal(err)
		}
	}
	if len(told) != 2 || !told[0] || told[1] {
		t.Fatalf("the tool should be told only of real changes: %v", told)
	}
	_ = f.c.SetEnabled(ctx, f.jules, "timers", true)
	if on, _ := f.c.Enabled(ctx, f.group, "timers"); !on {
		t.Fatal("Enabled said off")
	}
	if on, _ := f.c.Enabled(ctx, f.group, "timelines"); on {
		t.Fatal("an unbuilt tool read as enabled")
	}
	list, _ = f.c.List(ctx, f.casey)
	if !find(t, list, "timers").Enabled {
		t.Fatal("a child could not see the tool is on")
	}
}

func TestHidingAShortcutChangesOnlyMyView(t *testing.T) {
	f, ctx := newFx(t)
	built(t)
	if err := f.c.SetEnabled(ctx, f.jules, "timers", true); err != nil {
		t.Fatal(err)
	}
	if err := f.c.SetHidden(ctx, f.casey, "timers", true); err != nil {
		t.Fatal(err)
	}
	if err := f.c.SetHidden(ctx, f.casey, "timers", true); err != nil {
		t.Fatal("hiding twice failed")
	}
	mine, _ := f.c.List(ctx, f.casey)
	theirs, _ := f.c.List(ctx, f.robin)
	if !find(t, mine, "timers").Hidden || find(t, theirs, "timers").Hidden || !find(t, theirs, "timers").Enabled {
		t.Fatalf("hiding leaked: %+v %+v", find(t, mine, "timers"), find(t, theirs, "timers"))
	}
	// Showing it again cannot turn on a tool the group switched off.
	_ = f.c.SetEnabled(ctx, f.jules, "timers", false)
	if err := f.c.SetHidden(ctx, f.casey, "timers", false); err != nil {
		t.Fatal(err)
	}
	mine, _ = f.c.List(ctx, f.casey)
	if find(t, mine, "timers").Hidden || find(t, mine, "timers").Enabled {
		t.Fatal("showing a shortcut granted access")
	}
	if err := f.c.SetHidden(ctx, f.casey, "nothing", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown tool: %v", err)
	}
}
