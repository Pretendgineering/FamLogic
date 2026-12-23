package timelines

import (
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/dayprofiles"
)

func TestAKindOfDayMakesAPersonFollowAnotherTimelineAndNothingChangesWithoutOne(t *testing.T) {
	f, ctx := newFx(t)
	dp := &dayprofiles.Service{DB: f.db, Allow: f.c.Allow}
	f.c.Kinds = dp.KindsFor
	school, err := f.c.Save(ctx, f.robin, Input{Name: "School", Zone: "UTC", Shared: true, Blocks: []Block{{Start: 7 * 60, End: 8 * 60, Label: "Get ready"}}})
	if err != nil {
		t.Fatal(err)
	}
	sickTl, err := f.c.Save(ctx, f.robin, Input{Name: "Rest", Zone: "UTC", Shared: true, Blocks: []Block{{Start: 7 * 60, End: 8 * 60, Label: "Rest in bed"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.Assign(ctx, f.robin, school.ID, f.caseyMem, []int{0, 1, 2, 3, 4, 5, 6}); err != nil {
		t.Fatal(err)
	}
	at := func(d int) NowView {
		v, err := f.c.Now(ctx, f.robin, f.caseyMem, time.Date(2026, 12, d, 7, 30, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := at(21); v.Current == nil || v.Current.Label != "Get ready" {
		t.Fatalf("with no day profiles the weekday timeline applies: %+v", v)
	}
	kind, err := dp.SaveProfile(ctx, f.robin, dayprofiles.ProfileInput{Name: "Sick day", Color: "#aa3333"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.AssignKinds(ctx, f.robin, sickTl.ID, f.caseyMem, []string{"nope"}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unknown kind is refused: %v", err)
	}
	if err := f.c.AssignKinds(ctx, f.casey, sickTl.ID, f.caseyMem, []string{kind.ID}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot choose their own timeline for a kind of day: %v", err)
	}
	if err := f.c.AssignKinds(ctx, f.robin, sickTl.ID, f.caseyMem, []string{kind.ID}); err != nil {
		t.Fatal(err)
	}
	if v := at(21); v.Current == nil || v.Current.Label != "Get ready" {
		t.Fatalf("a kind of day that nobody has set changes nothing: %+v", v)
	}
	if _, err := dp.AddOverride(ctx, f.robin, dayprofiles.OverrideInput{Subject: f.caseyMem, ProfileID: kind.ID, From: "2026-12-22", To: "2026-12-22"}); err != nil {
		t.Fatal(err)
	}
	if v := at(22); v.Current == nil || v.Current.Label != "Rest in bed" || v.Name != "Rest" {
		t.Fatalf("on the sick day the other timeline applies: %+v", v)
	}
	if v := at(23); v.Current == nil || v.Current.Label != "Get ready" {
		t.Fatalf("the next day is back to normal: %+v", v)
	}
	m, err := f.c.KindAssignments(ctx, f.robin, sickTl.ID)
	if err != nil || len(m[f.caseyMem]) != 1 {
		t.Fatalf("who follows it on which kinds: %+v %v", m, err)
	}
	if _, err := f.c.KindAssignments(ctx, f.casey, sickTl.ID); !errors.Is(err, ErrNotAllowed) && !errors.Is(err, ErrNotFound) {
		t.Fatalf("a child cannot list them: %v", err)
	}
	if err := dp.RetireProfile(ctx, f.robin, kind.ID); err != nil {
		t.Fatal(err)
	}
	if v := at(22); v.Current == nil || v.Current.Label != "Get ready" {
		t.Fatalf("a retired kind no longer applies: %+v", v)
	}
}
