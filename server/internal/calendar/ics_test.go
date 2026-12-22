package calendar

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func unfold(s string) []string {
	s = strings.ReplaceAll(s, "\r\n ", "")
	return strings.Split(strings.TrimSuffix(s, "\r\n"), "\r\n")
}

func has(lines []string, want string) bool {
	for _, l := range lines {
		if l == want {
			return true
		}
	}
	return false
}

func TestICSWritesRepeatsExceptionsEditsAndAlarms(t *testing.T) {
	e := Event{UID: "uid1@famlogic", Revision: 3, Title: "Choir, with Sam; bring music", Notes: "Line one\nLine two", Location: "Hall", Start: "2026-12-28T19:00:00", End: "2026-12-28T20:30:00",
		Zone: "Europe/London", Rule: "FREQ=WEEKLY;UNTIL=20270301T190000", ExDates: []string{"2027-01-11T19:00:00"}, Reminders: []int{30, 0},
		Overrides: map[string]Override{
			"2027-01-04T19:00:00": {Cancelled: true},
			"2027-01-18T19:00:00": {Title: "Choir (concert)", Start: "2027-01-18T18:00:00"},
		}}
	out := ICS("Cedar family", []Event{e}, time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	if !strings.HasSuffix(out, "END:VCALENDAR\r\n") || strings.Contains(strings.ReplaceAll(out, "\r\n", ""), "\n") {
		t.Fatal("lines must end in CRLF")
	}
	l := unfold(out)
	for _, want := range []string{
		"BEGIN:VCALENDAR", "VERSION:2.0", "X-WR-CALNAME:Cedar family",
		"UID:uid1@famlogic", "SEQUENCE:2", "DTSTAMP:20261220T120000Z",
		"DTSTART;TZID=Europe/London:20261228T190000", "DTEND;TZID=Europe/London:20261228T203000",
		// the wall-clock UNTIL is written in UTC, as a TZID start needs (7pm in March is GMT)
		"RRULE:FREQ=WEEKLY;UNTIL=20270301T190000Z",
		"EXDATE;TZID=Europe/London:20270104T190000,20270111T190000",
		"SUMMARY:Choir\\, with Sam\\; bring music", "DESCRIPTION:Line one\\nLine two", "LOCATION:Hall",
		"TRIGGER:-PT30M", "TRIGGER:PT0S",
		"RECURRENCE-ID;TZID=Europe/London:20270118T190000", "DTSTART;TZID=Europe/London:20270118T180000", "DTEND;TZID=Europe/London:20270118T193000", "SUMMARY:Choir (concert)",
	} {
		if !has(l, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Count(out, "BEGIN:VEVENT") != 2 || strings.Count(out, "END:VEVENT") != 2 {
		t.Fatalf("a series and one edited date are two components:\n%s", out)
	}
}

func TestICSAllDayAndPlainEventsAndFolding(t *testing.T) {
	long := strings.Repeat("é", 100) + " " + strings.Repeat("x", 100)
	e := Event{UID: "u2", Revision: 1, Title: long, Start: "2026-12-24", End: "2026-12-26", Zone: "UTC", AllDay: true}
	out := ICS("", []Event{e}, time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))
	for _, raw := range strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n") {
		if len(raw) > 75 {
			t.Fatalf("a line is %d octets: %q", len(raw), raw)
		}
		if !utf8.ValidString(raw) {
			t.Fatalf("a character was split: %q", raw)
		}
	}
	l := unfold(out)
	if !has(l, "DTSTART;VALUE=DATE:20261224") || !has(l, "DTEND;VALUE=DATE:20261226") || !has(l, "SUMMARY:"+long) {
		t.Fatalf("%v", l)
	}
	if strings.Contains(out, "X-WR-CALNAME") || strings.Contains(out, "RRULE") || strings.Contains(out, "VALARM") {
		t.Fatal("nothing extra is written")
	}
	if strings.Contains(out, "ATTENDEE") || strings.Contains(out, "ORGANIZER") {
		t.Fatal("guest lists are never exported")
	}
}
