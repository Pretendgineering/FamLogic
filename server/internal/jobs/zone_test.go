package jobs

import (
	"reflect"
	"testing"
	"time"
)

func starts(t *testing.T, s Schedule, from, to string) []string {
	t.Helper()
	a, _ := time.Parse(time.RFC3339, from)
	b, _ := time.Parse(time.RFC3339, to)
	occ, err := s.Occurrences(a, b, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, o := range occ {
		out = append(out, o.Key+" = "+o.Start.Format("2006-01-02T15:04Z"))
	}
	return out
}

// TIME-01, daylight changes: a time the clocks skip runs once, just after the
// gap, and the next day returns to the wall time; a time that happens twice
// runs once, the first time. The key keeps the wall time either way.
func TestDaylightGapAndOverlap(t *testing.T) {
	ny := sched(t, "America/New_York", "2026-03-06T02:30:00", "FREQ=DAILY")
	got := starts(t, ny, "2026-03-06T00:00:00Z", "2026-03-11T00:00:00Z")
	want := []string{
		"2026-03-06T02:30:00 = 2026-03-06T07:30Z", // EST
		"2026-03-07T02:30:00 = 2026-03-07T07:30Z",
		"2026-03-08T02:30:00 = 2026-03-08T07:30Z", // gap: 03:30 EDT, once
		"2026-03-09T02:30:00 = 2026-03-09T06:30Z", // EDT
		"2026-03-10T02:30:00 = 2026-03-10T06:30Z",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("spring forward:\n got %v\nwant %v", got, want)
	}

	fall := sched(t, "America/New_York", "2026-10-31T01:30:00", "FREQ=DAILY")
	got = starts(t, fall, "2026-10-31T00:00:00Z", "2026-11-04T00:00:00Z")
	want = []string{
		"2026-10-31T01:30:00 = 2026-10-31T05:30Z", // EDT
		"2026-11-01T01:30:00 = 2026-11-01T05:30Z", // overlap: the first 01:30, once
		"2026-11-02T01:30:00 = 2026-11-02T06:30Z", // EST
		"2026-11-03T01:30:00 = 2026-11-03T06:30Z",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fall back:\n got %v\nwant %v", got, want)
	}
}

func TestDaylightSouthernAndHalfHour(t *testing.T) {
	for _, tc := range []struct{ zone, start, from, to string }{
		{"Australia/Sydney", "2026-10-03T02:30:00", "2026-10-03T00:00:00Z", "2026-10-07T00:00:00Z"},
		{"Australia/Lord_Howe", "2026-10-03T02:15:00", "2026-10-03T00:00:00Z", "2026-10-07T00:00:00Z"},
		{"Europe/London", "2026-03-28T01:30:00", "2026-03-28T00:00:00Z", "2026-04-01T00:00:00Z"},
		{"Pacific/Apia", "2026-04-04T03:30:00", "2026-04-03T00:00:00Z", "2026-04-08T00:00:00Z"},
	} {
		s := sched(t, tc.zone, tc.start, "FREQ=DAILY")
		a, _ := time.Parse(time.RFC3339, tc.from)
		b, _ := time.Parse(time.RFC3339, tc.to)
		occ, err := s.Occurrences(a, b, 0)
		if err != nil {
			t.Fatal(err)
		}
		days := map[string]int{}
		for _, o := range occ {
			days[o.Local.String()[:10]]++
		}
		for d, n := range days {
			if n != 1 {
				t.Errorf("%s: %s ran %d times", tc.zone, d, n)
			}
		}
		if len(days) < 3 {
			t.Errorf("%s: only %d days produced", tc.zone, len(days))
		}
	}
}

func TestWeeklyKeepsWallClockAcrossDaylightSaving(t *testing.T) {
	s := sched(t, "Europe/Berlin", "2026-03-23T07:00:00", "FREQ=WEEKLY;BYDAY=MO")
	got := starts(t, s, "2026-03-22T00:00:00Z", "2026-04-07T00:00:00Z")
	want := []string{
		"2026-03-23T07:00:00 = 2026-03-23T06:00Z", // CET
		"2026-03-30T07:00:00 = 2026-03-30T05:00Z", // CEST
		"2026-04-06T07:00:00 = 2026-04-06T05:00Z",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// Two times that a gap squeezes onto one instant are one run, not two.
func TestGapDoesNotDuplicate(t *testing.T) {
	s := sched(t, "America/New_York", "2026-03-08T02:30:00", "FREQ=DAILY;BYHOUR=2,3;BYMINUTE=30;COUNT=2")
	got := starts(t, s, "2026-03-08T00:00:00Z", "2026-03-09T00:00:00Z")
	if want := []string{"2026-03-08T02:30:00 = 2026-03-08T07:30Z"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestAllDayUsesTheLocalDay(t *testing.T) {
	s := sched(t, "Pacific/Auckland", "2026-12-24", "FREQ=YEARLY;COUNT=2")
	got := starts(t, s, "2026-01-01T00:00:00Z", "2030-01-01T00:00:00Z")
	want := []string{"2026-12-24 = 2026-12-23T11:00Z", "2027-12-24 = 2027-12-23T11:00Z"} // NZDT, UTC+13
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestUntilWithZ(t *testing.T) {
	// 2026-09-03 08:00 in Tokyo is 2026-09-02 23:00Z: a Z bound at 23:00Z keeps it, a minute earlier drops it.
	in := sched(t, "Asia/Tokyo", "2026-09-01T08:00:00", "FREQ=DAILY;UNTIL=20260902T230000Z")
	if got := keys(t, in, "2026-08-01T00:00:00Z", "2026-10-01T00:00:00Z", 0); len(got) != 3 {
		t.Fatalf("got %v", got)
	}
	out := sched(t, "Asia/Tokyo", "2026-09-01T08:00:00", "FREQ=DAILY;UNTIL=20260902T225900Z")
	if got := keys(t, out, "2026-08-01T00:00:00Z", "2026-10-01T00:00:00Z", 0); len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}

// A key is the wall time, so moving the same schedule's window between zones
// never renames an occurrence the schedule already made.
func TestKeysDoNotDependOnWhoAsks(t *testing.T) {
	s := sched(t, "America/Chicago", "2026-06-01T20:00:00", "FREQ=DAILY;COUNT=3")
	a, _ := time.Parse(time.RFC3339, "2026-05-01T00:00:00Z")
	b, _ := time.Parse(time.RFC3339, "2026-07-01T00:00:00Z")
	x, _ := s.Occurrences(a, b, 0)
	y, _ := s.Occurrences(a.In(time.FixedZone("x", 14*3600)), b.In(time.FixedZone("y", -11*3600)), 0)
	if !reflect.DeepEqual(x, y) || len(x) != 3 {
		t.Fatalf("%v vs %v", x, y)
	}
}
