package timers

import (
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

func (f *fx) at(d time.Duration) { *f.now = f.now.Add(d) }

func (f *fx) timer(t *testing.T, a records.Actor, in Input) Timer {
	t.Helper()
	if in.Kind == "" {
		in.Kind = "timer"
	}
	if in.Name == "" {
		in.Name = "Pasta"
	}
	if in.Kind == "timer" && in.DurationSecs == 0 {
		in.DurationSecs = 600
	}
	got, err := f.c.Create(t.Context(), a, in)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestATimerRunsPausesResumesAndEnds(t *testing.T) {
	f, ctx := newFx(t)
	tm := f.timer(t, f.casey, Input{})
	if tm.State != Idle || tm.RemainingSecs != 600 {
		t.Fatalf("new %+v", tm)
	}
	tm, _ = f.c.Act(ctx, f.casey, tm.ID, "start")
	f.at(4 * time.Minute)
	tm, _ = f.c.Act(ctx, f.casey, tm.ID, "pause")
	if tm.State != Paused || tm.RemainingSecs != 360 {
		t.Fatalf("paused %+v", tm)
	}
	f.at(time.Hour) // a paused timer does not run
	tm, _ = f.c.Act(ctx, f.casey, tm.ID, "resume")
	if again, _ := f.c.Act(ctx, f.casey, tm.ID, "resume"); again.EndsAt != tm.EndsAt {
		t.Fatal("resuming twice moved the end")
	}
	f.at(5 * time.Minute)
	if got, _ := f.c.Get(ctx, f.casey, tm.ID); got.State != Running {
		t.Fatalf("ended early: %+v", got)
	}
	f.at(2 * time.Minute)
	got, _ := f.c.Get(ctx, f.casey, tm.ID)
	if got.State != Done || got.FinishedAt == "" {
		t.Fatalf("not done: %+v", got)
	}
	if _, err := f.c.Act(ctx, f.casey, tm.ID, "pause"); !errors.Is(err, ErrState) {
		t.Fatalf("pausing a finished timer: %v", err)
	}
	got, _ = f.c.Act(ctx, f.casey, tm.ID, "reset")
	if got.State != Idle || got.RemainingSecs != 600 {
		t.Fatalf("reset %+v", got)
	}
}

func TestANextTimerStartsTheMomentTheFirstEnds(t *testing.T) {
	f, ctx := newFx(t)
	second := f.timer(t, f.casey, Input{Name: "Rest", DurationSecs: 120})
	first := f.timer(t, f.casey, Input{Name: "Work", DurationSecs: 300, NextID: second.ID})
	if _, err := f.c.Create(ctx, f.casey, Input{Name: "x", Kind: "timer", DurationSecs: 60, NextID: "tm_missing"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a missing next timer: %v", err)
	}
	start := *f.now
	_, _ = f.c.Act(ctx, f.casey, first.ID, "start")
	f.at(10 * time.Minute) // nobody looked for ten minutes
	got, _ := f.c.Get(ctx, f.casey, second.ID)
	if got.State != Done {
		t.Fatalf("the chain should have run through: %+v", got)
	}
	if want := start.Add(7 * time.Minute).UTC().Format(time.RFC3339Nano); got.FinishedAt != want {
		t.Fatalf("second ended at %s, want %s", got.FinishedAt, want)
	}
}

func TestAStopwatchTakesLapsAndSavesAResult(t *testing.T) {
	f, ctx := newFx(t)
	sw := f.timer(t, f.casey, Input{Kind: "stopwatch", Name: "Lap the garden"})
	_, _ = f.c.Act(ctx, f.casey, sw.ID, "start")
	f.at(30 * time.Second)
	sw, _ = f.c.Lap(ctx, f.casey, sw.ID)
	f.at(45 * time.Second)
	sw, _ = f.c.Lap(ctx, f.casey, sw.ID)
	if len(sw.Laps) != 2 || sw.Laps[0].AtMs != 30000 || sw.Laps[1].SplitMs != 45000 || sw.Laps[1].AtMs != 75000 {
		t.Fatalf("laps %+v", sw.Laps)
	}
	f.at(5 * time.Second)
	r, err := f.c.SaveResult(ctx, f.casey, sw.ID, "first go")
	if err != nil || r.TotalMs != 80000 || len(r.Laps) != 2 {
		t.Fatalf("result %+v %v", r, err)
	}
	if list, _ := f.c.Results(ctx, f.casey, sw.ID); len(list) != 1 {
		t.Fatalf("results %v", list)
	}
	if _, err := f.c.Lap(ctx, f.casey, f.timer(t, f.casey, Input{}).ID); !errors.Is(err, ErrState) {
		t.Fatalf("a lap on a timer: %v", err)
	}
	paused, _ := f.c.Act(ctx, f.casey, sw.ID, "pause")
	f.at(time.Hour)
	if paused.State != Paused || paused.ElapsedMs != 80000 {
		t.Fatalf("paused stopwatch %+v", paused)
	}
}

func TestPrivateSharedAndViewOnlyTimers(t *testing.T) {
	f, ctx := newFx(t)
	mine := f.timer(t, f.casey, Input{Name: "Homework", SourceRef: "maths sheet"})
	if list, _ := f.c.List(ctx, f.robin); len(list) != 0 {
		t.Fatalf("a private timer leaked: %v", list)
	}
	if _, err := f.c.Get(ctx, f.robin, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("private read: %v", err)
	}
	if err := f.c.Share(ctx, f.casey, mine.ID, f.robinMem, "view"); err != nil {
		t.Fatal(err)
	}
	seen, err := f.c.Get(ctx, f.robin, mine.ID)
	if err != nil || seen.SourceRef != "" || len(seen.Can) != 1 || seen.Can[0] != "view" {
		t.Fatalf("a view share should hide the source and the controls: %+v %v", seen, err)
	}
	if _, err := f.c.Act(ctx, f.robin, mine.ID, "start"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a viewer started it: %v", err)
	}
	_ = f.c.Share(ctx, f.casey, mine.ID, f.robinMem, "manage")
	if _, err := f.c.Act(ctx, f.robin, mine.ID, "start"); err != nil {
		t.Fatalf("a manager could not start it: %v", err)
	}
	if err := f.c.Share(ctx, f.robin, mine.ID, f.julesMem, "view"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a manager shared on: %v", err)
	}
	_ = f.c.Share(ctx, f.casey, mine.ID, f.robinMem, "")
	if _, err := f.c.Get(ctx, f.robin, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("a removed share still showed")
	}
	// A group timer is seen by everyone and managed by adults.
	if _, err := f.c.Create(ctx, f.casey, Input{Name: "Kitchen", Kind: "timer", DurationSecs: 60, Shared: true}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child made a group timer: %v", err)
	}
	g := f.timer(t, f.robin, Input{Name: "Oven", Shared: true})
	if got, err := f.c.Get(ctx, f.casey, g.ID); err != nil || len(got.Can) != 1 {
		t.Fatalf("a child should only view a group timer: %+v %v", got, err)
	}
	if _, err := f.c.Act(ctx, f.casey, g.ID, "start"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child started a group timer: %v", err)
	}
	if _, err := f.c.Act(ctx, f.jules, g.ID, "start"); err != nil {
		t.Fatalf("an adult could not manage a group timer: %v", err)
	}
}

func TestSwitchingTheToolOffPausesAndOnRestoresWithoutDuplicates(t *testing.T) {
	f, ctx := newFx(t)
	a := f.timer(t, f.casey, Input{Name: "A", DurationSecs: 600})
	b := f.timer(t, f.casey, Input{Name: "B", DurationSecs: 600})
	_, _ = f.c.Act(ctx, f.casey, a.ID, "start")
	_, _ = f.c.Act(ctx, f.casey, b.ID, "start")
	f.at(2 * time.Minute)
	_, _ = f.c.Act(ctx, f.casey, b.ID, "pause") // paused by a person
	if err := f.c.ToolChanged(ctx, f.group, false); err != nil {
		t.Fatal(err)
	}
	f.on = false
	if _, err := f.c.List(ctx, f.casey); !errors.Is(err, ErrOff) {
		t.Fatalf("a switched-off tool answered: %v", err)
	}
	f.at(time.Hour)
	f.on = true
	_ = f.c.ToolChanged(ctx, f.group, true)
	_ = f.c.ToolChanged(ctx, f.group, true) // twice changes nothing
	ga, _ := f.c.Get(ctx, f.casey, a.ID)
	gb, _ := f.c.Get(ctx, f.casey, b.ID)
	if ga.State != Running || ga.RemainingSecs != 480 {
		t.Fatalf("A should have kept its 8 minutes: %+v", ga)
	}
	if gb.State != Paused {
		t.Fatalf("a timer a person paused was restarted: %+v", gb)
	}
	if list, _ := f.c.List(ctx, f.casey); len(list) != 2 {
		t.Fatalf("duplicates or losses: %d", len(list))
	}
}

func TestValidationAndPresets(t *testing.T) {
	f, ctx := newFx(t)
	for _, bad := range []Input{{Name: "", Kind: "timer", DurationSecs: 5}, {Name: "x", Kind: "timer"}, {Name: "x", Kind: "stopwatch", DurationSecs: 5}, {Name: "x", Kind: "other"}} {
		if _, err := f.c.Create(ctx, f.casey, bad); !errors.Is(err, ErrBad) {
			t.Errorf("%+v accepted: %v", bad, err)
		}
	}
	p, err := f.c.SavePreset(ctx, f.casey, "Teeth", 120, "")
	if err != nil || p.DurationSecs != 120 {
		t.Fatalf("preset %+v %v", p, err)
	}
	if list, _ := f.c.Presets(ctx, f.robin); len(list) != 0 {
		t.Fatal("presets are personal")
	}
	if err := f.c.DeletePreset(ctx, f.casey, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.SavePreset(ctx, f.casey, "", 0, ""); !errors.Is(err, ErrBad) {
		t.Fatalf("empty preset: %v", err)
	}
}
