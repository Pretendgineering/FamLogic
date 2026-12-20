package policy

import (
	"context"
	"errors"
	"testing"
)

// 03H acceptance example: when Older Child gains access to a module, a member
// set to Inherit gains access, one set to Deny remains blocked, and an
// explicit Allow remains an override if the preset later changes back.
func TestPresetUpdatePreservesOverrides(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	// Robin and a third member, both Older Child.
	f.p.SetPreset(ctx, f.jules, f.group, f.robinMem, "older_child")
	if f.can(t, f.robin, f.group, "chores", "assign") {
		t.Fatal("Older Child cannot assign chores to begin with")
	}
	gain := []Change{{"chores", "assign", true}}
	imp, err := f.p.PreviewPresetChange(ctx, f.jules, f.group, "older_child", gain)
	if err != nil || len(imp) != 1 || imp[0].Effect != "gains" || imp[0].DisplayName != "Robin" {
		t.Fatalf("preview before applying: %+v %v", imp, err)
	}
	if f.can(t, f.robin, f.group, "chores", "assign") {
		t.Fatal("a preview must change nothing")
	}
	f.p.SetOverride(ctx, f.jules, f.group, f.robinMem, "chores", "assign", Deny)
	imp, _ = f.p.PreviewPresetChange(ctx, f.jules, f.group, "older_child", gain)
	if len(imp) != 1 || imp[0].Effect != "kept_by_override" {
		t.Fatalf("a Deny should be listed as kept: %+v", imp)
	}
	if err := f.p.UpdatePreset(ctx, f.jules, f.group, "older_child", gain); err != nil {
		t.Fatal(err)
	}
	if f.can(t, f.robin, f.group, "chores", "assign") {
		t.Fatal("Deny remains blocked after the preset gains access")
	}
	// Resetting only that grant to Inherit lets the preset speak, and leaves other overrides.
	f.p.SetOverride(ctx, f.jules, f.group, f.robinMem, "board", "create_shared", Allow)
	if err := f.p.ResetOverrides(ctx, f.jules, f.group, f.robinMem, []Grant{{"chores", "assign"}}); err != nil {
		t.Fatal(err)
	}
	if !f.can(t, f.robin, f.group, "chores", "assign") {
		t.Fatal("after reset, inherits the new preset value")
	}
	if !f.can(t, f.robin, f.group, "board", "create_shared") {
		t.Fatal("resetting one grant must leave the member's other overrides")
	}
	// An explicit Allow stays an override even when the preset later changes back.
	f.p.SetOverride(ctx, f.jules, f.group, f.robinMem, "chores", "assign", Allow)
	f.p.UpdatePreset(ctx, f.jules, f.group, "older_child", []Change{{"chores", "assign", false}})
	if !f.can(t, f.robin, f.group, "chores", "assign") {
		t.Fatal("explicit Allow survives the preset changing back")
	}
	// Reset all.
	f.p.ResetOverrides(ctx, f.jules, f.group, f.robinMem, nil)
	if f.can(t, f.robin, f.group, "chores", "assign") || f.can(t, f.robin, f.group, "board", "create_shared") {
		t.Fatal("full reset returns to the preset")
	}
}

func TestCustomPresetLeavesTheOriginalAlone(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	id, err := f.p.CreatePreset(ctx, f.jules, f.group, "Helper", "younger_child", []Change{{"board", "create_shared", true}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.p.CreatePreset(ctx, f.jules, f.group, "helper", "younger_child", nil); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("duplicate name: %v", err)
	}
	if _, err := f.p.CreatePreset(ctx, f.jules, f.group, "Bad", "younger_child", []Change{{"calendar", "manage_area", true}}); !errors.Is(err, ErrNeverGranted) {
		t.Fatalf("presets never grant manage_area: %v", err)
	}
	if err := f.p.SetPreset(ctx, f.jules, f.group, f.robinMem, id); err != nil {
		t.Fatal(err)
	}
	if !f.can(t, f.robin, f.group, "board", "create_shared") {
		t.Fatal("custom preset grants posting")
	}
	ps, err := f.p.Presets(ctx, f.robin, f.group)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.ID == "younger_child" {
			for _, g := range p.Grants {
				if g.Area == "board" && g.Action == "create_shared" {
					t.Fatal("the original preset was changed")
				}
			}
		}
	}
	// Another group's presets are separate.
	if _, err := f.p.Presets(ctx, f.jules, f.lake); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outsider reading another group's presets: %v", err)
	}
}

func TestPresetEditsAreGroupScopedAndAdminOnly(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	if err := f.p.UpdatePreset(ctx, f.robin, f.group, "friend", []Change{{"chores", "view", true}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("member editing a preset: %v", err)
	}
	if err := f.p.UpdatePreset(ctx, f.robin, f.lake, "friend", []Change{{"chores", "view", true}}); err != nil {
		t.Fatal(err)
	}
	// Cedar's Friend preset is unchanged by Lake's edit.
	if f.can(t, f.robin, f.group, "chores", "view") {
		t.Fatal("editing Lake's preset must not change Cedar's")
	}
}

func TestSentences(t *testing.T) {
	f := newFx(t)
	ctx := context.Background()
	f.p.SetPreset(ctx, f.jules, f.group, f.robinMem, "younger_child")
	es, _ := f.p.Effective(ctx, f.robin, f.group, f.robinMem)
	got := f.p.Cat.Sentences(es)
	found := false
	for _, s := range got {
		if s == "In Chores, can see, mark their own work done." {
			found = true
		}
	}
	if !found {
		t.Fatalf("sentences: %q", got)
	}
}
