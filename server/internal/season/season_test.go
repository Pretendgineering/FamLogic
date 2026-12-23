package season

import "testing"

func TestRanges(t *testing.T) {
	for _, c := range []struct {
		from, to, date string
		want           bool
	}{
		{"", "", "2026-06-15", true},
		{"06-01", "08-31", "2026-06-01", true},
		{"06-01", "08-31", "2026-08-31", true},
		{"06-01", "08-31", "2026-09-01", false},
		{"11-01", "02-28", "2026-12-25", true},
		{"11-01", "02-28", "2027-02-15", true},
		{"11-01", "02-28", "2027-03-01", false},
		{"11-01", "02-29", "2028-02-29", true},
		{"02-29", "03-15", "2027-03-01", true}, // a year with no 29 February still starts on 1 March
		{"02-29", "03-15", "2027-02-28", false},
	} {
		if got := In(c.from, c.to, c.date); got != c.want {
			t.Errorf("In(%q,%q,%q) = %v, want %v", c.from, c.to, c.date, got, c.want)
		}
	}
}

func TestNextStart(t *testing.T) {
	for _, c := range []struct{ from, to, date, want string }{
		{"", "", "2026-06-15", "2026-06-15"},
		{"10-01", "11-30", "2026-10-05", "2026-10-05"}, // in season stays
		{"10-01", "11-30", "2026-07-04", "2026-10-01"}, // before this year's season
		{"10-01", "11-30", "2026-12-20", "2027-10-01"}, // after: next year
		{"11-01", "02-28", "2027-03-10", "2027-11-01"}, // wrapping range
		{"11-01", "02-28", "2026-12-25", "2026-12-25"}, // inside the wrap
		{"02-29", "03-31", "2027-01-10", "2027-03-01"}, // no 29 Feb in 2027
		{"02-29", "03-31", "2028-01-10", "2028-02-29"}, // 2028 has one
	} {
		if got := NextStart(c.from, c.to, c.date); got != c.want {
			t.Errorf("NextStart(%q,%q,%q) = %q, want %q", c.from, c.to, c.date, got, c.want)
		}
	}
	if !Check("", "") || Check("06-01", "") || Check("13-01", "02-01") || !Check("02-29", "03-01") {
		t.Fatal("Check")
	}
}
