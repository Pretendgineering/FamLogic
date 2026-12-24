package health

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// A grant can let a carer read a person's visit notes and illness episodes, and add them. Reading and adding are
// two switches on the grant, both off unless it says so, and neither depends on the sections. What a carer adds is
// kept apart from the person's own records, says who added it, and appears in the person's own lists too, so the
// person and every carer who may read these see one history. The carer cannot change what the person wrote, and
// the person can take back anything a carer added.

const noteIDPrefix = "hcn_"

// episodeGrant says whether the actor holds a live grant over the person that lets them read, and add, visit notes
// and illness episodes. A carer who no longer holds care_for gets nothing, whatever grants remain.
func (s *Service) episodeGrant(ctx context.Context, a Actor, subject string) (read, add bool, err error) {
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return false, false, ErrNotFound
	}
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, "care_for"); err != nil || !ok {
		return false, false, nil
	}
	gs, err := s.grants(ctx, a.GroupID, me, `AND subject_id = ? AND carer_id = ?`, subject, me)
	if err != nil {
		return false, false, err
	}
	for _, g := range gs {
		read = read || g.ReadEpisodes
		add = add || (g.ReadEpisodes && g.AddEpisodes)
	}
	return read, add, nil
}

// careNotes reads what carers added for one person, as visit notes and episodes marked with who added them.
func (s *Service) careNotes(ctx context.Context, group, subject string) ([]Appointment, []Illness, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, carer_id, kind, body FROM health_care_notes WHERE group_id = ? AND subject_id = ? ORDER BY created_at, id`, group, subject)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	aps, ills := []Appointment{}, []Illness{}
	for rows.Next() {
		var id, carer, kind, body string
		if err := rows.Scan(&id, &carer, &kind, &body); err != nil {
			return nil, nil, err
		}
		var p map[string]any
		if json.Unmarshal([]byte(body), &p) != nil {
			continue
		}
		r := records.Record{ID: id, Revision: 1, Payload: p}
		switch kind {
		case "appointment":
			ap := appointmentOf(r)
			ap.By = carer
			aps = append(aps, ap)
		case "illness":
			il := illnessOf(r)
			il.By = carer
			ills = append(ills, il)
		}
	}
	return aps, ills, rows.Err()
}

// addNote keeps one note a carer added. A replay of the same request returns what it made.
func (s *Service) addNote(ctx context.Context, a Actor, subject, kind, changeID string, payload map[string]any, limit int) (string, string, error) {
	_, add, err := s.episodeGrant(ctx, a, subject)
	if err != nil {
		return "", "", err
	}
	if !add {
		return "", "", ErrNotFound
	}
	if changeID == "" {
		return "", "", fmt.Errorf("%w: missing change id", ErrBad)
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return "", "", ErrNotFound
	}
	var prior string
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM health_care_notes WHERE carer_id = ? AND change_id = ?`, me, changeID).Scan(&prior)
	if err == nil {
		return prior, me, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM health_care_notes WHERE group_id = ? AND subject_id = ? AND kind = ?`, a.GroupID, subject, kind).Scan(&n); err != nil {
		return "", "", err
	}
	if n >= limit {
		return "", "", fmt.Errorf("%w: up to %d", ErrBad, limit)
	}
	body, _ := json.Marshal(payload)
	id := noteIDPrefix + strings.TrimPrefix(ids.New("hn", s.now()), "hn_")
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO health_care_notes (id, group_id, subject_id, carer_id, kind, body, change_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, subject, me, kind, string(body), changeID, s.now().UTC().Format("2006-01-02T15:04:05Z")); err != nil {
		return "", "", err
	}
	s.audit(ctx, a, "health.care.note", id, kind)
	return id, me, nil
}

// CareAddAppointment adds a visit note to a person's list. The carer must hold a grant that lets them add.
func (s *Service) CareAddAppointment(ctx context.Context, a Actor, subject string, in AppointmentInput) (Appointment, error) {
	ap := Appointment{Title: in.Title, On: in.On, Notes: in.Notes, Questions: in.Questions}
	if err := ap.check(); err != nil {
		return Appointment{}, err
	}
	id, me, err := s.addNote(ctx, a, subject, "appointment", in.ChangeID, ap.payload(), maxAppointments)
	if err != nil {
		return Appointment{}, err
	}
	aps, _, err := s.careNotes(ctx, a.GroupID, subject)
	if err != nil {
		return Appointment{}, err
	}
	for _, x := range aps {
		if x.ID == id {
			x.By = me
			return x, nil
		}
	}
	return Appointment{}, ErrNotFound
}

// CareAddIllness adds an episode to a person's list. The carer must hold a grant that lets them add.
func (s *Service) CareAddIllness(ctx context.Context, a Actor, subject string, in IllnessInput) (Illness, error) {
	il := Illness{Title: in.Title, Started: in.Started, Ended: in.Ended, Log: in.Log}
	if err := il.check(); err != nil {
		return Illness{}, err
	}
	id, me, err := s.addNote(ctx, a, subject, "illness", in.ChangeID, il.payload(), maxIllnesses)
	if err != nil {
		return Illness{}, err
	}
	_, ills, err := s.careNotes(ctx, a.GroupID, subject)
	if err != nil {
		return Illness{}, err
	}
	for _, x := range ills {
		if x.ID == id {
			x.By = me
			return x, nil
		}
	}
	return Illness{}, ErrNotFound
}

// removeNoteOf takes back a note a carer added: the person it is about may, and the carer who added it may while
// their grant still lets them add.
func (s *Service) removeNoteOf(ctx context.Context, a Actor, id, kind string) error {
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return ErrNotFound
	}
	var subject, carer string
	err = s.DB.QueryRowContext(ctx, `SELECT subject_id, carer_id FROM health_care_notes WHERE id = ? AND group_id = ? AND kind = ?`, id, a.GroupID, kind).Scan(&subject, &carer)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	switch {
	case subject == me:
	case carer == me:
		if _, add, err := s.episodeGrant(ctx, a, subject); err != nil {
			return err
		} else if !add {
			return ErrNotFound
		}
	default:
		return ErrNotFound
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM health_care_notes WHERE id = ?`, id)
	return err
}

// CareRemoveAppointment and CareRemoveIllness let the carer who added a note take it back.
func (s *Service) CareRemoveAppointment(ctx context.Context, a Actor, id string) error {
	return s.removeNoteOf(ctx, a, id, "appointment")
}
func (s *Service) CareRemoveIllness(ctx context.Context, a Actor, id string) error {
	return s.removeNoteOf(ctx, a, id, "illness")
}
