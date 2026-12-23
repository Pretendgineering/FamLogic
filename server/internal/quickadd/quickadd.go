// Package quickadd turns a line of plain words into a proposed record. It is
// deliberately small and has no AI: it knows a few forms of date, time,
// repeat and person, and anything else it cannot be sure of becomes a
// question in the preview. It never writes; the client saves through the
// ordinary create calls, so every permission is checked there.
package quickadd

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
)

// Member is someone a line may name.
type Member struct{ ID, Name string }

// Question is something the line left unclear. The preview shows it and the
// person answers before anything is saved.
type Question struct {
	Field   string   `json:"field"` // date, time, person, repeat
	Message string   `json:"message"`
	Options []string `json:"options,omitempty"`
}

// Preview is the proposed record.
type Preview struct {
	Destination string     `json:"destination"` // task or event
	Title       string     `json:"title"`
	Date        string     `json:"date,omitempty"` // YYYY-MM-DD
	Time        string     `json:"time,omitempty"` // HH:MM, 24 hour
	Repeat      string     `json:"repeat,omitempty"`
	People      []string   `json:"people,omitempty"` // member ids
	Questions   []Question `json:"questions,omitempty"`
}

// Ready is true when nothing is unclear. A client still asks the person to
// confirm; Ready only says the preview needs no answers.
func (p Preview) Ready() bool { return len(p.Questions) == 0 && p.Title != "" }

var (
	weekdays = map[string]time.Weekday{"sun": 0, "sunday": 0, "mon": 1, "monday": 1, "tue": 2, "tues": 2, "tuesday": 2, "wed": 3, "wednesday": 3, "thu": 4, "thur": 4, "thurs": 4, "thursday": 4, "fri": 5, "friday": 5, "sat": 6, "saturday": 6}
	months   = map[string]time.Month{"jan": 1, "january": 1, "feb": 2, "february": 2, "mar": 3, "march": 3, "apr": 4, "april": 4, "may": 5, "jun": 6, "june": 6, "jul": 7, "july": 7, "aug": 8, "august": 8, "sep": 9, "sept": 9, "september": 9, "oct": 10, "october": 10, "nov": 11, "november": 11, "dec": 12, "december": 12}
	rWD      = "(?:sun(?:day)?|mon(?:day)?|tue(?:s(?:day)?)?|wed(?:nesday)?|thu(?:r(?:s(?:day)?)?)?|fri(?:day)?|sat(?:urday)?)"
	rMon     = "(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)"

	reEvery  = regexp.MustCompile(`(?i)\bevery\s+(day|week|weekday|month|` + rWD + `)\b|\b(daily|weekly|monthly)\b`)
	reISO    = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)
	reSlash  = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})\b`)
	reMonDay = regexp.MustCompile(`(?i)\b(` + rMon + `)\.?\s+(\d{1,2})(?:st|nd|rd|th)?\b`)
	reDayMon = regexp.MustCompile(`(?i)\b(\d{1,2})(?:st|nd|rd|th)?\s+(` + rMon + `)\b`)
	reIn     = regexp.MustCompile(`(?i)\bin\s+(\d{1,3})\s+(day|week)s?\b`)
	reRel    = regexp.MustCompile(`(?i)\b(today|tomorrow|tonight)\b`)
	reNextWD = regexp.MustCompile(`(?i)\b(?:(next|this)\s+)?(` + rWD + `)\b`)
	reTime   = regexp.MustCompile(`(?i)\b(?:at\s+)?(\d{1,2})(?::(\d{2}))?\s*(am|pm)\b`)
	reTime24 = regexp.MustCompile(`\b(?:at\s+)?([01]?\d|2[0-3]):([0-5]\d)\b`)
	reAtBare = regexp.MustCompile(`(?i)\bat\s+(\d{1,2})\b`)
	reNoon   = regexp.MustCompile(`(?i)\b(?:at\s+)?(noon|midnight)\b`)
	reFor    = regexp.MustCompile(`(?i)(?:^|\s)(?:for|assign(?:ed)?\s+to|@)\s*([A-Za-z][A-Za-z'\-]*)`)
	reEvent  = regexp.MustCompile(`(?i)\b(meeting|appointment|party|dinner with|lunch with|game|practice|recital|concert|visit|dentist|doctor|call with)\b`)
	reSpaces = regexp.MustCompile(`\s+`)
	reDangle = regexp.MustCompile(`(?i)\s+(on|at|by|in|for|to)\s*$`)
)

// Parse reads one line. now is the person's own clock, so "tomorrow" is
// tomorrow where they are. people is who the line may name: only members the
// person may assign to or invite, chosen by the caller.
func Parse(line string, now time.Time, people []Member) Preview {
	p := Preview{Destination: "task"}
	s := " " + strings.TrimSpace(line) + " "
	cut := func(re *regexp.Regexp, loc []int) { s = s[:loc[0]] + " " + s[loc[1]:] }

	// repeat
	if m := reEvery.FindStringSubmatchIndex(s); m != nil {
		word := strings.ToLower(strings.TrimSpace(s[m[0]:m[1]]))
		word = strings.TrimPrefix(word, "every ")
		cut(reEvery, m)
		p.Repeat = ruleFor(word)
		if p.Repeat != "" {
			if _, err := jobs.ParseRule(p.Repeat); err != nil {
				p.Repeat = ""
			}
		}
		if wd, ok := weekdays[word]; ok && p.Date == "" {
			p.Date = nextWeekday(now, wd, false).Format("2006-01-02")
		}
	}

	// date
	if p.Date == "" {
		switch {
		case reISO.MatchString(s):
			m := reISO.FindStringSubmatchIndex(s)
			y, _ := strconv.Atoi(s[m[2]:m[3]])
			mo, _ := strconv.Atoi(s[m[4]:m[5]])
			d, _ := strconv.Atoi(s[m[6]:m[7]])
			cut(reISO, m)
			p.setDate(y, time.Month(mo), d, now)
		case reMonDay.MatchString(s):
			m := reMonDay.FindStringSubmatchIndex(s)
			mo := months[strings.ToLower(s[m[2]:m[3]])]
			d, _ := strconv.Atoi(s[m[4]:m[5]])
			cut(reMonDay, m)
			p.setYearless(mo, d, now)
		case reDayMon.MatchString(s):
			m := reDayMon.FindStringSubmatchIndex(s)
			d, _ := strconv.Atoi(s[m[2]:m[3]])
			mo := months[strings.ToLower(s[m[4]:m[5]])]
			cut(reDayMon, m)
			p.setYearless(mo, d, now)
		case reSlash.MatchString(s):
			m := reSlash.FindStringSubmatchIndex(s)
			a, _ := strconv.Atoi(s[m[2]:m[3]])
			b, _ := strconv.Atoi(s[m[4]:m[5]])
			cut(reSlash, m)
			switch {
			case a > 12 && b <= 12:
				p.setYearless(time.Month(b), a, now)
			case b > 12 && a <= 12:
				p.setYearless(time.Month(a), b, now)
			case a == b:
				p.setYearless(time.Month(a), b, now)
			default:
				p.ask("date", fmt.Sprintf("Is %d/%d the month first or the day first?", a, b), []string{dateLabel(a, b), dateLabel(b, a)})
			}
		case reIn.MatchString(s):
			m := reIn.FindStringSubmatchIndex(s)
			n, _ := strconv.Atoi(s[m[2]:m[3]])
			if strings.ToLower(s[m[4]:m[5]]) == "week" {
				n *= 7
			}
			cut(reIn, m)
			p.Date = day(now).AddDate(0, 0, n).Format("2006-01-02")
		case reRel.MatchString(s):
			m := reRel.FindStringSubmatchIndex(s)
			w := strings.ToLower(s[m[2]:m[3]])
			cut(reRel, m)
			d := day(now)
			if w == "tomorrow" {
				d = d.AddDate(0, 0, 1)
			}
			p.Date = d.Format("2006-01-02")
			if w == "tonight" && p.Time == "" {
				p.Time = "19:00"
				p.ask("time", `"Tonight" could be any time. Is 7:00 PM right?`, []string{"19:00"})
			}
		case reNextWD.MatchString(s):
			m := reNextWD.FindStringSubmatchIndex(s)
			next := m[2] >= 0 && strings.EqualFold(s[m[2]:m[3]], "next")
			wd := weekdays[strings.ToLower(s[m[4]:m[5]])]
			cut(reNextWD, m)
			p.Date = nextWeekday(now, wd, next).Format("2006-01-02")
		}
	}

	// time
	switch {
	case reNoon.MatchString(s):
		m := reNoon.FindStringSubmatchIndex(s)
		if strings.EqualFold(s[m[2]:m[3]], "noon") {
			p.Time = "12:00"
		} else {
			p.Time = "00:00"
		}
		cut(reNoon, m)
	case reTime.MatchString(s):
		m := reTime.FindStringSubmatchIndex(s)
		h, _ := strconv.Atoi(s[m[2]:m[3]])
		mi := 0
		if m[4] >= 0 {
			mi, _ = strconv.Atoi(s[m[4]:m[5]])
		}
		pm := strings.EqualFold(s[m[6]:m[7]], "pm")
		cut(reTime, m)
		if h >= 1 && h <= 12 && mi < 60 {
			if h == 12 {
				h = 0
			}
			if pm {
				h += 12
			}
			p.Time = fmt.Sprintf("%02d:%02d", h, mi)
		} else {
			p.ask("time", "That time does not look right. What time did you mean?", nil)
		}
	case reTime24.MatchString(s):
		m := reTime24.FindStringSubmatchIndex(s)
		p.Time = fmt.Sprintf("%02s:%s", s[m[2]:m[3]], s[m[4]:m[5]])
		cut(reTime24, m)
	case reAtBare.MatchString(s):
		m := reAtBare.FindStringSubmatchIndex(s)
		h, _ := strconv.Atoi(s[m[2]:m[3]])
		cut(reAtBare, m)
		if h >= 1 && h <= 12 {
			p.ask("time", fmt.Sprintf("Is %d in the morning or the evening?", h), []string{fmt.Sprintf("%02d:00", h%12), fmt.Sprintf("%02d:00", h%12+12)})
		}
	}

	// people
	for {
		m := reFor.FindStringSubmatchIndex(s)
		if m == nil {
			break
		}
		name := s[m[2]:m[3]]
		hits := match(name, people)
		switch len(hits) {
		case 1:
			p.People = append(p.People, hits[0].ID)
			cut(reFor, m)
		case 0:
			if len(name) <= 1 {
				goto done
			}
			// "for dinner" is not a person; only ask when the word is a plausible name
			// and the line used an explicit marker.
			if strings.Contains(strings.ToLower(s[m[0]:m[1]]), "assign") || strings.Contains(s[m[0]:m[1]], "@") || name[0] >= 'A' && name[0] <= 'Z' {
				p.ask("person", fmt.Sprintf("Nobody here is called %s. Who did you mean?", name), names(people))
				cut(reFor, m)
			} else {
				goto done
			}
		default:
			p.ask("person", fmt.Sprintf("More than one person matches %s. Who did you mean?", name), names(hits))
			cut(reFor, m)
		}
	}
done:

	// destination
	if p.Time != "" || reEvent.MatchString(s) {
		p.Destination = "event"
	}
	if p.Repeat != "" && p.Date == "" {
		p.Date = day(now).Format("2006-01-02")
		p.ask("date", "When should it start?", []string{p.Date})
	}
	if p.Destination == "event" && p.Date == "" {
		p.ask("date", "What day is it on?", nil)
	}

	t := strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
	for reDangle.MatchString(t) {
		t = reDangle.ReplaceAllString(t, "")
	}
	t = strings.Trim(t, " ,.;-")
	if t != "" {
		t = strings.ToUpper(t[:1]) + t[1:]
	}
	p.Title = t
	return p
}

func (p *Preview) ask(field, msg string, opts []string) {
	for _, q := range p.Questions {
		if q.Field == field && q.Message == msg {
			return
		}
	}
	p.Questions = append(p.Questions, Question{Field: field, Message: msg, Options: opts})
}

func (p *Preview) setDate(y int, m time.Month, d int, now time.Time) {
	t := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	if t.Month() != m || t.Day() != d {
		p.ask("date", "That date does not exist. What day did you mean?", nil)
		return
	}
	p.Date = t.Format("2006-01-02")
}

// setYearless takes the next time the month and day come round, today included.
func (p *Preview) setYearless(m time.Month, d int, now time.Time) {
	for y := now.Year(); y <= now.Year()+1; y++ {
		t := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
		if t.Month() == m && t.Day() == d && !t.Before(day(now)) {
			p.Date = t.Format("2006-01-02")
			return
		}
	}
	p.ask("date", "That date does not exist. What day did you mean?", nil)
}

func day(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// nextWeekday is the next such day after today; "next" means the one in the
// following week when this week's has not passed.
func nextWeekday(now time.Time, wd time.Weekday, next bool) time.Time {
	d := day(now)
	add := (int(wd) - int(d.Weekday()) + 7) % 7
	if add == 0 {
		add = 7
	}
	if next && add < 7 && int(wd) > int(d.Weekday()) {
		add += 7
	}
	return d.AddDate(0, 0, add)
}

func ruleFor(w string) string {
	switch w {
	case "day", "daily":
		return "FREQ=DAILY"
	case "week", "weekly":
		return "FREQ=WEEKLY"
	case "month", "monthly":
		return "FREQ=MONTHLY"
	case "weekday":
		return "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR"
	}
	if wd, ok := weekdays[w]; ok {
		return "FREQ=WEEKLY;BYDAY=" + [...]string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}[wd]
	}
	return ""
}

func dateLabel(m, d int) string { return time.Month(m).String() + " " + strconv.Itoa(d) }

func match(name string, people []Member) []Member {
	var exact, prefix []Member
	n := strings.ToLower(name)
	for _, m := range people {
		first := strings.ToLower(strings.Fields(m.Name + " ")[0])
		switch {
		case strings.ToLower(m.Name) == n || first == n:
			exact = append(exact, m)
		case strings.HasPrefix(first, n) && len(n) >= 3:
			prefix = append(prefix, m)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return prefix
}

func names(ms []Member) []string {
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		out = append(out, m.Name)
	}
	return out
}
