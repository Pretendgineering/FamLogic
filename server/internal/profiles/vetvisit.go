package profiles

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// EventMaker puts one entry on a calendar as the person asking, so profiles never
// imports the calendar. The calendar's own permission check applies: someone who may
// not add to that calendar gets no entry.
type EventMaker interface {
	MakeEvent(ctx context.Context, a Actor, calendarID, title, notes, start, zone, rule string, reminders []int, changeID string) (eventID string, err error)
}

// Visit is one vet visit to record for a pet.
type Visit struct {
	Note    string // what the vet said or did, up to 400 characters
	Contact string // a contact the actor can read, such as the vet; optional
	// Next is a proposed next appointment. Nothing is put on a calendar unless it is given.
	Next *NextVisit
}

// NextVisit is the follow-up appointment the person approved when they recorded the visit.
type NextVisit struct {
	Date     string // 2027-01-12
	Time     string // 09:30, or empty for an all-day entry
	Zone     string // a time zone name such as Europe/London
	Calendar string
	// RemindMinutes is how long before it starts to remind, or 0 for none.
	RemindMinutes int
}

// VisitResult is what recording a visit did.
type VisitResult struct {
	Entry CareEntry
	Event string // the calendar entry made, or empty
}

// RecordVisit logs a vet visit once and, only when a next appointment is given and
// the actor may add to that calendar, puts it on the calendar once. A cost is not
// recorded here: a visit never needs the budget to be on, and no financial record
// is made from it. The same change id sent again changes nothing.
func (s *Service) RecordVisit(ctx context.Context, a Actor, profileID string, in Visit, changeID string) (VisitResult, error) {
	note := strings.TrimSpace(in.Note)
	if !validText(note, 400) || changeID == "" {
		return VisitResult{}, fmt.Errorf("%w: say what happened in up to 400 characters", ErrBad)
	}
	p, _, err := s.card(ctx, a, profileID)
	if err != nil {
		return VisitResult{}, err
	}
	if p.Species == "" {
		return VisitResult{}, fmt.Errorf("%w: a vet visit is recorded for a pet", ErrBad)
	}
	parts := []string{"Vet visit"} // the log has no vet kind (its table is fixed), so a visit is an "other" entry that says so
	if note != "" {
		parts = append(parts, note)
	}
	if in.Contact != "" {
		c, err := s.GetContact(ctx, a, in.Contact)
		if err != nil {
			return VisitResult{}, fmt.Errorf("%w: that contact was not found", ErrBad)
		}
		parts = append(parts, "Vet: "+c.Name)
	}
	var start, zone string
	if n := in.Next; n != nil {
		if _, err := time.Parse("2006-01-02", n.Date); err != nil {
			return VisitResult{}, fmt.Errorf("%w: give the next appointment as a date", ErrBad)
		}
		start = n.Date
		if n.Time != "" {
			if _, err := time.Parse("15:04", n.Time); err != nil {
				return VisitResult{}, fmt.Errorf("%w: give the time as hours and minutes", ErrBad)
			}
			start = n.Date + "T" + n.Time + ":00"
		}
		zone = n.Zone
		if n.Calendar == "" || zone == "" || n.RemindMinutes < 0 || n.RemindMinutes > 10080 {
			return VisitResult{}, fmt.Errorf("%w: choose a calendar and a time zone for the next appointment", ErrBad)
		}
		if s.Events == nil {
			return VisitResult{}, fmt.Errorf("%w: calendar entries are not available here", ErrBad)
		}
		parts = append(parts, "Next visit "+n.Date)
	}
	text := strings.Join(parts, " · ")
	if len([]rune(text)) > 500 {
		text = string([]rune(text)[:500])
	}
	e, _, err := s.LogCare(ctx, a, profileID, "other", text, true, changeID)
	if err != nil && !errors.Is(err, ErrRecent) {
		return VisitResult{}, err
	}
	res := VisitResult{Entry: e}
	if in.Next != nil {
		var rem []int
		if in.Next.RemindMinutes > 0 {
			rem = []int{in.Next.RemindMinutes}
		}
		title := "Vet: " + shownName(p)
		id, err := s.Events.MakeEvent(ctx, a, in.Next.Calendar, title, note, start, zone, "", rem, "vet:"+changeID)
		if err != nil {
			return res, err // the visit is kept; the same request again makes the entry once
		}
		res.Event = id
	}
	return res, nil
}

func shownName(p Person) string {
	if p.PreferredName != "" {
		return p.PreferredName
	}
	return p.Name
}
