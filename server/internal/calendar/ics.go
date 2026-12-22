package calendar

import (
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
)

// ICS writes events as an iCalendar file (RFC 5545) that other calendar apps
// can open or subscribe to. name is shown as the calendar's name. A repeating
// event is one VEVENT with its RRULE and exceptions; a date that was edited or
// moved is a second VEVENT with the same UID and a RECURRENCE-ID; a cancelled
// date is an EXDATE. Times keep their zone by name (TZID). Reminders become
// alarms. Invitation lists, guests and who the event is shared with are never
// written: a file shows only what a person could read in the calendar itself.
func ICS(name string, events []Event, stamp time.Time) string {
	var b icsWriter
	b.line("BEGIN:VCALENDAR")
	b.line("VERSION:2.0")
	b.line("PRODID:-//FamLogic//Calendar//EN")
	b.line("CALSCALE:GREGORIAN")
	b.line("METHOD:PUBLISH")
	if name != "" {
		b.prop("X-WR-CALNAME", name)
	}
	for _, e := range events {
		writeEvent(&b, e, stamp)
	}
	b.line("END:VCALENDAR")
	return b.String()
}

type icsWriter struct{ strings.Builder }

// line writes one content line, folded at 75 octets without splitting a character.
func (w *icsWriter) line(s string) {
	first := true
	for {
		limit := 75
		if !first {
			limit = 74 // the leading space of a continuation counts
			w.WriteString(" ")
		}
		if len(s) <= limit {
			w.WriteString(s)
			break
		}
		cut := limit
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		w.WriteString(s[:cut])
		w.WriteString("\r\n")
		s = s[cut:]
		first = false
	}
	w.WriteString("\r\n")
}

func (w *icsWriter) prop(name, text string) { w.line(name + ":" + escapeText(text)) }

func escapeText(s string) string {
	r := strings.NewReplacer("\\", "\\\\", ";", "\\;", ",", "\\,", "\r\n", "\\n", "\n", "\\n", "\r", "\\n")
	return r.Replace(s)
}

// icsTime renders a wall-clock value as a property parameter list and value.
func icsTime(name, wall, zone string, allDay bool) string {
	l, err := jobs.ParseLocal(wall)
	if err != nil {
		return name + ":" + wall
	}
	v := strings.NewReplacer("-", "", ":", "").Replace(l.String())
	if allDay || l.DateOnly() {
		return name + ";VALUE=DATE:" + v[:8]
	}
	return name + ";TZID=" + zone + ":" + v
}

func icsTimes(name string, walls []string, zone string, allDay bool) string {
	vals := make([]string, 0, len(walls))
	for _, w := range walls {
		if l, err := jobs.ParseLocal(w); err == nil {
			vals = append(vals, strings.NewReplacer("-", "", ":", "").Replace(l.String()))
		}
	}
	if allDay {
		for i := range vals {
			vals[i] = vals[i][:8]
		}
		return name + ";VALUE=DATE:" + strings.Join(vals, ",")
	}
	return name + ";TZID=" + zone + ":" + strings.Join(vals, ",")
}

func writeEvent(b *icsWriter, e Event, stamp time.Time) {
	zone, _ := jobs.LoadZone(e.Zone)
	b.line("BEGIN:VEVENT")
	b.line("UID:" + e.UID)
	b.line("DTSTAMP:" + stamp.UTC().Format("20060102T150405Z"))
	b.line(fmt.Sprintf("SEQUENCE:%d", max(e.Revision-1, 0)))
	b.line(icsTime("DTSTART", e.Start, e.Zone, e.AllDay))
	if e.End != "" {
		b.line(icsTime("DTEND", e.End, e.Zone, e.AllDay))
	}
	if rule := strings.TrimSpace(e.Rule); rule != "" {
		if r, err := jobs.ParseRule(rule); err == nil && zone != nil {
			rule = r.ICalString(zone)
		}
		b.line("RRULE:" + rule)
	}
	ex := append([]string(nil), e.ExDates...)
	for k, o := range e.Overrides {
		if o.Cancelled {
			ex = append(ex, k)
		}
	}
	sort.Strings(ex)
	if len(ex) > 0 {
		b.line(icsTimes("EXDATE", ex, e.Zone, e.AllDay))
	}
	if len(e.RDates) > 0 {
		b.line(icsTimes("RDATE", e.RDates, e.Zone, e.AllDay))
	}
	b.prop("SUMMARY", e.Title)
	if e.Notes != "" {
		b.prop("DESCRIPTION", e.Notes)
	}
	if e.Location != "" {
		b.prop("LOCATION", e.Location)
	}
	for _, x := range e.Extra {
		b.line(x)
	}
	writeAlarms(b, e)
	b.line("END:VEVENT")

	keys := make([]string, 0, len(e.Overrides))
	for k, o := range e.Overrides {
		if !o.Cancelled {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		o := e.Overrides[k]
		start := k
		if o.Start != "" {
			start = o.Start
		}
		end := ""
		switch {
		case o.End != "":
			end = o.End
		case e.End != "":
			ss, _ := jobs.ParseLocal(start)
			end = ss.Plus(e.duration()).String()
		}
		b.line("BEGIN:VEVENT")
		b.line("UID:" + e.UID)
		b.line("DTSTAMP:" + stamp.UTC().Format("20060102T150405Z"))
		b.line(fmt.Sprintf("SEQUENCE:%d", max(e.Revision-1, 0)))
		b.line(icsTime("RECURRENCE-ID", k, e.Zone, e.AllDay))
		b.line(icsTime("DTSTART", start, e.Zone, e.AllDay))
		if end != "" {
			b.line(icsTime("DTEND", end, e.Zone, e.AllDay))
		}
		b.prop("SUMMARY", firstNonEmpty(o.Title, e.Title))
		if n := firstNonEmpty(o.Notes, e.Notes); n != "" {
			b.prop("DESCRIPTION", n)
		}
		if l := firstNonEmpty(o.Location, e.Location); l != "" {
			b.prop("LOCATION", l)
		}
		writeAlarms(b, e)
		b.line("END:VEVENT")
	}
}

func writeAlarms(b *icsWriter, e Event) {
	for _, m := range e.Reminders {
		b.line("BEGIN:VALARM")
		b.line("ACTION:DISPLAY")
		b.prop("DESCRIPTION", e.Title)
		if m == 0 {
			b.line("TRIGGER:PT0S")
		} else {
			b.line(fmt.Sprintf("TRIGGER:-PT%dM", m))
		}
		b.line("END:VALARM")
	}
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
