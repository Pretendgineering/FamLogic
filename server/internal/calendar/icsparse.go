package calendar

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
)

// Imported is one event read from an outside iCalendar file, ready to be
// stored as an event on a read-only calendar.
type Imported struct {
	UID        string
	Title      string
	Notes      string
	Location   string
	Start, End string
	Zone       string
	Rule       string
	ExDates    []string
	RDates     []string
	// Overrides are changed or cancelled single dates, keyed by the date's
	// original wall-clock time in Zone.
	Overrides map[string]Override
	// Reminders are minutes before the start, from the file's alarms.
	Reminders []int
	// Extra are details FamLogic has no field for (categories, a link, a
	// colour, an app's own X- properties), kept so they can be sent back.
	Extra []string
}

// ParseResult is what reading an outside calendar produced. Skipped counts
// components that were not stored, so a person can be told.
type ParseResult struct {
	Events  []Imported
	Skipped int
}

// Limits keep one outside calendar from filling the database.
const (
	MaxImportBytes  = 5 << 20
	MaxImportEvents = 5000
)

type icsProp struct {
	name   string
	params map[string]string
	value  string
}

func unfoldICS(data string) []string {
	data = strings.ReplaceAll(strings.ReplaceAll(data, "\r\n", "\n"), "\r", "\n")
	var out []string
	for _, l := range strings.Split(data, "\n") {
		if (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")) && len(out) > 0 {
			out[len(out)-1] += l[1:]
			continue
		}
		out = append(out, l)
	}
	return out
}

func parseProp(l string) (icsProp, bool) {
	// The name and parameters end at the first colon outside quotes.
	inQ, cut := false, -1
	for i := 0; i < len(l); i++ {
		switch l[i] {
		case '"':
			inQ = !inQ
		case ':':
			if !inQ {
				cut = i
			}
		}
		if cut >= 0 {
			break
		}
	}
	if cut <= 0 {
		return icsProp{}, false
	}
	head, value := l[:cut], l[cut+1:]
	parts := splitParams(head)
	p := icsProp{name: strings.ToUpper(parts[0]), params: map[string]string{}, value: value}
	for _, kv := range parts[1:] {
		if k, v, ok := strings.Cut(kv, "="); ok {
			p.params[strings.ToUpper(k)] = strings.Trim(v, `"`)
		}
	}
	return p, true
}

func splitParams(s string) []string {
	var out []string
	inQ, start := false, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			inQ = !inQ
		case ';':
			if !inQ {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

func unescapeText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n', 'N':
				b.WriteByte('\n')
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// icsValue turns an iCalendar date or date-time into a wall-clock string in
// the zone the event will use. A time in UTC is kept in UTC; a floating time
// takes fallback.
func icsValue(p icsProp, fallback string) (local, zone string, err error) {
	v := strings.TrimSpace(p.value)
	if p.params["VALUE"] == "DATE" || len(v) == 8 {
		t, e := time.Parse("20060102", v)
		if e != nil {
			return "", "", fmt.Errorf("bad date %q", v)
		}
		return t.Format("2006-01-02"), "", nil
	}
	utc := strings.HasSuffix(v, "Z")
	t, e := time.Parse("20060102T150405", strings.TrimSuffix(v, "Z"))
	if e != nil {
		return "", "", fmt.Errorf("bad time %q", v)
	}
	switch {
	case utc:
		zone = "UTC"
	case p.params["TZID"] != "":
		zone = p.params["TZID"]
		if _, e := jobs.LoadZone(zone); e != nil {
			return "", "", fmt.Errorf("unknown time zone %q", zone)
		}
	default:
		zone = fallback
	}
	return t.Format("2006-01-02T15:04:05"), zone, nil
}

func icsDuration(v string) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	neg := strings.HasPrefix(v, "-")
	v = strings.TrimLeft(v, "+-")
	if !strings.HasPrefix(v, "P") {
		return 0, false
	}
	v = v[1:]
	var d time.Duration
	num := ""
	inTime := false
	for _, c := range v {
		switch {
		case c == 'T':
			inTime = true
		case c >= '0' && c <= '9':
			num += string(c)
		default:
			n, err := strconv.Atoi(num)
			if err != nil {
				return 0, false
			}
			num = ""
			switch {
			case c == 'W':
				d += time.Duration(n) * 7 * 24 * time.Hour
			case c == 'D':
				d += time.Duration(n) * 24 * time.Hour
			case c == 'H' && inTime:
				d += time.Duration(n) * time.Hour
			case c == 'M' && inTime:
				d += time.Duration(n) * time.Minute
			case c == 'S' && inTime:
				d += time.Duration(n) * time.Second
			default:
				return 0, false
			}
		}
	}
	if neg {
		d = -d
	}
	return d, true
}

// ParseICS reads the events of an outside iCalendar file. fallbackZone is
// used for times with no zone. Components it cannot represent (changed single
// dates, unknown zones, broken rules) are counted, not guessed.
func ParseICS(data []byte, fallbackZone string) (ParseResult, error) {
	if len(data) > MaxImportBytes {
		return ParseResult{}, fmt.Errorf("%w: the calendar is larger than %d MB", ErrBad, MaxImportBytes>>20)
	}
	lines := unfoldICS(string(data))
	if len(lines) == 0 || !strings.EqualFold(strings.TrimSpace(lines[0]), "BEGIN:VCALENDAR") {
		return ParseResult{}, fmt.Errorf("%w: that address did not return an iCalendar file", ErrBad)
	}
	var res ParseResult
	var cur []icsProp
	var changed []changedDate
	in := false
	inAlarm := false
	depth := 0
	for _, l := range lines {
		l = strings.TrimRight(l, " ")
		u := strings.ToUpper(l)
		switch {
		case !in && strings.HasPrefix(u, "X-WR-TIMEZONE"):
			if p, ok := parseProp(l); ok {
				if _, err := jobs.LoadZone(strings.TrimSpace(p.value)); err == nil {
					fallbackZone = strings.TrimSpace(p.value)
				}
			}
		case u == "BEGIN:VEVENT" && !in:
			in, cur, depth = true, nil, 0
		case in && strings.HasPrefix(u, "BEGIN:"):
			depth++
			inAlarm = u == "BEGIN:VALARM"
		case in && strings.HasPrefix(u, "END:") && depth > 0:
			depth--
			inAlarm = false
		case in && depth > 0 && inAlarm && strings.HasPrefix(u, "TRIGGER"):
			if p, ok := parseProp(l); ok && p.params["RELATED"] != "END" && p.params["VALUE"] != "DATE-TIME" {
				p.name = "X-ALARM-TRIGGER"
				cur = append(cur, p)
			}
		case u == "END:VEVENT" && in:
			in = false
			if len(res.Events) >= MaxImportEvents {
				res.Skipped++
				continue
			}
			if c, ok := changedDateOf(cur, fallbackZone); ok {
				changed = append(changed, c)
				continue
			}
			ev, ok := buildImported(cur, fallbackZone)
			if !ok {
				res.Skipped++
				continue
			}
			res.Events = append(res.Events, ev)
		case in && depth == 0:
			if p, ok := parseProp(l); ok {
				cur = append(cur, p)
			}
		}
	}
	// A changed date belongs to the series with the same UID. A series that is
	// not in the file, or a date it does not have, is skipped.
	for _, c := range changed {
		placed := false
		for i := range res.Events {
			if res.Events[i].UID != c.uid {
				continue
			}
			if key, ov, ok := c.in(res.Events[i].Zone); ok {
				if res.Events[i].Overrides == nil {
					res.Events[i].Overrides = map[string]Override{}
				}
				res.Events[i].Overrides[key] = ov
				placed = true
			}
			break
		}
		if !placed {
			res.Skipped++
		}
	}
	return res, nil
}

// changedDate is one VEVENT with a RECURRENCE-ID: a single date of a repeating
// event that was moved, edited or cancelled.
type changedDate struct {
	uid       string
	recur     icsProp
	start     *icsProp
	end       *icsProp
	title     string
	notes     string
	location  string
	cancelled bool
	fallback  string
}

func changedDateOf(props []icsProp, fallback string) (changedDate, bool) {
	c := changedDate{fallback: fallback}
	found := false
	for i := range props {
		p := props[i]
		switch p.name {
		case "RECURRENCE-ID":
			c.recur, found = p, true
		case "UID":
			c.uid = strings.TrimSpace(p.value)
		case "SUMMARY":
			c.title = strings.TrimSpace(unescapeText(p.value))
		case "DESCRIPTION":
			c.notes = unescapeText(p.value)
		case "LOCATION":
			c.location = unescapeText(p.value)
		case "DTSTART":
			c.start = &props[i]
		case "DTEND":
			c.end = &props[i]
		case "STATUS":
			c.cancelled = strings.EqualFold(strings.TrimSpace(p.value), "CANCELLED")
		}
	}
	return c, found && c.uid != ""
}

// wall reads a date or time as wall-clock text in the zone the series uses.
func wall(p icsProp, fallback, zone string) (string, bool) {
	v, z, err := icsValue(p, fallback)
	if err != nil {
		return "", false
	}
	if z == "" || z == zone || len(v) == 10 {
		return v, true
	}
	from, e1 := jobs.LoadZone(z)
	to, e2 := jobs.LoadZone(zone)
	if e1 != nil || e2 != nil {
		return "", false
	}
	t, e := time.ParseInLocation("2006-01-02T15:04:05", v, from)
	if e != nil {
		return "", false
	}
	return t.In(to).Format("2006-01-02T15:04:05"), true
}

func (c changedDate) in(zone string) (string, Override, bool) {
	key, ok := wall(c.recur, c.fallback, zone)
	if !ok {
		return "", Override{}, false
	}
	if c.cancelled {
		return key, Override{Cancelled: true}, true
	}
	ov := Override{Title: c.title, Notes: c.notes, Location: c.location}
	if c.start != nil {
		st, ok := wall(*c.start, c.fallback, zone)
		if !ok {
			return "", Override{}, false
		}
		if st != key {
			ov.Start = st
			if c.end != nil {
				if en, ok := wall(*c.end, c.fallback, zone); ok {
					ov.End = en
				}
			}
		}
	}
	return key, ov, true
}

func buildImported(props []icsProp, fallback string) (Imported, bool) {
	var ev Imported
	var dtstart, dtend, dur *icsProp
	for i := range props {
		p := props[i]
		switch p.name {
		case "UID":
			ev.UID = strings.TrimSpace(p.value)
		case "SUMMARY":
			ev.Title = strings.TrimSpace(unescapeText(p.value))
		case "DESCRIPTION":
			ev.Notes = unescapeText(p.value)
		case "LOCATION":
			ev.Location = unescapeText(p.value)
		case "DTSTART":
			dtstart = &props[i]
		case "DTEND":
			dtend = &props[i]
		case "DURATION":
			dur = &props[i]
		case "RRULE":
			ev.Rule = strings.TrimSpace(p.value)
		}
	}
	if dtstart == nil || ev.UID == "" {
		return Imported{}, false
	}
	if ev.Title == "" {
		ev.Title = "Untitled"
	}
	if len([]rune(ev.Title)) > 200 {
		ev.Title = string([]rune(ev.Title)[:200])
	}
	if len(ev.Notes) > 20000 {
		ev.Notes = ev.Notes[:20000]
	}
	if len(ev.Location) > 300 {
		ev.Location = ev.Location[:300]
	}
	start, zone, err := icsValue(*dtstart, fallback)
	if err != nil {
		return Imported{}, false
	}
	ev.Start, ev.Zone = start, zone
	switch {
	case dtend != nil:
		end, _, err := icsValue(*dtend, fallback)
		if err != nil {
			return Imported{}, false
		}
		ev.End = end
	case dur != nil:
		d, ok := icsDuration(dur.value)
		if !ok {
			return Imported{}, false
		}
		if len(start) == 10 {
			t, _ := time.Parse("2006-01-02", start)
			ev.End = t.Add(d).Format("2006-01-02")
		} else {
			t, _ := time.Parse("2006-01-02T15:04:05", start)
			ev.End = t.Add(d).Format("2006-01-02T15:04:05")
		}
	}
	if len(ev.Start) == 10 {
		ev.Zone = fallback
	}
	for _, p := range props {
		if p.name != "EXDATE" && p.name != "RDATE" {
			continue
		}
		for _, one := range strings.Split(p.value, ",") {
			q := icsProp{params: p.params, value: one}
			if strings.Contains(one, "/") { // a period: not supported
				continue
			}
			v, _, err := icsValue(q, ev.Zone)
			if err != nil {
				return Imported{}, false
			}
			if p.name == "EXDATE" {
				ev.ExDates = append(ev.ExDates, v)
			} else {
				ev.RDates = append(ev.RDates, v)
			}
		}
	}
	seenR := map[int]bool{}
	for _, p := range props {
		if p.name != "X-ALARM-TRIGGER" || len(ev.Reminders) >= MaxReminders {
			continue
		}
		d, ok := icsDuration(p.value)
		if !ok || d > 0 {
			continue
		}
		m := int((-d) / time.Minute)
		if m > MaxLeadMinutes || seenR[m] {
			continue
		}
		seenR[m] = true
		ev.Reminders = append(ev.Reminders, m)
	}
	for _, p := range props {
		if keepExtra(p.name) && len(ev.Extra) < maxExtra {
			if line := rawLine(p); len(line) <= maxExtraLen {
				ev.Extra = append(ev.Extra, line)
			}
		}
	}
	if _, err := checkTimes(ev.Start, ev.End, ev.Zone, ev.Rule, ev.ExDates, ev.RDates); err != nil {
		return Imported{}, false
	}
	return ev, true
}

const (
	maxExtra    = 40
	maxExtraLen = 2000
)

// keepExtra says which unknown properties are kept to send back: an app's own
// X- details and a short list of standard ones FamLogic has no field for.
// Anything else (attendees, organiser, who made it) is not kept.
func keepExtra(name string) bool {
	if strings.HasPrefix(name, "X-") && name != "X-ALARM-TRIGGER" {
		return validName(name)
	}
	switch name {
	case "CATEGORIES", "URL", "CLASS", "PRIORITY", "TRANSP", "STATUS", "COMMENT", "CONTACT", "GEO", "RESOURCES", "COLOR", "IMAGE", "CONFERENCE", "ATTACH":
		return true
	}
	return false
}

func validName(n string) bool {
	for _, c := range n {
		if !(c == '-' || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return n != ""
}

// rawLine writes a property back the way it was read.
func rawLine(p icsProp) string {
	var b strings.Builder
	b.WriteString(p.name)
	keys := make([]string, 0, len(p.params))
	for k := range p.params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := p.params[k]
		if strings.ContainsAny(v, ";:,") {
			v = `"` + v + `"`
		}
		b.WriteString(";" + k + "=" + v)
	}
	b.WriteString(":" + p.value)
	return b.String()
}
