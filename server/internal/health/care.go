package health

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/audit"
	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Care grants (spec 06AS, caregiver coordination). Health records are private to the person who keeps them. A
// care grant lets one named carer read chosen sections of one person's records, and nothing more: it never lets
// anyone change a record or read what the grant leaves out, and a Group Admin as such is never a carer.
//
// Who may name a carer follows two permissions, so a family can change it. A person whose preset has end_care
// names their own carers and can end any grant over them at once. For a person whose preset lacks end_care (a
// younger child by default), a Group Admin names the carers and ends them; the person cannot. A carer must hold
// care_for. Naming and ending go on the audit log.
const (
	SectionMeasure    = "measure"
	SectionWater      = "water"
	SectionSleep      = "sleep"
	SectionMedicines  = "medicines"
	SectionConditions = "conditions"
)

// Sections lists every section a grant can name, in the order they are shown.
var Sections = []string{SectionMeasure, SectionWater, SectionSleep, SectionMedicines, SectionConditions}

// CareGrant is one carer's access to one person's records.
type CareGrant struct {
	ID        string
	SubjectID string
	CarerID   string
	Sections  []string
	EndsOn    string
	NamedBy   string
	CreatedAt string
	// Mine says the viewer is the person the records belong to. CanEnd says the viewer may end it now.
	Mine   bool
	CanEnd bool
	// LogDoses says the carer may record that a dose was given. Only meaningful with the medicines section.
	LogDoses bool
	// ReadEpisodes says the carer may read the person's visit notes and illness episodes; AddEpisodes that they may
	// also add them. Both are off unless the grant says so.
	ReadEpisodes bool
	AddEpisodes  bool
}

// CareInput names a carer.
type CareInput struct {
	Subject      string   // the person the records belong to; empty means the actor
	Carer        string   // the membership id of the carer
	Sections     []string // empty means every section
	EndsOn       string   // a day, or empty for no end date
	LogDoses     bool     // the carer may record doses; needs the medicines section
	ReadEpisodes bool     // the carer may read visit notes and illness episodes
	AddEpisodes  bool     // the carer may add them; needs ReadEpisodes
}

func (s *Service) audit(ctx context.Context, a Actor, action, target, detail string) {
	if s.Audit != nil {
		s.Audit.RecordLater(ctx, audit.Entry{At: s.now(), Group: a.GroupID, Actor: a.AccountID, Action: action, Target: target, Detail: detail})
	}
}

func (s *Service) accountOf(ctx context.Context, group, member string) (string, error) {
	var acc string
	err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, member, group).Scan(&acc)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return acc, err
}

// can asks whether a member holds an action in the Health area.
func (s *Service) can(ctx context.Context, group, member, action string) (bool, error) {
	acc, err := s.accountOf(ctx, group, member)
	if err != nil {
		return false, err
	}
	return s.Allow(ctx, acc, group, Family, action)
}

func cleanSections(in []string) ([]string, error) {
	if len(in) == 0 {
		return append([]string(nil), Sections...), nil
	}
	seen := map[string]bool{}
	for _, x := range in {
		ok := false
		for _, k := range Sections {
			ok = ok || k == x
		}
		if !ok {
			return nil, fmt.Errorf("%w: a section is measurements, water, sleep, medicines or conditions", ErrBad)
		}
		seen[x] = true
	}
	var out []string
	for _, k := range Sections {
		if seen[k] {
			out = append(out, k)
		}
	}
	return out, nil
}

// NameCarer lets a carer read chosen sections of someone's records.
func (s *Service) NameCarer(ctx context.Context, a Actor, in CareInput) (CareGrant, error) {
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return CareGrant{}, ErrNotFound
	}
	subject := in.Subject
	if subject == "" {
		subject = me
	}
	sections, err := cleanSections(in.Sections)
	if err != nil {
		return CareGrant{}, err
	}
	if in.LogDoses {
		has := false
		for _, x := range sections {
			has = has || x == SectionMedicines
		}
		if !has {
			return CareGrant{}, fmt.Errorf("%w: recording doses needs the medicines section", ErrBad)
		}
	}
	if in.AddEpisodes && !in.ReadEpisodes {
		return CareGrant{}, fmt.Errorf("%w: adding visit notes and illness episodes needs reading them", ErrBad)
	}
	if in.EndsOn != "" {
		d, err := time.Parse("2006-01-02", in.EndsOn)
		if err != nil || d.Before(s.now().UTC().Truncate(24*time.Hour)) {
			return CareGrant{}, fmt.Errorf("%w: the end day is a day that is not past", ErrBad)
		}
	}
	if in.Carer == "" || in.Carer == subject {
		return CareGrant{}, fmt.Errorf("%w: choose someone else to care", ErrBad)
	}
	if _, err := s.accountOf(ctx, a.GroupID, in.Carer); err != nil {
		return CareGrant{}, fmt.Errorf("%w: that person is not in this group", ErrBad)
	}
	if ok, err := s.can(ctx, a.GroupID, in.Carer, "care_for"); err != nil {
		return CareGrant{}, err
	} else if !ok {
		return CareGrant{}, fmt.Errorf("%w: that person cannot be given care of health records", ErrNotAllowed)
	}
	canEnd, err := s.can(ctx, a.GroupID, subject, "end_care")
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return CareGrant{}, fmt.Errorf("%w: that person is not in this group", ErrBad)
		}
		return CareGrant{}, err
	}
	if subject == me {
		// A person names their own carers, only when they could also end them.
		if !canEnd {
			return CareGrant{}, ErrNotAllowed
		}
	} else {
		// Someone else names carers only for a person who cannot end access, and only a Group Admin does.
		if canEnd {
			return CareGrant{}, ErrNotAllowed
		}
		if err := s.may(ctx, a, "manage_area"); err != nil {
			return CareGrant{}, err
		}
	}
	var open int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM health_care_grants WHERE group_id = ? AND subject_id = ? AND carer_id = ? AND ended_at IS NULL AND (ends_on = '' OR ends_on >= ?)`, a.GroupID, subject, in.Carer, s.now().UTC().Format("2006-01-02")).Scan(&open); err != nil {
		return CareGrant{}, err
	}
	if open > 0 {
		return CareGrant{}, fmt.Errorf("%w: that person already has access; end it to change it", ErrBad)
	}
	sj, _ := json.Marshal(sections)
	id := ids.New("hc", s.now())
	now := s.now().UTC().Format(time.RFC3339)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO health_care_grants (id, group_id, subject_id, carer_id, sections, ends_on, named_by, created_at, can_log_doses, can_read_episodes, can_add_episodes) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, subject, in.Carer, string(sj), in.EndsOn, me, now, b2i(in.LogDoses), b2i(in.ReadEpisodes), b2i(in.AddEpisodes)); err != nil {
		return CareGrant{}, err
	}
	s.audit(ctx, a, "health.care.named", id, "sections: "+strings.Join(sections, ","))
	all, err := s.Care(ctx, a)
	if err != nil {
		return CareGrant{}, err
	}
	for _, g := range all {
		if g.ID == id {
			return g, nil
		}
	}
	return CareGrant{}, ErrNotFound
}

func (s *Service) grants(ctx context.Context, group, me, where string, args ...any) ([]CareGrant, error) {
	q := `SELECT id, subject_id, carer_id, sections, ends_on, named_by, created_at, can_log_doses, can_read_episodes, can_add_episodes FROM health_care_grants WHERE group_id = ? AND ended_at IS NULL AND (ends_on = '' OR ends_on >= ?) ` + where + ` ORDER BY created_at, id`
	all := append([]any{group, s.now().UTC().Format("2006-01-02")}, args...)
	rows, err := s.DB.QueryContext(ctx, q, all...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CareGrant
	for rows.Next() {
		var g CareGrant
		var sj string
		var logd, reade, adde int
		if err := rows.Scan(&g.ID, &g.SubjectID, &g.CarerID, &sj, &g.EndsOn, &g.NamedBy, &g.CreatedAt, &logd, &reade, &adde); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(sj), &g.Sections)
		g.Mine = g.SubjectID == me
		g.LogDoses = logd == 1
		g.ReadEpisodes, g.AddEpisodes = reade == 1, adde == 1
		out = append(out, g)
	}
	return out, rows.Err()
}

// Care lists the grants the actor is part of: those over their own records, those that make them a carer, and, for a
// Group Admin, those over people who cannot end access themselves. The viewer sees whether they may end each.
func (s *Service) Care(ctx context.Context, a Actor) ([]CareGrant, error) {
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return nil, ErrNotFound
	}
	all, err := s.grants(ctx, a.GroupID, me, "")
	if err != nil {
		return nil, err
	}
	admin := s.may(ctx, a, "manage_area") == nil
	var out []CareGrant
	for _, g := range all {
		mineAsSubject, asCarer := g.SubjectID == me, g.CarerID == me
		canEndSubject, err := s.can(ctx, a.GroupID, g.SubjectID, "end_care")
		if err != nil {
			continue
		}
		oversee := admin && !canEndSubject && !mineAsSubject
		if !mineAsSubject && !asCarer && !oversee {
			continue
		}
		g.CanEnd = asCarer || (mineAsSubject && canEndSubject) || oversee
		out = append(out, g)
	}
	return out, nil
}

// EndCare ends a grant at once. The person it is over may when their preset lets them end access; the carer may
// always step down; a Group Admin may for a person who cannot end access themselves.
func (s *Service) EndCare(ctx context.Context, a Actor, id string) error {
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return ErrNotFound
	}
	var subject, carer string
	err = s.DB.QueryRowContext(ctx, `SELECT subject_id, carer_id FROM health_care_grants WHERE id = ? AND group_id = ? AND ended_at IS NULL`, id, a.GroupID).Scan(&subject, &carer)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	canEnd, err := s.can(ctx, a.GroupID, subject, "end_care")
	if err != nil {
		return err
	}
	switch {
	case me == carer:
	case me == subject && canEnd:
	case me != subject && me != carer && !canEnd && s.may(ctx, a, "manage_area") == nil:
	default:
		// Someone with no part in it learns nothing about it.
		if me != subject && me != carer {
			return ErrNotFound
		}
		return ErrNotAllowed
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE health_care_grants SET ended_at = ?, ended_by = ? WHERE id = ? AND ended_at IS NULL`, s.now().UTC().Format(time.RFC3339), me, id); err != nil {
		return err
	}
	s.audit(ctx, a, "health.care.ended", id, "")
	return nil
}

// carerOf finds the grant that lets the actor read a section of a person's records, or ErrNotFound. A carer who
// no longer holds care_for reads nothing, whatever grants remain.
func (s *Service) carerOf(ctx context.Context, a Actor, subject, section string) error {
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return ErrNotFound
	}
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, "care_for"); err != nil || !ok {
		return ErrNotFound
	}
	gs, err := s.grants(ctx, a.GroupID, me, `AND subject_id = ? AND carer_id = ?`, subject, me)
	if err != nil {
		return err
	}
	for _, g := range gs {
		for _, x := range g.Sections {
			if x == section {
				return nil
			}
		}
	}
	return ErrNotFound
}

// CareRecords is what a carer reads of one person's records: only the sections the grant names, newest first.
type CareRecords struct {
	Entries    []Entry
	Medicines  []Medicine
	Conditions []Condition
	Sections   []string // the sections the grant lets the carer read
	Doses      []Dose   // the history of the medicines the carer reads, the person's own and those a carer gave
	CanLog     bool     // the carer may record a dose
	// Visit notes and illness episodes, only when a grant lets the carer read them. CanAddEpisodes says they may add.
	ReadEpisodes   bool
	CanAddEpisodes bool
	Appointments   []Appointment
	Illnesses      []Illness
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ReadFor reads the sections of a person's records that the actor's grant allows. It never changes anything.
func (s *Service) ReadFor(ctx context.Context, a Actor, subject string) (CareRecords, error) {
	var out CareRecords
	out.Entries, out.Medicines, out.Conditions = []Entry{}, []Medicine{}, []Condition{}
	var granted []string
	for _, sec := range Sections {
		if s.carerOf(ctx, a, subject, sec) == nil {
			granted = append(granted, sec)
		}
	}
	if len(granted) == 0 {
		return out, ErrNotFound
	}
	out.Sections = granted
	out.Appointments, out.Illnesses = []Appointment{}, []Illness{}
	has := map[string]bool{}
	for _, g := range granted {
		has[g] = true
	}
	recs, err := s.Records.ListUnfiltered(ctx, a.GroupID, Family)
	if err != nil {
		return out, err
	}
	for _, r := range recs {
		if r.OwnerID != subject {
			continue
		}
		switch str(r.Payload, "type") {
		case typeEntry:
			if e := entryOf(r); has[e.Kind] {
				out.Entries = append(out.Entries, e)
			}
		case typeMedicine:
			if has[SectionMedicines] {
				out.Medicines = append(out.Medicines, medicineOf(r))
			}
		case typeCondition:
			if has[SectionConditions] {
				out.Conditions = append(out.Conditions, conditionOf(r))
			}
		}
	}
	if has[SectionMedicines] {
		for _, m := range out.Medicines {
			own := []Dose{}
			for _, r := range recs {
				if r.OwnerID == subject && str(r.Payload, "type") == typeDose && str(r.Payload, "medicine") == m.ID {
					own = append(own, doseOf(r))
				}
			}
			given, err := s.carerDosesOf(ctx, a.GroupID, subject, m.ID)
			if err != nil {
				return out, err
			}
			out.Doses = append(out.Doses, append(own, given...)...)
		}
		sort.SliceStable(out.Doses, func(i, j int) bool { return out.Doses[i].At > out.Doses[j].At })
		if ok, err := s.canLog(ctx, a, subject); err == nil {
			out.CanLog = ok
		}
	}
	if read, add, err := s.episodeGrant(ctx, a, subject); err == nil && read {
		out.ReadEpisodes, out.CanAddEpisodes = true, add
		for _, r := range recs {
			if r.OwnerID != subject {
				continue
			}
			switch str(r.Payload, "type") {
			case typeAppointment:
				out.Appointments = append(out.Appointments, appointmentOf(r))
			case typeIllness:
				out.Illnesses = append(out.Illnesses, illnessOf(r))
			}
		}
		aps, ills, err := s.careNotes(ctx, a.GroupID, subject)
		if err != nil {
			return out, err
		}
		out.Appointments, out.Illnesses = append(out.Appointments, aps...), append(out.Illnesses, ills...)
		sortAppointments(out.Appointments)
		sortIllnesses(out.Illnesses)
	}
	sort.SliceStable(out.Entries, func(i, j int) bool { return out.Entries[i].At > out.Entries[j].At })
	if len(out.Entries) > 500 {
		out.Entries = out.Entries[:500]
	}
	s.readAudit(ctx, a, subject)
	return out, nil
}

// readAudit puts a carer's reading on the audit log: who read whose records, never what they say. A carer's
// screen asks again and again, so one entry covers ten minutes.
func (s *Service) readAudit(ctx context.Context, a Actor, subject string) {
	now := s.now()
	key := a.AccountID + "|" + subject
	if t, ok := s.seen.Load(key); ok && now.Sub(t.(time.Time)) < 10*time.Minute {
		return
	}
	s.seen.Store(key, now)
	s.audit(ctx, a, "health.care.read", subject, "")
}

var _ = records.ErrNotAllowed
