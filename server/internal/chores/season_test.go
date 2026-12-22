package chores

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/rewards"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

func TestInSeason(t *testing.T) {
	cases := []struct {
		from, to, date string
		want           bool
	}{
		{"", "", "2026-03-01", true},
		{"06-01", "08-31", "2026-06-01", true},
		{"06-01", "08-31", "2026-08-31T09:00:00", true},
		{"06-01", "08-31", "2026-12-20", false},
		{"11-01", "02-28", "2026-12-31", true}, // wraps the new year
		{"11-01", "02-28", "2027-01-15", true},
		{"11-01", "02-28", "2027-02-28", true},
		{"11-01", "02-28", "2027-03-01", false},
		{"11-01", "02-28", "2026-10-31", false},
		{"02-29", "02-29", "2028-02-29", true},
	}
	for _, c := range cases {
		if got := InSeason(c.from, c.to, c.date); got != c.want {
			t.Errorf("InSeason(%q,%q,%q) = %v, want %v", c.from, c.to, c.date, got, c.want)
		}
	}
	for _, bad := range []string{"6-1", "13-01", "02-30", "ab-cd", "0601"} {
		if validMD(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func keys(t *testing.T, f *fx) []string {
	t.Helper()
	rows, err := f.db.Query(`SELECT substr(occurrence_key, 1, 10) FROM chore_occurrences ORDER BY occurrence_key`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var k string
		rows.Scan(&k)
		out = append(out, k)
	}
	return out
}

// IDEA-111 acceptance: advance a seasonal chore across the year boundary with one
// device offline; it activates once, in season, and its history survives.
func TestSeasonalChoreAcrossTheYearBoundaryAfterAnOutage(t *testing.T) {
	f, ctx := newFx(t)
	task, _ := f.t.Create(ctx, f.jules, tasks.CreateInput{Title: "Put up the lights", Recurrence: &tasks.Recurrence{Rule: "FREQ=DAILY"}, ChangeID: "s", Audience: &everyone})
	set, err := f.c.Configure(ctx, f.jules, task.ID, Settings{Mode: ModeShared, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY", DueAfterMin: 14400, SeasonFrom: "12-30", SeasonTo: "01-02"})
	if err != nil || set.SeasonFrom != "12-30" {
		t.Fatalf("configure %+v %v", set, err)
	}
	// Nobody ticks for two weeks (the outage); catch-up makes the in-season days once.
	f.tick(t, time.Date(2027, 1, 3, 10, 0, 0, 0, time.UTC))
	want := []string{"2026-12-30", "2026-12-31", "2027-01-01", "2027-01-02"}
	if got := keys(t, f); !reflect.DeepEqual(got, want) {
		t.Fatalf("occurrences %v, want %v", got, want)
	}
	f.tick(t, time.Date(2027, 1, 3, 11, 0, 0, 0, time.UTC)) // a second run changes nothing
	if got := keys(t, f); !reflect.DeepEqual(got, want) {
		t.Fatalf("a second tick made %v", got)
	}
	// Do one, then the season ends: the history is still there.
	occ := f.open(t, f.robin)
	if _, err := f.c.Complete(ctx, f.robin, occ[0].ID, CompleteInput{ChangeID: "x"}); err != nil {
		t.Fatal(err)
	}
	f.tick(t, time.Date(2027, 2, 1, 9, 0, 0, 0, time.UTC))
	if got := keys(t, f); len(got) != 4 {
		t.Fatalf("out of season still made work: %v", got)
	}
	done, _ := f.c.List(ctx, f.robin, "done", false)
	completed := 0
	for _, o := range done {
		if o.Status == StatusCompleted {
			completed++
		}
	}
	if completed != 1 {
		t.Fatalf("history lost: %d completed", completed)
	}
	for _, bad := range []Settings{
		{Mode: ModeShared, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY", SeasonFrom: "06-01"},
		{Mode: ModeShared, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY", SeasonFrom: "13-01", SeasonTo: "02-01"},
		{Mode: ModeShared, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY", EffortWeight: 11},
	} {
		if _, err := f.c.Configure(ctx, f.jules, task.ID, bad); !errors.Is(err, ErrBad) {
			t.Fatalf("accepted %+v: %v", bad, err)
		}
	}
}

func TestWeeklyFairnessViewIsPrivateUnrankedAndHonoursAbsences(t *testing.T) {
	f, ctx := newFx(t)
	f.c.Rewards = &rewards.Service{DB: f.db, Allow: f.c.Allow, Now: f.c.Now}
	mk := func(title string, mins, weight, stars int) {
		task, _ := f.t.Create(ctx, f.jules, tasks.CreateInput{Title: title, Recurrence: &tasks.Recurrence{Rule: "FREQ=DAILY"}, ChangeID: "c-" + title, Audience: &everyone})
		if _, err := f.c.Configure(ctx, f.jules, task.ID, Settings{Mode: ModeShared, Zone: "UTC", Start: "2026-12-21T09:00:00", Rule: "FREQ=DAILY", DueAfterMin: 14400, EffortMin: mins, EffortWeight: weight, Stars: stars}); err != nil {
			t.Fatal(err)
		}
	}
	mk("Dishes", 20, 1, 2)
	mk("Bathroom", 40, 3, 5)
	f.tick(t, time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)) // Monday 21st and Tuesday 22nd
	for _, o := range f.open(t, f.casey) {
		who := f.casey
		if o.Title == "Bathroom" {
			who = f.robin
		}
		if _, err := f.c.Complete(ctx, who, o.ID, CompleteInput{ChangeID: "d-" + o.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.c.Fairness(ctx, f.casey, "", ""); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child saw the fairness view: %v", err)
	}
	if _, err := f.c.AddAbsence(ctx, f.jules, f.robinMem, "2026-12-23", "2026-12-24", "away"); err != nil {
		t.Fatal(err)
	}
	fr, err := f.c.Fairness(ctx, f.jules, "2026-12-23", "count")
	if err != nil || fr.From != "2026-12-21" || fr.To != "2026-12-28" {
		t.Fatalf("week %+v %v", fr, err)
	}
	by := map[string]Share{}
	var order []string
	for _, m := range fr.Members {
		by[m.MemberID] = m
		order = append(order, m.MemberID)
	}
	if !reflect.DeepEqual(order, []string{f.julesMem, f.robinMem, f.caseyMem}) {
		t.Fatalf("members not in join order (no ranking): %v", order)
	}
	if by[f.caseyMem].Completed != 2 || by[f.robinMem].Completed != 2 || by[f.julesMem].Completed != 0 {
		t.Fatalf("completions %+v", by)
	}
	if by[f.robinMem].ExcusedDays != 2 || by[f.robinMem].AvailableDays != 5 || by[f.caseyMem].AvailableDays != 7 {
		t.Fatalf("days %+v", by[f.robinMem])
	}
	for measure, want := range map[string][2]int{"minutes": {40 + 40, 20 + 20}, "weight": {3 + 3, 1 + 1}, "stars": {5 + 5, 2 + 2}} {
		fr, _ := f.c.Fairness(ctx, f.jules, "2026-12-21", measure)
		var got [2]int
		for _, m := range fr.Members {
			switch m.MemberID {
			case f.robinMem:
				got[0] = m.Value
			case f.caseyMem:
				got[1] = m.Value
			}
		}
		if got != want {
			t.Fatalf("%s: robin %d casey %d, want %v", measure, got[0], got[1], want)
		}
	}
	if m, err := f.c.SetFairnessMeasure(ctx, f.jules, "minutes"); err != nil || m != "minutes" {
		t.Fatal(err)
	}
	if fr, _ := f.c.Fairness(ctx, f.jules, "2026-12-21", ""); fr.Measure != "minutes" {
		t.Fatalf("group choice ignored: %s", fr.Measure)
	}
	if _, err := f.c.SetFairnessMeasure(ctx, f.casey, "count"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child set the measure: %v", err)
	}
	if _, err := f.c.Fairness(ctx, f.jules, "", "speed"); !errors.Is(err, ErrBad) {
		t.Fatalf("unknown measure: %v", err)
	}
}
