package thereabouts

import (
	"errors"
	"testing"
	"time"
)

func TestTheMonthViewShowsOnlyWhatEachDayWouldShowThatViewer(t *testing.T) {
	f, ctx := newFx(t)
	set := on(f, f.robinMem, f.julesMem)
	set.History, set.HistoryViewers = true, []string{f.robinMem}
	if _, err := f.c.SetSettings(ctx, f.casey, set); err != nil {
		t.Fatal(err)
	}
	month := f.now.Format("2006-01")
	day := f.now.Format("2006-01-02")
	f.c.Report(ctx, f.casey, spot)
	*f.now = f.now.Add(time.Minute)
	f.c.Report(ctx, f.casey, Position{Lat: spot.Lat + 0.01, Lng: spot.Lng, AccuracyM: 8})

	mine, err := f.c.Days(ctx, f.casey, f.caseyMem, month)
	if err != nil || len(mine) != 1 || mine[0].Day != day || mine[0].Points != 2 {
		t.Fatalf("the owner sees the one day with readings: %+v %v", mine, err)
	}
	if mine[0].DistanceM < 1100 || mine[0].DistanceM > 1120 || mine[0].DistanceM%10 != 0 {
		t.Fatalf("about 1.1 km, to the nearest ten metres: %d", mine[0].DistanceM)
	}
	seen, err := f.c.Days(ctx, f.robin, f.caseyMem, month)
	if err != nil || len(seen) != 1 || seen[0].Points != 2 || seen[0].Stays != 0 {
		t.Fatalf("a granted viewer sees the day, with no stays at a blurred share: %+v %v", seen, err)
	}
	// Live-only access, an unknown person and a viewer who no longer sees Casey are all the same answer as one day.
	if _, err := f.c.Days(ctx, f.jules, f.caseyMem, month); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no history grant, no calendar: %v", err)
	}
	if _, err := f.c.Days(ctx, f.jules, "mem_nobody", month); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown person: %v", err)
	}
	set.Viewers = []string{f.julesMem}
	f.c.SetSettings(ctx, f.casey, set)
	if _, err := f.c.Days(ctx, f.robin, f.caseyMem, month); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a grant does not outlive the audience: %v", err)
	}
	if _, err := f.c.Days(ctx, f.casey, f.caseyMem, "next month"); !errors.Is(err, ErrBad) {
		t.Fatalf("the month is checked: %v", err)
	}
	other := f.now.AddDate(0, 2, 0).Format("2006-01")
	if none, err := f.c.Days(ctx, f.casey, f.caseyMem, other); err != nil || len(none) != 0 {
		t.Fatalf("a month with nothing is empty: %+v %v", none, err)
	}
}

func TestTheMonthViewCountsStaysOnlyForWhoMaySeeThem(t *testing.T) {
	f, ctx, day := visitFx(t)
	set := on(f, f.robinMem)
	set.History, set.HistoryViewers, set.Precision = true, []string{f.robinMem}, Exact
	if _, err := f.c.SetSettings(ctx, f.casey, set); err != nil {
		t.Fatal(err)
	}
	f.c.Report(ctx, f.casey, spot)
	if err := f.c.RecordVisit(ctx, f.casey, f.caseyMem, "pl_home", "arrive", inland); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(45 * time.Minute)
	if err := f.c.RecordVisit(ctx, f.casey, f.caseyMem, "pl_home", "leave", inland); err != nil {
		t.Fatal(err)
	}
	month := day[:7]
	for _, who := range []struct {
		name string
		a    func() ([]Day, error)
	}{
		{"owner", func() ([]Day, error) { return f.c.Days(ctx, f.casey, f.caseyMem, month) }},
		{"granted viewer", func() ([]Day, error) { return f.c.Days(ctx, f.robin, f.caseyMem, month) }},
	} {
		got, err := who.a()
		if err != nil || len(got) != 1 || got[0].Stays != 1 || got[0].PlaceMinute != 45 {
			t.Fatalf("%s sees one stay of 45 minutes: %+v %v", who.name, got, err)
		}
	}
}
