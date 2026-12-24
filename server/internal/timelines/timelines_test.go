package timelines

import (
	"errors"
	"testing"
	"time"
)

func TestOverlapsAreRefusedWithAReasonIncludingOvernight(t *testing.T) {
	ok := []Block{{Start: 7 * 60, End: 8 * 60, Label: "Breakfast"}, {Start: 22 * 60, End: 6 * 60, Label: "Sleep"}}
	if err := Check(ok); err != nil {
		t.Fatalf("a gap between blocks and an overnight block is valid: %v", err)
	}
	bad := []Block{{Start: 22 * 60, End: 6 * 60, Label: "Sleep"}, {Start: 5 * 60, End: 7 * 60, Label: "Early start"}}
	if err := Check(bad); !errors.Is(err, ErrBad) {
		t.Fatalf("an overlap with the overnight block must be refused: %v", err)
	}
	if err := Check([]Block{{Start: 600, End: 600, Label: "Nothing"}}); !errors.Is(err, ErrBad) {
		t.Fatal("a block with no length must be refused")
	}
}

func TestEditingARunningBlockWaitsUnlessAppliedNow(t *testing.T) {
	f, ctx := newFx(t)
	// 8:00 UTC, a Sunday, 20 December 2026.
	tl, err := f.c.Save(ctx, f.robin, Input{Name: "School day", Zone: "UTC", Shared: true, Blocks: []Block{{Start: 7 * 60, End: 9 * 60, Label: "Morning"}}})
	if err != nil {
		t.Fatal(err)
	}
	*f.now = time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	tl, err = f.c.Save(ctx, f.robin, Input{ID: tl.ID, Name: "School day", Zone: "UTC", Shared: true, Blocks: []Block{{Start: 7 * 60, End: 8*60 + 30, Label: "Morning short"}}})
	if err != nil {
		t.Fatal(err)
	}
	if tl.Blocks[0].Label != "Morning" || len(tl.NextBlocks) != 1 || tl.NextFrom == "" {
		t.Fatalf("the running block must stay as it was with the change waiting: %+v", tl)
	}
	*f.now = time.Date(2026, 12, 20, 9, 1, 0, 0, time.UTC)
	tl, _ = f.c.Get(ctx, f.robin, tl.ID)
	if tl.Blocks[0].Label != "Morning short" || len(tl.NextBlocks) != 0 {
		t.Fatalf("once the block ended the change applies: %+v", tl)
	}
	*f.now = time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)
	tl, _ = f.c.Save(ctx, f.robin, Input{ID: tl.ID, Name: "School day", Zone: "UTC", Shared: true, ApplyNow: true, Blocks: []Block{{Start: 7 * 60, End: 10 * 60, Label: "Long"}}})
	if tl.Blocks[0].Label != "Long" {
		t.Fatalf("applyNow changes at once: %+v", tl)
	}
}

func TestAssignmentsFollowTheWeekdayAndOvernightCarriesOver(t *testing.T) {
	f, ctx := newFx(t)
	tl, err := f.c.Save(ctx, f.robin, Input{Name: "Night", Zone: "UTC", Shared: true, Blocks: []Block{{Start: 7 * 60, End: 8 * 60, Label: "Breakfast"}, {Start: 22 * 60, End: 6 * 60, Label: "Sleep"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.Assign(ctx, f.robin, tl.ID, f.caseyMem, []int{5, 6}); err != nil { // Saturday, Sunday
		t.Fatal(err)
	}
	at := func(d, h, m int) NowView {
		v, err := f.c.Now(ctx, f.robin, f.caseyMem, time.Date(2026, 12, d, h, m, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := at(20, 7, 30); v.Current == nil || v.Current.Label != "Breakfast" { // Sunday
		t.Fatalf("breakfast expected: %+v", v)
	}
	if v := at(20, 12, 0); v.Current != nil || v.Next == nil || v.Next.Label != "Sleep" {
		t.Fatalf("a gap stays blank with sleep next: %+v", v)
	}
	if v := at(21, 3, 0); v.Current != nil { // Monday 3am, Sunday's sleep carries over but Sunday is assigned
		if v.Current.Label != "Sleep" {
			t.Fatalf("unexpected block %+v", v)
		}
	} else {
		t.Fatalf("Sunday's overnight block should still run at Monday 3am: %+v", v)
	}
	if v := at(22, 7, 30); v.Current != nil { // Tuesday is not assigned
		t.Fatalf("an unassigned day shows nothing: %+v", v)
	}
}

func TestPermissionsAndPrivacy(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.Save(ctx, f.casey, Input{Name: "Mine", Zone: "UTC", Blocks: []Block{{Start: 60, End: 120, Label: "x"}}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child may only view: %v", err)
	}
	priv, err := f.c.Save(ctx, f.robin, Input{Name: "Robin private", Zone: "UTC", Blocks: []Block{{Start: 60, End: 120, Label: "x"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Get(ctx, f.jules, priv.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another person's private timeline is hidden even from the admin: %v", err)
	}
	if err := f.c.Assign(ctx, f.robin, priv.ID, f.caseyMem, []int{0}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Get(ctx, f.casey, priv.ID); err != nil {
		t.Fatalf("a timeline assigned to someone is visible to them: %v", err)
	}
	if _, err := f.c.Now(ctx, f.casey, f.robinMem, time.Now()); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("looking at another person's day needs assign: %v", err)
	}
	f.on = false
	if _, err := f.c.List(ctx, f.robin); !errors.Is(err, ErrOff) {
		t.Fatalf("switched off: %v", err)
	}
}

func TestAScreenSeesOnlyAGroupTimelineWithoutOwnerRoutinesOrEditRights(t *testing.T) {
	f, ctx := newFx(t)
	blocks := []Block{{Start: 7 * 60, End: 9 * 60, Label: "Morning", Emoji: "S", RoutineID: "rt1"}}
	shared, err := f.c.Save(ctx, f.robin, Input{Name: "School day", Zone: "UTC", Shared: true, Blocks: blocks})
	if err != nil {
		t.Fatal(err)
	}
	mine, err := f.c.Save(ctx, f.robin, Input{Name: "Mine", Zone: "UTC", Blocks: blocks})
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.c.ScreenTimeline(ctx, f.group, shared.ID)
	if err != nil || len(got.Blocks) != 1 || got.Blocks[0].Label != "Morning" || got.Zone != "UTC" {
		t.Fatalf("a screen reads the shared day: %+v %v", got, err)
	}
	if got.OwnerID != "" || got.CanEdit || got.Blocks[0].RoutineID != "" || len(got.NextBlocks) != 0 {
		t.Fatalf("owner, edit rights, linked routines and waiting changes stay off the wall: %+v", got)
	}
	if _, err := f.c.ScreenTimeline(ctx, f.group, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a personal timeline never reaches a screen: %v", err)
	}
	if _, err := f.c.ScreenTimeline(ctx, "grp_other", shared.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another group's timeline is never shown: %v", err)
	}
	if err := f.c.Retire(ctx, f.robin, shared.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.ScreenTimeline(ctx, f.group, shared.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a retired timeline stops showing: %v", err)
	}
}

func TestAScreenFollowsTheTimelineGivenToItForToday(t *testing.T) {
	f, ctx := newFx(t)
	blocks := []Block{{Start: 7 * 60, End: 9 * 60, Label: "Morning", Emoji: "S"}}
	tl, err := f.c.Save(ctx, f.robin, Input{Name: "School day", Zone: "UTC", Shared: true, Blocks: blocks})
	if err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	if got, err := f.c.ScreenFollowing(ctx, f.group, "scr1", monday); err != nil || got != "" {
		t.Fatalf("nothing given means the profile's own: %q %v", got, err)
	}
	if err := f.c.Assign(ctx, f.robin, tl.ID, "display:scr1", []int{0, 1}); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.c.ScreenFollowing(ctx, f.group, "scr1", monday); got != tl.ID {
		t.Fatalf("Monday is given: %q", got)
	}
	if got, _ := f.c.ScreenFollowing(ctx, f.group, "scr1", monday.AddDate(0, 0, 2)); got != "" {
		t.Fatalf("Wednesday is not: %q", got)
	}
	if got, _ := f.c.ScreenFollowing(ctx, f.group, "scr2", monday); got != "" {
		t.Fatalf("another screen is untouched: %q", got)
	}
}
