package chores

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// rota makes a daily 09:00 UTC chore with the given mode and settings.
func (f *fx) rota(t *testing.T, title string, in Settings) string {
	t.Helper()
	task, err := f.t.Create(t.Context(), f.jules, tasks.CreateInput{Title: title, Recurrence: &tasks.Recurrence{Rule: "FREQ=DAILY"}, ChangeID: "r-" + title, Audience: &everyone})
	if err != nil {
		t.Fatal(err)
	}
	in.Zone, in.Start, in.Rule = "UTC", "2026-12-20T09:00:00", "FREQ=DAILY"
	if in.DueAfterMin == 0 {
		in.DueAfterMin = 10 * 24 * 60 // long enough that nothing is missed while a test runs several days
	}
	if _, err := f.c.Configure(t.Context(), f.jules, task.ID, in); err != nil {
		t.Fatalf("configure: %v", err)
	}
	return task.ID
}

// days runs the clock forward day by day and returns who each occurrence went to.
func (f *fx) days(t *testing.T, id string, n int) []string {
	t.Helper()
	for d := 0; d < n; d++ {
		f.tick(t, at(9, 30).Add(time.Duration(d)*24*time.Hour))
	}
	rows, err := f.db.Query(`SELECT assignee FROM chore_occurrences WHERE chore_id = ? ORDER BY starts_at`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		rows.Scan(&a)
		out = append(out, a)
	}
	return out
}

func (f *fx) names(list []string) []string {
	m := map[string]string{f.julesMem: "jules", f.robinMem: "robin", f.caseyMem: "casey", "": "-"}
	var out []string
	for _, x := range list {
		out = append(out, m[x])
	}
	return out
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRotationCyclesInTheCustomOrder(t *testing.T) {
	f, _ := newFx(t)
	id := f.rota(t, "Dishes", Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem, f.julesMem}, SkipUnavailable: true})
	got := f.names(f.days(t, id, 4))
	if want := []string{"robin", "casey", "jules", "robin"}; !eq(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWeightsGiveSomeoneMoreTurns(t *testing.T) {
	f, _ := newFx(t)
	id := f.rota(t, "Dishes", Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem}, Weights: map[string]int{f.robinMem: 2}, SkipUnavailable: true})
	got := f.names(f.days(t, id, 6))
	if want := []string{"robin", "casey", "robin", "robin", "casey", "robin"}; !eq(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestAbsenceSkipsAMemberForThoseDaysOnly(t *testing.T) {
	f, ctx := newFx(t)
	id := f.rota(t, "Dishes", Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem, f.julesMem}, SkipUnavailable: true})
	if _, err := f.c.AddAbsence(ctx, f.casey, f.caseyMem, "2026-12-21", "2026-12-21", "flu"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child recorded an absence: %v", err)
	}
	if _, err := f.c.AddAbsence(ctx, f.jules, f.caseyMem, "2026-12-21", "2026-12-21", "flu"); err != nil {
		t.Fatal(err)
	}
	got := f.names(f.days(t, id, 4))
	// Day 2 was Casey's turn: she is away, so Jules does it; the turn carries on.
	if want := []string{"robin", "jules", "robin", "casey"}; !eq(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestAbsenceIsIgnoredWhenTheChoreDoesNotSkip(t *testing.T) {
	f, ctx := newFx(t)
	id := f.rota(t, "Dishes", Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem}})
	f.c.AddAbsence(ctx, f.jules, f.caseyMem, "2026-12-21", "2026-12-21", "")
	if got := f.names(f.days(t, id, 2)); !eq(got, []string{"robin", "casey"}) {
		t.Fatalf("got %v", got)
	}
}

func TestEveryoneAwayLeavesItOpenToAnyone(t *testing.T) {
	f, ctx := newFx(t)
	id := f.rota(t, "Dishes", Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem}, SkipUnavailable: true})
	for _, m := range []string{f.robinMem, f.caseyMem} {
		f.c.AddAbsence(ctx, f.jules, m, "2026-12-20", "2026-12-22", "trip")
	}
	got := f.names(f.days(t, id, 1))
	if !eq(got, []string{"-"}) {
		t.Fatalf("got %v, want nobody named", got)
	}
}

// The turn passes when the person whose turn it was has done it; an undone
// completion gives the turn back.
func TestTurnAdvancesOnCompletionAndUndoGivesItBack(t *testing.T) {
	f, ctx := newFx(t)
	id := f.rota(t, "Bins", Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem}, Advance: "completion", SkipUnavailable: true})
	got := f.names(f.days(t, id, 2))
	if !eq(got, []string{"robin", "robin"}) {
		t.Fatalf("an undone chore moved on: %v", got)
	}
	var first Occurrence
	for _, o := range f.open(t, f.jules) {
		if o.Key == "2026-12-20T09:00:00" {
			first = o
		}
	}
	if _, err := f.c.Complete(ctx, f.robin, first.ID, CompleteInput{ChangeID: "x"}); err != nil {
		t.Fatal(err)
	}
	f.tick(t, at(9, 30).Add(48*time.Hour))
	if got := f.names(assignees(t, f, id)); !eq(got, []string{"robin", "robin", "casey"}) {
		t.Fatalf("after completion: %v", got)
	}
	if _, err := f.c.Undo(ctx, f.robin, first.ID); err != nil {
		t.Fatal(err)
	}
	f.tick(t, at(9, 30).Add(72*time.Hour))
	if got := f.names(assignees(t, f, id)); !eq(got, []string{"robin", "robin", "casey", "robin"}) {
		t.Fatalf("after undo: %v", got)
	}
}

func assignees(t *testing.T, f *fx, id string) []string {
	rows, err := f.db.Query(`SELECT assignee FROM chore_occurrences WHERE chore_id = ? ORDER BY starts_at`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		rows.Scan(&a)
		out = append(out, a)
	}
	return out
}

// QA-CHORES: a one-time substitute gets the credit and the rotation order is untouched.
func TestSubstituteGetsTheCreditWithoutChangingTheRotation(t *testing.T) {
	f, ctx := newFx(t)
	id := f.rota(t, "Dishes", Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem, f.julesMem}, SkipUnavailable: true})
	if err := f.c.Substitute(ctx, f.casey, id, "2026-12-21T09:00:00", f.julesMem); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child set a substitute: %v", err)
	}
	if err := f.c.Substitute(ctx, f.jules, id, "2026-12-21T09:00:00", f.julesMem); err != nil {
		t.Fatal(err)
	}
	got := f.names(f.days(t, id, 3))
	if want := []string{"robin", "jules", "jules"}; !eq(got, want) {
		t.Fatalf("got %v want %v (the substitute covers day 2, then it is Jules's own turn)", got, want)
	}
	var day2 Occurrence
	for _, o := range f.open(t, f.jules) {
		if o.Key == "2026-12-21T09:00:00" {
			day2 = o
		}
	}
	if day2.SubstituteFor != f.caseyMem {
		t.Fatalf("the occurrence does not say whose turn it was: %+v", day2)
	}
	done, err := f.c.Complete(ctx, f.jules, day2.ID, CompleteInput{ChangeID: "s1"})
	if err != nil || done.Completion.Performers[0] != f.julesMem {
		t.Fatalf("credit: %+v %v", done.Completion, err)
	}
	// Taking the substitute back on a completed occurrence is refused.
	if err := f.c.Substitute(ctx, f.jules, id, "2026-12-21T09:00:00", ""); !errors.Is(err, ErrBad) {
		t.Fatalf("changed a completed occurrence: %v", err)
	}
	// An open one can be handed over and handed back.
	var day3 Occurrence
	for _, o := range f.open(t, f.jules) {
		if o.Key == "2026-12-22T09:00:00" {
			day3 = o
		}
	}
	if err := f.c.Substitute(ctx, f.jules, id, day3.Key, f.robinMem); err != nil {
		t.Fatal(err)
	}
	if g, _ := f.c.Get(ctx, f.jules, day3.ID); g.Assignee != f.robinMem || g.SubstituteFor != f.julesMem {
		t.Fatalf("after hand-over: %+v", g)
	}
	if err := f.c.Substitute(ctx, f.jules, id, day3.Key, ""); err != nil {
		t.Fatal(err)
	}
	if g, _ := f.c.Get(ctx, f.jules, day3.ID); g.Assignee != f.julesMem || g.SubstituteFor != "" {
		t.Fatalf("after handing back: %+v", g)
	}
}

func TestSubstituteIsRefusedForSharedChores(t *testing.T) {
	f, ctx := newFx(t)
	id, _ := f.daily(t, "Mow", ModeShared, nil)
	if err := f.c.Substitute(ctx, f.jules, id, "2026-12-21T09:00:00", f.robinMem); !errors.Is(err, ErrBad) {
		t.Fatalf("got %v", err)
	}
}

func TestRandomIsRepeatableAndSpreadAndSkipsTheAbsent(t *testing.T) {
	f, ctx := newFx(t)
	id := f.rota(t, "Surprise", Settings{Mode: ModeRandom, Members: []string{f.robinMem, f.caseyMem, f.julesMem}, SkipUnavailable: true})
	f.c.AddAbsence(ctx, f.jules, f.julesMem, "2026-12-20", "2027-01-30", "away")
	got := f.days(t, id, 20)
	seen := map[string]bool{}
	for _, g := range got {
		seen[g] = true
		if g == f.julesMem || g == "" {
			t.Fatalf("assigned %q, who is away or nobody", g)
		}
	}
	if len(seen) != 2 {
		t.Fatalf("20 random picks hit %d people, want both of the two available", len(seen))
	}
	// Running the handler again changes nothing (same occurrences, same people).
	f.tick(t, at(9, 30).Add(19*24*time.Hour))
	if again := assignees(t, f, id); !eq(again, got) {
		t.Fatalf("a repeat changed the picks")
	}
}

// The preview shows what will happen, and what happens is what it showed.
func TestPreviewMatchesWhatIsMade(t *testing.T) {
	f, ctx := newFx(t)
	id := f.rota(t, "Dishes", Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem, f.julesMem}, SkipUnavailable: true})
	f.c.AddAbsence(ctx, f.jules, f.robinMem, "2026-12-23", "2026-12-23", "")
	if err := f.c.Substitute(ctx, f.jules, id, "2026-12-22T09:00:00", f.robinMem); err != nil {
		t.Fatal(err)
	}
	prev, err := f.c.Preview(ctx, f.jules, id, 5)
	if err != nil || len(prev) != 5 {
		t.Fatalf("preview: %v %v", prev, err)
	}
	if prev[2].Source != SourceSubstitute {
		t.Fatalf("the third entry should be the substitute: %+v", prev[2])
	}
	if _, err := f.c.Preview(ctx, f.jules, id, 0); !errors.Is(err, ErrBad) {
		t.Fatalf("count 0: %v", err)
	}
	var want []string
	for _, p := range prev {
		want = append(want, p.Assignee)
	}
	// Previewing changed nothing.
	if pos := f.pos(t, id); pos != 0 {
		t.Fatalf("preview moved the turn to %d", pos)
	}
	got := f.days(t, id, 5)
	if !eq(got, want) {
		t.Fatalf("made %v, previewed %v", f.names(got), f.names(want))
	}
}

func (f *fx) pos(t *testing.T, id string) int {
	var p int
	if err := f.db.QueryRow(`SELECT rotation_pos FROM chore_settings WHERE chore_id = ?`, id).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRotationSettingsAreChecked(t *testing.T) {
	f, ctx := newFx(t)
	task, _ := f.t.Create(ctx, f.jules, tasks.CreateInput{Title: "Bins", Recurrence: &tasks.Recurrence{Rule: "FREQ=DAILY"}, ChangeID: "b", Audience: &everyone})
	base := Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem}, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY", Advance: "schedule"}
	cases := map[string]func(*Settings){
		"nobody in it":       func(s *Settings) { s.Members = nil },
		"bad advance":        func(s *Settings) { s.Advance = "sometimes" },
		"weight too big":     func(s *Settings) { s.Weights = map[string]int{f.robinMem: 11} },
		"weight for a guest": func(s *Settings) { s.Weights = map[string]int{f.julesMem: 2} },
	}
	for name, mod := range cases {
		in := base
		mod(&in)
		if _, err := f.c.Configure(ctx, f.jules, task.ID, in); !errors.Is(err, ErrBad) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPreviewTurnsFollowsTheOrderWithoutMovingTheTurn(t *testing.T) {
	f, ctx := newFx(t)
	id := f.rota(t, "Cooking", Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem, f.julesMem}, SkipUnavailable: true})
	got, err := f.c.PreviewTurns(ctx, f.robin, id, []string{"2026-12-22", "2026-12-23", "2026-12-24", "2026-12-25"})
	if err != nil || !eq(f.names(got), []string{"robin", "casey", "jules", "robin"}) {
		t.Fatalf("the order for four days: %v %v", f.names(got), err)
	}
	again, _ := f.c.PreviewTurns(ctx, f.robin, id, []string{"2026-12-22"})
	if !eq(f.names(again), []string{"robin"}) {
		t.Fatalf("a preview does not move the turn: %v", f.names(again))
	}
	if _, err := f.c.PreviewTurns(ctx, f.robin, "no-such-chore", nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown chore: %v", err)
	}
}

func TestTheReasonForAnAbsenceIsSeenOnlyByThePersonAndPeopleWhoSetThem(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.AddAbsence(ctx, f.jules, f.caseyMem, "2026-12-21", "2026-12-22", "flu"); err != nil {
		t.Fatal(err)
	}
	reason := func(a Actor) (string, int) {
		l, err := f.c.Absences(ctx, a)
		if err != nil || len(l) != 1 {
			t.Fatalf("absences: %+v %v", l, err)
		}
		return l[0].Reason, len(l)
	}
	if r, _ := reason(f.casey); r != "flu" {
		t.Fatalf("the person sees their own reason: %q", r)
	}
	if r, _ := reason(f.jules); r != "flu" {
		t.Fatalf("someone who sets absences sees it: %q", r)
	}
	// Someone else's absence: Casey (a child, no assign grant) sees the dates but not why.
	if _, err := f.c.AddAbsence(ctx, f.jules, f.robinMem, "2026-12-24", "2026-12-26", "custody week"); err != nil {
		t.Fatal(err)
	}
	l, err := f.c.Absences(ctx, f.casey)
	if err != nil || len(l) != 2 {
		t.Fatalf("absences: %+v %v", l, err)
	}
	for _, x := range l {
		if x.MemberID == f.robinMem && (x.Reason != "" || x.From != "2026-12-24") {
			t.Fatalf("a child sees the dates of an adult's absence but not the reason: %+v", x)
		}
	}
}

func TestComingBackEarlyEndsTheTimeAwayFromThatDayOnly(t *testing.T) {
	f, ctx := newFx(t)
	ab, err := f.c.AddAbsence(ctx, f.jules, f.caseyMem, "2026-12-20", "2026-12-26", "trip")
	if err != nil {
		t.Fatal(err)
	}
	other, err := f.c.AddAbsence(ctx, f.jules, f.robinMem, "2026-12-24", "2026-12-26", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.ReturnEarly(ctx, f.casey, other.ID, "2026-12-25"); err == nil {
		t.Fatal("a person without the grant ended someone else's time away")
	}
	_ = f.c.RemoveAbsence(ctx, f.jules, other.ID)
	until := func() string {
		l, _ := f.c.Absences(ctx, f.jules)
		if len(l) == 0 {
			return ""
		}
		return l[0].Until
	}
	if err := f.c.ReturnEarly(ctx, f.casey, ab.ID, "2026-12-23"); err != nil {
		t.Fatalf("the person may come back: %v", err)
	}
	if got := until(); got != "2026-12-22" {
		t.Fatalf("until %q, want the day before they came back", got)
	}
	if err := f.c.ReturnEarly(ctx, f.jules, ab.ID, "2026-12-30"); err == nil {
		t.Fatal("a time away that already ended cannot end again")
	}
	if err := f.c.ReturnEarly(ctx, f.jules, ab.ID, "bad"); err == nil {
		t.Fatal("a bad date is refused")
	}
	// Back on or before the first day: it never happened.
	if err := f.c.ReturnEarly(ctx, f.jules, ab.ID, "2026-12-19"); err != nil {
		t.Fatal(err)
	}
	if until() != "" {
		t.Fatal("an absence that had not started is taken back")
	}
}

func TestHouseholdAwaySetsEveryoneAwayExceptThoseListed(t *testing.T) {
	f, ctx := newFx(t)
	n, err := f.c.AwayHousehold(ctx, f.jules, "2026-12-24", "2026-12-28", "holiday", []string{f.caseyMem})
	if err != nil || n < 1 {
		t.Fatalf("household away: %d %v", n, err)
	}
	l, _ := f.c.Absences(ctx, f.jules)
	if len(l) != n {
		t.Fatalf("one absence each: %d vs %d", len(l), n)
	}
	for _, x := range l {
		if x.MemberID == f.caseyMem {
			t.Fatal("a person who was left out is away")
		}
	}
	if _, err := f.c.AwayHousehold(ctx, f.casey, "2026-12-24", "2026-12-28", "", nil); err == nil {
		t.Fatal("a person without the grant set the household away")
	}
	if _, err := f.c.AwayHousehold(ctx, f.jules, "2026-12-28", "2026-12-24", "", nil); err == nil {
		t.Fatal("dates the wrong way round are refused")
	}
}

func (f *fx) kindsOfDay(t *testing.T, names ...string) {
	t.Helper()
	for _, id := range names {
		if _, err := f.db.Exec(`INSERT INTO day_profiles (id, group_id, name, name_key, color, created_by, created_at) VALUES (?, ?, ?, ?, '#3366aa', ?, '2026-12-20T00:00:00Z')`, id, f.group, id, id, f.julesMem); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fx) statuses(t *testing.T, id string) []string {
	t.Helper()
	rows, err := f.db.Query(`SELECT status FROM chore_occurrences WHERE chore_id = ? ORDER BY starts_at`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

func TestAChoreLimitedToAKindOfDayPassesOverPeopleWhoseDayDoesNotFitAndNeverCountsAgainstThem(t *testing.T) {
	f, _ := newFx(t)
	f.kindsOfDay(t, "dp_school", "dp_sick")
	// Casey is on a sick day on 21 December; everyone else is on a school day.
	f.c.Kind = func(_ context.Context, _, subject, date string) (string, string, error) {
		if subject == f.caseyMem && date == "2026-12-21" {
			return "dp_sick", f.julesMem, nil
		}
		return "dp_school", f.julesMem, nil
	}
	id := f.rota(t, "Dishes", Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem, f.julesMem}, ExceptKinds: []string{"dp_sick"}})
	got := f.names(f.days(t, id, 4))
	// Day 2 was Casey's turn: her day does not fit, so Jules does it, like an absence; the turn carries on.
	if want := []string{"robin", "jules", "robin", "casey"}; !eq(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWhenNobodysDayFitsTheOccurrenceIsSkippedWithANoteAndTheTurnDoesNotMove(t *testing.T) {
	f, _ := newFx(t)
	f.kindsOfDay(t, "dp_school", "dp_holiday")
	f.c.Kind = func(_ context.Context, _, _, date string) (string, string, error) {
		if date == "2026-12-21" {
			return "dp_holiday", f.julesMem, nil
		}
		return "dp_school", f.julesMem, nil
	}
	id := f.rota(t, "Lunch boxes", Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem}, OnlyKinds: []string{"dp_school"}})
	f.days(t, id, 3)
	if got := f.statuses(t, id); !eq(got, []string{"open", "skipped", "open"}) {
		t.Fatalf("statuses %v", got)
	}
	var note string
	if err := f.db.QueryRow(`SELECT h.note FROM chore_history h JOIN chore_occurrences o ON o.id = h.occurrence_id WHERE o.chore_id = ? AND o.status = 'skipped' AND h.action = 'skipped'`, id).Scan(&note); err != nil || note != SkippedForDay {
		t.Fatalf("the reason is on the occurrence: %q %v", note, err)
	}
	list, err := f.c.List(t.Context(), f.jules, "done", false)
	if err != nil {
		t.Fatal(err)
	}
	var shown string
	for _, o := range list {
		if o.Status == StatusSkipped {
			shown = o.Note
		}
	}
	if shown != "Skipped: nobody was available." || strings.Contains(strings.ToLower(shown), "kind of day") {
		t.Fatalf("the list says why without naming a kind of day: %q", shown)
	}
	// Day 1 Robin, the holiday skipped without moving the turn, day 3 Casey (not Robin again).
	if got := f.names(f.assignees(t, id)); !eq(got, []string{"robin", "-", "casey"}) {
		t.Fatalf("assignees %v", got)
	}
}

func TestAnEssentialChoreIgnoresKindsOfDay(t *testing.T) {
	f, _ := newFx(t)
	f.kindsOfDay(t, "dp_sick")
	f.c.Kind = func(context.Context, string, string, string) (string, string, error) {
		return "dp_sick", f.julesMem, nil
	}
	id := f.rota(t, "Feed the cat", Settings{Mode: ModeRotating, Members: []string{f.robinMem, f.caseyMem}, ExceptKinds: []string{"dp_sick"}, Essential: true})
	f.days(t, id, 2)
	if got := f.statuses(t, id); !eq(got, []string{"open", "open"}) {
		t.Fatalf("an essential chore stopped for a kind of day: %v", got)
	}
}

func (f *fx) assignees(t *testing.T, id string) []string {
	t.Helper()
	rows, err := f.db.Query(`SELECT assignee FROM chore_occurrences WHERE chore_id = ? ORDER BY starts_at`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		rows.Scan(&a)
		out = append(out, a)
	}
	return out
}
