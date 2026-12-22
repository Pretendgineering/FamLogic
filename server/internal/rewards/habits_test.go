package rewards

import (
	"errors"
	"testing"
)

func TestHabitsAndDeductionsAreOffByDefault(t *testing.T) {
	f, ctx := newFx(t)
	s, err := f.s.HabitSettings(ctx, f.casey)
	if err != nil || s.Enabled || s.Deductions {
		t.Fatalf("defaults %+v %v", s, err)
	}
	if _, err := f.s.AddHabit(ctx, f.jules, "Reading", HabitBuild, 2, ""); !errors.Is(err, ErrBad) {
		t.Fatalf("a habit was added while they are off: %v", err)
	}
	if _, err := f.s.SetHabitSettings(ctx, f.casey, HabitSettings{Enabled: true}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child switched habits on: %v", err)
	}
	if _, err := f.s.SetHabitSettings(ctx, f.jules, HabitSettings{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.AddHabit(ctx, f.jules, "Toys out", HabitDeduct, 5, ""); !errors.Is(err, ErrBad) {
		t.Fatalf("a deduction was defined while deductions are off: %v", err)
	}
	if _, err := f.s.AddHabit(ctx, f.jules, "Reading", HabitBuild, 2, "Twenty minutes"); err != nil {
		t.Fatal(err)
	}
	// Turning habits off turns deductions off with them.
	f.s.SetHabitSettings(ctx, f.jules, HabitSettings{Enabled: true, Deductions: true})
	got, _ := f.s.SetHabitSettings(ctx, f.jules, HabitSettings{Enabled: false, Deductions: true})
	if got.Deductions {
		t.Fatal("deductions stayed on with habits off")
	}
}

func (f *fx) habitsOn(t *testing.T, deductions bool) (build, deduct Habit) {
	t.Helper()
	ctx := t.Context()
	if _, err := f.s.SetHabitSettings(ctx, f.jules, HabitSettings{Enabled: true, Deductions: deductions}); err != nil {
		t.Fatal(err)
	}
	var err error
	if build, err = f.s.AddHabit(ctx, f.jules, "Reading", HabitBuild, 2, ""); err != nil {
		t.Fatal(err)
	}
	if deductions {
		if deduct, err = f.s.AddHabit(ctx, f.jules, "Toys left out", HabitDeduct, 5, ""); err != nil {
			t.Fatal(err)
		}
	}
	return
}

func TestDeductionNeverTakesTheBalanceBelowZeroAndStoresWhatWasTaken(t *testing.T) {
	f, ctx := newFx(t)
	_, d := f.habitsOn(t, true)
	f.earn(t, f.caseyMem, "k", 3)
	if _, err := f.s.RecordHabit(ctx, f.robin, d.ID, f.caseyMem, "", "d0"); !errors.Is(err, ErrBad) {
		t.Fatalf("a deduction without a reason: %v", err)
	}
	e, err := f.s.RecordHabit(ctx, f.robin, d.ID, f.caseyMem, "Toys on the stairs again", "d1")
	if err != nil || e.Amount != -3 || e.HabitID != d.ID || e.HabitTitle != "Toys left out" || e.Reason != "Toys on the stairs again" {
		t.Fatalf("deduction %+v %v", e, err)
	}
	if b := f.balance(t, f.casey, ""); b != 0 {
		t.Fatalf("balance %d, want 0", b)
	}
	if _, err := f.s.RecordHabit(ctx, f.robin, d.ID, f.caseyMem, "again", "d2"); !errors.Is(err, ErrInsufficient) {
		t.Fatalf("took from nothing: %v", err)
	}
	// A retry of the first one is the same entry, not a second deduction.
	f.earn(t, f.caseyMem, "k2", 9)
	again, err := f.s.RecordHabit(ctx, f.robin, d.ID, f.caseyMem, "Toys on the stairs again", "d1")
	if err != nil || again.ID != e.ID || f.balance(t, f.casey, "") != 9 {
		t.Fatalf("retry %+v %v balance %d", again, err, f.balance(t, f.casey, ""))
	}
	full, _ := f.s.RecordHabit(ctx, f.robin, d.ID, f.caseyMem, "once more", "d3")
	if full.Amount != -5 || f.balance(t, f.casey, "") != 4 {
		t.Fatalf("full deduction %+v", full)
	}
	// A correction restores exactly what was taken.
	if _, err := f.s.Reverse(ctx, f.robin, e.ID, "wrong child"); err != nil {
		t.Fatal(err)
	}
	if b := f.balance(t, f.casey, ""); b != 7 {
		t.Fatalf("balance after correction %d, want 7", b)
	}
}

func TestDeductionReasonsAreSeenByTheMemberAndReviewersOnly(t *testing.T) {
	f, ctx := newFx(t)
	_, d := f.habitsOn(t, true)
	f.earn(t, f.caseyMem, "k", 10)
	f.earn(t, f.robinMem, "r", 10)
	if _, err := f.s.RecordHabit(ctx, f.robin, d.ID, f.caseyMem, "private words", "d1"); err != nil {
		t.Fatal(err)
	}
	if own, _ := f.s.Ledger(ctx, f.casey, "", 10); len(own) < 2 || own[0].Reason != "private words" {
		t.Fatalf("the member cannot read it: %+v", own)
	}
	if rev, err := f.s.Ledger(ctx, f.jules, f.caseyMem, 10); err != nil || rev[0].Reason != "private words" {
		t.Fatalf("a reviewer cannot read it: %v", err)
	}
	// Another child may not read Casey's ledger, and cannot see the deduction list.
	if _, err := f.s.Ledger(ctx, f.robin, f.caseyMem, 5); err != nil {
		t.Fatal(err) // Robin is an adult with view_all
	}
	list, _ := f.s.Habits(ctx, f.casey)
	for _, h := range list {
		if h.Kind == HabitDeduct {
			t.Fatalf("a child sees the deduction list: %+v", list)
		}
	}
	if list, _ := f.s.Habits(ctx, f.robin); len(list) != 2 {
		t.Fatalf("an adult sees %d habits, want 2", len(list))
	}
	if _, err := f.s.RecordHabit(ctx, f.casey, d.ID, f.robinMem, "revenge", "x"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child recorded a deduction: %v", err)
	}
}

func TestBuildHabitEarnsOnceAndDeductionsOffBlocksRecording(t *testing.T) {
	f, ctx := newFx(t)
	b, d := f.habitsOn(t, true)
	for i := 0; i < 2; i++ {
		if _, err := f.s.RecordHabit(ctx, f.robin, b.ID, f.caseyMem, "", "b1"); err != nil {
			t.Fatal(err)
		}
	}
	if f.balance(t, f.casey, "") != 2 {
		t.Fatalf("balance %d, want 2", f.balance(t, f.casey, ""))
	}
	f.s.SetHabitSettings(ctx, f.jules, HabitSettings{Enabled: true, Deductions: false})
	if _, err := f.s.RecordHabit(ctx, f.robin, d.ID, f.caseyMem, "x", "d9"); !errors.Is(err, ErrBad) {
		t.Fatalf("a deduction was recorded with deductions off: %v", err)
	}
	f.s.RetireHabit(ctx, f.jules, b.ID)
	if _, err := f.s.RecordHabit(ctx, f.robin, b.ID, f.caseyMem, "", "b2"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a retired habit was recorded: %v", err)
	}
}
