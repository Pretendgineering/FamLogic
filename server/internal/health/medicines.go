package health

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

const (
	typeMedicine = "medicine"
	typeDose     = "dose"
)

// Dose outcomes. A person says what happened; nothing is worked out for them.
const (
	DoseTaken   = "taken"
	DoseSkipped = "skipped"
)

const (
	maxMedicines   = 200
	maxGapMinutes  = 7 * 24 * 60
	maxDosesPerMed = 20000
)

// Medicine is something a person takes. Every figure is what they typed: the dose text, and the
// minimum time between doses, which the app never suggests and never fills in.
type Medicine struct {
	ID            string
	Revision      int
	Name          string
	Dose          string // exactly as typed, such as "5 ml" or "1 tablet"
	Note          string
	MinGapMinutes int    // 0 means the person set none
	RefillOn      string // a day, when the supply runs out or is due for a refill
	StoppedOn     string // a day; from then on the medicine is shown as stopped
}

// MedicineInput creates a medicine.
type MedicineInput struct {
	Name, Dose, Note, RefillOn, StoppedOn string
	MinGapMinutes                         int
	ChangeID                              string
}

// MedicineEdit changes a medicine; nil leaves a field as it is and an empty day clears it.
type MedicineEdit struct {
	Name, Dose, Note, RefillOn, StoppedOn *string
	MinGapMinutes                         *int
}

// Dose is one entry in a medicine's history.
type Dose struct {
	ID         string
	Revision   int
	MedicineID string
	At         string
	Outcome    string
	Note       string
	// By is the carer who gave it and recorded it. Empty when the person recorded it themselves.
	By string
}

// DoseInput records a dose. An empty At means now.
type DoseInput struct {
	At, Outcome, Note, ChangeID string
}

func day(s string) bool {
	if s == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func (m *Medicine) check() error {
	m.Name = strings.TrimSpace(m.Name)
	if m.Name == "" || !text(m.Name, 80) {
		return fmt.Errorf("%w: name the medicine, in up to 80 characters", ErrBad)
	}
	if !text(m.Dose, 80) || !text(m.Note, 500) {
		return fmt.Errorf("%w: a dose is up to 80 characters and a note up to 500", ErrBad)
	}
	if m.MinGapMinutes < 0 || m.MinGapMinutes > maxGapMinutes {
		return fmt.Errorf("%w: the time between doses is up to a week", ErrBad)
	}
	if !day(m.RefillOn) || !day(m.StoppedOn) {
		return fmt.Errorf("%w: a day looks like 2026-12-31", ErrBad)
	}
	return nil
}

func (m Medicine) payload() map[string]any {
	return map[string]any{"type": typeMedicine, "name": m.Name, "dose": m.Dose, "note": m.Note, "min_gap": m.MinGapMinutes, "refill_on": m.RefillOn, "stopped_on": m.StoppedOn}
}

func medicineOf(r records.Record) Medicine {
	return Medicine{ID: r.ID, Revision: r.Revision, Name: str(r.Payload, "name"), Dose: str(r.Payload, "dose"), Note: str(r.Payload, "note"),
		MinGapMinutes: int(num(r.Payload, "min_gap")), RefillOn: str(r.Payload, "refill_on"), StoppedOn: str(r.Payload, "stopped_on")}
}

func doseOf(r records.Record) Dose {
	return Dose{ID: r.ID, Revision: r.Revision, MedicineID: str(r.Payload, "medicine"), At: str(r.Payload, "at"), Outcome: str(r.Payload, "outcome"), Note: str(r.Payload, "note")}
}

func (s *Service) privately(r records.CreateInput) records.CreateInput {
	r.Family, r.Schema, r.Class = Family, 1, records.ClassSensitive
	r.Audience = policy.Audience{Kind: policy.AudiencePrivate}
	return r
}

// AddMedicine keeps a new medicine for the actor.
func (s *Service) AddMedicine(ctx context.Context, a Actor, in MedicineInput) (Medicine, error) {
	if err := s.may(ctx, a, "create_personal"); err != nil {
		return Medicine{}, err
	}
	if in.ChangeID == "" {
		return Medicine{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	m := Medicine{Name: in.Name, Dose: in.Dose, Note: in.Note, MinGapMinutes: in.MinGapMinutes, RefillOn: in.RefillOn, StoppedOn: in.StoppedOn}
	if err := m.check(); err != nil {
		return Medicine{}, err
	}
	have, err := s.ListMedicines(ctx, a)
	if err != nil {
		return Medicine{}, err
	}
	if len(have) >= maxMedicines {
		return Medicine{}, fmt.Errorf("%w: up to %d medicines", ErrBad, maxMedicines)
	}
	res, err := s.Records.Create(ctx, a, s.privately(records.CreateInput{Payload: m.payload(), ChangeID: in.ChangeID}))
	if err != nil {
		return Medicine{}, err
	}
	return medicineOf(res.Record), nil
}

// ListMedicines returns the actor's own medicines, by name.
func (s *Service) ListMedicines(ctx context.Context, a Actor) ([]Medicine, error) {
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
	out := []Medicine{}
	for _, r := range recs {
		if r.OwnerID == me && str(r.Payload, "type") == typeMedicine {
			out = append(out, medicineOf(r))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// EditMedicine changes one of the actor's medicines at a revision they have seen.
func (s *Service) EditMedicine(ctx context.Context, a Actor, id string, base int, in MedicineEdit, changeID string) (Medicine, error) {
	if err := s.may(ctx, a, "edit_own"); err != nil {
		return Medicine{}, err
	}
	r, _, err := s.mineOf(ctx, a, id, typeMedicine)
	if err != nil {
		return Medicine{}, err
	}
	m := medicineOf(r)
	set := func(dst, src *string) {
		if src != nil {
			*dst = *src
		}
	}
	set(&m.Name, in.Name)
	set(&m.Dose, in.Dose)
	set(&m.Note, in.Note)
	set(&m.RefillOn, in.RefillOn)
	set(&m.StoppedOn, in.StoppedOn)
	if in.MinGapMinutes != nil {
		m.MinGapMinutes = *in.MinGapMinutes
	}
	if err := m.check(); err != nil {
		return Medicine{}, err
	}
	res, err := s.Records.Update(ctx, a, id, base, m.payload(), changeID)
	if err != nil {
		return Medicine{}, err
	}
	return medicineOf(res.Record), nil
}

// RemoveMedicine deletes one of the actor's medicines and its history.
func (s *Service) RemoveMedicine(ctx context.Context, a Actor, id string) error {
	if err := s.may(ctx, a, "delete_own"); err != nil {
		return err
	}
	if _, _, err := s.mineOf(ctx, a, id, typeMedicine); err != nil {
		return err
	}
	doses, err := s.dosesOf(ctx, a, id)
	if err != nil {
		return err
	}
	for _, d := range doses {
		if err := s.Records.Delete(ctx, a, d.ID); err != nil {
			return err
		}
	}
	return s.Records.Delete(ctx, a, id)
}

// dosesOf is every dose of one medicine the actor kept, newest first.
func (s *Service) dosesOf(ctx context.Context, a Actor, medicine string) ([]Dose, error) {
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return nil, ErrNotFound
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	out := []Dose{}
	for _, r := range recs {
		if r.OwnerID == me && str(r.Payload, "type") == typeDose && str(r.Payload, "medicine") == medicine {
			out = append(out, doseOf(r))
		}
	}
	given, err := s.carerDosesOf(ctx, a.GroupID, me, medicine)
	if err != nil {
		return nil, err
	}
	out = append(out, given...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out, nil
}

// ListDoses is the history of one of the actor's medicines, newest first.
func (s *Service) ListDoses(ctx context.Context, a Actor, medicine string) ([]Dose, error) {
	if err := s.may(ctx, a, "view"); err != nil {
		return nil, err
	}
	if _, _, err := s.mineOf(ctx, a, medicine, typeMedicine); err != nil {
		return nil, err
	}
	return s.dosesOf(ctx, a, medicine)
}

// AddDose records a dose or a skipped dose. It is always kept: a closer-than-set repeat only
// brings a warning back, never a refusal, because a dose that was really taken must be on record
// (and an offline entry may arrive after the next one).
func (s *Service) AddDose(ctx context.Context, a Actor, medicine string, in DoseInput) (Dose, string, error) {
	if err := s.may(ctx, a, "create_personal"); err != nil {
		return Dose{}, "", err
	}
	if in.ChangeID == "" {
		return Dose{}, "", fmt.Errorf("%w: missing change id", ErrBad)
	}
	mr, _, err := s.mineOf(ctx, a, medicine, typeMedicine)
	if err != nil {
		return Dose{}, "", err
	}
	if in.Outcome == "" {
		in.Outcome = DoseTaken
	}
	if in.Outcome != DoseTaken && in.Outcome != DoseSkipped {
		return Dose{}, "", fmt.Errorf("%w: a dose was taken or skipped", ErrBad)
	}
	if !text(in.Note, 500) {
		return Dose{}, "", fmt.Errorf("%w: a note is up to 500 characters", ErrBad)
	}
	if in.At == "" {
		in.At = s.now().UTC().Format(time.RFC3339)
	}
	at, err := time.Parse(time.RFC3339, in.At)
	if err != nil || at.After(s.now().Add(5*time.Minute)) {
		return Dose{}, "", fmt.Errorf("%w: a time that is not in the future", ErrBad)
	}
	in.At = at.UTC().Format(time.RFC3339)
	have, err := s.dosesOf(ctx, a, medicine)
	if err != nil {
		return Dose{}, "", err
	}
	if len(have) >= maxDosesPerMed {
		return Dose{}, "", fmt.Errorf("%w: this medicine's history is full", ErrBad)
	}
	res, err := s.Records.Create(ctx, a, s.privately(records.CreateInput{Payload: map[string]any{"type": typeDose, "medicine": medicine, "at": in.At, "outcome": in.Outcome, "note": in.Note}, ChangeID: in.ChangeID}))
	if err != nil {
		return Dose{}, "", err
	}
	d := doseOf(res.Record)
	return d, closeWarning(medicineOf(mr), d, have), nil
}

// closeWarning says so when a taken dose is nearer another taken dose than the gap the person set.
// It never suggests a dose or a gap; with no gap set there is nothing to compare with.
func closeWarning(m Medicine, d Dose, others []Dose) string {
	if m.MinGapMinutes <= 0 || d.Outcome != DoseTaken {
		return ""
	}
	at, err := time.Parse(time.RFC3339, d.At)
	if err != nil {
		return ""
	}
	gap := time.Duration(m.MinGapMinutes) * time.Minute
	var nearest time.Duration = -1
	for _, o := range others {
		if o.ID == d.ID || o.Outcome != DoseTaken {
			continue
		}
		ot, err := time.Parse(time.RFC3339, o.At)
		if err != nil {
			continue
		}
		diff := at.Sub(ot)
		if diff < 0 {
			diff = -diff
		}
		if diff < gap && (nearest < 0 || diff < nearest) {
			nearest = diff
		}
	}
	if nearest < 0 {
		return ""
	}
	return fmt.Sprintf("Another dose is on record %s away, closer than the %s you set between doses.", spanWords(int(nearest.Minutes())), spanWords(m.MinGapMinutes))
}

func spanWords(mins int) string {
	switch {
	case mins < 1:
		return "less than a minute"
	case mins < 60:
		return fmt.Sprintf("%d minutes", mins)
	case mins%60 == 0:
		if mins/60 == 1 {
			return "1 hour"
		}
		return fmt.Sprintf("%d hours", mins/60)
	}
	return fmt.Sprintf("%d h %d min", mins/60, mins%60)
}

// RemoveDose deletes one of the actor's own doses, to correct a mistake.
func (s *Service) RemoveDose(ctx context.Context, a Actor, id string) error {
	if err := s.may(ctx, a, "delete_own"); err != nil {
		return err
	}
	if strings.HasPrefix(id, "hcd_") {
		// A dose a carer gave is part of the person's history, so the person can take it back.
		me, err := s.Records.MembershipOf(ctx, a)
		if err != nil {
			return ErrNotFound
		}
		res, err := s.DB.ExecContext(ctx, `DELETE FROM health_care_doses WHERE id = ? AND group_id = ? AND subject_id = ?`, id, a.GroupID, me)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	}
	if _, _, err := s.mineOf(ctx, a, id, typeDose); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}
