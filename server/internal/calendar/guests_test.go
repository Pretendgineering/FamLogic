package calendar

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func guestFx(t *testing.T) (*fx, string, string) {
	f, ctx := newFx(t)
	cal, err := f.c.CreateCalendar(ctx, f.jules, CalendarInput{Name: "Home", ChangeID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	ev, err := f.c.CreateEvent(ctx, f.jules, EventInput{CalendarID: cal.ID, Title: "Birthday tea", Notes: "Back door is open. Bring a cake.", Location: "the Cedar hall",
		Start: "2026-12-28T15:00:00", End: "2026-12-28T17:00:00", Zone: "UTC", Reminders: []int{30}, ChangeID: "e1"})
	if err != nil {
		t.Fatal(err)
	}
	return f, cal.ID, ev.ID
}

func TestGuestLinkShowsOnlyWhatWasChosen(t *testing.T) {
	f, _, evID := guestFx(t)
	ctx := t.Context()
	_, token, err := f.c.CreateGuestLink(ctx, f.jules, evID, GuestInput{Label: "Aunt May", Days: 30, ExtraMax: 2, Ask: "Any dietary needs?"})
	if err != nil || !strings.HasPrefix(token, GuestPrefix) {
		t.Fatalf("%v %q", err, token)
	}
	v, err := f.c.GuestView(ctx, token)
	if err != nil || v.Title != "Birthday tea" || v.Notes != "" || v.Place != "" || v.Ask == "" || v.Start.IsZero() {
		t.Fatalf("%v %+v", err, v)
	}
	ics, err := f.c.GuestICS(ctx, token)
	if err != nil || !strings.Contains(ics, "SUMMARY:Birthday tea") || strings.Contains(ics, "Cedar hall") || strings.Contains(ics, "Back door") || strings.Contains(ics, "VALARM") {
		t.Fatalf("%v\n%s", err, ics)
	}
	_, token2, _ := f.c.CreateGuestLink(ctx, f.jules, evID, GuestInput{Label: "Sam", Days: 7, ShowNotes: true, ShowPlace: true})
	v2, _ := f.c.GuestView(ctx, token2)
	if v2.Notes == "" || v2.Place != "the Cedar hall" {
		t.Fatalf("%+v", v2)
	}
}

func TestGuestAnswersAreCheckedAndSeenByTheOrganiserOnly(t *testing.T) {
	f, _, evID := guestFx(t)
	ctx := t.Context()
	l, token, _ := f.c.CreateGuestLink(ctx, f.jules, evID, GuestInput{Label: "Aunt May", Days: 30, ExtraMax: 2, Ask: "Any dietary needs?"})
	for _, bad := range []struct {
		r string
		n int
	}{{"perhaps", 0}, {Attending, 3}, {Attending, -1}} {
		if err := f.c.GuestRSVP(ctx, token, bad.r, bad.n, ""); !errors.Is(err, ErrBad) {
			t.Fatalf("%+v: %v", bad, err)
		}
	}
	if err := f.c.GuestRSVP(ctx, token, Attending, 1, "No nuts"); err != nil {
		t.Fatal(err)
	}
	v, _ := f.c.GuestView(ctx, token)
	if v.Response != Attending || v.Extra != 1 || v.Answer != "No nuts" {
		t.Fatalf("%+v", v)
	}
	if err := f.c.GuestRSVP(ctx, token, NotAttending, 2, "x"); err != nil {
		t.Fatal(err)
	}
	if v, _ := f.c.GuestView(ctx, token); v.Extra != 0 {
		t.Fatalf("%+v", v)
	}
	links, err := f.c.GuestLinks(ctx, f.jules, evID)
	if err != nil || len(links) != 1 || links[0].ID != l.ID || links[0].Response != NotAttending || links[0].RespondedAt == nil || links[0].OpenedAt == nil {
		t.Fatalf("%v %+v", err, links)
	}
	// A question that was not asked takes no answer.
	_, t2, _ := f.c.CreateGuestLink(ctx, f.jules, evID, GuestInput{Label: "Sam", Days: 7})
	f.c.GuestRSVP(ctx, t2, Attending, 0, "sneaky")
	if v, _ := f.c.GuestView(ctx, t2); v.Answer != "" {
		t.Fatalf("%+v", v)
	}
	// Other members cannot make, list or stop links.
	if _, _, err := f.c.CreateGuestLink(ctx, f.robin, evID, GuestInput{Label: "x", Days: 7}); err == nil {
		t.Fatal("a stranger made a link")
	}
	if _, err := f.c.GuestLinks(ctx, f.robin, evID); err == nil {
		t.Fatal("a stranger listed links")
	}
	if err := f.c.RevokeGuestLink(ctx, f.robin, evID, l.ID); err == nil {
		t.Fatal("a stranger stopped a link")
	}
}

func TestGuestLinksStopWhenTheyShould(t *testing.T) {
	f, _, evID := guestFx(t)
	ctx := t.Context()
	gone := func(token string) bool {
		_, err := f.c.GuestView(ctx, token)
		_, e2 := f.c.GuestICS(ctx, token)
		e3 := f.c.GuestRSVP(ctx, token, Attending, 0, "")
		return errors.Is(err, ErrNotFound) && errors.Is(e2, ErrNotFound) && errors.Is(e3, ErrNotFound)
	}
	if !gone("gl_nope") || !gone("") || !gone("fls_x") {
		t.Fatal("a made-up link worked")
	}
	l, revoked, _ := f.c.CreateGuestLink(ctx, f.jules, evID, GuestInput{Label: "A", Days: 7})
	_, short, _ := f.c.CreateGuestLink(ctx, f.jules, evID, GuestInput{Label: "B", Days: 1})
	_, deleted, _ := f.c.CreateGuestLink(ctx, f.jules, evID, GuestInput{Label: "C", Days: 7})
	if err := f.c.RevokeGuestLink(ctx, f.jules, evID, l.ID); err != nil {
		t.Fatal(err)
	}
	if !gone(revoked) {
		t.Fatal("a stopped link still works")
	}
	*f.now = f.now.Add(25 * time.Hour)
	if !gone(short) {
		t.Fatal("an expired link still works")
	}
	if gone(deleted) {
		t.Fatal("a live link stopped early")
	}
	if err := f.c.DeleteEvent(ctx, f.jules, evID); err != nil {
		t.Fatal(err)
	}
	if !gone(deleted) {
		t.Fatal("a deleted event is still open to guests")
	}
}

func TestGuestLinkStopsWhenTheOrganiserLeaves(t *testing.T) {
	f, _, evID := guestFx(t)
	ctx := t.Context()
	_, token, _ := f.c.CreateGuestLink(ctx, f.jules, evID, GuestInput{Label: "A", Days: 7})
	if _, err := f.c.DB.ExecContext(ctx, `UPDATE memberships SET removed_at = ? WHERE id = ?`, f.now.Format(time.RFC3339Nano), f.julesMem); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.GuestView(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}

func TestGuestLinkInputsAndRepeatingEvents(t *testing.T) {
	f, cal, _ := guestFx(t)
	ctx := t.Context()
	rep, err := f.c.CreateEvent(ctx, f.jules, EventInput{CalendarID: cal, Title: "Club", Start: "2026-12-21T18:00:00", End: "2026-12-21T19:00:00", Zone: "UTC", Rule: "FREQ=WEEKLY", ChangeID: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []GuestInput{{Label: "", Days: 7}, {Label: "x", Days: 0}, {Label: "x", Days: 400}, {Label: "x", Days: 7, ExtraMax: 11}, {Label: "x", Days: 7, Ask: strings.Repeat("q", 201)}} {
		if _, _, err := f.c.CreateGuestLink(ctx, f.jules, rep.ID, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%+v: %v", in, err)
		}
	}
	_, token, _ := f.c.CreateGuestLink(ctx, f.jules, rep.ID, GuestInput{Label: "A", Days: 30})
	v, err := f.c.GuestView(ctx, token)
	if err != nil || !v.Recurring || !v.End.After(*f.now) {
		t.Fatalf("%v %+v (now %v)", err, v, *f.now)
	}
}
