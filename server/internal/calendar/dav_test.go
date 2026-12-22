package calendar

import (
	"errors"
	"strings"
	"testing"
)

const davEvent = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:d1@phone\r\nSUMMARY:Dentist\r\nDTSTART;TZID=Europe/London:20261230T100000\r\nDTEND;TZID=Europe/London:20261230T110000\r\n" +
	"RRULE:FREQ=WEEKLY;COUNT=3\r\nCATEGORIES:Health\r\nX-APPLE-STRUCTURED-LOCATION;VALUE=URI:geo:51.5,-0.1\r\nATTENDEE:mailto:x@example.com\r\n" +
	"BEGIN:VALARM\r\nTRIGGER:-PT15M\r\nACTION:DISPLAY\r\nEND:VALARM\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:d1@phone\r\nRECURRENCE-ID;TZID=Europe/London:20270106T100000\r\nDTSTART;TZID=Europe/London:20270106T140000\r\nSUMMARY:Dentist (moved)\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func TestCalDAVPutGetKeepsExtrasAndChangedDates(t *testing.T) {
	f, ctx := newFx(t)
	cal, err := f.c.CreateCalendar(ctx, f.jules, CalendarInput{Name: "Mine", ChangeID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	e, created, err := f.c.DavPut(ctx, f.jules, cal.ID, "d1@phone", davEvent, "", true)
	if err != nil || !created {
		t.Fatalf("%v %v", err, created)
	}
	for _, want := range []string{"SUMMARY:Dentist", "CATEGORIES:Health", "X-APPLE-STRUCTURED-LOCATION;VALUE=URI:geo:51.5,-0.1", "TRIGGER:-PT15M", "RECURRENCE-ID;TZID=Europe/London:20270106T100000", "SUMMARY:Dentist (moved)"} {
		if !strings.Contains(e.ICS, want) {
			t.Fatalf("missing %q in\n%s", want, e.ICS)
		}
	}
	if strings.Contains(e.ICS, "ATTENDEE") {
		t.Fatal("an attendee was kept")
	}
	// It is the same event in the app as in the calendar.
	all, _ := f.c.DavEvents(ctx, f.jules, cal.ID)
	if len(all) != 1 || all[0].UID != "d1@phone" {
		t.Fatalf("%+v", all)
	}
	// Replacing: the app's copy wins, with a stale tag refused.
	changed := strings.Replace(davEvent, "SUMMARY:Dentist\r\n", "SUMMARY:Dentist new place\r\n", 1)
	if _, _, err := f.c.DavPut(ctx, f.jules, cal.ID, "d1@phone", changed, `"old"`, false); !errors.Is(err, ErrPrecondition) {
		t.Fatalf("stale tag: %v", err)
	}
	if _, _, err := f.c.DavPut(ctx, f.jules, cal.ID, "d1@phone", changed, "", true); !errors.Is(err, ErrPrecondition) {
		t.Fatalf("exists: %v", err)
	}
	e2, created, err := f.c.DavPut(ctx, f.jules, cal.ID, "d1@phone", changed, e.ETag(), false)
	if err != nil || created || e2.ETag() == e.ETag() || !strings.Contains(e2.ICS, "Dentist new place") {
		t.Fatalf("%v %v %q %q\n%s", err, created, e.ETag(), e2.ETag(), e2.ICS)
	}
	tag1, _ := f.c.DavTag(ctx, f.jules, cal.ID)
	if err := f.c.DavDelete(ctx, f.jules, cal.ID, "d1@phone", `"old"`); !errors.Is(err, ErrPrecondition) {
		t.Fatalf("%v", err)
	}
	if err := f.c.DavDelete(ctx, f.jules, cal.ID, "d1@phone", e2.ETag()); err != nil {
		t.Fatal(err)
	}
	if tag2, _ := f.c.DavTag(ctx, f.jules, cal.ID); tag1 == tag2 {
		t.Fatal("the calendar's tag did not change")
	}
	if _, err := f.c.DavEvent(ctx, f.jules, cal.ID, "d1@phone"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}

func TestCalDAVOnlyWhatThePersonMaySeeAndDo(t *testing.T) {
	f, ctx := newFx(t)
	cal, _ := f.c.CreateCalendar(ctx, f.jules, CalendarInput{Name: "Mine", ChangeID: "c1"})
	if _, _, err := f.c.DavPut(ctx, f.jules, cal.ID, "d1@phone", davEvent, "", true); err != nil {
		t.Fatal(err)
	}
	// Another member sees none of a private calendar, and cannot add to it.
	if mine, _ := f.c.DavCalendars(ctx, f.robin.AccountID); len(mine) != 0 {
		for _, c := range mine {
			if c.ID == cal.ID {
				t.Fatal("a private calendar was listed")
			}
		}
	}
	if _, err := f.c.DavEvents(ctx, f.robin, cal.ID); err == nil {
		t.Fatal("listed events of a private calendar")
	}
	if _, _, err := f.c.DavPut(ctx, f.robin, cal.ID, "d2@phone", strings.ReplaceAll(davEvent, "d1@phone", "d2@phone"), "", true); err == nil {
		t.Fatal("added to a private calendar")
	}
	// Shared view-only: can read, cannot change or delete.
	if err := f.c.SetSharing(ctx, f.jules, cal.ID, []ShareRule{{MemberID: f.robinMem, Level: "view"}}, "sh"); err != nil {
		t.Fatal(err)
	}
	if got, err := f.c.DavEvents(ctx, f.robin, cal.ID); err != nil || len(got) != 1 {
		t.Fatalf("%v %v", got, err)
	}
	if _, _, err := f.c.DavPut(ctx, f.robin, cal.ID, "d1@phone", davEvent, "", false); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("view-only edit: %v", err)
	}
	if err := f.c.DavDelete(ctx, f.robin, cal.ID, "d1@phone", ""); err == nil {
		t.Fatal("view-only delete")
	}
	if _, _, err := f.c.DavPut(ctx, f.jules, cal.ID, "other@x", davEvent, "", true); !errors.Is(err, ErrBad) {
		t.Fatalf("name must match uid: %v", err)
	}
	// Outside (read-only) calendars take nothing.
	f.c.Fetch = nil
}
