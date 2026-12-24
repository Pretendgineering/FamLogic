package routines

import (
	"context"
	"errors"
	"testing"
	"time"
)

func (f *fx) tick(t *testing.T, at time.Time) {
	t.Helper()
	*f.now = at
	if _, err := f.eng.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func (f *fx) bedtime(t *testing.T, o func(*Routine)) Routine {
	t.Helper()
	in := Routine{Title: "Bedtime", Kind: KindRoutine, Members: []string{f.caseyMem}, Start: "2026-12-20T19:00:00", Zone: "UTC", Rule: "FREQ=DAILY",
		EndsAfterMin: 120, EndWhenDone: true, Steps: []Step{{Text: "Brush teeth"}, {Text: "Pajamas on"}, {Text: "Read a book"}}}
	if o != nil {
		o(&in)
	}
	r, err := f.c.Save(t.Context(), f.robin, in)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestAnAdultSavesARoutineAndAChildCannot(t *testing.T) {
	f, ctx := newFx(t)
	r := f.bedtime(t, nil)
	if len(r.Steps) != 3 || r.Steps[0].Picture != "🪥" || r.Steps[0].ID == "" {
		t.Fatalf("steps %+v", r.Steps)
	}
	if _, err := f.c.Save(ctx, f.casey, Routine{Title: "x", Kind: KindRoutine, Steps: []Step{{Text: "a"}}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child saved a routine: %v", err)
	}
	got, err := f.c.Get(ctx, f.casey, r.ID)
	if err != nil || got.Title != "Bedtime" {
		t.Fatalf("a child could not read the bank: %v", err)
	}
	for _, bad := range []Routine{
		{Title: "", Kind: KindRoutine, Steps: []Step{{Text: "a"}}},
		{Title: "x", Kind: KindRoutine},
		{Title: "x", Kind: KindRoutine, Steps: []Step{{Text: "a", DurationKind: "suggested"}}},
		{Title: "x", Kind: KindReference, Start: "2026-12-20T19:00:00", Zone: "UTC", Members: []string{f.caseyMem}, Steps: []Step{{Text: "a"}}},
		{Title: "x", Kind: KindRoutine, Start: "2026-12-20T19:00:00", Zone: "Nowhere/Land", Members: []string{f.caseyMem}, Steps: []Step{{Text: "a"}}},
		{Title: "x", Kind: KindRoutine, Members: []string{"mem_elsewhere"}, Steps: []Step{{Text: "a"}}},
	} {
		if _, err := f.c.Save(ctx, f.robin, bad); !errors.Is(err, ErrBad) {
			t.Errorf("%+v accepted: %v", bad, err)
		}
	}
}

func TestAScheduledStartMakesOneRunWithItsOwnCopyOfTheSteps(t *testing.T) {
	f, ctx := newFx(t)
	r := f.bedtime(t, nil)
	f.tick(t, time.Date(2026, 12, 20, 19, 5, 0, 0, time.UTC))
	f.tick(t, time.Date(2026, 12, 20, 19, 6, 0, 0, time.UTC)) // a second tick changes nothing
	runs, err := f.c.Runs(ctx, f.casey, false, true)
	if err != nil || len(runs) != 1 || len(runs[0].Steps) != 3 || runs[0].Source != SourceScheduled || runs[0].EndsAt != "2026-12-20T21:00:00Z" {
		t.Fatalf("runs %+v %v", runs, err)
	}
	// Editing the routine changes later runs, never this one.
	r.Steps = append(r.Steps[:1], Step{Text: "Lights out"})
	if _, err := f.c.Save(ctx, f.robin, r); err != nil {
		t.Fatal(err)
	}
	got, _ := f.c.GetRun(ctx, f.casey, runs[0].ID)
	if len(got.Steps) != 3 || got.Steps[1].Text != "Pajamas on" {
		t.Fatalf("an edit changed a run in progress: %+v", got.Steps)
	}
	// Someone else cannot see the child's run unless they may assign.
	if rs, _ := f.c.Runs(ctx, f.jules, false, true); len(rs) != 0 {
		t.Fatalf("jules saw casey's runs without asking: %v", rs)
	}
	if rs, err := f.c.Runs(ctx, f.robin, true, true); err != nil || len(rs) != 1 {
		t.Fatalf("an adult could not see the group's runs: %v %v", rs, err)
	}
	if _, err := f.c.Runs(ctx, f.casey, true, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child listed everyone's runs: %v", err)
	}
}

func TestStepsAreTickedOnceAndTheRunEndsWhenDone(t *testing.T) {
	f, ctx := newFx(t)
	f.bedtime(t, nil)
	f.tick(t, time.Date(2026, 12, 20, 19, 1, 0, 0, time.UTC))
	run := mustOne(t, f)
	for i := 0; i < 3; i++ {
		got, err := f.c.CompleteStep(ctx, f.casey, run.ID, 0)
		if err != nil || got.Steps[0].DoneBy != f.caseyMem {
			t.Fatalf("tick %d: %+v %v", i, got, err)
		}
	}
	if _, err := f.c.CompleteStep(ctx, f.casey, run.ID, 9); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a missing step: %v", err)
	}
	if _, err := f.c.CompleteStep(ctx, f.jules, run.ID, 1); err != nil {
		t.Fatalf("an adult could not tick for a child: %v", err)
	}
	got, _ := f.c.CompleteStep(ctx, f.casey, run.ID, 2)
	if !got.Complete || got.CloseReason != EndAllDone || got.ClosedAt == "" {
		t.Fatalf("not closed when done: %+v", got)
	}
	if _, err := f.c.UndoStep(ctx, f.casey, run.ID, 2); !errors.Is(err, ErrClosed) {
		t.Fatalf("changed a closed run: %v", err)
	}
}

func TestAnUnfinishedRunEndsWithNoPenaltyAndTheNextOneStartsClear(t *testing.T) {
	f, ctx := newFx(t)
	f.bedtime(t, func(r *Routine) { r.Carryover = true })
	f.tick(t, time.Date(2026, 12, 20, 19, 1, 0, 0, time.UTC))
	run := mustOne(t, f)
	if _, err := f.c.CompleteStep(ctx, f.casey, run.ID, 0); err != nil {
		t.Fatal(err)
	}
	*f.now = time.Date(2026, 12, 20, 21, 30, 0, 0, time.UTC) // past the end; read sweeps
	got, err := f.c.GetRun(ctx, f.casey, run.ID)
	if err != nil || got.CloseReason != EndScheduled || got.Complete {
		t.Fatalf("scheduled end: %+v %v", got, err)
	}
	if got.Steps[1].DoneAt != "" || got.Steps[0].DoneAt == "" {
		t.Fatalf("the end changed steps: %+v", got.Steps)
	}
	f.tick(t, time.Date(2026, 12, 21, 19, 1, 0, 0, time.UTC))
	next, _ := f.c.Runs(ctx, f.casey, false, true)
	if len(next) != 1 || next[0].ID == run.ID {
		t.Fatalf("next run %+v", next)
	}
	for i, st := range next[0].Steps {
		if st.DoneAt != "" {
			t.Fatalf("step %d was not clear", i)
		}
		if want := i > 0; st.MissedBefore != want {
			t.Fatalf("step %d missedBefore %v", i, st.MissedBefore)
		}
	}
	old, _ := f.c.GetRun(ctx, f.casey, run.ID)
	if old.Steps[0].DoneAt == "" {
		t.Fatal("yesterday's progress was lost")
	}
}

func TestAnotherRoutineOnceLeavesTheOriginalRunAlone(t *testing.T) {
	f, ctx := newFx(t)
	f.bedtime(t, nil)
	f.tick(t, time.Date(2026, 12, 20, 19, 1, 0, 0, time.UTC))
	run := mustOne(t, f)
	if _, err := f.c.CompleteStep(ctx, f.casey, run.ID, 0); err != nil {
		t.Fatal(err)
	}
	other := f.bedtime(t, func(r *Routine) { r.Title = "Quick wind down"; r.Start, r.Zone, r.Rule, r.Members = "", "", "", nil })
	once, err := f.c.Start(ctx, f.casey, other.ID, "", true)
	if err != nil || once.Source != SourceOnce || once.MemberID != f.caseyMem {
		t.Fatalf("once %+v %v", once, err)
	}
	orig, _ := f.c.GetRun(ctx, f.casey, run.ID)
	if orig.ClosedAt != "" || orig.Steps[0].DoneAt == "" {
		t.Fatalf("the original changed: %+v", orig)
	}
	if _, err := f.c.Start(ctx, f.casey, other.ID, f.robinMem, false); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child started a run for someone else: %v", err)
	}
	ref := f.bedtime(t, func(r *Routine) { r.Kind = KindReference; r.Start, r.Zone, r.Rule, r.Members = "", "", "", nil })
	if _, err := f.c.Start(ctx, f.casey, ref.ID, "", false); !errors.Is(err, ErrBad) {
		t.Fatalf("a reference was run: %v", err)
	}
	ended, _ := f.c.End(ctx, f.casey, once.ID)
	if ended.CloseReason != EndManual || ended.Complete {
		t.Fatalf("ending by hand: %+v", ended)
	}
}

func TestAChildAsksForMoreTimeAndAnAdultGivesIt(t *testing.T) {
	f, ctx := newFx(t)
	f.bedtime(t, func(r *Routine) { r.Guided = true; r.Steps[0].DurationKind, r.Steps[0].DurationSecs = "suggested", 120 })
	f.tick(t, time.Date(2026, 12, 20, 19, 1, 0, 0, time.UTC))
	run := mustOne(t, f)
	h, err := f.c.RequestHelp(ctx, f.casey, run.ID, 0, "more_time")
	if err != nil || h.Kind != "more_time" {
		t.Fatalf("ask %+v %v", h, err)
	}
	again, _ := f.c.RequestHelp(ctx, f.casey, run.ID, 0, "more_time")
	if again.ID != h.ID {
		t.Fatal("a repeat made a second request")
	}
	if _, err := f.c.RequestHelp(ctx, f.casey, run.ID, 0, "bogus"); !errors.Is(err, ErrBad) {
		t.Fatalf("bogus kind: %v", err)
	}
	if _, err := f.c.OpenHelp(ctx, f.casey); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child read the help queue: %v", err)
	}
	list, _ := f.c.OpenHelp(ctx, f.robin)
	if len(list) != 1 {
		t.Fatalf("queue %v", list)
	}
	if _, err := f.c.AnswerHelp(ctx, f.casey, h.ID, 60); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child answered: %v", err)
	}
	if _, err := f.c.AnswerHelp(ctx, f.robin, h.ID, 5000); !errors.Is(err, ErrBad) {
		t.Fatalf("too much time: %v", err)
	}
	if _, err := f.c.AnswerHelp(ctx, f.robin, h.ID, 90); err != nil {
		t.Fatal(err)
	}
	got, _ := f.c.GetRun(ctx, f.casey, run.ID)
	if got.Steps[0].ExtraSecs != 90 || got.Steps[0].DoneAt != "" || len(got.Help) != 0 {
		t.Fatalf("after the answer: %+v", got)
	}
	if list, _ := f.c.OpenHelp(ctx, f.robin); len(list) != 0 {
		t.Fatalf("answered request still waiting: %v", list)
	}
}

func TestBankingStopsNewRunsButKeepsHistory(t *testing.T) {
	f, ctx := newFx(t)
	r := f.bedtime(t, nil)
	f.tick(t, time.Date(2026, 12, 20, 19, 1, 0, 0, time.UTC))
	if err := f.c.Retire(ctx, f.robin, r.ID); err != nil {
		t.Fatal(err)
	}
	f.tick(t, time.Date(2026, 12, 21, 19, 1, 0, 0, time.UTC))
	all, _ := f.c.Runs(ctx, f.robin, true, false)
	if len(all) != 1 {
		t.Fatalf("a banked routine started a run: %d", len(all))
	}
	if l, _ := f.c.List(ctx, f.robin, false); len(l) != 0 {
		t.Fatal("banked routine still listed")
	}
	if l, _ := f.c.List(ctx, f.robin, true); len(l) != 1 || !l[0].Retired {
		t.Fatal("banked routine lost")
	}
}

func TestPictures(t *testing.T) {
	for in, want := range map[string]string{"Brush teeth": "🪥", "🎒 Pack the bag": "🎒", "Feed the cat": "🐈", "Do a cartwheel": ""} {
		if got := PictureFor(in); got != want {
			t.Errorf("PictureFor(%q) = %q, want %q", in, got, want)
		}
	}
}

func mustOne(t *testing.T, f *fx) Run {
	t.Helper()
	runs, err := f.c.Runs(t.Context(), f.casey, false, true)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs %+v %v", runs, err)
	}
	return runs[0]
}

func TestAScheduledStartSkipsSomeoneWhoIsAwayButAHandStartStillWorks(t *testing.T) {
	f, ctx := newFx(t)
	f.c.Away = func(_ context.Context, _, member string, _ time.Time) bool { return member == f.caseyMem }
	r := f.bedtime(t, nil)
	f.tick(t, time.Date(2026, 12, 20, 19, 5, 0, 0, time.UTC))
	runs, err := f.c.Runs(ctx, f.robin, true, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range runs {
		if x.MemberID == f.caseyMem {
			t.Fatalf("a routine did not start for the person who is away: %+v", x)
		}
	}
	if _, err := f.c.Start(ctx, f.robin, r.ID, f.caseyMem, false); err != nil {
		t.Fatalf("starting it by hand still works: %v", err)
	}
}

func TestAnEssentialRoutineStillStartsForSomeoneWhoIsAwayAndASaveWithoutTheFlagKeepsIt(t *testing.T) {
	f, ctx := newFx(t)
	f.c.Away = func(context.Context, string, string, time.Time) bool { return true }
	r := f.bedtime(t, nil)
	r.Essential = true
	r, err := f.c.Save(ctx, f.robin, r)
	if err != nil {
		t.Fatal(err)
	}
	// A client that does not know the flag saves again without it: the choice stays.
	r.Essential = false
	r.KeepEssential = true
	if r, err = f.c.Save(ctx, f.robin, r); err != nil || !r.Essential {
		t.Fatalf("essential kept across a save that did not say: %+v %v", r.Essential, err)
	}
	f.tick(t, time.Date(2026, 12, 20, 19, 5, 0, 0, time.UTC))
	runs, err := f.c.Runs(ctx, f.robin, true, true)
	if err != nil || len(runs) == 0 {
		t.Fatalf("an essential routine started for someone away: %d %v", len(runs), err)
	}
}

func TestARoutineLimitedToAKindOfDayStartsOnlyOnThatKind(t *testing.T) {
	f, ctx := newFx(t)
	for _, id := range []string{"dp_school", "dp_sick"} {
		if _, err := f.db.Exec(`INSERT INTO day_profiles (id, group_id, name, name_key, color, created_by, created_at) VALUES (?, ?, ?, ?, 'blue', ?, '2026-12-20T00:00:00Z')`, id, f.group, id, id, f.julesMem); err != nil {
			t.Fatal(err)
		}
	}
	kind := "dp_school"
	f.c.Kind = func(context.Context, string, string, string) (string, string, error) { return kind, f.julesMem, nil }
	if _, err := f.c.Save(ctx, f.robin, Routine{Title: "x", Kind: KindRoutine, Members: []string{f.caseyMem}, OnlyKinds: []string{"dp_nope"}, Steps: []Step{{Text: "a"}}}); !errors.Is(err, ErrBad) {
		t.Fatalf("a kind that is not in the group is refused: %v", err)
	}
	r := f.bedtime(t, func(r *Routine) { r.OnlyKinds = []string{"dp_school"} })
	if len(r.OnlyKinds) != 1 || len(r.ExceptKinds) != 0 {
		t.Fatalf("lists round-trip: %+v %+v", r.OnlyKinds, r.ExceptKinds)
	}
	count := func() int {
		runs, err := f.c.Runs(ctx, f.casey, false, true)
		if err != nil {
			t.Fatal(err)
		}
		return len(runs)
	}
	kind = "dp_sick"
	f.tick(t, time.Date(2026, 12, 20, 19, 5, 0, 0, time.UTC))
	if count() != 0 {
		t.Fatal("a routine for school days started on a sick day")
	}
	kind = "dp_school"
	f.tick(t, time.Date(2026, 12, 21, 19, 5, 0, 0, time.UTC))
	if count() != 1 {
		t.Fatal("it did not start on a school day")
	}
	// A save that leaves the lists out keeps them, and an essential routine ignores them.
	r.KeepKinds = true
	r.OnlyKinds = nil
	if r, _ = f.c.Save(ctx, f.robin, r); len(r.OnlyKinds) != 1 {
		t.Fatalf("lists kept across a save that did not say: %+v", r.OnlyKinds)
	}
	if !(Routine{Essential: true, OnlyKinds: []string{"dp_school"}}).followsDay("dp_sick") {
		t.Fatal("an essential routine never stops for a kind of day")
	}
	if (Routine{ExceptKinds: []string{"dp_sick"}}).followsDay("dp_sick") || !(Routine{ExceptKinds: []string{"dp_sick"}}).followsDay("") {
		t.Fatal("except keeps it off that kind only")
	}
}

func TestFinishingEveryStepTellsTheDoneHookOnce(t *testing.T) {
	f, ctx := newFx(t)
	var told []string
	f.c.Done = func(_ context.Context, group, member, routine, run string, _ time.Time) error {
		told = append(told, group+"|"+member+"|"+run)
		return errors.New("a failing hook never stops a person ticking")
	}
	f.bedtime(t, nil)
	f.tick(t, time.Date(2026, 12, 20, 19, 1, 0, 0, time.UTC))
	run := mustOne(t, f)
	for i := 0; i < 3; i++ {
		if _, err := f.c.CompleteStep(ctx, f.casey, run.ID, i); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		if i < 2 && len(told) != 0 {
			t.Fatalf("told before the last step: %v", told)
		}
	}
	if len(told) != 1 || told[0] != f.group+"|"+f.caseyMem+"|"+run.ID {
		t.Fatalf("hook calls: %v", told)
	}
}
