package calendar

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

func sp(s string) *string { return &s }

func (f *fx) cal(t *testing.T, who Actor, name string, aud *policy.Audience, id string) Calendar {
	t.Helper()
	c, err := f.c.CreateCalendar(ctx0, who, CalendarInput{Name: name, Audience: aud, ChangeID: id})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (f *fx) members(ids ...string) *policy.Audience {
	return &policy.Audience{Kind: policy.AudienceSelected, IDs: ids}
}

func ev(cal, title, start, end, zone, rule, id string) EventInput {
	return EventInput{CalendarID: cal, Title: title, Start: start, End: end, Zone: zone, Rule: rule, ChangeID: id}
}

func titles(in []Instance) []string {
	var out []string
	for _, i := range in {
		out = append(out, i.Title+" "+i.Start.UTC().Format("01-02T15:04"))
	}
	return out
}

func d(s string) time.Time { t, _ := time.Parse(time.RFC3339, s); return t }

func TestCalendarsArePrivateByDefaultAndShareOneEventWithoutTheRest(t *testing.T) {
	f, ctx := newFx(t)
	mine := f.cal(t, f.robin, "Robin", nil, "c1")
	if !mine.Private || mine.Color != "blue" {
		t.Fatalf("a new calendar is private and has the default colour: %+v", mine)
	}
	if got, _ := f.c.ListCalendars(ctx, f.jules); len(got) != 0 {
		t.Fatalf("someone else saw a private calendar: %+v", got)
	}
	secret, err := f.c.CreateEvent(ctx, f.robin, ev(mine.ID, "Therapy", "2026-12-22T10:00:00", "2026-12-22T11:00:00", "Europe/London", "", "e1"))
	if err != nil || !secret.Private {
		t.Fatalf("an event in a private calendar is private: %+v %v", secret, err)
	}
	shared := ev(mine.ID, "Dentist, with Jules", "2026-12-23T09:00:00", "2026-12-23T09:30:00", "Europe/London", "", "e2")
	shared.Audience = f.members(f.robinMem, f.julesMem)
	one, err := f.c.CreateEvent(ctx, f.robin, shared)
	if err != nil || one.Private || one.CalendarID != mine.ID {
		t.Fatalf("share one appointment from a private calendar: %+v %v", one, err)
	}
	got, err := f.c.Occurrences(ctx, f.jules, d("2026-12-20T00:00:00Z"), d("2027-01-10T00:00:00Z"))
	if err != nil || !reflect.DeepEqual(titles(got), []string{"Dentist, with Jules 12-23T09:00"}) {
		t.Fatalf("jules sees only the shared appointment: %v %v", titles(got), err)
	}
	if _, err := f.c.GetCalendar(ctx, f.jules, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the shared appointment must not open its private calendar: %v", err)
	}
	if _, err := f.c.GetEvent(ctx, f.jules, secret.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the private event is reachable: %v", err)
	}
	if got, _ := f.c.Occurrences(ctx, f.casey, d("2026-12-20T00:00:00Z"), d("2027-01-10T00:00:00Z")); len(got) != 0 {
		t.Fatalf("a member who was not named saw it: %v", titles(got))
	}
}

func TestEventInASharedCalendarFollowsItsAudience(t *testing.T) {
	f, ctx := newFx(t)
	fam := f.cal(t, f.jules, "Family", &policy.Audience{Kind: policy.AudienceEveryone}, "c1")
	if fam.Private {
		t.Fatal("a calendar made for everyone is shared")
	}
	e, err := f.c.CreateEvent(ctx, f.jules, ev(fam.ID, "Pizza night", "2026-12-24T18:00:00", "", "Europe/London", "FREQ=WEEKLY", "e1"))
	if err != nil || e.Private || e.Audience.Kind != policy.AudienceEveryone {
		t.Fatalf("%+v %v", e, err)
	}
	if got, _ := f.c.ListCalendars(ctx, f.robin); len(got) != 1 {
		t.Fatalf("robin should see the family layer: %v", got)
	}
}

func TestCreateEventIsChosenOnPurposeAndValidated(t *testing.T) {
	f, ctx := newFx(t)
	mine := f.cal(t, f.robin, "Robin", nil, "c1")
	other := f.cal(t, f.jules, "Jules", nil, "c2")
	for name, in := range map[string]EventInput{
		"no calendar":        ev("", "x", "2026-12-24T09:00:00", "", "UTC", "", "a"),
		"calendar not yours": ev(other.ID, "x", "2026-12-24T09:00:00", "", "UTC", "", "b"),
		"no title":           ev(mine.ID, " ", "2026-12-24T09:00:00", "", "UTC", "", "c"),
		"no zone":            ev(mine.ID, "x", "2026-12-24T09:00:00", "", "", "", "d"),
		"bad zone":           ev(mine.ID, "x", "2026-12-24T09:00:00", "", "Mars/Base", "", "e"),
		"ends first":         ev(mine.ID, "x", "2026-12-24T09:00:00", "2026-12-24T08:00:00", "UTC", "", "f"),
		"mixed kinds":        ev(mine.ID, "x", "2026-12-24", "2026-12-25T01:00:00", "UTC", "", "g"),
		"bad rule":           ev(mine.ID, "x", "2026-12-24T09:00:00", "", "UTC", "FREQ=HOURLY", "h"),
		"bad time":           ev(mine.ID, "x", "tomorrow", "", "UTC", "", "i"),
	} {
		if _, err := f.c.CreateEvent(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	a, err := f.c.CreateEvent(ctx, f.robin, ev(mine.ID, "Once", "2026-12-24T09:00:00", "", "UTC", "", "same"))
	b, err2 := f.c.CreateEvent(ctx, f.robin, ev(mine.ID, "Once", "2026-12-24T09:00:00", "", "UTC", "", "same"))
	if err != nil || err2 != nil || a.ID != b.ID {
		t.Fatalf("the same change id must not create two events: %v %v", err, err2)
	}
	if a.UID == "" {
		t.Fatal("an event needs a UID that outlives edits")
	}
}

func TestRepeatsAreExpandedInTheEventsZoneAcrossDaylightSaving(t *testing.T) {
	f, ctx := newFx(t)
	mine := f.cal(t, f.robin, "Robin", nil, "c1")
	_, err := f.c.CreateEvent(ctx, f.robin, ev(mine.ID, "Swim", "2027-03-22T18:00:00", "2027-03-22T19:00:00", "Europe/London", "FREQ=WEEKLY;BYDAY=MO", "e1"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.c.Occurrences(ctx, f.robin, d("2027-03-20T00:00:00Z"), d("2027-04-06T00:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Swim 03-22T18:00", "Swim 03-29T17:00", "Swim 04-05T17:00"} // clocks went forward on 28 March
	if !reflect.DeepEqual(titles(got), want) {
		t.Fatalf("got %v want %v", titles(got), want)
	}
	if got[0].End.Sub(got[0].Start) != time.Hour || !got[0].Recurring || got[0].OccurrenceKey != "2027-03-22T18:00:00" {
		t.Fatalf("%+v", got[0])
	}
}

func TestWindowsAreBoundedAndOverlapsCount(t *testing.T) {
	f, ctx := newFx(t)
	mine := f.cal(t, f.robin, "Robin", nil, "c1")
	_, _ = f.c.CreateEvent(ctx, f.robin, ev(mine.ID, "Camping", "2026-12-24", "2026-12-28", "Europe/London", "", "e1")) // all day, 24th to 27th
	_, _ = f.c.CreateEvent(ctx, f.robin, ev(mine.ID, "Night shift", "2026-12-24T22:00:00", "2026-12-25T06:00:00", "Europe/London", "", "e2"))
	for _, c := range []struct {
		from, to string
		want     int
	}{
		{"2026-12-26T00:00:00Z", "2026-12-27T00:00:00Z", 1},
		{"2026-12-25T05:00:00Z", "2026-12-25T05:30:00Z", 2},
		{"2026-12-28T00:00:00Z", "2026-12-29T00:00:00Z", 0},
		{"2026-12-24T23:00:00Z", "2026-12-24T23:30:00Z", 2}, // the camp and the shift that began at 22:00
	} {
		got, err := f.c.Occurrences(ctx, f.robin, d(c.from), d(c.to))
		if err != nil || len(got) != c.want {
			t.Errorf("%s..%s: got %v err %v want %d", c.from, c.to, titles(got), err, c.want)
		}
	}
	if _, err := f.c.Occurrences(ctx, f.robin, d("2026-01-01T00:00:00Z"), d("2028-01-01T00:00:00Z")); !errors.Is(err, ErrBad) {
		t.Fatalf("an enormous window should be refused: %v", err)
	}
	if _, err := f.c.Occurrences(ctx, f.robin, d("2026-02-01T00:00:00Z"), d("2026-01-01T00:00:00Z")); !errors.Is(err, ErrBad) {
		t.Fatalf("a backwards window should be refused: %v", err)
	}
}

func TestOneOccurrenceCanBeEditedMovedCancelledAndReset(t *testing.T) {
	f, ctx := newFx(t)
	mine := f.cal(t, f.robin, "Robin", nil, "c1")
	e, _ := f.c.CreateEvent(ctx, f.robin, ev(mine.ID, "Piano", "2026-12-21T16:00:00", "2026-12-21T17:00:00", "UTC", "FREQ=WEEKLY;COUNT=4", "e1"))
	win := func() []string {
		got, err := f.c.Occurrences(ctx, f.robin, d("2026-12-01T00:00:00Z"), d("2027-02-01T00:00:00Z"))
		if err != nil {
			t.Fatal(err)
		}
		return titles(got)
	}
	e, err := f.c.EditOccurrence(ctx, f.robin, e.ID, e.Revision, "2026-12-28T16:00:00", Override{Title: "Piano recital", Start: "2026-12-29T10:00:00"}, "o1")
	if err != nil {
		t.Fatal(err)
	}
	e, err = f.c.CancelOccurrence(ctx, f.robin, e.ID, e.Revision, "2027-01-04T16:00:00", "o2")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Piano 12-21T16:00", "Piano recital 12-29T10:00", "Piano 01-11T16:00"}
	if got := win(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if _, err := f.c.EditOccurrence(ctx, f.robin, e.ID, e.Revision, "2026-12-30T16:00:00", Override{Title: "x"}, "o3"); !errors.Is(err, ErrBad) {
		t.Fatalf("a date that is not in the series must be refused: %v", err)
	}
	e, _ = f.c.ResetOccurrence(ctx, f.robin, e.ID, e.Revision, "2026-12-28T16:00:00", "o4")
	e, _ = f.c.ResetOccurrence(ctx, f.robin, e.ID, e.Revision, "2027-01-04T16:00:00", "o5")
	if got := win(); len(got) != 4 || got[1] != "Piano 12-28T16:00" {
		t.Fatalf("reset should restore the series: %v", got)
	}
	got, _ := f.c.GetEvent(ctx, f.robin, e.ID)
	if got.UID != e.UID {
		t.Fatal("UID changed")
	}
}

func TestMovedOccurrenceShowsWhereItMovedEvenOutsideTheWindowOfItsOldDate(t *testing.T) {
	f, ctx := newFx(t)
	mine := f.cal(t, f.robin, "Robin", nil, "c1")
	e, _ := f.c.CreateEvent(ctx, f.robin, ev(mine.ID, "Class", "2026-12-21T16:00:00", "2026-12-21T17:00:00", "UTC", "FREQ=WEEKLY", "e1"))
	_, err := f.c.EditOccurrence(ctx, f.robin, e.ID, e.Revision, "2026-12-28T16:00:00", Override{Start: "2027-01-20T16:00:00"}, "o1")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := f.c.Occurrences(ctx, f.robin, d("2027-01-19T00:00:00Z"), d("2027-01-21T00:00:00Z"))
	if len(got) != 1 || !got[0].Moved || got[0].OccurrenceKey != "2026-12-28T16:00:00" || got[0].End.Sub(got[0].Start) != time.Hour {
		t.Fatalf("%+v", got)
	}
}

func TestSeriesEditPreviewsAndDropsOrphanedOccurrenceEdits(t *testing.T) {
	f, ctx := newFx(t)
	mine := f.cal(t, f.robin, "Robin", nil, "c1")
	e, _ := f.c.CreateEvent(ctx, f.robin, ev(mine.ID, "Bins", "2026-12-21T07:00:00", "", "UTC", "FREQ=WEEKLY;BYDAY=MO", "e1"))
	e, _ = f.c.CancelOccurrence(ctx, f.robin, e.ID, e.Revision, "2026-12-28T07:00:00", "o1")
	p := Patch{Rule: sp("FREQ=WEEKLY;BYDAY=TU"), Start: sp("2026-12-22T07:00:00")}
	im, err := f.c.PreviewSeries(ctx, f.robin, e.ID, p)
	if err != nil || !reflect.DeepEqual(im.Dropped, []string{"2026-12-28T07:00:00"}) {
		t.Fatalf("%+v %v", im, err)
	}
	if again, _ := f.c.GetEvent(ctx, f.robin, e.ID); again.Revision != e.Revision {
		t.Fatal("a preview must not change anything")
	}
	e, err = f.c.EditSeries(ctx, f.robin, e.ID, e.Revision, p, "s1")
	if err != nil || len(e.Overrides) != 0 || e.Rule != "FREQ=WEEKLY;BYDAY=TU" {
		t.Fatalf("%+v %v", e, err)
	}
	if _, err := f.c.EditSeries(ctx, f.robin, e.ID, e.Revision, Patch{Title: sp("")}, "s2"); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	if _, err := f.c.EditSeries(ctx, f.robin, e.ID, e.Revision, Patch{Start: sp("2026-12-22")}, "s3"); !errors.Is(err, ErrBad) {
		t.Fatalf("turning a timed event into all-day must be refused: %v", err)
	}
}

func TestThisAndFollowingSplitsTheSeries(t *testing.T) {
	f, ctx := newFx(t)
	mine := f.cal(t, f.robin, "Robin", nil, "c1")
	e, _ := f.c.CreateEvent(ctx, f.robin, ev(mine.ID, "Choir", "2026-12-21T19:00:00", "2026-12-21T20:00:00", "UTC", "FREQ=WEEKLY;COUNT=6", "e1"))
	e, _ = f.c.CancelOccurrence(ctx, f.robin, e.ID, e.Revision, "2027-01-11T19:00:00", "o1") // after the split
	e, _ = f.c.CancelOccurrence(ctx, f.robin, e.ID, e.Revision, "2026-12-28T19:00:00", "o2") // before the split
	old, nw, err := f.c.EditFuture(ctx, f.robin, e.ID, e.Revision, "2027-01-04T19:00:00", Patch{Title: sp("Choir (new room)"), Location: sp("Hall")}, "f1")
	if err != nil {
		t.Fatal(err)
	}
	if nw.UID == old.UID || nw.SplitFrom != old.ID || nw.Title != "Choir (new room)" || nw.Rule != "FREQ=WEEKLY;COUNT=4" {
		t.Fatalf("the new series has its own UID and what is left of the count: %+v", nw)
	}
	got, _ := f.c.Occurrences(ctx, f.robin, d("2026-12-01T00:00:00Z"), d("2027-03-01T00:00:00Z"))
	want := []string{"Choir 12-21T19:00", "Choir (new room) 01-04T19:00", "Choir (new room) 01-18T19:00", "Choir (new room) 01-25T19:00"}
	if !reflect.DeepEqual(titles(got), want) {
		t.Fatalf("got %v want %v", titles(got), want)
	}
	if got[1].Location != "Hall" || got[1].End.Sub(got[1].Start) != time.Hour {
		t.Fatalf("%+v", got[1])
	}
	if _, ok := old.Overrides["2026-12-28T19:00:00"]; !ok || len(old.Overrides) != 1 || len(nw.Overrides) != 1 {
		t.Fatalf("occurrence edits go with their dates: old %v new %v", old.Overrides, nw.Overrides)
	}
	// Retrying the same change changes nothing.
	again, nw2, err := f.c.EditFuture(ctx, f.robin, e.ID, e.Revision, "2027-01-04T19:00:00", Patch{Title: sp("Choir (new room)"), Location: sp("Hall")}, "f1")
	if err == nil && (nw2.ID != nw.ID || again.ID != old.ID) {
		t.Fatalf("a retry made a second series: %v %v", nw2.ID, nw.ID)
	}
	if _, _, err := f.c.EditFuture(ctx, f.robin, old.ID, old.Revision, "2026-12-21T19:00:00", Patch{Title: sp("Whole")}, "f2"); err != nil {
		t.Fatalf("this and following from the first date is a series edit: %v", err)
	}
}

func TestDeleteAndRestoreAnEvent(t *testing.T) {
	f, ctx := newFx(t)
	mine := f.cal(t, f.robin, "Robin", nil, "c1")
	e, _ := f.c.CreateEvent(ctx, f.robin, ev(mine.ID, "Once", "2026-12-24T09:00:00", "", "UTC", "", "e1"))
	if err := f.c.DeleteEvent(ctx, f.robin, e.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.c.Occurrences(ctx, f.robin, d("2026-12-01T00:00:00Z"), d("2027-01-01T00:00:00Z")); len(got) != 0 {
		t.Fatal("deleted event still shows")
	}
	if err := f.c.RestoreEvent(ctx, f.robin, e.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.c.Occurrences(ctx, f.robin, d("2026-12-01T00:00:00Z"), d("2027-01-01T00:00:00Z")); len(got) != 1 {
		t.Fatal("restored event missing")
	}
}

func TestEditCalendarKeepsColoursToThePalette(t *testing.T) {
	f, ctx := newFx(t)
	c := f.cal(t, f.robin, "Robin", nil, "c1")
	if _, err := f.c.EditCalendar(ctx, f.robin, c.ID, c.Revision, nil, sp("#ff0000"), nil, nil, "x1"); !errors.Is(err, ErrBad) {
		t.Fatalf("colours are named: %v", err)
	}
	got, err := f.c.EditCalendar(ctx, f.robin, c.ID, c.Revision, sp("Robin's"), sp("teal"), sp("music"), sp("lessons"), "x2")
	if err != nil || got.Name != "Robin's" || got.Color != "teal" || got.Icon != "music" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := f.c.EditCalendar(ctx, f.jules, c.ID, got.Revision, sp("nope"), nil, nil, nil, "x3"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else edited a private calendar: %v", err)
	}
}

func TestHiddenLayersFollowTheMemberAndNeverChangeAccess(t *testing.T) {
	f, ctx := newFx(t)
	fam := f.cal(t, f.jules, "Family", &policy.Audience{Kind: policy.AudienceEveryone}, "c1")
	mine := f.cal(t, f.robin, "Robin", nil, "c2")
	if err := f.c.SetHiddenLayers(ctx, f.robin, []string{fam.ID, mine.ID}); err != nil {
		t.Fatal(err)
	}
	got, _ := f.c.HiddenLayers(ctx, f.robin)
	if len(got) != 2 {
		t.Fatalf("%v", got)
	}
	if other, _ := f.c.HiddenLayers(ctx, f.jules); len(other) != 0 {
		t.Fatalf("one member's choice reached another: %v", other)
	}
	if cals, _ := f.c.ListCalendars(ctx, f.robin); len(cals) != 2 {
		t.Fatal("hiding a layer must not remove access to it")
	}
	if err := f.c.SetHiddenLayers(ctx, f.jules, []string{mine.ID}); !errors.Is(err, ErrBad) {
		t.Fatalf("hiding someone else's private calendar must be refused: %v", err)
	}
	if err := f.c.SetHiddenLayers(ctx, f.robin, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.c.HiddenLayers(ctx, f.robin); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

func TestAScreenSeesOnlyTheHouseholdCalendarWithTitleAndTimeOnly(t *testing.T) {
	f, ctx := newFx(t)
	fam := f.cal(t, f.jules, "Family", &policy.Audience{Kind: policy.AudienceEveryone}, "c1")
	mine := f.cal(t, f.jules, "Jules", nil, "c2")
	few := f.cal(t, f.jules, "Cedar chores", f.members(f.robinMem), "c3")
	e1 := ev(fam.ID, "Pizza night", "2026-12-24T18:00:00", "", "Europe/London", "", "e1")
	e1.Notes, e1.Location = "Bring the good plates", "Robin's house"
	for _, in := range []EventInput{e1, ev(mine.ID, "Therapy", "2026-12-24T09:00:00", "", "Europe/London", "", "e2"), ev(few.ID, "Bins out", "2026-12-24T07:00:00", "", "Europe/London", "", "e3")} {
		if _, err := f.c.CreateEvent(ctx, f.jules, in); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.c.ScreenInstances(ctx, f.group, d("2026-12-24T00:00:00Z"), d("2026-12-25T00:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "Pizza night" {
		t.Fatalf("a screen shows the household calendar only: %v", titles(got))
	}
	if got[0].Notes != "" || got[0].Location != "" {
		t.Fatalf("notes and place never reach a wall: %+v", got[0])
	}
	if _, err := f.c.ScreenInstances(ctx, f.group, d("2026-01-01T00:00:00Z"), d("2026-06-01T00:00:00Z")); !errors.Is(err, ErrBad) {
		t.Fatalf("a long window is refused: %v", err)
	}
}
