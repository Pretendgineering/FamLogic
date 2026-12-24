package chores

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// A daily 09:00 UTC chore, created and configured by Jules for the whole group.
func (f *fx) daily(t *testing.T, title, mode string, members []string) (string, Settings) {
	t.Helper()
	ctx := t.Context()
	rec := &tasks.Recurrence{Rule: "FREQ=DAILY"}
	task, err := f.t.Create(ctx, f.jules, tasks.CreateInput{Title: title, Recurrence: rec, ChangeID: "c-" + title,
		Audience: &everyone})
	if err != nil {
		t.Fatal(err)
	}
	set, err := f.c.Configure(ctx, f.jules, task.ID, Settings{Mode: mode, Members: members, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY"})
	if err != nil {
		t.Fatalf("configure %s: %v", mode, err)
	}
	return task.ID, set
}

// tick moves the clock and lets the engine make what has come due.
func (f *fx) tick(t *testing.T, to time.Time) {
	t.Helper()
	*f.now = to
	if _, err := f.eng.Tick(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func (f *fx) open(t *testing.T, a Actor) []Occurrence {
	t.Helper()
	list, err := f.c.List(t.Context(), a, "open", false)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func at(h, m int) time.Time { return time.Date(2026, 12, 20, h, m, 0, 0, time.UTC) }

func TestConfigureMakesAChoreAndOccurrences(t *testing.T) {
	f, ctx := newFx(t)
	id, set := f.daily(t, "Feed the cat", ModeShared, nil)
	if set.Mode != ModeShared || set.DueAfterMin != 1440 {
		t.Fatalf("settings %+v", set)
	}
	task, _ := f.t.Get(ctx, f.jules, id)
	if task.Kind != tasks.KindChore {
		t.Fatalf("the task is a %s, want chore", task.Kind)
	}
	f.tick(t, at(8, 0))
	if n := len(f.open(t, f.jules)); n != 0 {
		t.Fatalf("%d occurrences before the first start", n)
	}
	f.tick(t, at(9, 30))
	if n := len(f.open(t, f.robin)); n != 1 {
		t.Fatalf("%d occurrences after the first start, want 1", n)
	}
	// Ticking again never makes it twice.
	f.tick(t, at(9, 40))
	if n := len(f.open(t, f.robin)); n != 1 {
		t.Fatalf("%d occurrences after a second tick", n)
	}
}

func TestOnlyAdultsConfigure(t *testing.T) {
	f, ctx := newFx(t)
	task, _ := f.t.Create(ctx, f.jules, tasks.CreateInput{Title: "Bins", Recurrence: &tasks.Recurrence{Rule: "FREQ=WEEKLY"}, ChangeID: "c1", Audience: &everyone})
	in := Settings{Mode: ModeShared, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=WEEKLY"}
	if _, err := f.c.Configure(ctx, f.casey, task.ID, in); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child configured a chore: %v", err)
	}
}

// QA-CHORES, first bullet: the same occurrence from two devices, a replay and
// one undo leave one completion that counts, and the chore carries on.
func TestCompleteTwiceFromTwoDevicesReplayAndUndo(t *testing.T) {
	f, ctx := newFx(t)
	f.daily(t, "Dishes", ModeShared, nil)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.robin)[0]
	// Phone and tablet send different change ids; the phone replays its own.
	r1, err := f.c.Complete(ctx, f.robin, occ.ID, CompleteInput{ChangeID: "phone-1", Note: "all done"})
	if err != nil || r1.Status != StatusCompleted || r1.Completion == nil {
		t.Fatalf("first completion: %+v %v", r1, err)
	}
	r2, err := f.c.Complete(ctx, f.robin, occ.ID, CompleteInput{ChangeID: "tablet-1"})
	if err != nil || r2.Completion.ID != r1.Completion.ID {
		t.Fatalf("second device made a second completion: %+v %v", r2.Completion, err)
	}
	if _, err := f.c.Complete(ctx, f.robin, occ.ID, CompleteInput{ChangeID: "phone-1"}); err != nil {
		t.Fatalf("replay failed: %v", err)
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM chore_completions WHERE occurrence_id = ?`, occ.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("%d completions stored, want 1", n)
	}
	// Undo once; undoing again is harmless.
	u, err := f.c.Undo(ctx, f.robin, occ.ID)
	if err != nil || u.Status != StatusOpen || u.Completion != nil {
		t.Fatalf("undo: %+v %v", u, err)
	}
	if _, err := f.c.Undo(ctx, f.robin, occ.ID); err != nil {
		t.Fatalf("second undo: %v", err)
	}
	// A replay of the old request must not bring the completion back.
	back, err := f.c.Complete(ctx, f.robin, occ.ID, CompleteInput{ChangeID: "phone-1"})
	if err != nil || back.Status != StatusOpen {
		t.Fatalf("a replay revived an undone completion: %+v %v", back, err)
	}
	// A fresh request does complete it again, and only one counts.
	again, err := f.c.Complete(ctx, f.robin, occ.ID, CompleteInput{ChangeID: "phone-2"})
	if err != nil || again.Status != StatusCompleted {
		t.Fatalf("complete after undo: %+v %v", again, err)
	}
	f.db.QueryRow(`SELECT COUNT(*) FROM chore_completions WHERE occurrence_id = ? AND undone_at IS NULL`, occ.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("%d counting completions, want 1", n)
	}
	// The next day's occurrence still exists.
	f.tick(t, at(9, 30).Add(24*time.Hour))
	if got := len(f.open(t, f.robin)); got != 1 {
		t.Fatalf("%d open after the next day, want 1", got)
	}
	e, _ := f.c.Get(ctx, f.robin, occ.ID)
	if len(e.History) < 4 {
		t.Fatalf("history %+v", e.History)
	}
}

func TestSharedChoreTakenByTheFirst(t *testing.T) {
	f, ctx := newFx(t)
	f.daily(t, "Mow", ModeShared, nil)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.robin)[0]
	if _, err := f.c.Complete(ctx, f.robin, occ.ID, CompleteInput{ChangeID: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Complete(ctx, f.jules, occ.ID, CompleteInput{ChangeID: "b"}); !errors.Is(err, ErrTaken) {
		t.Fatalf("a second person completed a shared chore: %v", err)
	}
}

func TestFixedAndIndividualBelongToTheirPeople(t *testing.T) {
	f, ctx := newFx(t)
	f.daily(t, "Make the bed", ModeIndividual, []string{f.caseyMem, f.robinMem})
	f.tick(t, at(9, 30))
	list := f.open(t, f.jules)
	if len(list) != 2 {
		t.Fatalf("%d copies, want one per person", len(list))
	}
	var caseys Occurrence
	for _, o := range list {
		if o.Assignee == f.caseyMem {
			caseys = o
		}
	}
	// Robin cannot do Casey's copy; an adult may record it for Casey.
	if _, err := f.c.Complete(ctx, f.robin, caseys.ID, CompleteInput{ChangeID: "r1"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("Robin did Casey's copy as herself: %v", err)
	}
	done, err := f.c.Complete(ctx, f.robin, caseys.ID, CompleteInput{ChangeID: "r2", Performers: []string{f.caseyMem}})
	if err != nil || !done.Completion.OnBehalf || done.Completion.Performers[0] != f.caseyMem {
		t.Fatalf("on behalf: %+v %v", done.Completion, err)
	}
	// Casey cannot record for anyone else.
	robins := f.open(t, f.casey)
	if len(robins) != 1 {
		t.Fatalf("%d left", len(robins))
	}
	if _, err := f.c.Complete(ctx, f.casey, robins[0].ID, CompleteInput{ChangeID: "c1", Performers: []string{f.robinMem}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child recorded for an adult: %v", err)
	}
	mine, _ := f.c.List(ctx, f.casey, "open", true)
	if len(mine) != 0 {
		t.Fatalf("Casey has %d left of her own", len(mine))
	}
}

func TestCollaborativeCreditsEveryone(t *testing.T) {
	f, ctx := newFx(t)
	f.daily(t, "Clean the garage", ModeCollaborative, nil)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.jules)[0]
	done, err := f.c.Complete(ctx, f.jules, occ.ID, CompleteInput{ChangeID: "g1", Performers: []string{f.julesMem, f.robinMem, f.caseyMem}})
	if err != nil || len(done.Completion.Performers) != 3 {
		t.Fatalf("collaborative: %+v %v", done.Completion, err)
	}
}

func TestMissedSkippedAndTheWindow(t *testing.T) {
	f, ctx := newFx(t)
	id, _ := f.daily(t, "Water plants", ModeOpen, nil)
	_ = id
	f.tick(t, at(9, 30))
	occ := f.open(t, f.robin)[0]
	// Skip needs the assign grant.
	if _, err := f.c.Skip(ctx, f.casey, occ.ID, "no"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child skipped: %v", err)
	}
	// Past its deadline an open occurrence is missed, and can no longer be done.
	f.tick(t, at(9, 30).Add(25*time.Hour))
	got, err := f.c.Get(ctx, f.robin, occ.ID)
	if err != nil || got.Status != StatusMissed {
		t.Fatalf("status %q %v, want missed", got.Status, err)
	}
	if _, err := f.c.Complete(ctx, f.robin, occ.ID, CompleteInput{ChangeID: "late"}); !errors.Is(err, ErrClosed) {
		t.Fatalf("completed a missed chore: %v", err)
	}
	// A new day's occurrence can be skipped; skipping twice is harmless; a skip
	// is its own state, not a miss.
	next := f.open(t, f.robin)[0]
	sk, err := f.c.Skip(ctx, f.robin, next.ID, "away")
	if err != nil || sk.Status != StatusSkipped {
		t.Fatalf("skip: %+v %v", sk, err)
	}
	if _, err := f.c.Skip(ctx, f.robin, next.ID, "away"); err != nil {
		t.Fatalf("second skip: %v", err)
	}
	f.tick(t, at(9, 30).Add(80*time.Hour))
	if g, _ := f.c.Get(ctx, f.robin, next.ID); g.Status != StatusSkipped {
		t.Fatalf("a skipped chore became %s", g.Status)
	}
	done, _ := f.c.List(ctx, f.robin, "done", false)
	if len(done) < 2 {
		t.Fatalf("%d in done", len(done))
	}
}

func TestOpensBeforeItsStart(t *testing.T) {
	f, ctx := newFx(t)
	task, _ := f.t.Create(ctx, f.jules, tasks.CreateInput{Title: "Lunch box", Recurrence: &tasks.Recurrence{Rule: "FREQ=DAILY"}, ChangeID: "lb", Audience: &everyone})
	if _, err := f.c.Configure(ctx, f.jules, task.ID, Settings{Mode: ModeShared, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY", OpensBeforeMin: 0}); err != nil {
		t.Fatal(err)
	}
	f.tick(t, at(9, 1))
	occ := f.open(t, f.jules)[0]
	// Move the clock back to before it opened (as a stale device would see it).
	*f.now = at(8, 0)
	if _, err := f.c.Complete(ctx, f.jules, occ.ID, CompleteInput{ChangeID: "early"}); !errors.Is(err, ErrNotYet) {
		t.Fatalf("done before it opened: %v", err)
	}
}

func TestPrivateAndDeletedChoresStayOutOfOtherLists(t *testing.T) {
	f, ctx := newFx(t)
	task, _ := f.t.Create(ctx, f.jules, tasks.CreateInput{Title: "Secret errand", Recurrence: &tasks.Recurrence{Rule: "FREQ=DAILY"}, ChangeID: "se"})
	if _, err := f.c.Configure(ctx, f.jules, task.ID, Settings{Mode: ModeShared, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY"}); err != nil {
		t.Fatal(err)
	}
	f.tick(t, at(9, 30))
	if n := len(f.open(t, f.robin)); n != 0 {
		t.Fatalf("Robin sees %d of Jules's private chores", n)
	}
	occ := f.open(t, f.jules)[0]
	if _, err := f.c.Get(ctx, f.robin, occ.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Robin opened a private occurrence: %v", err)
	}
	// Deleting the chore stops new occurrences.
	if err := f.t.Delete(ctx, f.jules, task.ID); err != nil {
		t.Fatal(err)
	}
	f.tick(t, at(9, 30).Add(48*time.Hour))
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM chore_occurrences WHERE chore_id = ?`, task.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("%d occurrences, a deleted chore made more", n)
	}
}

func TestRetireStopsNewOccurrencesAndKeepsHistory(t *testing.T) {
	f, ctx := newFx(t)
	id, _ := f.daily(t, "Vacuum", ModeShared, nil)
	f.tick(t, at(9, 30))
	if err := f.c.Retire(ctx, f.jules, id); err != nil {
		t.Fatal(err)
	}
	if err := f.c.Retire(ctx, f.jules, id); err != nil {
		t.Fatalf("second retire: %v", err)
	}
	f.tick(t, at(9, 30).Add(72*time.Hour))
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM chore_occurrences WHERE chore_id = ?`, id).Scan(&n)
	if n != 1 {
		t.Fatalf("%d occurrences after retiring, want the 1 from before", n)
	}
	if s, _ := f.c.Settings(ctx, f.jules, id); !s.Retired {
		t.Fatal("not retired")
	}
}

// TIME-01: across the spring-forward gap a 02:30 chore still happens once a day.
func TestTime01AcrossTheClockChange(t *testing.T) {
	f, ctx := newFx(t)
	*f.now = time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC)
	task, _ := f.t.Create(ctx, f.jules, tasks.CreateInput{Title: "Early check", Recurrence: &tasks.Recurrence{Rule: "FREQ=DAILY"}, ChangeID: "ec", Audience: &everyone})
	if _, err := f.c.Configure(ctx, f.jules, task.ID, Settings{Mode: ModeShared, Zone: "America/New_York", Start: "2026-03-06T02:30:00", Rule: "FREQ=DAILY"}); err != nil {
		t.Fatal(err)
	}
	f.tick(t, time.Date(2026, 3, 11, 12, 0, 0, 0, time.UTC))
	rows, err := f.db.Query(`SELECT starts_at FROM chore_occurrences WHERE chore_id = ? ORDER BY starts_at`, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var s string
		rows.Scan(&s)
		got = append(got, s)
	}
	// 6, 7 (EST, 07:30Z), 8 (gap: runs once after it, 07:30Z), 9, 10, 11 (EDT, 06:30Z).
	if len(got) != 6 {
		t.Fatalf("%d occurrences %v, want one per day for 6 days", len(got), got)
	}
	if got[2] != "2026-03-08T07:30:00Z" {
		t.Fatalf("the day of the gap started at %s, want 07:30Z", got[2])
	}
}

// Two requests that arrive at the same moment produce one completion, not two.
func TestSimultaneousCompletionsMakeOne(t *testing.T) {
	f, ctx := newFx(t)
	f.daily(t, "Bins out", ModeShared, nil)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.robin)[0]
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			who := f.robin
			if i%2 == 1 {
				who = f.jules
			}
			_, errs[i] = f.c.Complete(ctx, who, occ.ID, CompleteInput{ChangeID: fmt.Sprintf("race-%d", i)})
		}()
	}
	wg.Wait()
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM chore_completions WHERE occurrence_id = ? AND undone_at IS NULL`, occ.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("%d counting completions, want 1 (errors %v)", n, errs)
	}
	for _, e := range errs {
		if e != nil && !errors.Is(e, ErrTaken) {
			t.Fatalf("unexpected error %v", e)
		}
	}
}

func TestTheDoneAndUndoneHooksFireOncePerCompletionAndNeverBlockIt(t *testing.T) {
	f, ctx := newFx(t)
	var done, undone []string
	f.c.Done = func(_ context.Context, group, member, choreID, cid string, _ time.Time) error {
		done = append(done, member+"|"+cid)
		return errors.New("a failing hook never stops a completion")
	}
	f.c.Undone = func(_ context.Context, cid string) error {
		undone = append(undone, cid)
		return errors.New("nor an undo")
	}
	f.daily(t, "Dishes", ModeShared, nil)
	f.tick(t, at(9, 30))
	occ := f.open(t, f.robin)[0]
	r1, err := f.c.Complete(ctx, f.robin, occ.ID, CompleteInput{ChangeID: "phone-1"})
	if err != nil || r1.Status != StatusCompleted {
		t.Fatalf("completion: %+v %v", r1, err)
	}
	for _, id := range []string{"phone-1", "tablet-1"} {
		if _, err := f.c.Complete(ctx, f.robin, occ.ID, CompleteInput{ChangeID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if len(done) != 1 || done[0] != f.robinMem+"|"+r1.Completion.ID {
		t.Fatalf("done hook: %v", done)
	}
	if _, err := f.c.Undo(ctx, f.robin, occ.ID); err != nil {
		t.Fatal(err)
	}
	if len(undone) != 1 || undone[0] != r1.Completion.ID {
		t.Fatalf("undone hook: %v", undone)
	}
}

func TestMakeNowMakesTheOccurrenceOnce(t *testing.T) {
	f, ctx := newFx(t)
	id, _ := f.daily(t, "Water the plants", ModeShared, nil)
	start := at(9, 30)
	for range 2 {
		if err := f.c.MakeNow(ctx, f.jules.GroupID, id, start); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(f.open(t, f.robin)); n != 1 {
		t.Fatalf("%d occurrences after making it twice, want 1", n)
	}
}
