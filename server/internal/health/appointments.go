package health

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

const typeAppointment = "appointment"

const (
	maxAppointments = 200
	maxQuestions    = 30
)

// Appointment is a note the person keeps to get ready for a visit: what it is, the day if they
// know it, the questions to ask and anything to bring. Every word is theirs. It stays private to
// them, is never put on the calendar and is not shared with a carer: the calendar entry, if they
// want one, is made by hand elsewhere with only a name and a day.
type Appointment struct {
	ID        string
	Revision  int
	Title     string
	On        string // the day of the visit, or empty
	Questions []string
	Notes     string
	Done      bool
	// By is the carer who added it. Empty when the person made it.
	By string
}

// AppointmentInput creates one.
type AppointmentInput struct {
	Title, On, Notes, ChangeID string
	Questions                  []string
}

// AppointmentEdit changes one; nil leaves a field and an empty day clears it.
type AppointmentEdit struct {
	Title, On, Notes *string
	Questions        *[]string
	Done             *bool
}

func (a *Appointment) check() error {
	a.Title = strings.TrimSpace(a.Title)
	if a.Title == "" || !text(a.Title, 100) {
		return fmt.Errorf("%w: name the visit, in up to 100 characters", ErrBad)
	}
	if !day(a.On) {
		return fmt.Errorf("%w: a day looks like 2026-12-31", ErrBad)
	}
	if !text(a.Notes, 2000) {
		return fmt.Errorf("%w: notes are up to 2000 characters", ErrBad)
	}
	clean := make([]string, 0, len(a.Questions))
	for _, q := range a.Questions {
		q = strings.TrimSpace(q)
		if q == "" {
			continue
		}
		if !text(q, 300) {
			return fmt.Errorf("%w: a question is up to 300 characters", ErrBad)
		}
		clean = append(clean, q)
	}
	if len(clean) > maxQuestions {
		return fmt.Errorf("%w: up to %d questions", ErrBad, maxQuestions)
	}
	a.Questions = clean
	return nil
}

func (a Appointment) payload() map[string]any {
	qs := make([]any, 0, len(a.Questions))
	for _, q := range a.Questions {
		qs = append(qs, q)
	}
	return map[string]any{"type": typeAppointment, "title": a.Title, "on": a.On, "questions": qs, "notes": a.Notes, "done": a.Done}
}

func strList(p map[string]any, k string) []string {
	out := []string{}
	if l, ok := p[k].([]any); ok {
		for _, v := range l {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func appointmentOf(r records.Record) Appointment {
	done, _ := r.Payload["done"].(bool)
	return Appointment{ID: r.ID, Revision: r.Revision, Title: str(r.Payload, "title"), On: str(r.Payload, "on"), Questions: strList(r.Payload, "questions"),
		Notes: str(r.Payload, "notes"), Done: done}
}

// AddAppointment keeps a visit note for the actor.
func (s *Service) AddAppointment(ctx context.Context, a Actor, in AppointmentInput) (Appointment, error) {
	if err := s.may(ctx, a, "create_personal"); err != nil {
		return Appointment{}, err
	}
	if in.ChangeID == "" {
		return Appointment{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	ap := Appointment{Title: in.Title, On: in.On, Notes: in.Notes, Questions: in.Questions}
	if err := ap.check(); err != nil {
		return Appointment{}, err
	}
	have, err := s.ListAppointments(ctx, a)
	if err != nil {
		return Appointment{}, err
	}
	if len(have) >= maxAppointments {
		return Appointment{}, fmt.Errorf("%w: up to %d", ErrBad, maxAppointments)
	}
	res, err := s.Records.Create(ctx, a, s.privately(records.CreateInput{Payload: ap.payload(), ChangeID: in.ChangeID}))
	if err != nil {
		return Appointment{}, err
	}
	return appointmentOf(res.Record), nil
}

// ListAppointments returns the actor's own: the ones to come first by day, then the done ones.
func (s *Service) ListAppointments(ctx context.Context, a Actor) ([]Appointment, error) {
	if err := s.may(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return nil, ErrNotFound
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	out := []Appointment{}
	for _, r := range recs {
		if r.OwnerID == me && str(r.Payload, "type") == typeAppointment {
			out = append(out, appointmentOf(r))
		}
	}
	// What a carer added for the person is part of their list, marked with who added it.
	aps, _, err := s.careNotes(ctx, a.GroupID, me)
	if err != nil {
		return nil, err
	}
	out = append(out, aps...)
	sortAppointments(out)
	return out, nil
}

// EditAppointment changes one of the actor's own at a revision they have seen.
func (s *Service) EditAppointment(ctx context.Context, a Actor, id string, base int, in AppointmentEdit, changeID string) (Appointment, error) {
	if err := s.may(ctx, a, "edit_own"); err != nil {
		return Appointment{}, err
	}
	r, _, err := s.mineOf(ctx, a, id, typeAppointment)
	if err != nil {
		return Appointment{}, err
	}
	ap := appointmentOf(r)
	if in.Title != nil {
		ap.Title = *in.Title
	}
	if in.On != nil {
		ap.On = *in.On
	}
	if in.Notes != nil {
		ap.Notes = *in.Notes
	}
	if in.Questions != nil {
		ap.Questions = *in.Questions
	}
	if in.Done != nil {
		ap.Done = *in.Done
	}
	if err := ap.check(); err != nil {
		return Appointment{}, err
	}
	res, err := s.Records.Update(ctx, a, id, base, ap.payload(), changeID)
	if err != nil {
		return Appointment{}, err
	}
	return appointmentOf(res.Record), nil
}

// RemoveAppointment deletes one of the actor's own.
func (s *Service) RemoveAppointment(ctx context.Context, a Actor, id string) error {
	if err := s.may(ctx, a, "delete_own"); err != nil {
		return err
	}
	if strings.HasPrefix(id, noteIDPrefix) {
		return s.removeNoteOf(ctx, a, id, "appointment")
	}
	if _, _, err := s.mineOf(ctx, a, id, typeAppointment); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}

// sortAppointments puts the ones to come first by day, then the done ones.
func sortAppointments(out []Appointment) {
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Done != out[j].Done {
			return !out[i].Done
		}
		if out[i].On != out[j].On {
			if out[i].On == "" || out[j].On == "" {
				return out[i].On != ""
			}
			return out[i].On < out[j].On
		}
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
}
