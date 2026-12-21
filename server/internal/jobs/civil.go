package jobs

import (
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // named zones must work in a minimal container image
)

// civil is a calendar date and wall-clock time with no zone. It is always
// computed through UTC so that daylight-saving changes cannot disturb the
// date arithmetic; a zone is applied only by resolve.
type civil struct {
	y        int
	mo       time.Month
	d        int
	h, mi, s int
}

func (c civil) t() time.Time { return time.Date(c.y, c.mo, c.d, c.h, c.mi, c.s, 0, time.UTC) }

func fromT(t time.Time) civil {
	return civil{t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second()}
}

func (c civil) addDays(n int) civil { return fromT(c.t().AddDate(0, 0, n)) }
func (c civil) date() civil         { return civil{y: c.y, mo: c.mo, d: c.d} }
func (c civil) before(o civil) bool { return c.t().Before(o.t()) }
func (c civil) weekday() time.Weekday {
	return c.t().Weekday()
}
func (c civil) yearDay() int { return c.t().YearDay() }

func daysInMonth(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func daysInYear(y int) int {
	return time.Date(y+1, 1, 0, 0, 0, 0, 0, time.UTC).YearDay()
}

// Local is a wall-clock time in a schedule's named zone: a date with a time,
// or a date alone for an all-day occurrence. Its string form
// ("2026-03-08T02:30:00" or "2026-03-08") is the occurrence key, so the key
// does not change when a daylight-saving rule moves the real instant.
type Local struct {
	c        civil
	dateOnly bool
}

// ParseLocal reads "2006-01-02", "2006-01-02T15:04" or "2006-01-02T15:04:05".
func ParseLocal(s string) (Local, error) {
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.Parse(layout, s); err == nil {
			return Local{c: fromT(t)}, nil
		}
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return Local{c: fromT(t), dateOnly: true}, nil
	}
	return Local{}, fmt.Errorf("jobs: %q is not a local date or date and time", s)
}

// LocalOf returns the wall-clock reading of t in zone.
func LocalOf(t time.Time, zone *time.Location) Local {
	return Local{c: fromT(t.In(zone))}
}

// String is the stable key form.
func (l Local) String() string {
	if l.dateOnly {
		return l.c.t().Format("2006-01-02")
	}
	return l.c.t().Format("2006-01-02T15:04:05")
}

// DateOnly reports whether this is an all-day value.
func (l Local) DateOnly() bool { return l.dateOnly }

// resolve turns a wall-clock time in loc into an instant by the RFC 5545 rules
// (section 3.3.5): a time that does not exist because the clocks went forward
// is read with the offset from before the change, which lands it after the
// gap (02:30 becomes 03:30); a time that happens twice because the clocks went
// back means the first of the two.
func resolve(c civil, loc *time.Location) time.Time {
	naive := c.t()
	_, before := naive.Add(-24 * time.Hour).In(loc).Zone()
	_, after := naive.Add(24 * time.Hour).In(loc).Zone()
	a := naive.Add(-time.Duration(before) * time.Second)
	if before == after {
		return a
	}
	b := naive.Add(-time.Duration(after) * time.Second)
	okA, okB := fromT(a.In(loc)) == c, fromT(b.In(loc)) == c
	switch {
	case okA && okB:
		if b.Before(a) {
			return b
		}
		return a
	case okA:
		return a
	case okB:
		return b
	default:
		return a
	}
}

// LoadZone loads an IANA zone name; "" and "UTC" give UTC.
func LoadZone(name string) (*time.Location, error) {
	if strings.TrimSpace(name) == "" {
		return time.UTC, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("jobs: unknown time zone %q", name)
	}
	return loc, nil
}

// Plus adds a wall-clock duration to l, reading both ends as calendar time
// (so a day is a day even across a daylight-saving change).
func (l Local) Plus(d time.Duration) Local {
	return Local{c: fromT(l.c.t().Add(d)), dateOnly: l.dateOnly}
}

// Minus is the wall-clock difference l - o, ignoring any zone.
func (l Local) Minus(o Local) time.Duration { return l.c.t().Sub(o.c.t()) }

// Before reports whether l is earlier on the wall clock than o.
func (l Local) Before(o Local) bool { return l.c.before(o.c) }

// In returns the instant l names in zone, by the same gap and overlap rules
// as the schedules.
func (l Local) In(zone *time.Location) time.Time { return resolve(l.c, zone).UTC() }
