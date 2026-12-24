package progress

import (
	"errors"
	"testing"
	"time"
)

func f64(v float64) *float64 { return &v }

func tru() *bool { b := true; return &b }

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

// A goal shared with chosen people exists only for them: not for the rest of the group, and not for a Group
// Admin who is not one of them.
func TestAGoalSharedWithChosenPeopleIsNotTheGroupsAndNotAnAdminsAsSuch(t *testing.T) {
	f, ctx := newFx(t)
	g, err := f.c.Create(ctx, f.robin, Input{Name: "Camp savings", Unit: "$", Kind: KindCount, Target: f64(200),
		With: []Share{{Member: f.caseyMem, CanAdd: true}}, Milestones: []Milestone{{Label: "Halfway", At: 100}, {Label: "Tents", At: 150}}})
	if err != nil || g.Audience != "private" || len(g.SharedWith) != 1 || len(g.Milestones) != 2 {
		t.Fatalf("made: %+v %v", g, err)
	}
	if _, err := f.c.Get(ctx, f.jules, g.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a Group Admin who is not named read the goal: %v", err)
	}
	if l, _ := f.c.List(ctx, f.jules); len(l) != 0 {
		t.Fatalf("the admin's list shows it: %d", len(l))
	}
	seen, err := f.c.Get(ctx, f.casey, g.ID)
	if err != nil || !seen.CanAdd || seen.CanEdit {
		t.Fatalf("the person it is shared with adds but does not edit: %+v %v", seen, err)
	}
	if l, _ := f.c.List(ctx, f.casey); len(l) != 1 {
		t.Fatalf("the shared person's list: %d", len(l))
	}
	if _, err := f.c.Update(ctx, f.casey, g.ID, Input{Name: "Mine now", Kind: KindCount}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a contributor changed the goal: %v", err)
	}
	if err := f.c.Archive(ctx, f.casey, g.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a contributor archived the goal: %v", err)
	}
	g, _ = f.c.AddEntry(ctx, f.casey, g.ID, "", 120, "")
	if g.Current != 120 || !g.Milestones[0].Reached || g.Milestones[1].Reached {
		t.Fatalf("milestones: %+v", g.Milestones)
	}
	// Without the breakdown, other people's entries do not say who made them, and no one's total is shown.
	owner, _ := f.c.Get(ctx, f.robin, g.ID)
	if len(owner.Contributions) != 0 || owner.Entries[0].By == "" {
		t.Fatalf("the maker sees who added and no breakdown: %+v", owner)
	}
	if _, err := f.c.AddEntry(ctx, f.robin, g.ID, "", 10, ""); err != nil {
		t.Fatal(err)
	}
	seen, _ = f.c.Get(ctx, f.casey, g.ID)
	for _, e := range seen.Entries {
		if e.Value == 10 && e.By != "" {
			t.Fatalf("someone else's entry names its maker: %+v", e)
		}
	}
	// A contributor can remove their own entry, not the maker's.
	var mine, theirs string
	for _, e := range seen.Entries {
		if e.Value == 120 {
			mine = e.ID
		} else {
			theirs = e.ID
		}
	}
	if _, err := f.c.RemoveEntry(ctx, f.casey, g.ID, theirs); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removed someone else's entry: %v", err)
	}
	if _, err := f.c.RemoveEntry(ctx, f.casey, g.ID, mine); err != nil {
		t.Fatalf("removing their own: %v", err)
	}
	// Sharing a goal needs the right to share; a teenager's own tracker stays theirs.
	if _, err := f.c.Create(ctx, f.casey, Input{Name: "Mine", Kind: KindCount, With: []Share{{Member: f.robinMem}}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child shared a goal: %v", err)
	}
	// Sharing with someone outside the group, or with oneself, is refused.
	if _, err := f.c.Create(ctx, f.robin, Input{Name: "Odd", Kind: KindCount, With: []Share{{Member: "m_nobody"}}}); !errors.Is(err, ErrBad) {
		t.Fatalf("shared with a stranger: %v", err)
	}
	if _, err := f.c.Create(ctx, f.robin, Input{Name: "Odd", Kind: KindCount, With: []Share{{Member: f.robinMem}}}); !errors.Is(err, ErrBad) {
		t.Fatalf("shared with oneself: %v", err)
	}
}

// A group goal can take contributions from every member, with an optional breakdown that is never ranked.
func TestAGroupGoalTakesContributionsFromMembersAndTheBreakdownIsOptionalAndUnranked(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.Create(ctx, f.robin, Input{Name: "Odd", Kind: KindCount, Contribute: "members"}); !errors.Is(err, ErrBad) {
		t.Fatalf("contributions from members on a private goal: %v", err)
	}
	g, err := f.c.Create(ctx, f.robin, Input{Name: "Family reading", Unit: "min", Kind: KindCount, Target: f64(600), Shared: true, Contribute: "members"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.AddEntry(ctx, f.casey, g.ID, "", 30, ""); err != nil {
		t.Fatalf("a child adds to a goal that takes members' contributions: %v", err)
	}
	if _, err := f.c.AddEntry(ctx, f.jules, g.ID, "", 90, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Update(ctx, f.casey, g.ID, Input{Name: "x", Kind: KindCount, Shared: true}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child changed the goal: %v", err)
	}
	seen, _ := f.c.Get(ctx, f.casey, g.ID)
	if len(seen.Contributions) != 0 {
		t.Fatalf("totals shown with the breakdown off: %+v", seen.Contributions)
	}
	for _, e := range seen.Entries {
		if e.Value == 90 && e.By != "" {
			t.Fatalf("the admin's entry names them to a child: %+v", e)
		}
	}
	g, err = f.c.Update(ctx, f.robin, g.ID, Input{Name: "Family reading", Unit: "min", Kind: KindCount, Target: f64(600), Contribute: "members", Breakdown: tru()})
	if err != nil || !g.Breakdown || len(g.Contributions) != 2 {
		t.Fatalf("breakdown on: %+v %v", g, err)
	}
	// In a fixed order by person, never by amount.
	if g.Contributions[0].Member > g.Contributions[1].Member {
		t.Fatalf("contributions are ordered by amount or at random: %+v", g.Contributions)
	}
	if _, err := f.c.Create(ctx, f.robin, Input{Name: "Score", Kind: KindLevel, Shared: true, Breakdown: tru()}); !errors.Is(err, ErrBad) {
		t.Fatalf("a breakdown on a level: %v", err)
	}
}

// An update from a client that does not know about shared goals leaves the shares, milestones and contribution
// setting as they are; an empty list clears them.
func TestAnOlderClientsUpdateKeepsTheSharedGoalSettings(t *testing.T) {
	f, ctx := newFx(t)
	g, err := f.c.Create(ctx, f.robin, Input{Name: "Camp savings", Kind: KindCount, Target: f64(200), With: []Share{{Member: f.caseyMem, CanAdd: true}}, Milestones: []Milestone{{Label: "Halfway", At: 100}}})
	if err != nil {
		t.Fatal(err)
	}
	g, err = f.c.Update(ctx, f.robin, g.ID, Input{Name: "Camp savings 2", Kind: KindCount, Target: f64(250)})
	if err != nil || len(g.SharedWith) != 1 || len(g.Milestones) != 1 || g.Name != "Camp savings 2" {
		t.Fatalf("an update that did not mention them lost them: %+v %v", g, err)
	}
	g, err = f.c.Update(ctx, f.robin, g.ID, Input{Name: "Camp savings 2", Kind: KindCount, With: []Share{}, Milestones: []Milestone{}})
	if err != nil || len(g.SharedWith) != 0 || len(g.Milestones) != 0 {
		t.Fatalf("empty lists clear them: %+v %v", g, err)
	}
	if _, err := f.c.Get(ctx, f.casey, g.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a person it is no longer shared with still reads it: %v", err)
	}
}

func TestACountFollowsOneOfItsOwnersRoutinesAndEachRunCountsOnce(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.db.Exec(`INSERT INTO routines (id, group_id, title, kind, members, created_by, created_at, updated_at) VALUES ('rt_bed', ?, 'Bedtime', 'routine', '[]', ?, ?, ?)`, f.group, f.julesMem, f.now.Format(time.RFC3339), f.now.Format(time.RFC3339)); err != nil {
		t.Fatalf("routine fixture: %v", err)
	}
	rt := "rt_bed"
	in := Input{Name: "Bedtimes", Unit: "nights", Kind: KindCount, Routine: &rt}
	tr, err := f.c.Create(ctx, f.casey, in)
	if err != nil || tr.Routine != "rt_bed" {
		t.Fatalf("create: %+v %v", tr, err)
	}
	bad := "rt_missing"
	if _, err := f.c.Create(ctx, f.casey, Input{Name: "x", Kind: KindCount, Routine: &bad}); !errors.Is(err, ErrBad) {
		t.Fatalf("a routine that is not there: %v", err)
	}
	if _, err := f.c.Create(ctx, f.casey, Input{Name: "x", Kind: KindLevel, Routine: &rt}); !errors.Is(err, ErrBad) {
		t.Fatalf("a level cannot follow a routine: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := f.c.RoutineDone(ctx, f.group, f.caseyMem, "rt_bed", "run1", *f.now); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.c.RoutineDone(ctx, f.group, f.robinMem, "rt_bed", "run2", *f.now); err != nil {
		t.Fatal(err)
	}
	got, _ := f.c.Get(ctx, f.casey, tr.ID)
	if got.Current != 1 || got.Streak != 1 {
		t.Fatalf("one run counts once and only for its owner: %+v", got)
	}
	// Leaving the field out of an update keeps the link; an empty string unlinks.
	if up, err := f.c.Update(ctx, f.casey, tr.ID, Input{Name: "Bedtimes", Unit: "nights", Kind: KindCount}); err != nil || up.Routine != "rt_bed" {
		t.Fatalf("an older client's update dropped the link: %+v %v", up, err)
	}
	none := ""
	if up, err := f.c.Update(ctx, f.casey, tr.ID, Input{Name: "Bedtimes", Unit: "nights", Kind: KindCount, Routine: &none}); err != nil || up.Routine != "" {
		t.Fatalf("unlink: %+v %v", up, err)
	}
}

func TestACountFollowsAChoreAndUndoingTakesItAway(t *testing.T) {
	f, ctx := newFx(t)
	stamp := f.now.Format(time.RFC3339)
	if _, err := f.db.Exec(`INSERT INTO chore_settings (chore_id, group_id, mode, members, zone, start, rule, created_by, created_at, updated_at) VALUES ('ch_dish', ?, 'fixed', '[]', 'UTC', ?, '', ?, ?, ?)`, f.group, stamp, f.julesMem, stamp, stamp); err != nil {
		t.Fatalf("chore fixture: %v", err)
	}
	ch, rt := "ch_dish", "rt_x"
	tr, err := f.c.Create(ctx, f.casey, Input{Name: "Dishes", Unit: "times", Kind: KindCount, Chore: &ch})
	if err != nil || tr.Chore != "ch_dish" {
		t.Fatalf("create: %+v %v", tr, err)
	}
	if _, err := f.c.Create(ctx, f.casey, Input{Name: "x", Kind: KindCount, Chore: &ch, Routine: &rt}); !errors.Is(err, ErrBad) {
		t.Fatalf("a routine and a chore together: %v", err)
	}
	gone := "ch_gone"
	if _, err := f.c.Create(ctx, f.casey, Input{Name: "x", Kind: KindCount, Chore: &gone}); !errors.Is(err, ErrBad) {
		t.Fatalf("a chore that is not there: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := f.c.ChoreDone(ctx, f.group, f.caseyMem, "ch_dish", "cc1", *f.now); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.c.ChoreDone(ctx, f.group, f.robinMem, "ch_dish", "cc1", *f.now); err != nil {
		t.Fatal(err)
	}
	got, _ := f.c.Get(ctx, f.casey, tr.ID)
	if got.Current != 1 {
		t.Fatalf("one completion counts once and only for its performer: %+v", got)
	}
	if err := f.c.ChoreUndone(ctx, "cc1"); err != nil {
		t.Fatal(err)
	}
	if got, _ = f.c.Get(ctx, f.casey, tr.ID); got.Current != 0 {
		t.Fatalf("undo left it: %+v", got)
	}
	if up, err := f.c.Update(ctx, f.casey, tr.ID, Input{Name: "Dishes", Kind: KindCount}); err != nil || up.Chore != "ch_dish" {
		t.Fatalf("an older client's update dropped the link: %+v %v", up, err)
	}
}
