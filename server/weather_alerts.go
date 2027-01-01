package main

// Weather Alerts: a tool each grown-up (or older child the family lets use it) switches on for
// themselves. It watches places they choose: where they are, fences they can see (Home…), and
// family members who share their location with them. Alerts come from the US National Weather
// Service (api.weather.gov), the authoritative source for the United States; places elsewhere
// say they aren't covered rather than showing nothing as if all were clear.
//
// What's sent to the weather service: a point rounded to about 1 km, never a name. Nothing
// about where anyone is goes in the log. A notification names the place for your own places
// ("Home", "where you are") and says "where someone you watch is" for people, so a lock screen
// doesn't read out where a family member is.
//
// These are a supplement: the phone's own emergency alerts and local warnings come first.
// Nothing here promises delivery.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	nwsBase  = env("NWS_URL", "https://api.weather.gov") // "off" switches alerts off on this server
	nwsHTTP  = &http.Client{Timeout: 20 * time.Second}
	nwsEvery = 5 * time.Minute
)

// WeatherWatch is what one person has chosen to watch.
type WeatherWatch struct {
	On     bool     `json:"on"`
	Here   bool     `json:"here"`   // where this person is (their own last location)
	Places []string `json:"places"` // fence ids
	People []string `json:"people"` // member ids (only while they share their location with this person)
	// Which alerts: "warnings" (the default: the ones that mean act now), "watches" (and
	// watches), "advisories" (and advisories), "all" (and statements).
	Level  string `json:"level"`
	Notify bool   `json:"notify"`
	// Quiet hours ("22:00"-"07:00", this server's clock): alerts are still listed, but only
	// extreme ones notify. The phone's own settings still apply on top.
	QuietFrom string `json:"quietFrom,omitempty"`
	QuietTo   string `json:"quietTo,omitempty"`
	// Alerts already notified (so a restart doesn't notify again); the newest few.
	Told []string `json:"told,omitempty"`
}

// WeatherAlert is one alert as shown.
type WeatherAlert struct {
	ID          string   `json:"id"`
	Event       string   `json:"event"` // "Tornado Warning"
	Kind        string   `json:"kind"`  // warning, watch, advisory or statement
	Severity    string   `json:"severity"`
	Urgency     string   `json:"urgency,omitempty"`
	Headline    string   `json:"headline,omitempty"`
	Description string   `json:"description,omitempty"`
	Instruction string   `json:"instruction,omitempty"`
	Area        string   `json:"area,omitempty"`
	Sender      string   `json:"sender,omitempty"`
	Sent        string   `json:"sent,omitempty"`
	Expires     string   `json:"expires,omitempty"`
	For         []string `json:"for"` // the watched places it covers: "Home", "Where you are", "Sam"
	replaces    []string
	forKinds    []string // here, place or person, matching For
}

type weatherSpot struct {
	Label  string `json:"label"`
	Kind   string `json:"kind"`   // here, place or person
	ID     string `json:"id"`     // the fence's or person's id
	Status string `json:"status"` // ok, unknown (no location), stale, outside (not covered), unavailable
	lat    float64
	lon    float64
}

// One weather-service answer for a rounded point, kept for a few minutes.
type nwsPoint struct {
	at      time.Time
	covered bool
	alerts  []WeatherAlert
	err     string
}

type weatherState struct {
	mu     sync.Mutex
	points map[string]*nwsPoint
	// Per person: the last successful look, and the last failure (shown, not logged with places).
	last map[string]time.Time
	fail map[string]string
}

var weather = &weatherState{points: map[string]*nwsPoint{}, last: map[string]time.Time{}, fail: map[string]string{}}

func alertKind(event string) string {
	e := strings.ToLower(event)
	switch {
	case strings.HasSuffix(e, "warning") || strings.Contains(e, "emergency"):
		return "warning"
	case strings.HasSuffix(e, "watch"):
		return "watch"
	case strings.HasSuffix(e, "advisory"):
		return "advisory"
	}
	return "statement"
}

// wanted says whether an alert passes the person's level.
func wanted(level string, a WeatherAlert) bool {
	switch level {
	case "all":
		return true
	case "advisories":
		return a.Kind != "statement"
	case "watches":
		return a.Kind == "warning" || a.Kind == "watch"
	}
	return a.Kind == "warning"
}

// roundSpot keeps two decimals (about 1 km): enough for alert areas, no more.
func roundSpot(v float64) float64 { return math.Round(v*100) / 100 }

func nwsGet(ctx context.Context, path string, into any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, nwsBase+path, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/geo+json")
	req.Header.Set("User-Agent", "FamLogic/"+version+" (self-hosted family app; https://github.com/Pretendgineering/FamLogic)")
	resp, err := nwsHTTP.Do(req)
	if err != nil {
		return 0, errors.New("the weather service didn't answer")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return resp.StatusCode, fmt.Errorf("the weather service answered %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(into); err != nil {
		return resp.StatusCode, errors.New("the weather service sent something that isn't alerts")
	}
	return resp.StatusCode, nil
}

// lookPoint asks the weather service about one rounded point (cached for a few minutes).
func lookPoint(lat, lon float64) *nwsPoint {
	key := fmt.Sprintf("%.2f,%.2f", lat, lon)
	weather.mu.Lock()
	if p, ok := weather.points[key]; ok && time.Since(p.at) < nwsEvery-30*time.Second {
		weather.mu.Unlock()
		return p
	}
	weather.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	p := &nwsPoint{at: time.Now()}
	// Coverage first: the service knows only US points (others answer 404).
	var meta struct{}
	switch code, err := nwsGet(ctx, fmt.Sprintf("/points/%.2f,%.2f", lat, lon), &meta); {
	case code == http.StatusNotFound:
		p.covered = false
	case err != nil:
		p.err = err.Error()
	default:
		p.covered = true
		var fc struct {
			Features []struct {
				Properties struct {
					ID          string `json:"id"`
					Event       string `json:"event"`
					Severity    string `json:"severity"`
					Urgency     string `json:"urgency"`
					Headline    string `json:"headline"`
					Description string `json:"description"`
					Instruction string `json:"instruction"`
					AreaDesc    string `json:"areaDesc"`
					SenderName  string `json:"senderName"`
					Sent        string `json:"sent"`
					Expires     string `json:"expires"`
					Ends        string `json:"ends"`
					MessageType string `json:"messageType"`
					References  []struct {
						ID string `json:"identifier"`
					} `json:"references"`
				} `json:"properties"`
			} `json:"features"`
		}
		if _, err := nwsGet(ctx, fmt.Sprintf("/alerts/active?point=%.2f,%.2f", lat, lon), &fc); err != nil {
			p.err = err.Error()
			break
		}
		for _, f := range fc.Features {
			pr := f.Properties
			if pr.ID == "" || pr.MessageType == "Cancel" {
				continue
			}
			exp := pr.Ends
			if exp == "" {
				exp = pr.Expires
			}
			a := WeatherAlert{ID: pr.ID, Event: pr.Event, Kind: alertKind(pr.Event), Severity: pr.Severity, Urgency: pr.Urgency,
				Headline: pr.Headline, Description: pr.Description, Instruction: pr.Instruction, Area: pr.AreaDesc,
				Sender: pr.SenderName, Sent: pr.Sent, Expires: exp}
			for _, r := range pr.References {
				a.replaces = append(a.replaces, r.ID)
			}
			p.alerts = append(p.alerts, a)
		}
		// An update lists what it replaces: show the newest only.
		gone := map[string]bool{}
		for _, a := range p.alerts {
			for _, r := range a.replaces {
				gone[r] = true
			}
		}
		p.alerts = slices.DeleteFunc(p.alerts, func(a WeatherAlert) bool { return gone[a.ID] })
	}
	weather.mu.Lock()
	if p.err == "" {
		weather.points[key] = p
	}
	weather.mu.Unlock()
	return p
}

// weatherSpots: what a person watches, as they're allowed to see it right now. Someone who has
// stopped sharing their location (or never did) is listed without a place, and not looked up.
func (s *Server) weatherSpots(me *Member, w WeatherWatch) []weatherSpot {
	out := []weatherSpot{}
	fresh := func(l *Location) string {
		if l == nil {
			return "unknown"
		}
		if time.Since(time.UnixMilli(l.Time)) > 6*time.Hour {
			return "stale"
		}
		return "ok"
	}
	mapOn := s.store.ModuleOn("thereabouts")
	seesMap := mapOn && me.may("thereabouts/view")
	if !mapOn {
		here := *me
		here.Loc = nil
		me = &here
	}
	if w.Here {
		sp := weatherSpot{Label: "Where you are", Kind: "here", ID: me.ID, Status: fresh(me.Loc)}
		if me.Loc != nil {
			sp.lat, sp.lon = me.Loc.Lat, me.Loc.Lon
		}
		out = append(out, sp)
	}
	places := s.store.PlacesFor(me.ID)
	for _, id := range w.Places {
		i := slices.IndexFunc(places, func(p Place) bool { return p.ID == id })
		if i < 0 {
			out = append(out, weatherSpot{Label: "A fence you can't see now", Kind: "place", ID: id, Status: "unavailable"})
			continue
		}
		out = append(out, weatherSpot{Label: places[i].Name, Kind: "place", ID: id, Status: "ok", lat: places[i].Lat, lon: places[i].Lon})
	}
	for _, id := range w.People {
		m, ok := s.store.MemberByID(id)
		if !ok || m.ID == me.ID {
			continue
		}
		// The same rule as the map: only while they share their location with you.
		// (Admin Mode adds nothing here: an adult's whereabouts are theirs to share.)
		if !seesMap || !sharesLocationWith(m, me) {
			out = append(out, weatherSpot{Label: m.Name, Kind: "person", ID: id, Status: "unavailable"})
			continue
		}
		sp := weatherSpot{Label: m.Name, Kind: "person", ID: id, Status: fresh(m.Loc)}
		if m.Loc != nil {
			sp.lat, sp.lon = m.Loc.Lat, m.Loc.Lon
		}
		out = append(out, sp)
	}
	return out
}

// weatherFor looks up everything a person watches: their spots (with coverage) and the alerts
// that pass their level, each listing which of their spots it covers.
func (s *Server) weatherFor(me *Member, w WeatherWatch) ([]weatherSpot, []WeatherAlert, string) {
	spots := s.weatherSpots(me, w)
	byID := map[string]*WeatherAlert{}
	failed := ""
	for i := range spots {
		sp := &spots[i]
		if sp.Status != "ok" && sp.Status != "stale" {
			continue
		}
		p := lookPoint(roundSpot(sp.lat), roundSpot(sp.lon))
		switch {
		case p.err != "":
			sp.Status, failed = "unavailable", p.err
			continue
		case !p.covered:
			sp.Status = "outside"
			continue
		}
		for _, a := range p.alerts {
			if !wanted(w.Level, a) {
				continue
			}
			if have, ok := byID[a.ID]; ok {
				if !slices.Contains(have.For, sp.Label) {
					have.For = append(have.For, sp.Label)
					have.forKinds = append(have.forKinds, sp.Kind)
				}
				continue
			}
			cp := a
			cp.For, cp.forKinds = []string{sp.Label}, []string{sp.Kind}
			byID[a.ID] = &cp
		}
	}
	alerts := []WeatherAlert{}
	for _, a := range byID {
		alerts = append(alerts, *a)
	}
	rank := map[string]int{"Extreme": 0, "Severe": 1, "Moderate": 2, "Minor": 3}
	sort.Slice(alerts, func(i, j int) bool {
		ri, ok1 := rank[alerts[i].Severity]
		rj, ok2 := rank[alerts[j].Severity]
		if !ok1 {
			ri = 4
		}
		if !ok2 {
			rj = 4
		}
		if ri != rj {
			return ri < rj
		}
		return alerts[i].Sent > alerts[j].Sent
	})
	return spots, alerts, failed
}

func inQuiet(from, to string, now time.Time) bool {
	if from == "" || to == "" || from == to {
		return false
	}
	t := now.Format("15:04")
	if from < to {
		return t >= from && t < to
	}
	return t >= from || t < to // overnight, e.g. 22:00-07:00
}

// checkWeather: every few minutes, for everyone who switched alerts on with notifications,
// notify new alerts once (an update of one already told isn't told again).
func (s *Server) checkWeather(now time.Time) {
	if strings.EqualFold(nwsBase, "off") || !s.store.ModuleOn("weatheralerts") {
		return
	}
	for _, m := range s.store.Members() {
		w := m.WeatherAlerts
		if w == nil || !w.On {
			continue
		}
		_, alerts, failed := s.weatherFor(&m, *w)
		weather.mu.Lock()
		if failed == "" {
			weather.last[m.ID] = now
			delete(weather.fail, m.ID)
		} else {
			weather.fail[m.ID] = failed
		}
		weather.mu.Unlock()
		if !w.Notify {
			continue
		}
		told := slices.Clone(w.Told)
		changed := false
		for _, a := range alerts {
			if slices.Contains(told, a.ID) {
				continue
			}
			again := slices.ContainsFunc(a.replaces, func(r string) bool { return slices.Contains(told, r) })
			told = append(told, a.ID)
			changed = true
			if again || (inQuiet(w.QuietFrom, w.QuietTo, now) && a.Severity != "Extreme") {
				continue
			}
			s.store.Notice(m.ID, "⚠️ "+a.Event, alertWhere(a)+". Open Weather Alerts for what to do.")
		}
		if changed {
			if len(told) > 200 {
				told = told[len(told)-200:]
			}
			s.store.SetWeatherTold(m.ID, told)
		}
	}
}

// alertWhere: "Near Home", "Where you are", or "Where someone you watch is" (no names, no places
// on a lock screen beyond your own fence's name).
func alertWhere(a WeatherAlert) string {
	parts := []string{}
	person := false
	for i, f := range a.For {
		switch a.forKinds[i] {
		case "here":
			parts = append(parts, "where you are")
		case "person":
			person = true
		default:
			parts = append(parts, "near "+f)
		}
	}
	if person {
		parts = append(parts, "where someone you watch is")
	}
	if len(parts) == 0 {
		return "Somewhere you watch"
	}
	s := strings.Join(parts, ", ")
	return strings.ToUpper(s[:1]) + s[1:]
}

// KeepWeather checks alerts for everyone who watches, every few minutes.
func (s *Server) KeepWeather(ctx context.Context) {
	t := time.NewTicker(nwsEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.checkWeather(now)
		}
	}
}

// SetWeatherWatch saves what a person watches (keeping what they've been told).
func (s *Store) SetWeatherWatch(id string, w WeatherWatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[id]
	if !ok {
		return ErrNotFound
	}
	if m.WeatherAlerts != nil {
		w.Told = m.WeatherAlerts.Told
	}
	m.WeatherAlerts = &w
	return s.saveLocked()
}

func (s *Store) SetWeatherTold(id string, told []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m, ok := s.d.Members[id]; ok && m.WeatherAlerts != nil {
		w := *m.WeatherAlerts
		w.Told = told
		m.WeatherAlerts = &w
		_ = s.saveLocked()
	}
}

// GET /api/weather/alerts: what you watch, how each place stands, and the alerts now.
// PUT /api/weather/alerts {on, here, places, people, level, notify, quietFrom, quietTo}.
func (s *Server) handleWeatherAlerts(w http.ResponseWriter, r *http.Request, me *Member) {
	if !s.moduleOn(w, me, "weatheralerts", true) {
		return
	}
	if me.ID == "admin" {
		writeError(w, http.StatusForbidden, "Weather Alerts is for people's own accounts")
		return
	}
	if strings.EqualFold(nwsBase, "off") {
		writeError(w, http.StatusNotFound, "weather alerts are switched off on this server")
		return
	}
	if r.Method == http.MethodPut {
		var in WeatherWatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "bad request")
			return
		}
		if !slices.Contains([]string{"warnings", "watches", "advisories", "all"}, in.Level) {
			in.Level = "warnings"
		}
		if len(in.Places) > 20 || len(in.People) > 20 {
			writeError(w, http.StatusBadRequest, "watch at most 20 places and 20 people")
			return
		}
		// Only fences you can see, and only people who share their location with you.
		mine := s.store.PlacesFor(me.ID)
		in.Places = slices.DeleteFunc(slices.Clone(in.Places), func(id string) bool {
			return !slices.ContainsFunc(mine, func(p Place) bool { return p.ID == id })
		})
		for _, id := range in.People {
			m, ok := s.store.MemberByID(id)
			if !ok || m.ID == me.ID || !me.may("thereabouts/view") || !sharesLocationWith(m, me) {
				writeError(w, http.StatusForbidden, "you can watch only people who share their location with you")
				return
			}
		}
		for _, t := range []string{in.QuietFrom, in.QuietTo} {
			if t != "" {
				if _, err := time.Parse("15:04", t); err != nil {
					writeError(w, http.StatusBadRequest, "quiet hours are like 22:00")
					return
				}
			}
		}
		in.Told = nil
		if err := s.store.SetWeatherWatch(me.ID, in); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		me, _ = s.store.MemberByID(me.ID)
	}
	watch := WeatherWatch{Level: "warnings", Notify: true}
	if me.WeatherAlerts != nil {
		watch = *me.WeatherAlerts
		watch.Told = nil
	}
	out := map[string]any{"watch": watch, "provider": "US National Weather Service (weather.gov)", "coverage": "United States"}
	// Who you could watch: people sharing their location with you.
	people := []map[string]string{}
	for _, m := range s.store.Members() {
		if m.ID != me.ID && !m.Display && me.may("thereabouts/view") && sharesLocationWith(&m, me) {
			people = append(people, map[string]string{"id": m.ID, "name": m.Name})
		}
	}
	out["people"] = people
	places := []map[string]string{}
	for _, p := range s.store.PlacesFor(me.ID) {
		places = append(places, map[string]string{"id": p.ID, "name": p.Name})
	}
	out["places"] = places
	if watch.On {
		spots, alerts, failed := s.weatherFor(me, watch)
		now := time.Now()
		weather.mu.Lock()
		if failed == "" {
			weather.last[me.ID] = now
			delete(weather.fail, me.ID)
		} else {
			weather.fail[me.ID] = failed
		}
		out["updated"] = weather.last[me.ID].UnixMilli()
		if weather.last[me.ID].IsZero() {
			out["updated"] = 0
		}
		out["error"] = weather.fail[me.ID]
		weather.mu.Unlock()
		out["spots"] = spots
		out["alerts"] = alerts
	}
	writeJSON(w, http.StatusOK, out)
}
