package wakeclock

import (
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/dayprofiles"
)

var sick = Day{Nearly: 9 * 60, Wake: 10 * 60, Bedtime: 20 * 60}

func TestAGroupWithNoDayProfilesRunsExactlyAsBefore(t *testing.T) {
	f, ctx := newFx(t)
	dp := &dayprofiles.Service{DB: f.db, Allow: f.c.Allow, Clock: func() time.Time { return *f.now }}
	f.c.Kinds = dp.KindsFor
	made, err := f.c.Save(ctx, f.robin, Input{SubjectID: f.caseyMem, Label: "Casey", Icon: "star", Color: "#3366aa", HomeZone: "UTC", Days: week(school)})
	if err != nil {
		t.Fatal(err)
	}
	if made.KindDays != nil || made.Resolved != nil {
		t.Fatalf("nothing is added when no kind of day is used: %+v", made)
	}
	if s, _ := Compute(made, time.Date(2026, 12, 20, 6, 45, 0, 0, time.UTC)); s.State != "nearly" {
		t.Fatalf("weekday times apply: %+v", s)
	}
}

func TestAKindOfDayChangesTheTimesButNeverShowsItsName(t *testing.T) {
	f, ctx := newFx(t)
	dp := &dayprofiles.Service{DB: f.db, Allow: f.c.Allow, Clock: func() time.Time { return *f.now }}
	f.c.Kinds = dp.KindsFor
	kind, err := dp.SaveProfile(ctx, f.robin, dayprofiles.ProfileInput{Name: "Sick day", Color: "#aa3333"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Save(ctx, f.robin, Input{SubjectID: f.caseyMem, Label: "Casey", Icon: "star", Color: "#3366aa", HomeZone: "UTC", Days: week(school), KindDays: map[string]Day{"nope": sick}}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unknown kind of day is refused: %v", err)
	}
	made, err := f.c.Save(ctx, f.robin, Input{SubjectID: f.caseyMem, Label: "Casey", Icon: "star", Color: "#3366aa", HomeZone: "UTC", Days: week(school), KindDays: map[string]Day{kind.ID: sick}})
	if err != nil {
		t.Fatal(err)
	}
	// 20 and 21 December are sick days for Casey, set as an override above the usual week.
	if _, err := dp.AddOverride(ctx, f.robin, dayprofiles.OverrideInput{Subject: f.caseyMem, ProfileID: kind.ID, From: "2026-12-21", To: "2026-12-22"}); err != nil {
		t.Fatal(err)
	}
	got, err := f.c.Get(ctx, f.robin, made.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Resolved) != 2 || got.Resolved["2026-12-21"] != sick || got.Resolved["2026-12-22"] != sick {
		t.Fatalf("the two sick days resolve to the sick times, by date: %+v", got.Resolved)
	}
	if s, _ := Compute(got, time.Date(2026, 12, 21, 6, 45, 0, 0, time.UTC)); s.State != "stay" {
		t.Fatalf("on a sick day 06:45 is still bed time: %+v", s)
	}
	if s, _ := Compute(got, time.Date(2026, 12, 23, 6, 45, 0, 0, time.UTC)); s.State != "nearly" {
		t.Fatalf("other days are unchanged: %+v", s)
	}
	// A one-day exception still beats the kind of day.
	ex, err := f.c.Override(ctx, f.robin, made.ID, "2026-12-21", Day{Nearly: 5 * 60, Wake: 6 * 60, Bedtime: 20 * 60})
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := Compute(ex, time.Date(2026, 12, 21, 6, 30, 0, 0, time.UTC)); s.State != "up" {
		t.Fatalf("an exception beats a kind of day: %+v", s)
	}
	// The child sees the result, not the kinds, and cannot see how it is set.
	mine, err := f.c.Get(ctx, f.casey, made.ID)
	if err != nil || mine.KindDays != nil || len(mine.Resolved) != 2 {
		t.Fatalf("a child gets the times without the kind: %+v %v", mine, err)
	}
	// A screen gets the clock without the kinds.
	scr, err := f.c.ScreenSchedules(ctx, f.group)
	if err != nil || len(scr) != 1 || scr[0].KindDays != nil || scr[0].Resolved["2026-12-21"] != sick {
		t.Fatalf("a screen sees times only: %+v %v", scr, err)
	}
	// Saving without kind days keeps them; saving an empty set clears them.
	kept, err := f.c.Save(ctx, f.robin, Input{ID: made.ID, SubjectID: f.caseyMem, Label: "Casey", Icon: "star", Color: "#3366aa", HomeZone: "UTC", Days: week(school)})
	if err != nil || len(kept.KindDays) != 1 {
		t.Fatalf("an older client's save keeps them: %+v %v", kept, err)
	}
	cleared, err := f.c.Save(ctx, f.robin, Input{ID: made.ID, SubjectID: f.caseyMem, Label: "Casey", Icon: "star", Color: "#3366aa", HomeZone: "UTC", Days: week(school), KindDays: map[string]Day{}})
	if err != nil || len(cleared.KindDays) != 0 || len(cleared.Resolved) != 0 {
		t.Fatalf("an empty set clears them: %+v %v", cleared, err)
	}
	// Retiring the kind stops it applying.
	if _, err := f.c.Save(ctx, f.robin, Input{ID: made.ID, SubjectID: f.caseyMem, Label: "Casey", Icon: "star", Color: "#3366aa", HomeZone: "UTC", Days: week(school), KindDays: map[string]Day{kind.ID: sick}}); err != nil {
		t.Fatal(err)
	}
	if err := dp.RetireProfile(ctx, f.robin, kind.ID); err != nil {
		t.Fatal(err)
	}
	after, _ := f.c.Get(ctx, f.robin, made.ID)
	if len(after.Resolved) != 0 || len(after.KindDays) != 0 {
		t.Fatalf("a retired kind no longer applies: %+v", after)
	}
}
