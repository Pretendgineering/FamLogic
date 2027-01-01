package main

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Things people send to one person: "I've seen your SOS", "pick me up", "call
// me", and reminders tied to a place ("when I get home, take the trash out").

const (
	EventSOSSeen  = "sos_seen" // to the person with the SOS: someone has seen it
	EventRequest  = "request"  // to one person: Kind is one of RequestKinds
	EventReminder = "reminder" // to the person who set it, on arriving or leaving
)

var (
	ErrNoSOS       = errors.New("they don't have an SOS right now")
	ErrBadRequest  = errors.New("requests are \"pickup\" or \"call\"")
	ErrBadReminder = errors.New("a reminder needs a fence and 1-140 characters of text")
)

// SOSSeen tells the person with an SOS that `viewerID` has seen it (once per person per SOS).
func (s *Store) SOSSeen(viewerID, sosID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	viewer, ok1 := s.d.Members[viewerID]
	m, ok2 := s.d.Members[sosID]
	if !ok1 || !ok2 || len(sharedCircles(viewer, m)) == 0 {
		return ErrNotFound
	}
	if m.SOSSince == 0 {
		return ErrNoSOS
	}
	if slices.Contains(m.SOSSeenBy, viewerID) {
		return nil
	}
	m.SOSSeenBy = append(m.SOSSeenBy, viewerID)
	s.addEventLocked(Event{Type: EventSOSSeen, MemberID: viewer.ID, Name: viewer.Name, To: m.ID})
	return s.saveLocked()
}

// SOSSeenNames are the names of who has seen member id's SOS.
func (s *Store) sosSeenNamesLocked(m *Member) []string {
	out := []string{}
	for _, id := range m.SOSSeenBy {
		if v, ok := s.d.Members[id]; ok {
			out = append(out, v.Name)
		}
	}
	return out
}

// RequestKinds are what one person can send another: requests ("pick me up",
// "call me") and nudges ("where are you?", a heart, a thumbs up, and "here I am",
// the answer to "where are you?").
var RequestKinds = map[string]bool{"pickup": true, "call": true, "where": true, "heart": true, "thumbs": true, "here": true,
	// More nudges (0.20): a wave, a smile, "come home", and a few for fun.
	"wave": true, "smile": true, "comehome": true, "cowboy": true, "alien": true,
	// 0.39.2: a hug, a car (on my way), a rainbow, a dinosaur.
	"hug": true, "car": true, "rainbow": true, "dino": true,
	// Between adults only.
	"coffee": true, "eggplant": true, "peach": true, "coming": true}

// adultNudges go only from one adult (a parent or grandparent) to another.
var adultNudges = map[string]bool{"coffee": true, "eggplant": true, "peach": true}

// nudgeKinds are the friendly ones a parent can switch off for a child.
var nudgeKinds = map[string]bool{"where": true, "heart": true, "thumbs": true, "here": true, "wave": true, "smile": true,
	"comehome": true, "cowboy": true, "alien": true, "hug": true, "car": true, "rainbow": true, "dino": true,
	"coffee": true, "eggplant": true, "peach": true}

func isAdult(m *Member) bool { return m.role() == RoleParent || m.role() == RoleGrandparent }

// actsForFamily: adults, and the family's displays (a TV or wall tablet the whole
// household uses), which may tick off anyone's chores, routines and lists.
func actsForFamily(m *Member) bool { return isAdult(m) || m.Display }

// Request sends one person a request or nudge. It carries the sender's last
// location, so the other person knows where they are.
func (s *Store) Request(fromID, toID, kind string, loc *Location) error {
	if !RequestKinds[kind] {
		return ErrBadRequest
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	from, ok1 := s.d.Members[fromID]
	to, ok2 := s.d.Members[toID]
	if !ok1 || !ok2 || fromID == toID || len(sharedCircles(from, to)) == 0 {
		return ErrNotFound
	}
	if adultNudges[kind] && !(from.may("thereabouts/nudge_grown_ups") && to.may("thereabouts/nudge_grown_ups")) {
		return ErrBadRequest
	}
	needs := "thereabouts/request"
	if nudgeKinds[kind] {
		needs = "thereabouts/nudge"
	}
	if !from.may(needs) {
		return ErrNotAllowed
	}
	if s.mapOnLocked() {
		s.applyFixLocked(from, loc)
	}
	if kind == "coming" {
		s.startRideLocked(from, to) // "On my way": their app shows how far you are
	}
	e := Event{Type: EventRequest, MemberID: from.ID, Name: from.Name, To: to.ID, Kind: kind}
	// The location sent with the request (shared with this one person even while
	// paused), else their last one unless they've paused sharing.
	if loc != nil {
		e.Lat, e.Lon, e.Acc = loc.Lat, loc.Lon, loc.Accuracy
	} else if from.Loc != nil && !from.Paused && s.mapOnLocked() {
		e.Lat, e.Lon, e.Acc = from.Loc.Lat, from.Loc.Lon, from.Loc.Accuracy
	}
	if !from.Paused && from.Loc != nil && s.mapOnLocked() {
		e.Place = s.placeNameForLocked(from, to)
	}
	s.addEventLocked(e)
	return s.saveLocked()
}

// Reminder is a note to yourself for when you arrive at (or leave) a fence. It fires once.
type Reminder struct {
	ID        string `json:"id"`
	MemberID  string `json:"memberId"`
	PlaceID   string `json:"placeId"`
	OnLeave   bool   `json:"onLeave,omitempty"`
	Text      string `json:"text"`
	CreatedAt int64  `json:"createdAt"`
	// Repeat keeps the reminder after it goes off (at most once in 30 minutes), instead of going off once.
	Repeat    bool   `json:"repeat,omitempty"`
	LastFired int64  `json:"lastFired,omitempty"`
	By        string `json:"by,omitempty"` // who set it, if not the person it's for
}

// setBy is who set a reminder: By, or (when empty) the person it's for. Setting reminders
// for someone else came in 0.58 along with By, so before that everyone set their own.
func (r Reminder) setBy() string {
	if r.By != "" {
		return r.By
	}
	return r.MemberID
}

func cleanReminderText(t string) (string, bool) {
	t = strings.Join(strings.Fields(t), " ")
	return t, t != "" && utf8.RuneCountInString(t) <= maxNoteLen
}

// AddReminder sets a reminder for a fence in one of the member's groups.
func (s *Store) AddReminder(memberID, placeID, text string, onLeave bool) (*Reminder, error) {
	return s.AddReminderFor(memberID, placeID, text, onLeave, false, "")
}

// AddReminderFor is AddReminder with the options: repeating, and who set it for them.
func (s *Store) AddReminderFor(memberID, placeID, text string, onLeave, repeat bool, by string) (*Reminder, error) {
	text, ok := cleanReminderText(text)
	if !ok {
		return nil, ErrBadReminder
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Members[memberID]
	p, ok2 := s.d.Places[placeID]
	if !ok || !ok2 || !slices.Contains(m.Circles, p.CircleID) {
		return nil, ErrBadReminder
	}
	r := &Reminder{ID: randomString(6), MemberID: memberID, PlaceID: placeID, OnLeave: onLeave, Text: text, CreatedAt: time.Now().UnixMilli(), Repeat: repeat, By: by}
	s.d.Reminders[r.ID] = r
	cp := *r
	return &cp, s.saveLocked()
}

// RemindersFor lists a member's reminders, oldest first.
func (s *Store) RemindersFor(memberID string) []Reminder {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Reminder{}
	for _, r := range s.d.Reminders {
		if r.MemberID == memberID {
			out = append(out, *r)
		}
	}
	slices.SortFunc(out, func(a, b Reminder) int { return int(a.CreatedAt - b.CreatedAt) })
	return out
}

func (s *Store) DeleteReminder(memberID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.d.Reminders[id]
	if !ok || r.MemberID != memberID {
		return ErrNotFound
	}
	delete(s.d.Reminders, id)
	return s.saveLocked()
}

// fireRemindersLocked sends (and removes) m's reminders for arriving at or
// leaving p. They're private, so they ignore alert hours and sharing settings.
func (s *Store) fireRemindersLocked(m *Member, p *Place, leaving bool) {
	if s.onArrive != nil {
		go s.onArrive(m.ID, p.ID, p.Name, leaving)
	}
	for id, r := range s.d.Reminders {
		if r.MemberID != m.ID || r.PlaceID != p.ID || r.OnLeave != leaving {
			continue
		}
		if r.Repeat && time.Now().UnixMilli()-r.LastFired < 30*60_000 {
			continue // it went off a moment ago
		}
		s.addEventLocked(Event{Type: EventReminder, MemberID: m.ID, Name: m.Name, To: m.ID, Note: r.Text,
			PlaceID: p.ID, Place: p.Name, Kind: map[bool]string{false: "arrive", true: "leave"}[leaving]})
		if !r.Repeat {
			delete(s.d.Reminders, id)
		} else {
			r.LastFired = time.Now().UnixMilli()
		}
	}
}

// deletePlaceRemindersLocked drops reminders for a fence that's gone.
func (s *Store) deletePlaceRemindersLocked(placeID string) {
	for id, r := range s.d.Reminders {
		if r.PlaceID == placeID {
			delete(s.d.Reminders, id)
		}
	}
}
