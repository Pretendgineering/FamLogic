// Package season is the yearly month-day range shared by seasonal chores and
// seasonal maintenance jobs. A range is two month-days, both inclusive, that may
// wrap the new year (11-01 to 02-28). 29 February is allowed.
package season

import "time"

// Valid reports whether s is a month-day such as "06-01".
func Valid(s string) bool {
	if len(s) != 5 || s[2] != '-' {
		return false
	}
	_, err := time.Parse("2006-01-02", "2000-"+s) // 2000 was a leap year
	return err == nil
}

// Check reports whether from and to are either both empty (all year) or both valid.
func Check(from, to string) bool {
	if from == "" && to == "" {
		return true
	}
	return from != "" && to != "" && Valid(from) && Valid(to)
}

// In reports whether a local date (or a wall-clock key starting with one,
// "2026-12-20T09:00:00") falls in the range. No range means all year.
func In(from, to, date string) bool {
	if from == "" || to == "" || len(date) < 10 {
		return true
	}
	md := date[5:10]
	if from <= to {
		return md >= from && md <= to
	}
	return md >= from || md <= to
}

// NextStart is the first date on or after date that is in season: date itself
// when it is, otherwise the first day of the next season. A season that starts
// on 29 February starts on 1 March in a year that has none.
func NextStart(from, to, date string) string {
	if In(from, to, date) || len(date) < 10 {
		return date
	}
	d, err := time.Parse("2006-01-02", date[:10])
	if err != nil {
		return date
	}
	y := d.Year()
	cand := startIn(y, from)
	if cand.Before(d) {
		cand = startIn(y+1, from)
	}
	return cand.Format("2006-01-02")
}

func startIn(year int, md string) time.Time {
	t, _ := time.Parse("2006-01-02", "2000-"+md)
	return time.Date(year, t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) // 29 Feb becomes 1 Mar when the year has none
}
