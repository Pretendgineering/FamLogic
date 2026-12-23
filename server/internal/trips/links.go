package trips

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Lists makes and reads checklists, so packing lists live in Tasks like every other checklist. The
// trip keeps only the checklist's id.
type Lists interface {
	// Template returns a packing template the actor may use.
	Template(ctx context.Context, a Actor, id string) (name string, items []string, err error)
	// Create makes an unticked checklist assigned to the given people (none means the actor, privately).
	Create(ctx context.Context, a Actor, title string, items, assignees []string, changeID string) (id string, err error)
	// Title returns a checklist's title when the actor may still read it.
	Title(ctx context.Context, a Actor, id string) (string, bool)
}

// Events puts the trip's span on a calendar and takes it off again.
type Events interface {
	Make(ctx context.Context, a Actor, calendarID, title, start, end, zone string, audience policy.Audience, changeID string) (eventID string, err error)
	Remove(ctx context.Context, a Actor, eventID string) error
}

// Packing is a checklist made for a trip.
type Packing struct {
	ID    string
	Title string
}

const maxPacking = 30

// StartPacking makes a packing checklist from a template for the given travelers and links it to the
// trip. The template is copied: later edits to it never reach the trip's list. Leaving the travelers
// empty makes the list for the person asking, privately.
func (s *Service) StartPacking(ctx context.Context, a Actor, tripID, templateID string, forMembers []string, changeID string) (Packing, error) {
	if s.Lists == nil {
		return Packing{}, ErrNotFound
	}
	tr, err := s.trip(ctx, a, tripID)
	if err != nil {
		return Packing{}, err
	}
	if changeID == "" {
		return Packing{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	if err := s.mayChange(ctx, a, tr); err != nil {
		return Packing{}, err
	}
	have := packingIDs(tr)
	if len(have) >= maxPacking {
		return Packing{}, fmt.Errorf("%w: a trip holds up to %d packing lists", ErrBad, maxPacking)
	}
	on := map[string]bool{}
	for _, t := range strs(tr.Payload["travelers"]) {
		on[t] = true
	}
	on[tr.OwnerID] = true
	for _, m := range forMembers {
		if !on[m] {
			return Packing{}, fmt.Errorf("%w: a packing list is for people on the trip", ErrBad)
		}
	}
	name, items, err := s.Lists.Template(ctx, a, templateID)
	if err != nil {
		return Packing{}, err
	}
	title := strings.TrimSpace(str(tr.Payload, "name") + ": " + name)
	id, err := s.Lists.Create(ctx, a, title, items, uniq(forMembers), changeID)
	if err != nil {
		return Packing{}, err
	}
	if _, err := s.Records.Update(ctx, a, tripID, tr.Revision, map[string]any{"packing": anys(append(have, id))}, "pack-"+id); err != nil {
		return Packing{}, err
	}
	return Packing{ID: id, Title: title}, nil
}

func packingIDs(tr records.Record) []string { return strs(tr.Payload["packing"]) }

// Packing lists the trip's packing checklists the actor may still read. A list that was deleted or is
// not theirs is left out; the trip never widens anyone's access to a checklist.
func (s *Service) Packing(ctx context.Context, a Actor, tripID string) ([]Packing, error) {
	tr, err := s.trip(ctx, a, tripID)
	if err != nil {
		return nil, err
	}
	out := []Packing{}
	if s.Lists == nil {
		return out, nil
	}
	for _, id := range packingIDs(tr) {
		if title, ok := s.Lists.Title(ctx, a, id); ok {
			out = append(out, Packing{ID: id, Title: title})
		}
	}
	return out, nil
}

// CalendarLink says which calendar entry stands for the whole trip.
type CalendarLink struct {
	Calendar string
	Event    string
	Zone     string
}

// Calendar returns the trip's calendar link, if it has one.
func (s *Service) Calendar(ctx context.Context, a Actor, tripID string) (CalendarLink, bool, error) {
	tr, err := s.trip(ctx, a, tripID)
	if err != nil {
		return CalendarLink{}, false, err
	}
	return linkOf(tr)
}

func linkOf(tr records.Record) (CalendarLink, bool, error) {
	m, _ := tr.Payload["calendar"].(map[string]any)
	if m == nil || str(m, "event") == "" {
		return CalendarLink{}, false, nil
	}
	return CalendarLink{Calendar: str(m, "calendar"), Event: str(m, "event"), Zone: str(m, "zone")}, true, nil
}

// AddToCalendar puts the trip on a calendar as one all-day entry from its first day to its last. The
// entry carries the trip's name and dates only: never the destination, stops, bookings or notes, so
// changing a stop never touches the calendar. It is readable by the trip's own readers, and is kept in
// step when the trip's name, dates or readers change.
func (s *Service) AddToCalendar(ctx context.Context, a Actor, tripID, calendarID, zone string) (CalendarLink, error) {
	if s.Events == nil {
		return CalendarLink{}, ErrNotFound
	}
	tr, err := s.trip(ctx, a, tripID)
	if err != nil {
		return CalendarLink{}, err
	}
	if err := s.mayChange(ctx, a, tr); err != nil {
		return CalendarLink{}, err
	}
	if _, ok, _ := linkOf(tr); ok {
		return CalendarLink{}, fmt.Errorf("%w: this trip is already on a calendar", ErrBad)
	}
	if str(tr.Payload, "start") == "" {
		return CalendarLink{}, fmt.Errorf("%w: give the trip its dates first", ErrBad)
	}
	link, err := s.makeEntry(ctx, a, tr, calendarID, zone)
	if err != nil {
		return CalendarLink{}, err
	}
	if _, err := s.Records.Update(ctx, a, tripID, tr.Revision, map[string]any{"calendar": map[string]any{"calendar": link.Calendar, "event": link.Event, "zone": link.Zone}}, "cal-"+link.Event); err != nil {
		_ = s.Events.Remove(ctx, a, link.Event)
		return CalendarLink{}, err
	}
	return link, nil
}

func (s *Service) makeEntry(ctx context.Context, a Actor, tr records.Record, calendarID, zone string) (CalendarLink, error) {
	aud := tr.Audience
	if aud.Kind == policy.AudienceSelected {
		aud = policy.Audience{Kind: policy.AudienceSelected, IDs: uniq(append([]string{tr.OwnerID}, aud.IDs...))}
	}
	id, err := s.Events.Make(ctx, a, calendarID, str(tr.Payload, "name"), str(tr.Payload, "start"), str(tr.Payload, "end"), zone, aud, fmt.Sprintf("trip-%s-%d", tr.ID, time.Now().UnixNano()))
	if err != nil {
		return CalendarLink{}, err
	}
	return CalendarLink{Calendar: calendarID, Event: id, Zone: zone}, nil
}

// RemoveFromCalendar takes the trip's entry off its calendar.
func (s *Service) RemoveFromCalendar(ctx context.Context, a Actor, tripID string) error {
	tr, err := s.trip(ctx, a, tripID)
	if err != nil {
		return err
	}
	if err := s.mayChange(ctx, a, tr); err != nil {
		return err
	}
	link, ok, _ := linkOf(tr)
	if !ok || s.Events == nil {
		return nil
	}
	if err := s.Events.Remove(ctx, a, link.Event); err != nil && !isGone(err) {
		return err
	}
	_, err = s.Records.Update(ctx, a, tripID, tr.Revision, map[string]any{"calendar": map[string]any{}}, "uncal-"+link.Event)
	return err
}

func isGone(err error) bool {
	return err != nil && (err == ErrNotFound || strings.Contains(err.Error(), "not found"))
}

// resync replaces the trip's calendar entry so it matches the trip's current name, dates and
// readers. A trip with no link, or no dates left, is left alone (the entry is dropped when the
// dates go). Best effort: the trip itself has already changed.
func (s *Service) resync(ctx context.Context, a Actor, tripID string) {
	if s.Events == nil {
		return
	}
	tr, err := s.trip(ctx, a, tripID)
	if err != nil {
		return
	}
	link, ok, _ := linkOf(tr)
	if !ok {
		return
	}
	_ = s.Events.Remove(ctx, a, link.Event)
	patch := map[string]any{"calendar": map[string]any{}}
	if str(tr.Payload, "start") != "" {
		if nl, err := s.makeEntry(ctx, a, tr, link.Calendar, link.Zone); err == nil {
			patch["calendar"] = map[string]any{"calendar": nl.Calendar, "event": nl.Event, "zone": nl.Zone}
		}
	}
	_, _ = s.Records.Update(ctx, a, tripID, tr.Revision, patch, fmt.Sprintf("resync-%s-%d", tripID, tr.Revision))
}

// mayChange reports whether the actor may change the trip itself (its maker, or someone who may edit
// shared trips); linking a list or a calendar entry writes to the trip.
func (s *Service) mayChange(ctx context.Context, a Actor, tr records.Record) error {
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return err
	}
	if tr.OwnerID != me && !s.may(ctx, a, "edit_shared") {
		return ErrNotAllowed
	}
	return nil
}
