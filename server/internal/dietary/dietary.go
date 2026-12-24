// Package dietary keeps per-person dietary tags and matches them against what a
// meal needs (spec "Dietary integration", IDEA-125). A tag is its own record in
// family "dietary", sealed because allergies are sensitive, and its own permission
// area, so a planner can use a restriction without ever seeing the medical detail
// behind it: the tag says "peanuts, required"; the Health section of the profile
// stays under its own audience. Nothing here claims a meal is safe. Matching is by
// name, an ingredient it cannot place is reported as unchecked, and a required
// exclusion that matches is a conflict, never silently dropped.
package dietary

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Family is the record family and permission area.
const Family = "dietary"

// Kinds and levels (spec: allergies, intolerances, religious and ethical
// restrictions, dislikes and custom categories; required, strong, ordinary).
var (
	kinds  = map[string]bool{"allergy": true, "intolerance": true, "religious": true, "ethical": true, "dislike": true, "custom": true}
	levels = map[string]int{"ordinary": 1, "strong": 2, "required": 3}
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Tag is one dietary tag on one person.
type Tag struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	Person   string `json:"person"` // profile id
	Kind     string `json:"kind"`
	Label    string `json:"label"` // what is avoided or preferred, e.g. peanuts
	Level    string `json:"level"`
	Until    string `json:"until"` // a date for a temporary tag such as a guest's, else empty
	Source   string `json:"source"`
	// Event and Guest are set on a temporary tag for a guest at one event (source rsvp).
	// Person is then empty and the tag ends with the event.
	Event string `json:"event"`
	Guest string `json:"guest"`
}

// Input makes a tag.
type Input struct {
	Person   string
	Kind     string
	Label    string
	Level    string
	Until    string
	Source   string // self, planner or rsvp; informational
	Event    string // a guest's tag: the event it is for (needs Guest, not Person)
	Guest    string
	ChangeID string
}

// EventGate lets the service ask the calendar whether the actor may change an event
// and on which day it ends, so a guest's tag stops with the event.
type EventGate interface {
	LastDay(ctx context.Context, a records.Actor, eventID string) (string, error)
}

// Service keeps dietary tags.
type Service struct {
	Records *records.Service
	Allow   records.Authorize
	Now     func() time.Time
	Events  EventGate // optional: lets a planner tag a guest of an event
	DB      *sql.DB   // optional: keeps the group's food swap list; nil leaves swaps off
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func str(p map[string]any, k string) string { v, _ := p[k].(string); return v }

func tagOf(r records.Record) Tag {
	return Tag{ID: r.ID, Revision: r.Revision, Person: str(r.Payload, "person"), Kind: str(r.Payload, "kind"), Label: str(r.Payload, "label"),
		Level: str(r.Payload, "level"), Until: str(r.Payload, "until"), Source: str(r.Payload, "source"),
		Event: str(r.Payload, "event"), Guest: str(r.Payload, "guest")}
}

func (in *Input) check() error {
	in.Label = strings.TrimSpace(in.Label)
	switch {
	case !kinds[in.Kind]:
		return fmt.Errorf("%w: a kind is allergy, intolerance, religious, ethical, dislike or custom", ErrBad)
	case in.Label == "" || utf8.RuneCountInString(in.Label) > 60 || strings.ContainsRune(in.Label, 0):
		return fmt.Errorf("%w: name what it is, in up to 60 characters", ErrBad)
	case levels[in.Level] == 0:
		return fmt.Errorf("%w: a level is required, strong or ordinary", ErrBad)
	}
	if in.Until != "" {
		if _, err := time.Parse("2006-01-02", in.Until); err != nil {
			return fmt.Errorf("%w: the end date is a date", ErrBad)
		}
	}
	if in.Source == "" {
		in.Source = "planner"
	}
	if in.Source != "self" && in.Source != "planner" && in.Source != "rsvp" {
		return fmt.Errorf("%w: unknown source", ErrBad)
	}
	return nil
}

func (s *Service) may(ctx context.Context, a records.Actor, action string) bool {
	if s.Allow == nil {
		return false
	}
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, action)
	return err == nil && ok
}

// person loads the profile a tag is for and says whether it is the actor's own.
func (s *Service) person(ctx context.Context, a records.Actor, id string) (own bool, err error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != "profiles" || str(r.Payload, "type") != "person" || str(r.Payload, "species") != "" {
		return false, ErrNotFound
	}
	if m := str(r.Payload, "member"); m != "" {
		var mine string
		if err := s.Records.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&mine); err == nil && mine == m {
			return true, nil
		}
	}
	return false, nil
}

// Add tags a person. Someone who may edit shared tags can tag anyone; anyone else
// may tag only their own card, which is how a person shares their own restriction.
func (s *Service) Add(ctx context.Context, a records.Actor, in Input) (Tag, error) {
	if in.Event != "" {
		return s.addGuest(ctx, a, in)
	}
	if err := in.check(); err != nil {
		return Tag{}, err
	}
	own, err := s.person(ctx, a, in.Person)
	if err != nil {
		return Tag{}, err
	}
	if !s.may(ctx, a, "create_shared") && !(own && s.may(ctx, a, "edit_own")) {
		return Tag{}, ErrNotAllowed
	}
	if !own && !s.may(ctx, a, "edit_shared") {
		return Tag{}, ErrNotAllowed
	}
	res, err := s.Records.CreateGranted(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassSensitive,
		Audience: policy.Audience{Kind: policy.AudienceEveryone}, ChangeID: in.ChangeID,
		Payload: map[string]any{"person": in.Person, "kind": in.Kind, "label": in.Label, "level": in.Level, "until": in.Until, "source": in.Source}}, "-")
	if err != nil {
		return Tag{}, err
	}
	return tagOf(res.Record), nil
}

// List returns the tags the actor may see, optionally for one person. Expired
// temporary tags are left out.
func (s *Service) List(ctx context.Context, a records.Actor, person string) ([]Tag, error) {
	rs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	today := s.now().Format("2006-01-02")
	out := []Tag{}
	for _, r := range rs {
		t := tagOf(r)
		if (person != "" && t.Person != person) || (t.Until != "" && t.Until < today) {
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

// Change is an edit to a tag.
type Change struct {
	Label *string
	Level *string
	Until *string
}

// Update changes a tag's name, level or end date.
func (s *Service) Update(ctx context.Context, a records.Actor, id string, base int, c Change, changeID string) (Tag, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family {
		return Tag{}, ErrNotFound
	}
	patch := map[string]any{}
	probe := Input{Kind: str(r.Payload, "kind"), Label: str(r.Payload, "label"), Level: str(r.Payload, "level"), Until: str(r.Payload, "until"), Source: str(r.Payload, "source")}
	if c.Label != nil {
		probe.Label = *c.Label
	}
	if c.Level != nil {
		probe.Level = *c.Level
	}
	if c.Until != nil {
		probe.Until = *c.Until
	}
	if err := probe.check(); err != nil {
		return Tag{}, err
	}
	patch["label"], patch["level"], patch["until"] = probe.Label, probe.Level, probe.Until
	res, err := s.Records.Update(ctx, a, id, base, patch, changeID)
	if err != nil {
		return Tag{}, err
	}
	return tagOf(res.Record), nil
}

// Remove moves a tag to the recycle bin.
func (s *Service) Remove(ctx context.Context, a records.Actor, id string) error {
	if r, err := s.Records.Get(ctx, a, id); err != nil || r.Family != Family {
		return ErrNotFound
	}
	return s.Records.Delete(ctx, a, id)
}

// Conflict is one tag that an ingredient touches.
type Conflict struct {
	Ingredient string `json:"ingredient"`
	Person     string `json:"person"` // profile id
	Tag        string `json:"tag"`    // tag id
	Label      string `json:"label"`
	Kind       string `json:"kind"`
	Level      string `json:"level"`
	// Swaps are the group's own suggestions for this ingredient. They are shown beside the conflict
	// and never remove it.
	Swaps []Swap `json:"swaps"`
}

// Result is what checking a meal finds. Conflicts are ordered required first.
// Unchecked lists ingredients FamLogic could not place against any known food
// group or tag; they are never presumed safe. Checked is always only a name match.
type Result struct {
	Conflicts []Conflict `json:"conflicts"`
	Unchecked []string   `json:"unchecked"`
	Diners    int        `json:"diners"`
	Note      string     `json:"note"`
	// SwapNote is set when any conflict carries swaps from the group's list.
	SwapNote string `json:"swapNote"`
}

// Note is shown with every result.
const Note = "Matching is by ingredient name only and never guarantees a meal is free of an allergen. Check labels."

// Check matches the tags of the diners against ingredient names. It works for
// anyone who may view dietary tags and never returns the medical detail behind
// them. Diners are profile ids.
func (s *Service) Check(ctx context.Context, a records.Actor, diners, ingredients []string) (Result, error) {
	if !s.may(ctx, a, "view") {
		return Result{}, ErrNotAllowed
	}
	want := map[string]bool{}
	for _, d := range diners {
		want[d] = true
	}
	tags, err := s.List(ctx, a, "")
	if err != nil {
		return Result{}, err
	}
	res := Result{Conflicts: []Conflict{}, Unchecked: []string{}, Diners: len(want), Note: Note}
	listed, err := s.swaps(ctx, a.GroupID)
	if err != nil {
		return Result{}, err
	}
	for _, ing := range ingredients {
		name := strings.TrimSpace(ing)
		if name == "" {
			continue
		}
		hit, known := false, knownFood(name)
		for _, t := range tags {
			if !want[t.Person] && !(t.Event != "" && want["event:"+t.Event]) {
				continue
			}
			who := t.Person
			if t.Event != "" {
				who = t.Guest
			}
			if matches(name, t.Label) {
				hit = true
				res.Conflicts = append(res.Conflicts, Conflict{Ingredient: name, Person: who, Tag: t.ID, Label: t.Label, Kind: t.Kind, Level: t.Level, Swaps: swapsFor(listed, name)})
			}
		}
		if !hit && !known {
			res.Unchecked = append(res.Unchecked, name)
		}
	}
	sort.SliceStable(res.Conflicts, func(i, j int) bool { return levels[res.Conflicts[i].Level] > levels[res.Conflicts[j].Level] })
	for _, c := range res.Conflicts {
		if len(c.Swaps) > 0 {
			res.SwapNote = SwapNote
			break
		}
	}
	return res, nil
}

// addGuest tags a guest of one event (an RSVP answer turned into a note the planner can
// use). It needs the right to change that event and to edit shared tags, and the tag
// ends on the event's last day, so it never outlives the party.
func (s *Service) addGuest(ctx context.Context, a records.Actor, in Input) (Tag, error) {
	guest := strings.TrimSpace(in.Guest)
	if in.Person != "" || guest == "" || len([]rune(guest)) > 80 {
		return Tag{}, fmt.Errorf("%w: name the guest, up to 80 characters, and leave the person empty", ErrBad)
	}
	if s.Events == nil {
		return Tag{}, fmt.Errorf("%w: guest tags are not available here", ErrBad)
	}
	if !s.may(ctx, a, "create_shared") || !s.may(ctx, a, "edit_shared") {
		return Tag{}, ErrNotAllowed
	}
	day, err := s.Events.LastDay(ctx, a, in.Event)
	if err != nil {
		return Tag{}, err
	}
	in.Source, in.Until = "rsvp", day
	if err := in.check(); err != nil {
		return Tag{}, err
	}
	res, err := s.Records.CreateGranted(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassSensitive,
		Audience: policy.Audience{Kind: policy.AudienceEveryone}, ChangeID: in.ChangeID,
		Payload: map[string]any{"person": "", "kind": in.Kind, "label": in.Label, "level": in.Level, "until": in.Until, "source": "rsvp", "event": in.Event, "guest": guest}}, "-")
	if err != nil {
		return Tag{}, err
	}
	return tagOf(res.Record), nil
}
