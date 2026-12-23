package dayprofiles

import (
	"sort"
	"strings"
	"time"
)

// Rule is a recurring or dated assignment of a kind of day. Subject is a membership id, or empty for the whole group.
// Weekdays is a bit mask (bit 0 is Monday); 0 means every day. From and To (2026-12-25) are empty when open.
type Rule struct {
	ID, Subject, ProfileID string
	Weekdays               int
	From, To               string
	// EveryWeeks repeats the rule every that many weeks, counted from the week (Monday to Sunday) of From, so
	// 2 is every other week. 0 or 1 is every week. It needs From.
	EveryWeeks int
	CreatedAt  string
}

// Override is a temporary assignment for a span of dates. It sits above every rule and leaves them as they are.
type Override struct {
	ID, Subject, ProfileID string
	From, To               string
	CreatedAt              string
}

// Resolution says which kind of day a date is for a person, and why.
type Resolution struct {
	Date      string
	ProfileID string // empty when no profile applies
	// Source is "override", "rule" or "none"; Scope is "person" or "group".
	Source, Scope string
	By            string // the rule or override that decided
	// Conflict is true when two assignments of the same strength disagreed; the newest won and Others names the rest.
	Conflict bool
	Others   []string
	// Packing is the kind's packing note, filled in for people who may read the day.
	Packing string
}

const day = "2006-01-02"

func weekdayBit(d time.Time) int { return 1 << ((int(d.Weekday()) + 6) % 7) }

func covers(from, to, date string) bool {
	return (from == "" || date >= from) && (to == "" || date <= to)
}

func spanDays(from, to string) int {
	if from == "" || to == "" {
		return 1 << 20 // open spans are the widest
	}
	a, err1 := time.Parse(day, from)
	b, err2 := time.Parse(day, to)
	if err1 != nil || err2 != nil {
		return 1 << 20
	}
	return int(b.Sub(a).Hours()/24) + 1
}

type cand struct {
	id, profile, created string
	scope                string
	rank                 [3]int // lower is stronger: person before group, then narrower span, then named weekdays before every day
}

func less(a, b cand) bool {
	for i := range a.rank {
		if a.rank[i] != b.rank[i] {
			return a.rank[i] < b.rank[i]
		}
	}
	return a.created > b.created // newest first
}

func sameStrength(a, b cand) bool { return a.rank == b.rank }

// Resolve decides the kind of day for a membership on a date. Order, strongest first: an override for the person,
// an override for the group, a rule for the person, a rule for the group. Within one of those, a dated rule beats
// an undated one, a shorter span beats a longer one, and named weekdays beat every day. If two of equal strength
// still disagree, the newest wins and the result says so (Conflict), so a person can fix it on purpose.
func Resolve(subject, date string, rules []Rule, overrides []Override) Resolution {
	t, err := time.Parse(day, date)
	res := Resolution{Date: date, Source: "none"}
	if err != nil {
		return res
	}
	bit := weekdayBit(t)
	pick := func(cs []cand) (Resolution, bool) {
		if len(cs) == 0 {
			return Resolution{}, false
		}
		sort.Slice(cs, func(i, j int) bool { return less(cs[i], cs[j]) })
		r := Resolution{Date: date, ProfileID: cs[0].profile, By: cs[0].id, Scope: cs[0].scope}
		for _, o := range cs[1:] {
			if sameStrength(cs[0], o) && o.profile != cs[0].profile {
				r.Conflict = true
				r.Others = append(r.Others, o.id)
			}
		}
		return r, true
	}
	for _, scope := range []string{"person", "group"} {
		var cs []cand
		for _, o := range overrides {
			if (scope == "person") != (o.Subject != "") || (o.Subject != "" && o.Subject != subject) || !covers(o.From, o.To, date) {
				continue
			}
			cs = append(cs, cand{id: o.ID, profile: o.ProfileID, created: o.CreatedAt, scope: scope, rank: [3]int{0, spanDays(o.From, o.To), 0}})
		}
		if r, ok := pick(cs); ok {
			r.Source = "override"
			return r
		}
	}
	for _, scope := range []string{"person", "group"} {
		var cs []cand
		for _, r := range rules {
			if (scope == "person") != (r.Subject != "") || (r.Subject != "" && r.Subject != subject) || !covers(r.From, r.To, date) {
				continue
			}
			if r.Weekdays != 0 && r.Weekdays&bit == 0 {
				continue
			}
			if !inWeek(r, t) {
				continue
			}
			dated := 1
			if r.From != "" || r.To != "" {
				dated = 0
			}
			named := 1
			if r.Weekdays != 0 {
				named = 0
			}
			cs = append(cs, cand{id: r.ID, profile: r.ProfileID, created: r.CreatedAt, scope: scope, rank: [3]int{dated, spanDays(r.From, r.To), named}})
		}
		if r, ok := pick(cs); ok {
			r.Source = "rule"
			return r
		}
	}
	return res
}

// WeekdaysMask turns weekdays (0 is Monday) into the stored mask. A list that names none means every day.
func WeekdaysMask(days []int) (int, bool) {
	m := 0
	for _, d := range days {
		if d < 0 || d > 6 {
			return 0, false
		}
		m |= 1 << d
	}
	return m, true
}

// WeekdaysList is the other way.
func WeekdaysList(mask int) []int {
	out := []int{}
	for d := 0; d < 7; d++ {
		if mask&(1<<d) != 0 {
			out = append(out, d)
		}
	}
	return out
}

func validDay(s string) bool { _, err := time.Parse(day, s); return err == nil }

func cleanName(s string) string { return strings.Join(strings.Fields(s), " ") }

// MaxEveryWeeks bounds how far apart a repeating rule's weeks may be.
const MaxEveryWeeks = 8

func mondayOf(t time.Time) time.Time {
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
}

// inWeek says whether a rule that repeats every few weeks is on in the week of t.
func inWeek(r Rule, t time.Time) bool {
	if r.EveryWeeks <= 1 || r.From == "" {
		return true
	}
	from, err := time.Parse(day, r.From)
	if err != nil {
		return true
	}
	weeks := int(mondayOf(t).Sub(mondayOf(from)).Hours()/24) / 7
	return weeks >= 0 && weeks%r.EveryWeeks == 0
}
