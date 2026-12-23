package profiles

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Vaccinations (S23, spec 06AQ). A vaccine is its own sealed record that belongs
// to a card, not a section, so a client that has never heard of vaccines
// neither shows nor changes them, and saving a card or a section never drops one.
// It is read by the same people as a vet or health section: the person, those
// who may change anyone's card, and whoever wrote it.
const typeVaccine = "vaccine"

// Vaccine reminders (Proposed): one reminder two weeks before a booster is due,
// and one when it is overdue. A notice never names the vaccine.
const (
	VaccineJobKind   = "profiles.vaccine_reminders"
	VaccineSourceKey = "profiles.vaccine_reminders"
	VaccineSetting   = "profiles.vaccine_reminders"
	VaccineLead      = 14 // days before the due date
)

// Vaccine is one vaccination: what, when it was given and when the next is due.
type Vaccine struct {
	ID       string
	Person   string
	Revision int
	Name     string
	GivenOn  string // YYYY-MM-DD, may be empty
	DueOn    string // YYYY-MM-DD, may be empty
	Notes    string
	Audience policy.Audience
	Owner    string
}

// VaccineInput is a new vaccine.
type VaccineInput struct {
	Name, GivenOn, DueOn, Notes string
	Audience                    *policy.Audience
	ChangeID                    string
}

// VaccineEdit names what changes; nil leaves a value as it is, and an empty
// date clears it.
type VaccineEdit struct {
	Name, GivenOn, DueOn, Notes *string
}

func vaccineOf(r records.Record) Vaccine {
	return Vaccine{ID: r.ID, Person: str(r.Payload, "person"), Revision: r.Revision, Name: str(r.Payload, "name"), GivenOn: str(r.Payload, "given_on"),
		DueOn: str(r.Payload, "due_on"), Notes: str(r.Payload, "notes"), Audience: r.Audience, Owner: r.OwnerID}
}

func validDay(d string) bool {
	if d == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}

func (in VaccineInput) check() error {
	n := strings.TrimSpace(in.Name)
	if n == "" || !validText(n, 120) || !validText(in.Notes, 1000) || !validDay(in.GivenOn) || !validDay(in.DueOn) {
		return fmt.Errorf("%w: a vaccine needs a name of up to 120 characters and dates written 2026-04-09", ErrBad)
	}
	if in.GivenOn != "" && in.DueOn != "" && in.DueOn < in.GivenOn {
		return fmt.Errorf("%w: the next dose cannot be due before this one was given", ErrBad)
	}
	return nil
}

// AddVaccine records a vaccination on a card.
func (s *Service) AddVaccine(ctx context.Context, a Actor, personID string, in VaccineInput) (Vaccine, error) {
	if in.ChangeID == "" {
		return Vaccine{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	if err := in.check(); err != nil {
		return Vaccine{}, err
	}
	p, me, err := s.card(ctx, a, personID)
	if err != nil {
		return Vaccine{}, err
	}
	if err := s.canEdit(ctx, a, me, p); err != nil {
		return Vaccine{}, err
	}
	var aud policy.Audience
	if in.Audience != nil {
		aud = *in.Audience
	} else if aud, err = s.defaultAudience(ctx, a, KindVet, p, me); err != nil {
		return Vaccine{}, err
	}
	if err := checkAudience(KindVet, p, aud); err != nil {
		return Vaccine{}, err
	}
	res, err := s.Records.CreateGranted(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassSensitive, Audience: aud,
		Payload:  map[string]any{"type": typeVaccine, "person": personID, "name": strings.TrimSpace(in.Name), "given_on": in.GivenOn, "due_on": in.DueOn, "notes": in.Notes},
		ChangeID: in.ChangeID}, "-")
	if err != nil {
		return Vaccine{}, err
	}
	return vaccineOf(res.Record), nil
}

// Vaccines lists a card's vaccinations that the actor may read, soonest due first.
func (s *Service) Vaccines(ctx context.Context, a Actor, personID string) ([]Vaccine, error) {
	if _, _, err := s.card(ctx, a, personID); err != nil {
		return nil, err
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	out := []Vaccine{}
	for _, r := range recs {
		if str(r.Payload, "type") == typeVaccine && str(r.Payload, "person") == personID {
			out = append(out, vaccineOf(r))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		x, y := out[i].DueOn, out[j].DueOn
		if (x == "") != (y == "") {
			return y == ""
		}
		if x != y {
			return x < y
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (s *Service) vaccine(ctx context.Context, a Actor, id string) (Vaccine, Person, string, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return Vaccine{}, Person{}, "", err
	}
	if r.Family != Family || str(r.Payload, "type") != typeVaccine {
		return Vaccine{}, Person{}, "", ErrNotFound
	}
	v := vaccineOf(r)
	p, me, err := s.card(ctx, a, v.Person)
	if err != nil {
		return Vaccine{}, Person{}, "", err
	}
	return v, p, me, nil
}

// EditVaccine changes a vaccination at a revision the caller has seen.
func (s *Service) EditVaccine(ctx context.Context, a Actor, id string, base int, in VaccineEdit, changeID string) (Vaccine, error) {
	cur, p, me, err := s.vaccine(ctx, a, id)
	if err != nil {
		return Vaccine{}, err
	}
	if err := s.canEdit(ctx, a, me, p); err != nil {
		return Vaccine{}, err
	}
	next := VaccineInput{Name: cur.Name, GivenOn: cur.GivenOn, DueOn: cur.DueOn, Notes: cur.Notes}
	patch := map[string]any{}
	if in.Name != nil {
		next.Name = *in.Name
		patch["name"] = strings.TrimSpace(*in.Name)
	}
	if in.GivenOn != nil {
		next.GivenOn = *in.GivenOn
		patch["given_on"] = *in.GivenOn
	}
	if in.DueOn != nil {
		next.DueOn = *in.DueOn
		patch["due_on"] = *in.DueOn
	}
	if in.Notes != nil {
		next.Notes = *in.Notes
		patch["notes"] = *in.Notes
	}
	if err := next.check(); err != nil {
		return Vaccine{}, err
	}
	if len(patch) == 0 {
		return cur, nil
	}
	res, err := s.Records.UpdateGranted(ctx, a, id, base, patch, changeID, "-")
	if err != nil {
		return Vaccine{}, err
	}
	return vaccineOf(res.Record), nil
}

// DeleteVaccine moves a vaccination to the recycle bin.
func (s *Service) DeleteVaccine(ctx context.Context, a Actor, id string) error {
	_, p, me, err := s.vaccine(ctx, a, id)
	if err != nil {
		return err
	}
	if err := s.canEdit(ctx, a, me, p); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}

// SweepVaccines tells the people who can read a vaccination when its next dose
// is two weeks away and when it is overdue, once each per due date, unless they
// turned the reminders off. The notice carries no vaccine name.
func (s *Service) SweepVaccines(ctx context.Context, now time.Time) (int, error) {
	if s.Notify == nil {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM groups WHERE archived_at IS NULL ORDER BY id`)
	if err != nil {
		return 0, err
	}
	var groups []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		groups = append(groups, id)
	}
	rows.Close()
	told := 0
	for _, g := range groups {
		n, err := s.sweepGroupVaccines(ctx, g, now)
		if err != nil {
			return told, err
		}
		told += n
	}
	return told, nil
}

func (s *Service) sweepGroupVaccines(ctx context.Context, group string, now time.Time) (int, error) {
	recs, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return 0, err
	}
	live := map[string]bool{} // cards that exist
	for _, r := range recs {
		if str(r.Payload, "type") == typePerson {
			live[r.ID] = true
		}
	}
	today := now.UTC().Format("2006-01-02")
	soon := now.UTC().AddDate(0, 0, VaccineLead).Format("2006-01-02")
	var members []memberRow
	told := 0
	for _, r := range recs {
		if str(r.Payload, "type") != typeVaccine || !live[str(r.Payload, "person")] {
			continue
		}
		v := vaccineOf(r)
		stage := ""
		switch {
		case v.DueOn == "":
			continue
		case v.DueOn < today:
			stage = "overdue"
		case v.DueOn <= soon:
			stage = "soon"
		default:
			continue
		}
		if members == nil {
			if members, err = s.activeMembers(ctx, group, now); err != nil {
				return told, err
			}
		}
		for _, m := range members {
			if s.Settings != nil {
				if rs, err := s.Settings.Get(ctx, VaccineSetting, group, m.id); err != nil {
					return told, err
				} else if on, _ := rs.Value.(bool); !on {
					continue
				}
			}
			// Only someone who can read the vaccination hears about it.
			if _, err := s.Records.Get(ctx, records.Actor{AccountID: m.account, GroupID: group}, v.ID); err != nil {
				continue
			}
			var one int
			err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM profile_vaccine_reminders WHERE vaccine_id = ? AND account_id = ? AND due_on = ? AND stage = ?`,
				v.ID, m.account, v.DueOn, stage).Scan(&one)
			if err == nil {
				continue
			} else if err != sql.ErrNoRows {
				return told, err
			}
			if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: m.account, Category: Family, RecordRef: v.Person, Priority: notify.Normal}); err != nil {
				return told, err
			}
			if _, err := s.DB.ExecContext(ctx, `INSERT INTO profile_vaccine_reminders (vaccine_id, account_id, due_on, stage, group_id, sent_at) VALUES (?, ?, ?, ?, ?, ?)`,
				v.ID, m.account, v.DueOn, stage, group, now.UTC().Format(time.RFC3339Nano)); err != nil {
				return told, err
			}
			told++
		}
	}
	return told, nil
}
