package jobs

import (
	"errors"
	"sort"
	"time"
)

// Occurrence is one run of a schedule. Key is the wall-clock start in the
// schedule's zone ("2026-03-08T02:30:00"); it names the occurrence for its
// whole life, whichever instant daylight saving gives it. Start is that
// instant in UTC.
type Occurrence struct {
	Key   string
	Local Local
	Start time.Time
}

// Schedule is one source of occurrences: a start, a named zone, an optional
// rule, and extra or removed dates. Everything is anchored in Zone, so
// "every Monday at 07:00" stays at 07:00 on the wall clock across daylight
// saving, and travelling never moves it silently.
type Schedule struct {
	Start   Local
	Zone    *time.Location
	Rule    *Rule // nil: a single occurrence at Start
	ExDates []Local
	RDates  []Local
}

// horizon bounds Next for rules that may never match again.
const horizon = 10 * 366 * 24 * time.Hour

// Occurrences returns up to limit occurrences whose start is after `after` and
// not after upTo, earliest first. Two occurrences that daylight saving moves
// to the same instant count once (the earlier key wins). limit <= 0 means no
// limit, which the caller must keep reasonable by bounding upTo.
func (s Schedule) Occurrences(after, upTo time.Time, limit int) ([]Occurrence, error) {
	if s.Zone == nil {
		return nil, errors.New("jobs: schedule has no time zone")
	}
	if !after.Before(upTo) {
		return nil, nil
	}
	lo := fromT(after.In(s.Zone)).addDays(-2)
	stop := fromT(upTo.In(s.Zone)).addDays(2)
	allDay := s.Start.dateOnly
	dt := s.Start.c

	var noms []civil
	inRange := func(c civil) bool { return !c.before(lo) && !stop.before(c) }
	if s.Rule == nil {
		if inRange(dt) {
			noms = append(noms, dt)
		}
	} else {
		untilOK := func(civil) bool { return true }
		if u := s.Rule.Until; u != nil {
			untilOK = func(c civil) bool {
				switch {
				case u.dateOnly:
					return !u.c.date().before(c.date())
				case u.UTC:
					return !u.c.t().Before(resolve(c, s.Zone))
				}
				return !u.c.before(c)
			}
		}
		err := s.Rule.each(dt, allDay, lo, stop, untilOK, func(c civil) bool {
			if inRange(c) {
				noms = append(noms, c)
			}
			return limit <= 0 || len(noms) < limit+4
		})
		if err != nil {
			return nil, err
		}
	}
	for _, r := range s.RDates {
		if inRange(r.c) {
			noms = append(noms, r.c)
		}
	}
	sort.Slice(noms, func(a, b int) bool { return noms[a].before(noms[b]) })

	var out []Occurrence
	seen := map[time.Time]bool{}
	for i, c := range noms {
		if i > 0 && noms[i-1] == c || s.excluded(c) {
			continue
		}
		at := resolve(c, s.Zone)
		if !at.After(after) || at.After(upTo) || seen[at] {
			continue
		}
		seen[at] = true
		l := Local{c: c, dateOnly: allDay}
		out = append(out, Occurrence{Key: l.String(), Local: l, Start: at.UTC()})
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Start.Before(out[b].Start) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s Schedule) excluded(c civil) bool {
	for _, e := range s.ExDates {
		if e.dateOnly && e.c.date() == c.date() || e.c == c {
			return true
		}
	}
	return false
}

// Next returns the first occurrence after `after`, looking up to ten years
// ahead; ok is false if there is none.
func (s Schedule) Next(after time.Time) (Occurrence, bool, error) {
	for _, span := range []time.Duration{40 * 24 * time.Hour, 400 * 24 * time.Hour, horizon} {
		occ, err := s.Occurrences(after, after.Add(span), 1)
		if err != nil || len(occ) > 0 {
			if len(occ) == 0 {
				return Occurrence{}, false, err
			}
			return occ[0], true, err
		}
	}
	return Occurrence{}, false, nil
}
