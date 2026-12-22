package calendar

import (
	"strings"
	"testing"
	"time"
)

const sample = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\n" +
	"BEGIN:VEVENT\r\nUID:a1@lake\r\nSUMMARY:Choir\\, with Sam\r\nDTSTART;TZID=Europe/London:20261229T190000\r\nDTEND;TZID=Europe/London:20261229T203000\r\n" +
	"RRULE:FREQ=WEEKLY;COUNT=4\r\nEXDATE;TZID=Europe/London:20270105T190000\r\nDESCRIPTION:Bring music\\nand a pen. This line is long enough that it is\r\n  folded by the sender\r\nLOCATION:Hall\r\n" +
	"BEGIN:VALARM\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:a2@lake\r\nSUMMARY:Holiday\r\nDTSTART;VALUE=DATE:20261224\r\nDTEND;VALUE=DATE:20261227\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:a3@lake\r\nSUMMARY:Call\r\nDTSTART:20261230T100000Z\r\nDURATION:PT45M\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:a1@lake\r\nRECURRENCE-ID;TZID=Europe/London:20270112T190000\r\nDTSTART;TZID=Europe/London:20270112T200000\r\nSUMMARY:Choir moved\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:a4@lake\r\nSUMMARY:Odd zone\r\nDTSTART;TZID=Eastern Standard Time:20261230T100000\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func TestParseICS(t *testing.T) {
	r, err := ParseICS([]byte(sample), "Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Events) != 3 || r.Skipped != 1 {
		t.Fatalf("events %d skipped %d", len(r.Events), r.Skipped)
	}
	a := r.Events[0]
	if a.Title != "Choir, with Sam" || a.Start != "2026-12-29T19:00:00" || a.End != "2026-12-29T20:30:00" || a.Zone != "Europe/London" {
		t.Fatalf("%+v", a)
	}
	if a.Rule != "FREQ=WEEKLY;COUNT=4" || len(a.ExDates) != 1 || a.ExDates[0] != "2027-01-05T19:00:00" {
		t.Fatalf("%+v", a)
	}
	if !strings.Contains(a.Notes, "Bring music\nand a pen") || !strings.Contains(a.Notes, "folded by the sender") || a.Location != "Hall" {
		t.Fatalf("%q", a.Notes)
	}
	ov, ok := a.Overrides["2027-01-12T19:00:00"]
	if !ok || ov.Title != "Choir moved" || ov.Start != "2027-01-12T20:00:00" {
		t.Fatalf("%+v", a.Overrides)
	}
	h := r.Events[1]
	if h.Start != "2026-12-24" || h.End != "2026-12-27" {
		t.Fatalf("%+v", h)
	}
	c := r.Events[2]
	if c.Zone != "UTC" || c.End != "2026-12-30T10:45:00" {
		t.Fatalf("%+v", c)
	}
}

func TestParseICSRefusesOtherContent(t *testing.T) {
	for _, in := range []string{"", "<html>nope</html>", "BEGIN:VCARD\r\nEND:VCARD\r\n"} {
		if _, err := ParseICS([]byte(in), "UTC"); err == nil {
			t.Fatalf("accepted %q", in)
		}
	}
}

func TestParseICSRoundTripsOurOwnExport(t *testing.T) {
	ev := Event{UID: "x@famlogic", Title: "Dinner", Start: "2026-12-25T18:00:00", End: "2026-12-25T20:00:00", Zone: "Europe/London", Rule: "FREQ=DAILY;COUNT=3", Revision: 1}
	out := ICS("Cedar", []Event{ev}, time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC))
	r, err := ParseICS([]byte(out), "UTC")
	if err != nil || len(r.Events) != 1 || r.Events[0].Title != "Dinner" || r.Events[0].Rule != "FREQ=DAILY;COUNT=3" {
		t.Fatalf("%v %+v", err, r)
	}
}

func TestChangedAndCancelledDatesAndUTCKeys(t *testing.T) {
	in := "BEGIN:VCALENDAR\r\nX-WR-TIMEZONE:America/New_York\r\n" +
		"BEGIN:VEVENT\r\nUID:s@x\r\nSUMMARY:Practice\r\nDTSTART:20270105T180000\r\nRRULE:FREQ=WEEKLY;COUNT=5\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:s@x\r\nRECURRENCE-ID:20270112T180000\r\nSTATUS:CANCELLED\r\nDTSTART:20270112T180000\r\nSUMMARY:Practice\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:s@x\r\nRECURRENCE-ID;TZID=America/New_York:20270119T180000\r\nDTSTART;TZID=America/New_York:20270119T170000\r\nDTEND;TZID=America/New_York:20270119T183000\r\nSUMMARY:Practice (early)\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:gone@x\r\nRECURRENCE-ID:20270112T180000\r\nDTSTART:20270112T190000\r\nSUMMARY:Orphan\r\nEND:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	r, err := ParseICS([]byte(in), "UTC")
	if err != nil || len(r.Events) != 1 || r.Skipped != 1 {
		t.Fatalf("%v %+v", err, r)
	}
	e := r.Events[0]
	if e.Zone != "America/New_York" {
		t.Fatalf("a file that names its zone should use it: %q", e.Zone)
	}
	if !e.Overrides["2027-01-12T18:00:00"].Cancelled {
		t.Fatalf("%+v", e.Overrides)
	}
	if o := e.Overrides["2027-01-19T18:00:00"]; o.Title != "Practice (early)" || o.Start != "2027-01-19T17:00:00" || o.End != "2027-01-19T18:30:00" {
		t.Fatalf("%+v", o)
	}
}
