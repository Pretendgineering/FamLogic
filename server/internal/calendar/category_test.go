package calendar

import (
	"errors"
	"strings"
	"testing"
)

func TestEventCategory(t *testing.T) {
	f, _ := newFx(t)
	cal := f.cal(t, f.robin, "Family", nil, "c1")
	in := ev(cal.ID, "Soccer", "2026-12-28T17:00:00", "2026-12-28T18:00:00", "UTC", "FREQ=WEEKLY", "e1")
	in.Category = "  Sports  "
	e, err := f.c.CreateEvent(ctx0, f.robin, in)
	if err != nil || e.Category != "Sports" {
		t.Fatalf("%v %q", err, e.Category)
	}
	long := ev(cal.ID, "x", "2026-12-28T17:00:00", "", "UTC", "", "e2")
	long.Category = strings.Repeat("a", MaxCategory+1)
	if _, err := f.c.CreateEvent(ctx0, f.robin, long); !errors.Is(err, ErrBad) {
		t.Fatalf("a long category: %v", err)
	}
	long.Category = "two\nlines"
	if _, err := f.c.CreateEvent(ctx0, f.robin, long); !errors.Is(err, ErrBad) {
		t.Fatalf("a category with a new line: %v", err)
	}
	// Other edits leave it alone; a change and a clear work.
	title := "Soccer practice"
	e, err = f.c.EditSeries(ctx0, f.robin, e.ID, e.Revision, Patch{Title: &title}, "ed1")
	if err != nil || e.Category != "Sports" {
		t.Fatalf("%v %q", err, e.Category)
	}
	cat := "Practice"
	e, _ = f.c.EditSeries(ctx0, f.robin, e.ID, e.Revision, Patch{Category: &cat}, "ed2")
	if e.Category != "Practice" {
		t.Fatalf("%q", e.Category)
	}
	empty := ""
	e, _ = f.c.EditSeries(ctx0, f.robin, e.ID, e.Revision, Patch{Category: &empty}, "ed3")
	if e.Category != "" {
		t.Fatalf("%q", e.Category)
	}
	// "This and following" carries it to the new series.
	e, _ = f.c.EditSeries(ctx0, f.robin, e.ID, e.Revision, Patch{Category: &cat}, "ed4")
	_, nw, err := f.c.EditFuture(ctx0, f.robin, e.ID, e.Revision, "2027-01-04T17:00:00", Patch{Title: &title}, "ed5")
	if err != nil || nw.Category != "Practice" {
		t.Fatalf("%v %q", err, nw.Category)
	}
}
