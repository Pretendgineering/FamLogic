package calendar

import (
	"context"
	"errors"
	"fmt"
	"github.com/pretendgineering/famlogic/server/internal/ids"
	"sort"
	"time"
)

// This file is what the CalDAV door (spec 06P: "Two-way CalDAV per person")
// needs from calendars. Every call is made as the person, so what they may
// see and change is decided exactly as in the app.

// DavCalendar is a calendar one person can reach, with who they are in its group.
type DavCalendar struct {
	Actor     Actor
	GroupName string
	Calendar
}

// DavEvent is one event as a calendar app sees it: a file named by its UID,
// with an entity tag that changes whenever the event does.
type DavEvent struct {
	ID         string
	UID        string
	CalendarID string
	Revision   int
	ModifiedAt time.Time
	ICS        string
}

// ETag is the event's entity tag. It changes with every revision.
func (e DavEvent) ETag() string { return fmt.Sprintf(`"%s-%d"`, e.ID, e.Revision) }

// DavCalendars lists the calendars a person can read in every group they are
// an active member of.
func (s *Service) DavCalendars(ctx context.Context, accountID string) ([]DavCalendar, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.group_id, g.name FROM memberships m JOIN groups g ON g.id = m.group_id
		WHERE m.account_id = ? AND m.removed_at IS NULL
		  AND NOT (m.suspended_at IS NOT NULL AND (m.suspended_until IS NULL OR m.suspended_until > ?))
		ORDER BY g.name, g.id`, accountID, s.now().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	type grp struct{ id, name string }
	var groups []grp
	for rows.Next() {
		var g grp
		if err := rows.Scan(&g.id, &g.name); err != nil {
			rows.Close()
			return nil, err
		}
		groups = append(groups, g)
	}
	rows.Close()
	var out []DavCalendar
	for _, g := range groups {
		a := Actor{AccountID: accountID, GroupID: g.id}
		cals, err := s.ListCalendars(ctx, a)
		if err != nil {
			continue
		}
		for _, c := range cals {
			out = append(out, DavCalendar{Actor: a, GroupName: g.name, Calendar: c})
		}
	}
	return out, nil
}

// DavCalendar finds one calendar among those the person can reach.
func (s *Service) DavCalendar(ctx context.Context, accountID, calendarID string) (DavCalendar, error) {
	all, err := s.DavCalendars(ctx, accountID)
	if err != nil {
		return DavCalendar{}, err
	}
	for _, c := range all {
		if c.ID == calendarID {
			return c, nil
		}
	}
	return DavCalendar{}, ErrNotFound
}

// DavEvents lists the events of a calendar the actor can read.
func (s *Service) DavEvents(ctx context.Context, a Actor, calendarID string) ([]DavEvent, error) {
	if _, err := s.GetCalendar(ctx, a, calendarID); err != nil {
		return nil, err
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	var out []DavEvent
	for _, r := range recs {
		if r.Deleted || str(r.Payload, "kind") != kindEvent || str(r.Payload, "calendar") != calendarID {
			continue
		}
		e := eventOf(r)
		out = append(out, DavEvent{ID: e.ID, UID: e.UID, CalendarID: calendarID, Revision: e.Revision, ModifiedAt: r.UpdatedAt, ICS: ICS("", []Event{e}, r.UpdatedAt)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UID < out[j].UID })
	return out, nil
}

// DavEvent finds one event of a calendar by its UID.
func (s *Service) DavEvent(ctx context.Context, a Actor, calendarID, uid string) (DavEvent, error) {
	all, err := s.DavEvents(ctx, a, calendarID)
	if err != nil {
		return DavEvent{}, err
	}
	for _, e := range all {
		if e.UID == uid {
			return e, nil
		}
	}
	return DavEvent{}, ErrNotFound
}

// ErrPrecondition is returned when a calendar app's If-Match or If-None-Match
// does not hold: the event changed, or already exists.
var ErrPrecondition = errors.New("the event has changed since you last saw it")

// DavPut stores an event a calendar app sent, creating it or replacing it. The
// app's copy wins for the fields it knows: that is what two-way means. ifMatch
// is the entity tag the app last saw ("" for none); ifNoneMatch asks that it
// not exist yet.
func (s *Service) DavPut(ctx context.Context, a Actor, calendarID, resourceUID, body, ifMatch string, ifNoneMatch bool) (DavEvent, bool, error) {
	cal, err := s.GetCalendar(ctx, a, calendarID)
	if err != nil {
		return DavEvent{}, false, err
	}
	if cal.ReadOnly {
		return DavEvent{}, false, ErrNotAllowed
	}
	res, err := ParseICS([]byte(body), "UTC")
	if err != nil {
		return DavEvent{}, false, err
	}
	if len(res.Events) != 1 {
		return DavEvent{}, false, fmt.Errorf("%w: send one event (with its changed dates) at a time", ErrBad)
	}
	im := res.Events[0]
	if im.UID != resourceUID {
		return DavEvent{}, false, fmt.Errorf("%w: the event's UID must match its file name", ErrBad)
	}
	in := EventInput{CalendarID: calendarID, Title: im.Title, Notes: im.Notes, Location: im.Location, Start: im.Start, End: im.End, Zone: im.Zone,
		Rule: im.Rule, ExDates: im.ExDates, RDates: im.RDates, Reminders: im.Reminders, UID: im.UID, Overrides: im.Overrides, Extra: im.Extra}
	allDay, err := in.check()
	if err != nil {
		return DavEvent{}, false, err
	}
	cur, err := s.DavEvent(ctx, a, calendarID, resourceUID)
	switch {
	case errors.Is(err, ErrNotFound):
		if ifMatch != "" {
			return DavEvent{}, false, ErrPrecondition
		}
		in.ChangeID = "dav:" + ids.New("chg", s.now())
		ev, err := s.CreateEvent(ctx, a, in)
		if err != nil {
			return DavEvent{}, false, err
		}
		out, err := s.DavEvent(ctx, a, calendarID, ev.UID)
		return out, true, err
	case err != nil:
		return DavEvent{}, false, err
	}
	if ifNoneMatch || (ifMatch != "" && ifMatch != cur.ETag()) {
		return DavEvent{}, false, ErrPrecondition
	}
	old, err := s.GetEvent(ctx, a, cur.ID)
	if err != nil {
		return DavEvent{}, false, err
	}
	if err := s.eventCan(ctx, a, old, "edit_items"); err != nil {
		return DavEvent{}, false, err
	}
	p := eventPayload(in, allDay, old.UID)
	p["follows"] = old.Follows
	delete(p, "uid")
	delete(p, "calendar")
	delete(p, "category") // a calendar app does not know it; keep what FamLogic set
	if _, err := s.Records.Update(ctx, a, old.ID, old.Revision, p, "dav:"+ids.New("chg", s.now())); err != nil {
		return DavEvent{}, false, err
	}
	out, err := s.DavEvent(ctx, a, calendarID, resourceUID)
	return out, false, err
}

// DavDelete removes an event a calendar app deleted.
func (s *Service) DavDelete(ctx context.Context, a Actor, calendarID, uid, ifMatch string) error {
	cur, err := s.DavEvent(ctx, a, calendarID, uid)
	if err != nil {
		return err
	}
	if ifMatch != "" && ifMatch != cur.ETag() {
		return ErrPrecondition
	}
	return s.DeleteEvent(ctx, a, cur.ID)
}

// DavTag is a calendar's change tag: it changes when any event in it is added,
// changed or removed, so an app can skip a calendar that has not changed.
func (s *Service) DavTag(ctx context.Context, a Actor, calendarID string) (string, error) {
	evs, err := s.DavEvents(ctx, a, calendarID)
	if err != nil {
		return "", err
	}
	h := uint64(1469598103934665603)
	for _, e := range evs {
		for _, c := range []byte(e.ETag()) {
			h ^= uint64(c)
			h *= 1099511628211
		}
	}
	return fmt.Sprintf("%x-%d", h, len(evs)), nil
}
