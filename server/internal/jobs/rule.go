package jobs

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrUnsupported is returned for a valid RFC 5545 rule part FamLogic does not
// implement (sub-daily frequencies, BYWEEKNO, BYEASTER). Such a rule is
// refused rather than silently misread.
var ErrUnsupported = errors.New("jobs: recurrence rule part not supported")

// DayRef is a BYDAY entry: a weekday with an optional ordinal (2 for the
// second, -1 for the last).
type DayRef struct {
	N   int
	Day time.Weekday
}

// Until is an UNTIL limit. UTC says it was written with a trailing Z and so
// names an instant; otherwise it is a wall-clock bound in the schedule's zone.
type Until struct {
	c        civil
	dateOnly bool
	UTC      bool
}

// Rule is a parsed RFC 5545 RRULE for DAILY, WEEKLY, MONTHLY and YEARLY
// frequencies.
type Rule struct {
	Freq       string
	Interval   int
	Count      int
	Until      *Until
	ByMonth    []int
	ByMonthDay []int
	ByYearDay  []int
	ByDay      []DayRef
	ByHour     []int
	ByMinute   []int
	BySecond   []int
	BySetPos   []int
	Wkst       time.Weekday
}

var dayCodes = map[string]time.Weekday{"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday, "TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday}
var dayNames = [...]string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}

// ParseRule reads an RRULE value such as "FREQ=WEEKLY;BYDAY=MO,WE". A leading
// "RRULE:" is accepted. Parts are case-insensitive and may not repeat.
func ParseRule(s string) (*Rule, error) {
	s = strings.TrimSpace(s)
	if len(s) >= 6 && strings.EqualFold(s[:6], "RRULE:") {
		s = s[6:]
	}
	if s == "" {
		return nil, errors.New("jobs: empty recurrence rule")
	}
	r := &Rule{Interval: 1, Wkst: time.Monday}
	seen := map[string]bool{}
	for _, part := range strings.Split(s, ";") {
		k, v, ok := strings.Cut(part, "=")
		k = strings.ToUpper(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		if !ok || k == "" || v == "" {
			return nil, fmt.Errorf("jobs: bad recurrence rule part %q", part)
		}
		if seen[k] {
			return nil, fmt.Errorf("jobs: %s given twice", k)
		}
		seen[k] = true
		var err error
		switch k {
		case "FREQ":
			f := strings.ToUpper(v)
			switch f {
			case "DAILY", "WEEKLY", "MONTHLY", "YEARLY":
				r.Freq = f
			case "SECONDLY", "MINUTELY", "HOURLY":
				return nil, fmt.Errorf("%w: FREQ=%s", ErrUnsupported, f)
			default:
				return nil, fmt.Errorf("jobs: unknown FREQ %q", v)
			}
		case "INTERVAL":
			r.Interval, err = atoiRange(v, 1, 1000, k)
		case "COUNT":
			r.Count, err = atoiRange(v, 1, 1000000, k)
		case "UNTIL":
			r.Until, err = parseUntil(v)
		case "BYMONTH":
			r.ByMonth, err = intList(v, 1, 12, false, k)
		case "BYMONTHDAY":
			r.ByMonthDay, err = intList(v, 1, 31, true, k)
		case "BYYEARDAY":
			r.ByYearDay, err = intList(v, 1, 366, true, k)
		case "BYHOUR":
			r.ByHour, err = intList(v, 0, 23, false, k)
		case "BYMINUTE":
			r.ByMinute, err = intList(v, 0, 59, false, k)
		case "BYSECOND":
			r.BySecond, err = intList(v, 0, 59, false, k)
		case "BYSETPOS":
			r.BySetPos, err = intList(v, 1, 366, true, k)
		case "BYDAY":
			r.ByDay, err = parseByDay(v)
		case "WKST":
			wd, ok := dayCodes[strings.ToUpper(v)]
			if !ok {
				return nil, fmt.Errorf("jobs: bad WKST %q", v)
			}
			r.Wkst = wd
		case "BYWEEKNO", "BYEASTER":
			return nil, fmt.Errorf("%w: %s", ErrUnsupported, k)
		default:
			return nil, fmt.Errorf("jobs: unknown recurrence rule part %q", k)
		}
		if err != nil {
			return nil, err
		}
	}
	if r.Freq == "" {
		return nil, errors.New("jobs: recurrence rule has no FREQ")
	}
	if r.Count > 0 && r.Until != nil {
		return nil, errors.New("jobs: COUNT and UNTIL cannot both be given")
	}
	if len(r.BySetPos) > 0 && len(r.ByMonth)+len(r.ByMonthDay)+len(r.ByYearDay)+len(r.ByDay)+len(r.ByHour)+len(r.ByMinute)+len(r.BySecond) == 0 {
		return nil, errors.New("jobs: BYSETPOS needs another BY part")
	}
	if len(r.ByYearDay) > 0 && r.Freq != "YEARLY" {
		return nil, errors.New("jobs: BYYEARDAY is only for YEARLY")
	}
	if len(r.ByMonthDay) > 0 && r.Freq == "WEEKLY" {
		return nil, errors.New("jobs: BYMONTHDAY is not allowed with WEEKLY")
	}
	if r.Freq != "MONTHLY" && r.Freq != "YEARLY" {
		for _, d := range r.ByDay {
			if d.N != 0 {
				return nil, errors.New("jobs: a numbered BYDAY needs MONTHLY or YEARLY")
			}
		}
	}
	return r, nil
}

func atoiRange(v string, lo, hi int, name string) (int, error) {
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("jobs: %s must be %d to %d", name, lo, hi)
	}
	return n, nil
}

func intList(v string, lo, hi int, signed bool, name string) ([]int, error) {
	var out []int
	for _, p := range strings.Split(v, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		a := n
		if a < 0 && signed {
			a = -a
		}
		if err != nil || n == 0 && lo > 0 || a < lo || a > hi {
			return nil, fmt.Errorf("jobs: bad %s value %q", name, p)
		}
		out = append(out, n)
	}
	return out, nil
}

func parseByDay(v string) ([]DayRef, error) {
	var out []DayRef
	for _, p := range strings.Split(v, ",") {
		p = strings.ToUpper(strings.TrimSpace(p))
		if len(p) < 2 {
			return nil, fmt.Errorf("jobs: bad BYDAY value %q", p)
		}
		wd, ok := dayCodes[p[len(p)-2:]]
		if !ok {
			return nil, fmt.Errorf("jobs: bad BYDAY value %q", p)
		}
		n := 0
		if ord := p[:len(p)-2]; ord != "" {
			var err error
			if n, err = strconv.Atoi(ord); err != nil || n == 0 || n > 53 || n < -53 {
				return nil, fmt.Errorf("jobs: bad BYDAY value %q", p)
			}
		}
		out = append(out, DayRef{N: n, Day: wd})
	}
	return out, nil
}

func parseUntil(v string) (*Until, error) {
	v = strings.ToUpper(v)
	switch {
	case strings.HasSuffix(v, "Z"):
		t, err := time.Parse("20060102T150405Z", v)
		if err != nil {
			return nil, fmt.Errorf("jobs: bad UNTIL %q", v)
		}
		return &Until{c: fromT(t), UTC: true}, nil
	case strings.Contains(v, "T"):
		t, err := time.Parse("20060102T150405", v)
		if err != nil {
			return nil, fmt.Errorf("jobs: bad UNTIL %q", v)
		}
		return &Until{c: fromT(t)}, nil
	}
	t, err := time.Parse("20060102", v)
	if err != nil {
		return nil, fmt.Errorf("jobs: bad UNTIL %q", v)
	}
	return &Until{c: fromT(t), dateOnly: true}, nil
}

// String returns the canonical form, which parses back to an equal rule.
func (r *Rule) String() string {
	p := []string{"FREQ=" + r.Freq}
	if r.Interval > 1 {
		p = append(p, "INTERVAL="+strconv.Itoa(r.Interval))
	}
	if r.Count > 0 {
		p = append(p, "COUNT="+strconv.Itoa(r.Count))
	}
	if u := r.Until; u != nil {
		switch {
		case u.dateOnly:
			p = append(p, "UNTIL="+u.c.t().Format("20060102"))
		case u.UTC:
			p = append(p, "UNTIL="+u.c.t().Format("20060102T150405Z"))
		default:
			p = append(p, "UNTIL="+u.c.t().Format("20060102T150405"))
		}
	}
	add := func(name string, v []int) {
		if len(v) == 0 {
			return
		}
		s := make([]string, len(v))
		for i, n := range v {
			s[i] = strconv.Itoa(n)
		}
		p = append(p, name+"="+strings.Join(s, ","))
	}
	add("BYMONTH", r.ByMonth)
	add("BYYEARDAY", r.ByYearDay)
	add("BYMONTHDAY", r.ByMonthDay)
	if len(r.ByDay) > 0 {
		s := make([]string, len(r.ByDay))
		for i, d := range r.ByDay {
			if d.N != 0 {
				s[i] = strconv.Itoa(d.N)
			}
			s[i] += dayNames[d.Day]
		}
		p = append(p, "BYDAY="+strings.Join(s, ","))
	}
	add("BYHOUR", r.ByHour)
	add("BYMINUTE", r.ByMinute)
	add("BYSECOND", r.BySecond)
	add("BYSETPOS", r.BySetPos)
	if r.Wkst != time.Monday {
		p = append(p, "WKST="+dayNames[r.Wkst])
	}
	return strings.Join(p, ";")
}

// weekStart returns the first day of the week (per WKST) containing d.
func (r *Rule) weekStart(d civil) civil {
	back := (int(d.weekday()) - int(r.Wkst) + 7) % 7
	return d.date().addDays(-back)
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// firstPeriod returns the period index to begin from for a search starting at
// lo. Without COUNT every period is independent, so earlier ones are skipped.
func (r *Rule) firstPeriod(dt, lo civil) int {
	if r.Count > 0 || !dt.before(lo) {
		return 0
	}
	var diff int
	switch r.Freq {
	case "DAILY":
		diff = int(lo.date().t().Sub(dt.date().t()).Hours() / 24)
	case "WEEKLY":
		diff = int(r.weekStart(lo).t().Sub(r.weekStart(dt).t()).Hours() / 24 / 7)
	case "MONTHLY":
		diff = (lo.y-dt.y)*12 + int(lo.mo-dt.mo)
	default:
		diff = lo.y - dt.y
	}
	if k := diff/r.Interval - 1; k > 0 {
		return k
	}
	return 0
}

// periodDays lists the dates of period k that the rule's day parts accept.
func (r *Rule) periodDays(dt civil, k int) []civil {
	var universe []civil
	n := k * r.Interval
	switch r.Freq {
	case "DAILY":
		universe = []civil{dt.date().addDays(n)}
	case "WEEKLY":
		ws := r.weekStart(dt).addDays(7 * n)
		for i := 0; i < 7; i++ {
			universe = append(universe, ws.addDays(i))
		}
	case "MONTHLY":
		first := fromT(time.Date(dt.y, dt.mo+time.Month(n), 1, 0, 0, 0, 0, time.UTC))
		for d := 1; d <= daysInMonth(first.y, first.mo); d++ {
			universe = append(universe, civil{y: first.y, mo: first.mo, d: d})
		}
	default:
		y := dt.y + n
		for d := 0; d < daysInYear(y); d++ {
			universe = append(universe, fromT(time.Date(y, 1, 1+d, 0, 0, 0, 0, time.UTC)))
		}
	}
	var out []civil
	for _, d := range universe {
		if r.acceptDay(dt, d) {
			out = append(out, d)
		}
	}
	return out
}

func (r *Rule) acceptDay(dt, d civil) bool {
	if len(r.ByMonth) > 0 && !has(r.ByMonth, int(d.mo)) {
		return false
	}
	if len(r.ByYearDay) > 0 && !hasSigned(r.ByYearDay, d.yearDay(), daysInYear(d.y)) {
		return false
	}
	if len(r.ByMonthDay) > 0 && !hasSigned(r.ByMonthDay, d.d, daysInMonth(d.y, d.mo)) {
		return false
	}
	if len(r.ByDay) > 0 {
		ok := false
		for _, ref := range r.ByDay {
			if ref.Day != d.weekday() {
				continue
			}
			if ref.N == 0 || r.nth(d, ref.N) {
				ok = true
				break
			}
		}
		return ok
	}
	if len(r.ByMonthDay)+len(r.ByYearDay) > 0 {
		return true
	}
	switch r.Freq { // nothing chose the day: follow DTSTART
	case "WEEKLY":
		return d.weekday() == dt.weekday()
	case "MONTHLY":
		return d.d == dt.d
	case "YEARLY":
		return d.d == dt.d && (len(r.ByMonth) > 0 || d.mo == dt.mo)
	}
	return true
}

// nth reports whether d is the nth (or, if negative, nth from last) such
// weekday within its month, or within its year for a YEARLY rule with no BYMONTH.
func (r *Rule) nth(d civil, n int) bool {
	day, total := d.d, daysInMonth(d.y, d.mo)
	if r.Freq == "YEARLY" && len(r.ByMonth) == 0 {
		day, total = d.yearDay(), daysInYear(d.y)
	}
	if n > 0 {
		return (day-1)/7+1 == n
	}
	return (total-day)/7+1 == -n
}

func has(l []int, v int) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func hasSigned(l []int, v, size int) bool {
	for _, x := range l {
		if x == v || x < 0 && size+x+1 == v {
			return true
		}
	}
	return false
}

func sortedOr(l []int, def int) []int {
	if len(l) == 0 {
		return []int{def}
	}
	out := append([]int(nil), l...)
	sort.Ints(out)
	return out
}

// each calls fn with every occurrence, in order, from the first period that
// could reach lo until fn returns false, the rule ends, or a candidate passes
// stop. Candidates before dt are never produced. Candidates before lo may be.
func (r *Rule) each(dt civil, allDay bool, lo, stop civil, untilOK func(civil) bool, fn func(civil) bool) error {
	hours, mins, secs := sortedOr(r.ByHour, dt.h), sortedOr(r.ByMinute, dt.mi), sortedOr(r.BySecond, dt.s)
	if allDay {
		hours, mins, secs = []int{0}, []int{0}, []int{0}
	}
	count := 0
	for k, empty := r.firstPeriod(dt, lo), 0; ; k++ {
		days := r.periodDays(dt, k)
		if len(days) == 0 {
			// A rule like 30 February never matches; stop searching far past the bound.
			if empty++; empty > 20000 {
				return nil
			}
			if r.periodAnchor(dt, k).before(stop) {
				continue
			}
			return nil
		}
		empty = 0
		var set []civil
		for _, d := range days {
			for _, h := range hours {
				for _, m := range mins {
					for _, s := range secs {
						set = append(set, civil{d.y, d.mo, d.d, h, m, s})
					}
				}
			}
		}
		if len(r.BySetPos) > 0 {
			var pick []civil
			for _, p := range r.BySetPos {
				i := p - 1
				if p < 0 {
					i = len(set) + p
				}
				if i >= 0 && i < len(set) {
					pick = append(pick, set[i])
				}
			}
			sort.Slice(pick, func(a, b int) bool { return pick[a].before(pick[b]) })
			set = pick
		}
		for _, c := range set {
			if c.before(dt) {
				continue
			}
			if !untilOK(c) || stop.before(c) {
				return nil
			}
			if count++; r.Count > 0 && count > r.Count {
				return nil
			}
			if !fn(c) {
				return nil
			}
		}
		if stop.before(r.periodAnchor(dt, k+1)) {
			return nil
		}
	}
}

// periodAnchor is the first date a period could produce.
func (r *Rule) periodAnchor(dt civil, k int) civil {
	n := k * r.Interval
	switch r.Freq {
	case "DAILY":
		return dt.date().addDays(n)
	case "WEEKLY":
		return r.weekStart(dt).addDays(7 * n)
	case "MONTHLY":
		return fromT(time.Date(dt.y, dt.mo+time.Month(n), 1, 0, 0, 0, 0, time.UTC))
	}
	return civil{y: dt.y + n, mo: 1, d: 1}
}

// EndedBefore returns a copy of the rule that stops before the occurrence at
// l, for splitting a series: "this and following" ends the old series just
// before the first changed occurrence. COUNT is dropped for an UNTIL, which
// keeps the earlier occurrences exactly as they were.
func (r *Rule) EndedBefore(l Local) *Rule {
	cp := *r
	cp.Count = 0
	prev := l.Plus(-time.Second)
	if l.dateOnly {
		prev = l.Plus(-24 * time.Hour)
	}
	cp.Until = &Until{c: prev.c, dateOnly: l.dateOnly}
	return &cp
}

// ICalString is String for use beside a DTSTART with a TZID: iCalendar wants
// such a rule's UNTIL in UTC, so a wall-clock UNTIL is converted using zone.
func (r *Rule) ICalString(zone *time.Location) string {
	if r.Until == nil || r.Until.dateOnly || r.Until.UTC {
		return r.String()
	}
	cp := *r
	cp.Until = &Until{c: fromT(resolve(r.Until.c, zone).UTC()), UTC: true}
	return cp.String()
}
