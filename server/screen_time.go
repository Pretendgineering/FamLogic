package main

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Screen time and bedtime on a kids' tablet (FamLogic Launcher, phase 6). A parent sets one
// daily limit for the tablet's apps (FamLogic itself never counts), optional limits for single
// apps, and a bedtime for school nights (Sunday to Thursday) and for weekends (Friday and
// Saturday). The tablet counts what's used, sends each day's minutes per app, and closes an app
// whose time is up. "Ask for more time" tells the parents, who give 15, 30 or 60 minutes or say
// no. The minutes are kept 30 days, for the Screen time report (a tool, for parents only).
//
// The tablet enforces it as far as a home-screen app can; the server only keeps the settings
// and the record, and never trusts the tablet to change them.

type ScreenTime struct {
	DailyMinutes int                       `json:"dailyMinutes,omitempty"` // 0: no daily limit
	AppMinutes   map[string]int            `json:"appMinutes,omitempty"`   // package → minutes a day
	School       *Bedtime                  `json:"school,omitempty"`       // Sunday to Thursday nights
	Weekend      *Bedtime                  `json:"weekend,omitempty"`      // Friday and Saturday nights
	Usage        map[string]map[string]int `json:"usage,omitempty"`        // day (2006-01-02) → package → minutes
	Labels       map[string]string         `json:"labels,omitempty"`       // package → name, for the report
	Extra        map[string]int            `json:"extra,omitempty"`        // day → minutes a parent added
	Asks         []TimeAsk                 `json:"asks,omitempty"`
}

// Bedtime: from From until To the next morning ("20:00" to "07:00").
type Bedtime struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type TimeAsk struct {
	ID      string `json:"id"`
	Day     string `json:"day"`
	Pkg     string `json:"pkg,omitempty"`
	Label   string `json:"label,omitempty"`
	At      int64  `json:"at"`
	Answer  string `json:"answer,omitempty"` // "" waiting, "yes" or "no"
	Minutes int    `json:"minutes,omitempty"`
	By      string `json:"by,omitempty"` // the parent who answered
}

const (
	screenKeepDays = 30
	maxAsksKept    = 20
)

var (
	hhmmRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	dayRe  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

func validBedtime(b *Bedtime) bool {
	return b == nil || (hhmmRe.MatchString(b.From) && hhmmRe.MatchString(b.To) && b.From != b.To)
}

// nearToday: a day the tablet may report for: today, yesterday or tomorrow (time zones, a late
// upload), never further.
func nearToday(day string, now time.Time) bool {
	if !dayRe.MatchString(day) {
		return false
	}
	for _, d := range []int{-1, 0, 1} {
		if now.AddDate(0, 0, d).Format("2006-01-02") == day {
			return true
		}
	}
	return false
}

// pruneScreen drops minutes, extra time and answers older than 30 days.
func pruneScreen(st *ScreenTime, now time.Time) {
	cut := now.AddDate(0, 0, -screenKeepDays).Format("2006-01-02")
	for day := range st.Usage {
		if day < cut {
			delete(st.Usage, day)
		}
	}
	for day := range st.Extra {
		if day < cut {
			delete(st.Extra, day)
		}
	}
	st.Asks = slices.DeleteFunc(st.Asks, func(a TimeAsk) bool { return a.Day < cut })
	if n := len(st.Asks); n > maxAsksKept {
		st.Asks = st.Asks[n-maxAsksKept:]
	}
}

// screenView: what the tablet needs to enforce it (and a parent sees when setting it). The
// minutes themselves are only in the report.
func screenView(la *LauncherApps, now time.Time) map[string]any {
	st := la.Screen
	if st == nil {
		st = &ScreenTime{}
	}
	apps := map[string]int{}
	for k, v := range st.AppMinutes {
		apps[k] = v
	}
	extra := map[string]int{}
	for _, d := range []int{-1, 0, 1} {
		day := now.AddDate(0, 0, d).Format("2006-01-02")
		if n := st.Extra[day]; n > 0 {
			extra[day] = n
		}
	}
	asks := []TimeAsk{}
	for _, a := range st.Asks {
		if nearToday(a.Day, now) {
			asks = append(asks, a)
		}
	}
	return map[string]any{"dailyMinutes": st.DailyMinutes, "appMinutes": apps, "school": st.School, "weekend": st.Weekend,
		"extra": extra, "asks": asks}
}

type screenBody struct {
	DailyMinutes *int           `json:"dailyMinutes"`
	AppMinutes   map[string]int `json:"appMinutes"` // 0 removes an app's limit
	School       *Bedtime       `json:"school"`
	Weekend      *Bedtime       `json:"weekend"`
	NoSchool     bool           `json:"noSchool"`  // no bedtime on school nights
	NoWeekend    bool           `json:"noWeekend"` // none at weekends
}

// PUT /api/launcher/{id}/screen (parents): the limits and bedtime.
func (s *Server) handleScreenSet(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.may("screentime/manage") {
		writeError(w, http.StatusForbidden, "only parents set screen time")
		return
	}
	var b screenBody
	if !readJSON(w, r, &b) {
		return
	}
	if (b.DailyMinutes != nil && (*b.DailyMinutes < 0 || *b.DailyMinutes > 24*60)) || !validBedtime(b.School) || !validBedtime(b.Weekend) || len(b.AppMinutes) > maxLauncherApps {
		writeError(w, http.StatusBadRequest, "limits are 0 to 1440 minutes; bedtimes are two different times like 20:00 and 07:00")
		return
	}
	for pkg, n := range b.AppMinutes {
		if !pkgRe.MatchString(pkg) || n < 0 || n > 24*60 {
			writeError(w, http.StatusBadRequest, "limits are 0 to 1440 minutes")
			return
		}
	}
	m, ok := s.store.updateLauncher(r.PathValue("id"), func(la *LauncherApps) {
		if la.Screen == nil {
			la.Screen = &ScreenTime{}
		}
		st := la.Screen
		if b.DailyMinutes != nil {
			st.DailyMinutes = *b.DailyMinutes
		}
		for pkg, n := range b.AppMinutes {
			if st.AppMinutes == nil {
				st.AppMinutes = map[string]int{}
			}
			if n == 0 {
				delete(st.AppMinutes, pkg)
			} else {
				st.AppMinutes[pkg] = n
			}
		}
		if b.School != nil {
			st.School = b.School
		}
		if b.NoSchool {
			st.School = nil
		}
		if b.Weekend != nil {
			st.Weekend = b.Weekend
		}
		if b.NoWeekend {
			st.Weekend = nil
		}
	})
	if !ok {
		writeError(w, http.StatusNotFound, "no such display")
		return
	}
	writeJSON(w, http.StatusOK, launcherView(m))
}

// PUT /api/launcher/usage (the tablet): {day, minutes: {package: minutes}, labels?}. Each report
// replaces that day's numbers (the tablet counts the whole day each time).
func (s *Server) handleScreenUsage(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.Display {
		writeError(w, http.StatusForbidden, "only a display reports its screen time")
		return
	}
	var b struct {
		Day     string            `json:"day"`
		Minutes map[string]int    `json:"minutes"`
		Labels  map[string]string `json:"labels"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	now := time.Now()
	if !nearToday(b.Day, now) || len(b.Minutes) > maxLauncherApps {
		writeError(w, http.StatusBadRequest, "report today's minutes")
		return
	}
	for pkg, n := range b.Minutes {
		if !pkgRe.MatchString(pkg) || n < 0 || n > 24*60 {
			writeError(w, http.StatusBadRequest, "each app is 0 to 1440 minutes")
			return
		}
	}
	_, ok := s.store.updateLauncher(me.ID, func(la *LauncherApps) {
		if la.Screen == nil {
			la.Screen = &ScreenTime{}
		}
		st := la.Screen
		if st.Usage == nil {
			st.Usage = map[string]map[string]int{}
		}
		day := map[string]int{}
		for pkg, n := range b.Minutes {
			if n > 0 {
				day[pkg] = n
			}
		}
		st.Usage[b.Day] = day
		for pkg, l := range b.Labels {
			l = strings.TrimSpace(l)
			if pkgRe.MatchString(pkg) && l != "" && len(l) <= 120 && b.Minutes[pkg] > 0 {
				if st.Labels == nil {
					st.Labels = map[string]string{}
				}
				st.Labels[pkg] = l
			}
		}
		pruneScreen(st, now)
	})
	if !ok {
		writeError(w, http.StatusNotFound, "no such display")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": true})
}

// POST /api/launcher/ask (the tablet): {pkg?, label?}: "Ask for more time". One question waits at
// a time; the parents get a notice.
func (s *Server) handleScreenAsk(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.Display || me.LauncherApps == nil || me.LauncherApps.Mode != ModeKids {
		writeError(w, http.StatusForbidden, "only a kids' tablet asks for more time")
		return
	}
	var b struct {
		Pkg   string `json:"pkg"`
		Label string `json:"label"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if b.Pkg != "" && !pkgRe.MatchString(b.Pkg) {
		writeError(w, http.StatusBadRequest, "no such app")
		return
	}
	b.Label = strings.TrimSpace(b.Label)
	if len(b.Label) > 60 {
		b.Label = b.Label[:60]
	}
	now := time.Now()
	var ask TimeAsk
	waiting := false
	_, ok := s.store.updateLauncher(me.ID, func(la *LauncherApps) {
		if la.Screen == nil {
			la.Screen = &ScreenTime{}
		}
		st := la.Screen
		for _, a := range st.Asks {
			if a.Answer == "" && nearToday(a.Day, now) {
				waiting, ask = true, a
				return
			}
		}
		ask = TimeAsk{ID: randomString(8), Day: now.Format("2006-01-02"), Pkg: b.Pkg, Label: b.Label, At: now.UnixMilli()}
		st.Asks = append(st.Asks, ask)
		pruneScreen(st, now)
	})
	if !ok {
		writeError(w, http.StatusNotFound, "no such display")
		return
	}
	if !waiting {
		what := "more screen time"
		if ask.Label != "" {
			what = "more time on " + ask.Label
		}
		s.store.ChoreEvents(s.launcherParents(), Event{Type: "notice", Name: "More screen time?",
			Note: fmt.Sprintf("%s asks for %s. Answer in Tools → Screen time.", me.Name, what)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"ask": ask, "alreadyAsked": waiting})
}

// launcherParents: who's told about a kids' tablet's questions: the parents with the app.
func (s *Server) launcherParents() []string {
	out := []string{}
	for _, m := range s.store.Members() {
		if !m.Display && m.role() == RoleParent {
			out = append(out, m.ID)
		}
	}
	return out
}

// POST /api/launcher/{id}/asks/{ask} (parents): {minutes: 15|30|60} gives that much more today,
// {minutes: 0} says no.
func (s *Server) handleScreenAnswer(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.may("screentime/manage") {
		writeError(w, http.StatusForbidden, "only parents answer")
		return
	}
	var b struct {
		Minutes int `json:"minutes"`
	}
	if !readJSON(w, r, &b) {
		return
	}
	if b.Minutes != 0 && b.Minutes != 15 && b.Minutes != 30 && b.Minutes != 60 {
		writeError(w, http.StatusBadRequest, "give 15, 30 or 60 minutes, or say no")
		return
	}
	found, done := false, false
	_, ok := s.store.updateLauncher(r.PathValue("id"), func(la *LauncherApps) {
		if la.Screen == nil {
			return
		}
		st := la.Screen
		for i := range st.Asks {
			a := &st.Asks[i]
			if a.ID != r.PathValue("ask") {
				continue
			}
			found = true
			if a.Answer != "" {
				done = true // another parent got there first
				return
			}
			a.By, a.Minutes = me.ID, b.Minutes
			if b.Minutes > 0 {
				a.Answer = "yes"
				if st.Extra == nil {
					st.Extra = map[string]int{}
				}
				st.Extra[a.Day] += b.Minutes
			} else {
				a.Answer = "no"
			}
		}
	})
	switch {
	case !ok || !found:
		writeError(w, http.StatusNotFound, "no such question")
	case done:
		writeError(w, http.StatusConflict, "someone has already answered")
	default:
		m, _ := s.store.MemberByID(r.PathValue("id"))
		writeJSON(w, http.StatusOK, launcherView(m))
	}
}

// GET /api/launcher/screen-report (parents): each kids' tablet's minutes per app per day, the
// last 30 days, and any questions waiting.
func (s *Server) handleScreenReport(w http.ResponseWriter, r *http.Request, me *Member) {
	if !me.may("screentime/view") {
		writeError(w, http.StatusForbidden, "only parents see screen time")
		return
	}
	now := time.Now()
	out := []map[string]any{}
	for _, m := range s.store.Members() {
		if !m.Display || m.LauncherApps == nil || m.LauncherApps.Mode != ModeKids {
			continue
		}
		la := m.LauncherApps
		st := la.Screen
		if st == nil {
			st = &ScreenTime{}
		}
		labels := map[string]string{}
		for _, a := range la.Installed {
			labels[a.Pkg] = a.Label
		}
		for k, v := range st.Labels {
			if labels[k] == "" {
				labels[k] = v
			}
		}
		days := []map[string]any{}
		for i := 0; i < screenKeepDays; i++ {
			day := now.AddDate(0, 0, -i).Format("2006-01-02")
			used, ok := st.Usage[day]
			if !ok {
				continue
			}
			total := 0
			apps := []map[string]any{}
			for pkg, n := range used {
				total += n
				label := labels[pkg]
				if label == "" {
					label = pkg
				}
				apps = append(apps, map[string]any{"pkg": pkg, "label": label, "minutes": n})
			}
			slices.SortFunc(apps, func(a, b map[string]any) int { return b["minutes"].(int) - a["minutes"].(int) })
			days = append(days, map[string]any{"day": day, "total": total, "apps": apps, "extra": st.Extra[day]})
		}
		view := launcherView(&m)
		out = append(out, map[string]any{"id": m.ID, "name": m.Name, "forChildren": view["forChildren"], "days": days,
			"screen": view["screen"], "installed": view["installed"]})
	}
	slices.SortFunc(out, func(a, b map[string]any) int { return strings.Compare(a["name"].(string), b["name"].(string)) })
	writeJSON(w, http.StatusOK, map[string]any{"tablets": out})
}
