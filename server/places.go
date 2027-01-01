package main

import (
	"errors"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

// mapData is what Map keeps in the data file (store.go).
type mapData struct {
	Places map[string]*Place `json:"places,omitempty"`
	// Place reminders, by id (see requests.go).
	Reminders map[string]*Reminder `json:"reminders,omitempty"`
	// Trails, per member, oldest point first (see trails.go).
	Trails     map[string][]TrailPoint `json:"trails,omitempty"`
	CheckPlans []CheckPlan             `json:"checkPlans,omitempty"`
}

func (d *mapData) ready() {
	if d.Places == nil {
		d.Places = map[string]*Place{}
	}
	if d.Trails == nil {
		d.Trails = map[string][]TrailPoint{}
	}
	if d.Reminders == nil {
		d.Reminders = map[string]*Reminder{}
	}
}

// Places and geofences: named areas such as Home or School that belong to one
// circle, with "Sam arrived at School" / "Alex left Work" alerts.

// Place is a named area on the map that belongs to one circle.
type Place struct {
	ID        string  `json:"id"`
	CircleID  string  `json:"circleId"`
	Name      string  `json:"name"`
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
	Radius    float64 `json:"radius"` // meters
	CreatedBy string  `json:"createdBy,omitempty"`
	// When alerts are on (nil = always). See schedule.go.
	Schedule *Schedule `json:"schedule,omitempty"`
	// Kind: "grocery" (a shop: leaving it asks "just been shopping?") or "fuel" (a
	// station: "did you just fill up?"); "" for an ordinary place.
	Kind string `json:"kind,omitempty"`
	// Category groups fences in lists ("Shops", "Fuel", "Schools", "Family"): the family's own words.
	Category  string `json:"category,omitempty"`
	CreatedAt int64  `json:"createdAt"`
}

// Presence is whether a member is inside a place, as last decided.
type Presence struct {
	Inside bool `json:"inside"`
	// First time a fix put them outside while they were counted as inside. A
	// departure only counts once it has lasted a little while (a GPS blip
	// shouldn't announce "left Home").
	OutsideSince int64 `json:"outsideSince,omitempty"`
	// While counted outside: when they were last seen inside and moving (or first
	// seen inside). Arrival is only announced once they've stayed put this long,
	// so driving past a fence says nothing.
	ArriveSince int64 `json:"arriveSince,omitempty"`
	// When this visit began (the first fix inside), for how long it lasted.
	EnteredAt int64 `json:"enteredAt,omitempty"`
	// Near: inside, for reminders (fence reminders, and to-dos and chores with a fence). They go
	// off at once: on the first fix inside, and on the first fix clearly past the edge, without
	// the wait that arrivals and departures announced to the family have. nil: from before
	// 0.79, taken from Inside (so nothing goes off for where someone already is).
	Near *bool `json:"near,omitempty"`
}

func ptrBool(b bool) *bool { return &b }

const (
	EventArrived = "arrived"
	EventLeft    = "left"

	minPlaceRadius = 30
	maxPlaceRadius = 5000
	// Fixes less precise than this are ignored for arrivals and departures.
	maxGeofenceAccuracy = 250
	// How long someone must stay outside (and how many fixes) before "left" is announced.
	departureDelay = 60 * time.Second
	// How long someone must be inside a fence without moving before "arrived" is announced.
	arrivalDelay = 2 * time.Minute
	// Faster than this (about 9 km/h, a brisk jog) counts as moving, not arrived.
	movingSpeed = 2.5
	// A shop or fuel station only counts as a visit (and asks what was bought or how
	// much fuel went in) after this long inside, from the first fix there. A fill-up
	// or a quick shop takes about this long; driving through the forecourt doesn't.
	shopVisitTime = 5 * time.Minute
)

var ErrBadPlace = errors.New("fences need a name and a radius between 30 m and 5 km")

// exitMargin is the buffer zone around a place: you arrive when inside the
// radius, but only leave once you're this much further out, so standing near
// the edge doesn't flip back and forth.
func exitMargin(radius float64) float64 { return math.Max(40, radius*0.25) }

// distanceMeters is the great-circle distance between two points.
func distanceMeters(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371000.0
	toRad := func(d float64) float64 { return d * math.Pi / 180 }
	dLat, dLon := toRad(lat2-lat1), toRad(lon2-lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * r * math.Asin(math.Min(1, math.Sqrt(a)))
}

func validPlace(p *Place) bool {
	return p.Name != "" && p.Radius >= minPlaceRadius && p.Radius <= maxPlaceRadius &&
		p.Lat >= -90 && p.Lat <= 90 && p.Lon >= -180 && p.Lon <= 180
}

// PlacesFor returns the places in a member's circles, by name.
func (s *Store) PlacesFor(memberID string) []Place {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.d.Members[memberID]
	if !ok {
		return nil
	}
	return s.placesLocked(func(p *Place) bool { return slices.Contains(m.Circles, p.CircleID) })
}

// AllPlaces is for the dashboard.
func (s *Store) AllPlaces() []Place {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.placesLocked(func(*Place) bool { return true })
}

func (s *Store) placesLocked(keep func(*Place) bool) []Place {
	out := []Place{}
	for _, p := range s.d.Places {
		if keep(p) {
			out = append(out, *p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// CreatePlace adds a place to a circle. byMember must be in that circle ("" = the
// admin). Everyone currently inside is counted as already there, so making a
// place doesn't announce a burst of arrivals.
func (s *Store) CreatePlace(byMember string, p Place) (*Place, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validPlace(&p) {
		return nil, ErrBadPlace
	}
	if p.Schedule != nil && !p.Schedule.valid() {
		return nil, ErrBadSchedule
	}
	if _, ok := s.d.Circles[p.CircleID]; !ok {
		return nil, ErrNotFound
	}
	if byMember != "" {
		m, ok := s.d.Members[byMember]
		if !ok || !slices.Contains(m.Circles, p.CircleID) {
			return nil, ErrNotFound
		}
	}
	p.ID = randomString(6)
	p.CreatedBy = byMember
	p.CreatedAt = time.Now().UnixMilli()
	s.d.Places[p.ID] = &p
	for _, m := range s.d.Members {
		if m.Loc != nil && !m.Paused && slices.Contains(m.Circles, p.CircleID) {
			inside := distanceMeters(m.Loc.Lat, m.Loc.Lon, p.Lat, p.Lon) <= p.Radius
			setPresence(m, p.ID, Presence{Inside: inside, Near: ptrBool(inside)})
		}
	}
	cp := p
	return &cp, s.saveLocked()
}

// PlaceUpdate lists what to change; nil fields stay as they are.
type PlaceUpdate struct {
	Name             *string
	Lat, Lon, Radius *float64
	// SetSchedule changes the schedule to Schedule (nil = always alert).
	SetSchedule bool
	Schedule    *Schedule
	Kind        *string
	Category    *string
}

// UpdatePlace renames, moves, resizes or reschedules a place. byMember must be in its circle.
func (s *Store) UpdatePlace(byMember, id string, u PlaceUpdate) (*Place, error) {
	name, lat, lon, radius := u.Name, u.Lat, u.Lon, u.Radius
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.d.Places[id]
	if !ok || !s.mayEditPlaceLocked(byMember, p) {
		return nil, ErrNotFound
	}
	next := *p
	if name != nil {
		next.Name = *name
	}
	if lat != nil && lon != nil {
		next.Lat, next.Lon = *lat, *lon
	}
	if radius != nil {
		next.Radius = *radius
	}
	if u.Category != nil {
		next.Category = cleanPlaceCategory(*u.Category)
	}
	if u.Kind != nil {
		next.Kind = cleanPlaceKind(*u.Kind)
	}
	if u.SetSchedule {
		if u.Schedule != nil && !u.Schedule.valid() {
			return nil, ErrBadSchedule
		}
		next.Schedule = u.Schedule
	}
	if !validPlace(&next) {
		return nil, ErrBadPlace
	}
	*p = next
	cp := *p
	return &cp, s.saveLocked()
}

func (s *Store) DeletePlace(byMember, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.d.Places[id]
	if !ok || !s.mayEditPlaceLocked(byMember, p) {
		return ErrNotFound
	}
	delete(s.d.Places, id)
	s.deletePlaceRemindersLocked(id)
	for _, m := range s.d.Members {
		delete(m.Presence, id)
	}
	return s.saveLocked()
}

func (s *Store) mayEditPlaceLocked(byMember string, p *Place) bool {
	if byMember == "" {
		return true // the admin
	}
	m, ok := s.d.Members[byMember]
	return ok && slices.Contains(m.Circles, p.CircleID)
}

func setPresence(m *Member, placeID string, pr Presence) {
	if m.Presence == nil {
		m.Presence = map[string]*Presence{}
	}
	m.Presence[placeID] = &pr
}

// checkPlacesLocked updates where a member is after a new fix and raises
// arrived/left alerts. Caller holds the lock and saves.
func (s *Store) checkPlacesLocked(m *Member, loc Location) {
	if loc.Accuracy > maxGeofenceAccuracy {
		return // too vague to say whether they're in or out
	}
	now := time.Now()
	for _, p := range s.d.Places {
		if !slices.Contains(m.Circles, p.CircleID) {
			continue
		}
		d := distanceMeters(loc.Lat, loc.Lon, p.Lat, p.Lon)
		pr, known := m.Presence[p.ID]
		if known {
			s.remindNearLocked(m, p, pr, d, loc.Accuracy)
		}
		switch {
		case !known:
			// First fix since the place exists (or since joining the circle): just note it.
			setPresence(m, p.ID, Presence{Inside: d <= p.Radius, Near: ptrBool(d <= p.Radius)})
			continue
		case !pr.Inside && d <= p.Radius:
			// Inside, but only arrived once they've stayed put for a while.
			if pr.EnteredAt == 0 {
				pr.EnteredAt = now.UnixMilli()
			}
			if pr.ArriveSince == 0 || isMoving(loc) {
				pr.ArriveSince = now.UnixMilli()
			} else if now.Sub(time.UnixMilli(pr.ArriveSince)) >= arrivalDelay {
				s.arriveLocked(m, p, pr)
			}
		case !pr.Inside:
			pr.ArriveSince, pr.EnteredAt = 0, 0 // passed by without stopping: nothing to say
		case pr.Inside && d > p.Radius+exitMargin(p.Radius):
			clearlyOut := d-loc.Accuracy > p.Radius+2*exitMargin(p.Radius)
			if pr.OutsideSince == 0 && !clearlyOut {
				pr.OutsideSince = now.UnixMilli() // might be a GPS blip: wait for another fix
			} else if clearlyOut || now.Sub(time.UnixMilli(pr.OutsideSince)) >= departureDelay {
				// Leaving a shop or a fuel station after a real visit: a gentle question for whoever
				// was there (even if they don't share arrivals; it's only to them).
				if p.Kind != "" && m.inFamily() && (pr.EnteredAt == 0 || now.Sub(time.UnixMilli(pr.EnteredAt)) >= shopVisitTime) {
					s.addEventLocked(Event{Type: EventPlacePrompt, Kind: p.Kind, To: m.ID, MemberID: m.ID, Name: m.Name, PlaceID: p.ID, Place: p.Name})
				}
				pr.Inside, pr.OutsideSince, pr.EnteredAt = false, 0, 0
				s.placeEventLocked(EventLeft, m, p)
			}
		case pr.Inside:
			pr.OutsideSince = 0 // back inside (or in the buffer zone): no departure
		}
	}
}

func isMoving(loc Location) bool { return loc.Driving || loc.Speed > movingSpeed }

// arriveLocked counts a member as arrived at a place: the alert and any reminders there.
func (s *Store) arriveLocked(m *Member, p *Place, pr *Presence) {
	pr.Inside, pr.OutsideSince, pr.ArriveSince = true, 0, 0
	s.placeEventLocked(EventArrived, m, p)
}

// remindNearLocked sends reminders the moment someone comes into a fence or goes out of it
// (see Presence.Near): inside its edge to arrive, and out past its buffer zone, the whole
// fix's accuracy too, to leave (so a GPS blip doesn't say they've left).
func (s *Store) remindNearLocked(m *Member, p *Place, pr *Presence, d, accuracy float64) {
	if pr.Near == nil {
		pr.Near = ptrBool(pr.Inside)
	}
	switch {
	case !*pr.Near && d <= p.Radius:
		pr.Near = ptrBool(true)
		s.fireRemindersLocked(m, p, false)
	case *pr.Near && d-accuracy > p.Radius+exitMargin(p.Radius):
		pr.Near = ptrBool(false)
		s.fireRemindersLocked(m, p, true)
	}
}

// confirmArrivals announces arrivals for people who stopped inside a fence and have
// stayed put since, even if their phone sends no new fix (phones save battery when
// still). Run every minute.
func (s *Store) confirmArrivals(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for _, m := range s.d.Members {
		if m.Loc == nil || m.Paused || m.Display || m.Loc.Accuracy > maxGeofenceAccuracy || isMoving(*m.Loc) {
			continue
		}
		for id, pr := range m.Presence {
			p, ok := s.d.Places[id]
			if !ok || pr.Inside || pr.ArriveSince == 0 || now.Sub(time.UnixMilli(pr.ArriveSince)) < arrivalDelay || !slices.Contains(m.Circles, p.CircleID) {
				continue
			}
			if distanceMeters(m.Loc.Lat, m.Loc.Lon, p.Lat, p.Lon) <= p.Radius {
				s.arriveLocked(m, p, pr)
				changed = true
			}
		}
	}
	if changed {
		_ = s.saveLocked()
	}
}

// leaveCirclePlacesLocked: m isn't in the circle any more, so isn't at any of its places.
func (s *Store) leaveCirclePlacesLocked(m *Member, circleID string) {
	for pid, p := range s.d.Places {
		if p.CircleID == circleID {
			delete(m.Presence, pid)
		}
	}
}

// deleteCirclePlacesLocked removes the places (and their reminders) of a deleted circle.
func (s *Store) deleteCirclePlacesLocked(id string) {
	for pid, p := range s.d.Places {
		if p.CircleID == id {
			s.deletePlaceRemindersLocked(pid)
			delete(s.d.Places, pid)
		}
	}
}

func cleanPlaceCategory(c string) string {
	c = strings.Join(strings.Fields(c), " ")
	if r := []rune(c); len(r) > 24 {
		c = string(r[:24])
	}
	return c
}

func cleanPlaceKind(k string) string {
	if k == "grocery" || k == "fuel" {
		return k
	}
	return ""
}

func (s *Store) placeEventLocked(kind string, m *Member, p *Place) {
	if !m.SharesArrivals() {
		return
	}
	if p.Schedule != nil && !p.Schedule.Active(time.Now()) {
		return // outside the fence's alert hours (where they are is still tracked)
	}
	s.addEventLocked(Event{
		Type: kind, MemberID: m.ID, Name: m.Name,
		CircleID: p.CircleID, PlaceID: p.ID, Place: p.Name,
		Lat: p.Lat, Lon: p.Lon,
	})
}

// AdminPlaceNames maps each member to a place they're in (for the dashboard).
func (s *Store) AdminPlaceNames() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := map[string]string{}
	for _, m := range s.d.Members {
		if m.Paused {
			continue
		}
		var names []string
		for id, pr := range m.Presence {
			if p, ok := s.d.Places[id]; ok && pr.Inside {
				names = append(names, p.Name)
			}
		}
		if len(names) > 0 {
			sort.Strings(names)
			out[m.ID] = names[0]
		}
	}
	return out
}

// placeNameForLocked returns the name of a place `m` is in, as `viewer` would see it:
// only places in circles where `m` shares their location with the viewer.
func (s *Store) placeNameForLocked(m, viewer *Member) string {
	var names []string
	for id, pr := range m.Presence {
		p, ok := s.d.Places[id]
		if !ok || !pr.Inside || !slices.Contains(viewer.Circles, p.CircleID) ||
			!slices.Contains(m.Circles, p.CircleID) || slices.Contains(m.HiddenFrom, p.CircleID) {
			continue
		}
		names = append(names, p.Name)
	}
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names)
	return names[0]
}
