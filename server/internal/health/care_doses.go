package health

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// A carer a person has allowed to log doses can record that a dose was given, so the person's history is whole and a
// second carer sees it before giving another. The dose is kept in the person's history and says who gave it. The
// carer changes nothing else, and the app never suggests a dose or a gap: the warning only compares with the gap the
// person typed.

// carerDosesOf is the doses carers gave for one of a person's medicines.
func (s *Service) carerDosesOf(ctx context.Context, group, subject, medicine string) ([]Dose, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, medicine_id, at, outcome, note, carer_id FROM health_care_doses WHERE group_id = ? AND subject_id = ? AND medicine_id = ?`, group, subject, medicine)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Dose
	for rows.Next() {
		var d Dose
		if err := rows.Scan(&d.ID, &d.MedicineID, &d.At, &d.Outcome, &d.Note, &d.By); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// canLog says whether the actor holds a live grant over the person that lets them read medicines and record doses.
func (s *Service) canLog(ctx context.Context, a Actor, subject string) (bool, error) {
	if err := s.carerOf(ctx, a, subject, SectionMedicines); err != nil {
		return false, nil
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return false, ErrNotFound
	}
	gs, err := s.grants(ctx, a.GroupID, me, `AND subject_id = ? AND carer_id = ?`, subject, me)
	if err != nil {
		return false, err
	}
	for _, g := range gs {
		if g.LogDoses {
			return true, nil
		}
	}
	return false, nil
}

// CareDose records that a dose of one of the person's medicines was given or skipped. It is always kept, like the
// person's own, and a closer-than-typed repeat only brings a warning back.
func (s *Service) CareDose(ctx context.Context, a Actor, subject, medicine string, in DoseInput) (Dose, string, error) {
	ok, err := s.canLog(ctx, a, subject)
	if err != nil {
		return Dose{}, "", err
	}
	if !ok {
		return Dose{}, "", ErrNotFound
	}
	if in.ChangeID == "" {
		return Dose{}, "", fmt.Errorf("%w: missing change id", ErrBad)
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Dose{}, "", ErrNotFound
	}
	// A replay of the same request returns the dose it made.
	var prior string
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM health_care_doses WHERE carer_id = ? AND change_id = ?`, me, in.ChangeID).Scan(&prior)
	if err == nil {
		doses, err := s.carerDosesOf(ctx, a.GroupID, subject, medicine)
		if err != nil {
			return Dose{}, "", err
		}
		for _, d := range doses {
			if d.ID == prior {
				return d, "", nil
			}
		}
		return Dose{}, "", ErrNotFound
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Dose{}, "", err
	}
	recs, err := s.Records.ListUnfiltered(ctx, a.GroupID, Family)
	if err != nil {
		return Dose{}, "", err
	}
	var med Medicine
	found := false
	var own []Dose
	for _, r := range recs {
		if r.OwnerID != subject {
			continue
		}
		switch str(r.Payload, "type") {
		case typeMedicine:
			if r.ID == medicine {
				med, found = medicineOf(r), true
			}
		case typeDose:
			if str(r.Payload, "medicine") == medicine {
				own = append(own, doseOf(r))
			}
		}
	}
	if !found {
		return Dose{}, "", ErrNotFound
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
	given, err := s.carerDosesOf(ctx, a.GroupID, subject, medicine)
	if err != nil {
		return Dose{}, "", err
	}
	have := append(own, given...)
	if len(have) >= maxDosesPerMed {
		return Dose{}, "", fmt.Errorf("%w: this medicine's history is full", ErrBad)
	}
	id := "hcd_" + strings.TrimPrefix(ids.New("hd", s.now()), "hd_")
	d := Dose{ID: id, MedicineID: medicine, At: at.UTC().Format(time.RFC3339), Outcome: in.Outcome, Note: in.Note, By: me}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO health_care_doses (id, group_id, subject_id, medicine_id, carer_id, at, outcome, note, change_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, subject, medicine, me, d.At, d.Outcome, d.Note, in.ChangeID, s.now().UTC().Format(time.RFC3339)); err != nil {
		return Dose{}, "", err
	}
	s.audit(ctx, a, "health.care.dose", id, "")
	return d, closeWarning(med, d, have), nil
}

// RemoveCareDose takes back a dose the carer gave. Only the carer who recorded it, and only while they may still log.
func (s *Service) RemoveCareDose(ctx context.Context, a Actor, id string) error {
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return ErrNotFound
	}
	var subject string
	err = s.DB.QueryRowContext(ctx, `SELECT subject_id FROM health_care_doses WHERE id = ? AND group_id = ? AND carer_id = ?`, id, a.GroupID, me).Scan(&subject)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if ok, err := s.canLog(ctx, a, subject); err != nil {
		return err
	} else if !ok {
		return ErrNotFound
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM health_care_doses WHERE id = ?`, id)
	return err
}
