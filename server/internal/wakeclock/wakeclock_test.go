package wakeclock

import (
	"errors"
	"testing"
	"time"
)

func week(d Day) map[int]Day {
	m := map[int]Day{}
	for i := 0; i < 7; i++ {
		m[i] = d
	}
	return m
}

var school = Day{Nearly: 6*60 + 30, Wake: 7 * 60, Bedtime: 20 * 60}

func TestStatesChangeExactlyAtTheBoundariesWithASymbolEach(t *testing.T) {
	sc := Schedule{ID: "wk", Label: "Casey", HomeZone: "UTC", Days: week(school)}
	at := func(h, m int) State {
		s, err := Compute(sc, time.Date(2026, 12, 20, h, m, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, c := range []struct {
		h, m          int
		state, symbol string
	}{{6, 29, "stay", "moon"}, {6, 30, "nearly", "sunrise"}, {6, 59, "nearly", "sunrise"}, {7, 0, "up", "sun"}, {19, 59, "up", "sun"}, {20, 0, "stay", "moon"}, {23, 59, "stay", "moon"}, {0, 0, "stay", "moon"}} {
		if got := at(c.h, c.m); got.State != c.state || got.Symbol != c.symbol || got.Words == "" {
			t.Fatalf("%02d:%02d = %+v, want %s", c.h, c.m, got, c.state)
		}
	}
	if s := at(6, 45); s.ChangeAt != "2026-12-20T07:00:00Z" {
		t.Fatalf("the next change is the wake time: %s", s.ChangeAt)
	}
}

func TestATimeZoneChangeDoesNotShiftHomeUnlessTravelIsOn(t *testing.T) {
	sc := Schedule{ID: "wk", HomeZone: "America/New_York", Days: week(school)}
	// 12:00 UTC is 07:00 in New York (EST): time to get up.
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	if s, _ := Compute(sc, at); s.State != "up" || s.Zone != "America/New_York" {
		t.Fatalf("home time applies: %+v", s)
	}
	sc.TravelZone = "Europe/London"
	if s, _ := Compute(sc, at); s.State != "up" || s.Zone != "Europe/London" || s.Minute != 12*60 {
		t.Fatalf("travel mode follows the place being visited: %+v", s)
	}
}

func TestOneDayExceptionAppliesOnlyToThatDay(t *testing.T) {
	f, ctx := newFx(t)
	sc, err := f.c.Save(ctx, f.robin, Input{SubjectID: f.caseyMem, Label: "Casey", Icon: "star", Color: "#3366aa", HomeZone: "UTC", Days: week(school)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Override(ctx, f.robin, sc.ID, "2026-12-20", Day{Nearly: 8 * 60, Wake: 9 * 60, Bedtime: 21 * 60}); err != nil {
		t.Fatal(err)
	}
	*f.now = time.Date(2026, 12, 20, 8, 30, 0, 0, time.UTC)
	if s, _ := f.c.Now(ctx, f.casey, sc.ID); s.State != "nearly" {
		t.Fatalf("the exception holds today: %+v", s)
	}
	*f.now = time.Date(2026, 12, 21, 8, 30, 0, 0, time.UTC)
	if s, _ := f.c.Now(ctx, f.casey, sc.ID); s.State != "up" {
		t.Fatalf("tomorrow is back to normal: %+v", s)
	}
	if _, err := f.c.Override(ctx, f.robin, sc.ID, "2026-12-01", school); !errors.Is(err, ErrBad) {
		t.Fatalf("a past day is refused: %v", err)
	}
}

func TestAChildSeesOnlyTheirOwnClockAndCannotEdit(t *testing.T) {
	f, ctx := newFx(t)
	mine, err := f.c.Save(ctx, f.robin, Input{SubjectID: f.caseyMem, Label: "Casey", Icon: "star", Color: "#3366aa", HomeZone: "UTC", Days: week(school)})
	if err != nil {
		t.Fatal(err)
	}
	other, _ := f.c.Save(ctx, f.robin, Input{SubjectID: f.julesMem, Label: "Jules", Icon: "moon", Color: "#aa6633", HomeZone: "UTC", Days: week(school)})
	list, err := f.c.List(ctx, f.casey)
	if err != nil || len(list) != 1 || list[0].ID != mine.ID || list[0].CanEdit {
		t.Fatalf("a child lists only their own, without edit: %+v %v", list, err)
	}
	if _, err := f.c.Get(ctx, f.casey, other.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another person's clock is hidden: %v", err)
	}
	if _, err := f.c.Save(ctx, f.casey, Input{ID: mine.ID, SubjectID: f.caseyMem, Label: "Casey", Icon: "star", Color: "#3366aa", HomeZone: "UTC", Days: week(Day{Nearly: 1, Wake: 2, Bedtime: 1200})}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot change the schedule: %v", err)
	}
	if _, err := f.c.Save(ctx, f.robin, Input{SubjectID: f.caseyMem, Label: "x", Icon: "star", Color: "#3366aa", HomeZone: "UTC", Days: week(Day{Nearly: 500, Wake: 400, Bedtime: 1200})}); !errors.Is(err, ErrBad) {
		t.Fatalf("times out of order are refused: %v", err)
	}
	f.on = false
	if _, err := f.c.List(ctx, f.robin); !errors.Is(err, ErrOff) {
		t.Fatalf("switched off: %v", err)
	}
}

func TestAScreenSeesEveryClockButNotWhoOwnsItOrHowToEditIt(t *testing.T) {
	f, ctx := newFx(t)
	mine, err := f.c.Save(ctx, f.robin, Input{SubjectID: f.caseyMem, Label: "Casey", Icon: "star", Color: "#3366aa", HomeZone: "UTC", Days: week(school)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Save(ctx, f.robin, Input{SubjectID: f.julesMem, Label: "Jules", Icon: "moon", Color: "#aa6633", HomeZone: "UTC", Days: week(school)}); err != nil {
		t.Fatal(err)
	}
	list, err := f.c.ScreenSchedules(ctx, f.group)
	if err != nil || len(list) != 2 {
		t.Fatalf("a screen lists the group's clocks: %+v %v", list, err)
	}
	for _, sc := range list {
		if sc.SubjectID != "" || sc.CanEdit || len(sc.Exceptions) != 0 {
			t.Fatalf("who a clock belongs to and its exceptions stay off the wall: %+v", sc)
		}
	}
	if st, err := f.c.ScreenNow(ctx, f.group, mine.ID); err != nil || st.Label != "Casey" {
		t.Fatalf("a screen reads what a clock says: %+v %v", st, err)
	}
	if _, err := f.c.ScreenNow(ctx, "grp_other", mine.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another group's clock is never shown: %v", err)
	}
	if other, _ := f.c.ScreenSchedules(ctx, "grp_other"); len(other) != 0 {
		t.Fatalf("another group's clocks are never listed: %+v", other)
	}
}
