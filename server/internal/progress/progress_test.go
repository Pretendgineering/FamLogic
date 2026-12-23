package progress

import (
	"errors"
	"testing"
)

func f64(v float64) *float64 { return &v }

func TestAPrivateTrackerIsOnlyItsOwnersAndACountAddsUp(t *testing.T) {
	f, ctx := newFx(t)
	tr, err := f.c.Create(ctx, f.casey, Input{Name: "Reading", Unit: "min", Kind: KindCount, Target: f64(100)})
	if err != nil || tr.Audience != "private" || tr.Fraction == nil || *tr.Fraction != 0 {
		t.Fatalf("a child makes their own: %+v %v", tr, err)
	}
	if _, err := f.c.Get(ctx, f.robin, tr.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an adult must not see a child's private tracker: %v", err)
	}
	if _, err := f.c.Get(ctx, f.jules, tr.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not even a group admin: %v", err)
	}
	if _, err := f.c.AddEntry(ctx, f.casey, tr.ID, "2026-12-19", 30, ""); err != nil {
		t.Fatal(err)
	}
	tr, err = f.c.AddEntry(ctx, f.casey, tr.ID, "", 45, "chapter 3")
	if err != nil || tr.Current != 75 || *tr.Fraction != 0.75 || tr.Reached || tr.Streak != 2 {
		t.Fatalf("75 of 100 with two days in a row: %+v %v", tr, err)
	}
	tr, _ = f.c.AddEntry(ctx, f.casey, tr.ID, "", 50, "")
	if !tr.Reached || *tr.Fraction != 1 {
		t.Fatalf("the target is reached and the bar stops at full: %+v", tr)
	}
	list, _ := f.c.List(ctx, f.robin)
	if len(list) != 0 {
		t.Fatalf("robin's list has nothing of casey's: %d", len(list))
	}
}

func TestSharedTrackersAreTheGroupsAndOnlyAdultsMakeThem(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.Create(ctx, f.casey, Input{Name: "Reading together", Kind: KindCount, Shared: true}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child made a shared tracker: %v", err)
	}
	tr, err := f.c.Create(ctx, f.robin, Input{Name: "Family reading", Unit: "books", Kind: KindCount, Target: f64(12), Shared: true})
	if err != nil {
		t.Fatal(err)
	}
	seen, err := f.c.Get(ctx, f.casey, tr.ID)
	if err != nil || seen.CanAdd || seen.CanEdit {
		t.Fatalf("a child sees it but cannot add: %+v %v", seen, err)
	}
	if _, err := f.c.AddEntry(ctx, f.casey, tr.ID, "", 1, ""); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child added to a shared tracker: %v", err)
	}
	if _, err := f.c.AddEntry(ctx, f.jules, tr.ID, "", 1, ""); err != nil {
		t.Fatalf("an adult adds to the group's: %v", err)
	}
}

func TestALevelComesDownToATargetAndEntriesAreChecked(t *testing.T) {
	f, ctx := newFx(t)
	tr, err := f.c.Create(ctx, f.robin, Input{Name: "Mile time", Unit: "min", Kind: KindLevel, Direction: Down, Target: f64(8)})
	if err != nil {
		t.Fatal(err)
	}
	f.c.AddEntry(ctx, f.robin, tr.ID, "2026-12-10", 12, "")
	tr, _ = f.c.AddEntry(ctx, f.robin, tr.ID, "2026-12-15", 10, "")
	if tr.Current != 10 || tr.Fraction == nil || *tr.Fraction != 0.5 || tr.Reached || tr.Streak != 0 {
		t.Fatalf("halfway from 12 to 8 and no run today: %+v", tr)
	}
	if _, err := f.c.AddEntry(ctx, f.robin, tr.ID, "2027-01-01", 9, ""); !errors.Is(err, ErrBad) {
		t.Fatalf("a day in the future: %v", err)
	}
	if _, err := f.c.Create(ctx, f.robin, Input{Name: "Bad", Kind: KindCount, Direction: Down}); !errors.Is(err, ErrBad) {
		t.Fatalf("a count that comes down: %v", err)
	}
	if err := f.c.Archive(ctx, f.robin, tr.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Get(ctx, f.robin, tr.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an archived tracker is gone from view: %v", err)
	}
}

func TestStreakIsGentle(t *testing.T) {
	e := func(days ...string) []Entry {
		var out []Entry
		for _, d := range days {
			out = append(out, Entry{Day: d})
		}
		return out
	}
	if n := streak(e("2026-12-18", "2026-12-19"), "2026-12-20", nil); n != 2 {
		t.Fatalf("yesterday still counts while today is open: %d", n)
	}
	if n := streak(e("2026-12-17", "2026-12-18"), "2026-12-20", nil); n != 0 {
		t.Fatalf("a run that ended is 0, never negative: %d", n)
	}
	if n := streak(nil, "2026-12-20", nil); n != 0 {
		t.Fatal(n)
	}
}

// ISO-02: when the tool is turned off while a client still has an editor open,
// every call the editor makes is refused, and nothing is resurrected by a cached
// shortcut; turning the tool back on brings the same trackers back.
func TestTurningTheToolOffRefusesEveryCallFromAnOpenEditor(t *testing.T) {
	f, ctx := newFx(t)
	f.on = true
	tr, err := f.c.Create(ctx, f.casey, Input{Name: "Reading", Unit: "min", Kind: KindCount, Target: f64(100)})
	if err != nil {
		t.Fatal(err)
	}
	f.on = false
	if _, err := f.c.Create(ctx, f.casey, Input{Name: "Late", Unit: "min", Kind: KindCount, Target: f64(10)}); !errors.Is(err, ErrOff) {
		t.Fatalf("create after the tool went off: %v", err)
	}
	if _, err := f.c.AddEntry(ctx, f.casey, tr.ID, "2026-12-19", 5, ""); !errors.Is(err, ErrOff) {
		t.Fatalf("an entry from a stale editor: %v", err)
	}
	if _, err := f.c.Update(ctx, f.casey, tr.ID, Input{Name: "Renamed", Unit: "min", Kind: KindCount, Target: f64(100)}); !errors.Is(err, ErrOff) {
		t.Fatalf("an edit from a stale editor: %v", err)
	}
	if _, err := f.c.List(ctx, f.casey); !errors.Is(err, ErrOff) {
		t.Fatalf("list: %v", err)
	}
	f.on = true
	if got, err := f.c.Get(ctx, f.casey, tr.ID); err != nil || got.Name != "Reading" {
		t.Fatalf("turning it back on: %+v %v", got, err)
	}
}

func TestDaysAwayNeitherCountNorBreakAStreak(t *testing.T) {
	e := func(days ...string) []Entry {
		var out []Entry
		for _, d := range days {
			out = append(out, Entry{Day: d})
		}
		return out
	}
	away := func(from, to string) func(string) bool {
		return func(d string) bool { return d >= from && d <= to }
	}
	// Two days of entries, three days away, then today with nothing yet: the run is the two days, not lost.
	if n := streak(e("2026-12-16", "2026-12-17"), "2026-12-21", away("2026-12-18", "2026-12-20")); n != 2 {
		t.Fatalf("a trip does not break the run: %d", n)
	}
	// Today is itself an away day.
	if n := streak(e("2026-12-16", "2026-12-17"), "2026-12-19", away("2026-12-18", "2026-12-22")); n != 2 {
		t.Fatalf("away today keeps the run: %d", n)
	}
	// Without being away the same gap ends it.
	if n := streak(e("2026-12-16", "2026-12-17"), "2026-12-21", nil); n != 0 {
		t.Fatalf("unexcused days end the run: %d", n)
	}
	// An entry on an away day still counts.
	if n := streak(e("2026-12-17", "2026-12-18"), "2026-12-19", away("2026-12-18", "2026-12-18")); n != 2 {
		t.Fatalf("an entry made while away counts: %d", n)
	}
}
