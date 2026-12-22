package calendar

import (
	"context"
	"testing"
	"time"
)

type fakeDates struct {
	byMember map[string][]SignificantDate
	asked    []string
}

func (f *fakeDates) SignificantDates(_ context.Context, _ string, viewer string) ([]SignificantDate, error) {
	f.asked = append(f.asked, viewer)
	return f.byMember[viewer], nil
}

func TestBirthdaysShowOnlyWhatTheSourceGivesThisViewerAndCannotBeEdited(t *testing.T) {
	f, ctx := newFx(t)
	robinM, _ := f.c.membership(ctx, f.robin)
	year := 2014
	src := &fakeDates{byMember: map[string][]SignificantDate{
		robinM: {
			{Key: "birthday:ash:03-05", Title: "Ash's birthday", Kind: "birthday", Month: 3, Day: 5, Year: &year, SubjectRef: "card-ash"},
			{Key: "birthday:lee:02-29", Title: "Lee's birthday", Kind: "birthday", Month: 2, Day: 29},
		},
	}}
	f.c.Dates = src
	from := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)
	got, err := f.c.Occurrences(ctx, f.robin, from, to)
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %+v", err, got)
	}
	for _, in := range got {
		if !in.Derived || !in.AllDay || in.CalendarID != BirthdaysLayer || in.EventID != "" {
			t.Fatalf("%+v", in)
		}
	}
	var lee, ash Instance
	for _, in := range got {
		if in.SubjectRef == "" {
			lee = in
		} else {
			ash = in
		}
	}
	// 2027 has no 29 February: Lee shows on the 28th.
	if lee.Start.Month() != time.February || lee.Start.Day() != 28 || ash.Start.Month() != time.March || ash.Start.Day() != 5 {
		t.Fatalf("lee %v ash %v", lee.Start, ash.Start)
	}
	// Someone the source gives nothing to sees nothing, and a leap year keeps the 29th.
	none, _ := f.c.Occurrences(ctx, f.jules, from, to)
	if len(none) != 0 {
		t.Fatalf("%+v", none)
	}
	leapGot, _ := f.c.Occurrences(ctx, f.robin, time.Date(2028, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC))
	if len(leapGot) != 1 || leapGot[0].Start.Day() != 29 {
		t.Fatalf("%+v", leapGot)
	}
	// Nothing before the person was born.
	early, _ := f.c.Occurrences(ctx, f.robin, time.Date(2010, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2010, 4, 1, 0, 0, 0, 0, time.UTC))
	if len(early) != 0 {
		t.Fatalf("%+v", early)
	}
	// The layer can be switched off like any other, and no source means an empty layer.
	if err := f.c.SetHiddenLayers(ctx, f.robin, []string{BirthdaysLayer}); err != nil {
		t.Fatal(err)
	}
	if h, _ := f.c.HiddenLayers(ctx, f.robin); len(h) != 1 || h[0] != BirthdaysLayer {
		t.Fatalf("%v", h)
	}
	f.c.Dates = nil
	if off, _ := f.c.Occurrences(ctx, f.robin, from, to); len(off) != 0 {
		t.Fatalf("%+v", off)
	}
}
