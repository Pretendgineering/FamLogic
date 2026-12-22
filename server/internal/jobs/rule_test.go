package jobs

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := LoadZone(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func sched(t *testing.T, zoneName, start, rule string) Schedule {
	t.Helper()
	l, err := ParseLocal(start)
	if err != nil {
		t.Fatal(err)
	}
	s := Schedule{Start: l, Zone: zone(t, zoneName)}
	if rule != "" {
		if s.Rule, err = ParseRule(rule); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func keys(t *testing.T, s Schedule, from, to string, limit int) []string {
	t.Helper()
	a, err := time.Parse(time.RFC3339, from)
	if err != nil {
		t.Fatal(err)
	}
	b, err := time.Parse(time.RFC3339, to)
	if err != nil {
		t.Fatal(err)
	}
	occ, err := s.Occurrences(a, b, limit)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, o := range occ {
		out = append(out, o.Key)
	}
	return out
}

func TestRuleExpansion(t *testing.T) {
	const far = "2040-01-01T00:00:00Z"
	cases := []struct {
		name, start, rule string
		limit             int
		want              []string
	}{
		{"daily every 2 days, count", "2026-09-01T09:00:00", "FREQ=DAILY;INTERVAL=2;COUNT=3", 0,
			[]string{"2026-09-01T09:00:00", "2026-09-03T09:00:00", "2026-09-05T09:00:00"}},
		{"weekly Tuesday and Thursday for 4", "2026-09-01T08:00:00", "FREQ=WEEKLY;BYDAY=TU,TH;COUNT=4", 0,
			[]string{"2026-09-01T08:00:00", "2026-09-03T08:00:00", "2026-09-08T08:00:00", "2026-09-10T08:00:00"}},
		{"every other week, Sunday week start (RFC 5545 example)", "1997-08-05T09:00:00", "FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=SU", 0,
			[]string{"1997-08-05T09:00:00", "1997-08-17T09:00:00", "1997-08-19T09:00:00", "1997-08-31T09:00:00"}},
		{"same rule, Monday week start (RFC 5545 example)", "1997-08-05T09:00:00", "FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=MO", 0,
			[]string{"1997-08-05T09:00:00", "1997-08-10T09:00:00", "1997-08-19T09:00:00", "1997-08-24T09:00:00"}},
		{"monthly on the 31st skips short months", "2026-01-31T10:00:00", "FREQ=MONTHLY;COUNT=4", 0,
			[]string{"2026-01-31T10:00:00", "2026-03-31T10:00:00", "2026-05-31T10:00:00", "2026-07-31T10:00:00"}},
		{"last day of the month", "2026-01-31T10:00:00", "FREQ=MONTHLY;BYMONTHDAY=-1;COUNT=4", 0,
			[]string{"2026-01-31T10:00:00", "2026-02-28T10:00:00", "2026-03-31T10:00:00", "2026-04-30T10:00:00"}},
		{"second Saturday of the month", "2026-01-10T10:00:00", "FREQ=MONTHLY;BYDAY=2SA;COUNT=3", 0,
			[]string{"2026-01-10T10:00:00", "2026-02-14T10:00:00", "2026-03-14T10:00:00"}},
		{"last Friday of the month", "2026-01-30T10:00:00", "FREQ=MONTHLY;BYDAY=-1FR;COUNT=3", 0,
			[]string{"2026-01-30T10:00:00", "2026-02-27T10:00:00", "2026-03-27T10:00:00"}},
		{"last weekday of the month with BYSETPOS", "2026-01-30T17:00:00", "FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1;COUNT=3", 0,
			[]string{"2026-01-30T17:00:00", "2026-02-27T17:00:00", "2026-03-31T17:00:00"}},
		{"leap day yearly only in leap years", "2024-02-29T12:00:00", "FREQ=YEARLY;COUNT=3", 0,
			[]string{"2024-02-29T12:00:00", "2028-02-29T12:00:00", "2032-02-29T12:00:00"}},
		{"yearly birthday", "2026-06-15", "FREQ=YEARLY;COUNT=2", 0,
			[]string{"2026-06-15", "2027-06-15"}},
		{"yearly 100th day", "2026-04-10T07:00:00", "FREQ=YEARLY;BYYEARDAY=100;COUNT=2", 0,
			[]string{"2026-04-10T07:00:00", "2027-04-10T07:00:00"}},
		{"US Thanksgiving: fourth Thursday of November", "2026-11-26T12:00:00", "FREQ=YEARLY;BYMONTH=11;BYDAY=4TH;COUNT=3", 0,
			[]string{"2026-11-26T12:00:00", "2027-11-25T12:00:00", "2028-11-23T12:00:00"}},
		{"several times a day", "2026-09-01T08:00:00", "FREQ=DAILY;BYHOUR=8,12,18;COUNT=4", 0,
			[]string{"2026-09-01T08:00:00", "2026-09-01T12:00:00", "2026-09-01T18:00:00", "2026-09-02T08:00:00"}},
		{"until date is inclusive", "2026-09-01T08:00:00", "FREQ=DAILY;UNTIL=20260903", 0,
			[]string{"2026-09-01T08:00:00", "2026-09-02T08:00:00", "2026-09-03T08:00:00"}},
		{"limit", "2026-09-01T08:00:00", "FREQ=DAILY", 2,
			[]string{"2026-09-01T08:00:00", "2026-09-02T08:00:00"}},
		{"no rule is a single occurrence", "2026-09-01T08:00:00", "", 0,
			[]string{"2026-09-01T08:00:00"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := keys(t, sched(t, "UTC", c.start, c.rule), "1990-01-01T00:00:00Z", far, c.limit)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v\nwant %v", got, c.want)
			}
		})
	}
}

func TestExceptionsAndExtraDates(t *testing.T) {
	s := sched(t, "UTC", "2026-09-01T08:00:00", "FREQ=DAILY;COUNT=4")
	ex, _ := ParseLocal("2026-09-02T08:00:00")
	exDay, _ := ParseLocal("2026-09-04")
	extra, _ := ParseLocal("2026-09-10T18:30:00")
	s.ExDates = []Local{ex, exDay}
	s.RDates = []Local{extra, extra}
	got := keys(t, s, "2026-01-01T00:00:00Z", "2027-01-01T00:00:00Z", 0)
	want := []string{"2026-09-01T08:00:00", "2026-09-03T08:00:00", "2026-09-10T18:30:00"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestWindowIsAfterExclusiveAndUpToInclusive(t *testing.T) {
	s := sched(t, "UTC", "2026-09-01T08:00:00", "FREQ=DAILY")
	got := keys(t, s, "2026-09-02T08:00:00Z", "2026-09-04T08:00:00Z", 0)
	want := []string{"2026-09-03T08:00:00", "2026-09-04T08:00:00"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestStartingFarInTheFutureOfTheStartMatchesStartingAtTheStart(t *testing.T) {
	// Skipping whole periods must not change which days a rule picks.
	rules := []string{"FREQ=DAILY;INTERVAL=3", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,FR", "FREQ=MONTHLY;INTERVAL=5;BYDAY=2TU", "FREQ=YEARLY;INTERVAL=3;BYMONTH=2;BYMONTHDAY=29"}
	for _, r := range rules {
		s := sched(t, "Europe/London", "2020-02-29T07:30:00", r)
		all := keys(t, s, "2019-01-01T00:00:00Z", "2032-01-01T00:00:00Z", 0)
		tail := keys(t, s, "2027-03-05T00:00:00Z", "2032-01-01T00:00:00Z", 0)
		var want []string
		for _, k := range all {
			if k > "2027-03-05" {
				want = append(want, k)
			}
		}
		if !reflect.DeepEqual(tail, want) {
			t.Errorf("%s: window differs from full run:\n%v\n%v", r, tail, want)
		}
	}
}

func TestNeverMatchingRuleEnds(t *testing.T) {
	s := sched(t, "UTC", "2026-01-30T08:00:00", "FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30")
	if _, ok, err := s.Next(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil || ok {
		t.Fatalf("expected nothing, got ok=%v err=%v", ok, err)
	}
}

func TestParseRuleRoundTripAndErrors(t *testing.T) {
	for _, in := range []string{
		"FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE;WKST=SU",
		"FREQ=MONTHLY;COUNT=5;BYDAY=-1FR",
		"FREQ=YEARLY;UNTIL=20301231T000000Z;BYMONTH=11;BYDAY=4TH",
		"FREQ=DAILY;UNTIL=20261231;BYHOUR=8,12",
	} {
		r, err := ParseRule("rrule:" + strings.ToLower(in))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		if got := r.String(); got != in {
			t.Errorf("round trip: got %s want %s", got, in)
		}
	}
	for in, why := range map[string]string{
		"":                                  "empty",
		"INTERVAL=2":                        "no freq",
		"FREQ=HOURLY":                       "unsupported",
		"FREQ=YEARLY;BYWEEKNO=20":           "unsupported",
		"FREQ=DAILY;COUNT=2;UNTIL=20260101": "count and until",
		"FREQ=DAILY;BYDAY=2MO":              "ordinal on daily",
		"FREQ=WEEKLY;BYMONTHDAY=3":          "monthday on weekly",
		"FREQ=MONTHLY;BYMONTHDAY=0":         "zero day",
		"FREQ=MONTHLY;BYMONTHDAY=32":        "range",
		"FREQ=MONTHLY;BYSETPOS=1":           "setpos alone",
		"FREQ=DAILY;FREQ=DAILY":             "twice",
		"FREQ=DAILY;FOO=1":                  "unknown",
		"FREQ=DAILY;INTERVAL=0":             "interval",
	} {
		if _, err := ParseRule(in); err == nil {
			t.Errorf("%q (%s) should be refused", in, why)
		}
	}
}

func TestICalStringPutsUntilInUTC(t *testing.T) {
	zone, _ := time.LoadLocation("Europe/London")
	r, err := ParseRule("FREQ=WEEKLY;UNTIL=20260705T190000;BYDAY=SU")
	if err != nil {
		t.Fatal(err)
	}
	if got := r.ICalString(zone); got != "FREQ=WEEKLY;UNTIL=20260705T180000Z;BYDAY=SU" {
		t.Fatalf("%s", got)
	}
	d, _ := ParseRule("FREQ=DAILY;UNTIL=20260705")
	if got := d.ICalString(zone); got != "FREQ=DAILY;UNTIL=20260705" {
		t.Fatalf("%s", got)
	}
}
