// Package dayprofiles stores the kinds of day a family has (school day, holiday, night shift, sick day, custody day)
// and works out which one a date is for a person. Other parts of FamLogic will use the answer as a condition;
// nothing reads it yet. Other people's profiles can be private (Sick Day, Custody Day), so reading them needs the
// assign grant, and no shared screen is ever shown one.
package dayprofiles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area.
const Area = "dayprofiles"

// Errors, safe to show.
var (
	ErrBad        = errors.New("that is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Profile is one kind of day.
type Profile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
	Icon  string `json:"icon"`
	// Handover marks a change into or out of this kind as a change of home, which is reminded the day before.
	Handover bool `json:"handover"`
	// Packing is a short note to take along when the day comes (a change of home). It is given only to people
	// who may set days, to edit it; people who may only read a person's days see it on the days themselves.
	Packing string `json:"packing,omitempty"`
}

// ProfileInput makes or changes a kind of day.
type ProfileInput struct {
	ID    string
	Name  string
	Color string
	Icon  string
	// Handover is the new choice; nil leaves it as it was (a client that does not know it).
	Handover *bool
	// Packing is the new note; nil leaves it as it was.
	Packing *string
}

// Service holds the day profiles.
type Service struct {
	DB    *sql.DB
	Allow records.Authorize
	Clock func() time.Time
	// Notify tells people about a handover. Nil leaves handover reminders off.
	Notify HandoverNotifier
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func (s *Service) may(ctx context.Context, a records.Actor, action string) bool {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
	return err == nil && ok
}

// me is the actor's membership.
func (s *Service) me(ctx context.Context, a records.Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (s *Service) member(ctx context.Context, group, id string) bool {
	var n int
	return s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, id, group).Scan(&n) == nil && n == 1
}

// canSet says whether the actor may set days for a subject: for themselves with edit_own, for anyone (and the
// whole group, subject "") with assign.
func (s *Service) canSet(ctx context.Context, a records.Actor, me, subject string) bool {
	if s.may(ctx, a, "assign") {
		return true
	}
	return subject != "" && subject == me && s.may(ctx, a, "edit_own")
}

// canRead says whether the actor may read a subject's days: their own, or anyone's with assign.
func (s *Service) canRead(ctx context.Context, a records.Actor, me, subject string) bool {
	if !s.may(ctx, a, "view") {
		return false
	}
	return subject == me || s.may(ctx, a, "assign")
}

// Profiles lists the kinds of day. Needs view.
func (s *Service) Profiles(ctx context.Context, a records.Actor) ([]Profile, error) {
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	canSeePacking := s.may(ctx, a, "assign")
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, color, icon, handover, packing FROM day_profiles WHERE group_id = ? AND retired_at IS NULL ORDER BY name_key`, a.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Profile{}
	for rows.Next() {
		var p Profile
		var h int
		if err := rows.Scan(&p.ID, &p.Name, &p.Color, &p.Icon, &h, &p.Packing); err != nil {
			return nil, err
		}
		p.Handover = h == 1
		if !canSeePacking {
			p.Packing = ""
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SaveProfile makes a kind of day (create_shared) or changes one (edit_shared).
func (s *Service) SaveProfile(ctx context.Context, a records.Actor, in ProfileInput) (Profile, error) {
	action := "create_shared"
	if in.ID != "" {
		action = "edit_shared"
	}
	if !s.may(ctx, a, action) {
		return Profile{}, ErrNotAllowed
	}
	in.Name = cleanName(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 40 || !colorRe.MatchString(in.Color) || len([]rune(in.Icon)) > 16 {
		return Profile{}, fmt.Errorf("%w: a name up to 40 characters and a colour such as #3366aa are needed", ErrBad)
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return Profile{}, err
	}
	key := strings.ToLower(in.Name)
	hand := 0
	if in.Handover != nil && *in.Handover {
		hand = 1
	}
	keep := in.Handover == nil
	pack, keepPack := "", in.Packing == nil
	if in.Packing != nil {
		pack = strings.TrimSpace(*in.Packing)
		if len([]rune(pack)) > 500 {
			return Profile{}, fmt.Errorf("%w: a packing note is up to 500 characters", ErrBad)
		}
	}
	if in.ID == "" {
		in.ID = ids.New("dp", s.now())
		_, err = s.DB.ExecContext(ctx, `INSERT INTO day_profiles (id, group_id, name, name_key, color, icon, handover, packing, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			in.ID, a.GroupID, in.Name, key, in.Color, in.Icon, hand, pack, me, s.now().UTC().Format(time.RFC3339))
	} else {
		var res sql.Result
		res, err = s.DB.ExecContext(ctx, `UPDATE day_profiles SET name = ?, name_key = ?, color = ?, icon = ?, handover = CASE WHEN ? THEN handover ELSE ? END, packing = CASE WHEN ? THEN packing ELSE ? END WHERE id = ? AND group_id = ? AND retired_at IS NULL`, in.Name, key, in.Color, in.Icon, keep, hand, keepPack, pack, in.ID, a.GroupID)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return Profile{}, ErrNotFound
			}
		}
	}
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return Profile{}, fmt.Errorf("%w: a kind of day with that name already exists", ErrBad)
		}
		return Profile{}, err
	}
	var h int
	var packing string
	_ = s.DB.QueryRowContext(ctx, `SELECT handover, packing FROM day_profiles WHERE id = ?`, in.ID).Scan(&h, &packing)
	return Profile{ID: in.ID, Name: in.Name, Color: in.Color, Icon: in.Icon, Handover: h == 1, Packing: packing}, nil
}

// RetireProfile removes a kind of day. Assignments of it stop applying. Needs edit_shared.
func (s *Service) RetireProfile(ctx context.Context, a records.Actor, id string) error {
	if !s.may(ctx, a, "edit_shared") {
		return ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE day_profiles SET retired_at = ? WHERE id = ? AND group_id = ? AND retired_at IS NULL`, s.now().UTC().Format(time.RFC3339), id, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// RuleInput is a new assignment. Subject empty means the whole group. No weekdays means every day.
type RuleInput struct {
	Subject, ProfileID string
	Weekdays           []int
	From, To           string
	EveryWeeks         int
}

// OverrideInput is a new temporary override.
type OverrideInput struct {
	Subject, ProfileID string
	From, To           string
}

func (s *Service) profileOK(ctx context.Context, group, id string) bool {
	var n int
	return s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM day_profiles WHERE id = ? AND group_id = ? AND retired_at IS NULL`, id, group).Scan(&n) == nil && n == 1
}

func (s *Service) checkSubject(ctx context.Context, a records.Actor, subject string) (me string, err error) {
	if me, err = s.me(ctx, a); err != nil {
		return "", err
	}
	if subject != "" && !s.member(ctx, a.GroupID, subject) {
		return "", ErrNotFound
	}
	if !s.canSet(ctx, a, me, subject) {
		return "", ErrNotAllowed
	}
	return me, nil
}

func (s *Service) toRule(in RuleInput) (Rule, error) {
	mask, ok := WeekdaysMask(in.Weekdays)
	if !ok || (in.From != "" && !validDay(in.From)) || (in.To != "" && !validDay(in.To)) || (in.From != "" && in.To != "" && in.To < in.From) {
		return Rule{}, fmt.Errorf("%w: weekdays are 0 for Monday to 6 for Sunday, and dates look like 2026-12-25", ErrBad)
	}
	if in.EveryWeeks < 0 || in.EveryWeeks > MaxEveryWeeks || (in.EveryWeeks > 1 && in.From == "") {
		return Rule{}, fmt.Errorf("%w: repeating every few weeks needs a first day, and up to %d weeks", ErrBad, MaxEveryWeeks)
	}
	weeks := in.EveryWeeks
	if weeks == 0 {
		weeks = 1
	}
	return Rule{Subject: in.Subject, ProfileID: in.ProfileID, Weekdays: mask, From: in.From, To: in.To, EveryWeeks: weeks}, nil
}

func (s *Service) toOverride(in OverrideInput) (Override, error) {
	if !validDay(in.From) || !validDay(in.To) || in.To < in.From {
		return Override{}, fmt.Errorf("%w: an override needs a first and last day, like 2026-12-25", ErrBad)
	}
	return Override{Subject: in.Subject, ProfileID: in.ProfileID, From: in.From, To: in.To}, nil
}

// AddRule assigns a kind of day by weekday and date range.
func (s *Service) AddRule(ctx context.Context, a records.Actor, in RuleInput) (Rule, error) {
	me, err := s.checkSubject(ctx, a, in.Subject)
	if err != nil {
		return Rule{}, err
	}
	r, err := s.toRule(in)
	if err != nil {
		return Rule{}, err
	}
	if !s.profileOK(ctx, a.GroupID, in.ProfileID) {
		return Rule{}, ErrNotFound
	}
	r.ID, r.CreatedAt = ids.New("dr", s.now()), s.now().UTC().Format(time.RFC3339Nano)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO day_profile_rules (id, group_id, subject_id, profile_id, weekdays, from_day, to_day, every_weeks, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, a.GroupID, r.Subject, r.ProfileID, r.Weekdays, r.From, r.To, r.EveryWeeks, me, r.CreatedAt)
	return r, err
}

// AddOverride sets a kind of day for a span of dates, above every rule.
func (s *Service) AddOverride(ctx context.Context, a records.Actor, in OverrideInput) (Override, error) {
	me, err := s.checkSubject(ctx, a, in.Subject)
	if err != nil {
		return Override{}, err
	}
	o, err := s.toOverride(in)
	if err != nil {
		return Override{}, err
	}
	if !s.profileOK(ctx, a.GroupID, in.ProfileID) {
		return Override{}, ErrNotFound
	}
	o.ID, o.CreatedAt = ids.New("do", s.now()), s.now().UTC().Format(time.RFC3339Nano)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO day_profile_overrides (id, group_id, subject_id, profile_id, from_day, to_day, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		o.ID, a.GroupID, o.Subject, o.ProfileID, o.From, o.To, me, o.CreatedAt)
	return o, err
}

// Remove takes away a rule or an override, with the same permission needed to make it.
func (s *Service) Remove(ctx context.Context, a records.Actor, id string) error {
	for _, table := range []string{"day_profile_rules", "day_profile_overrides"} {
		var subject string
		err := s.DB.QueryRowContext(ctx, `SELECT subject_id FROM `+table+` WHERE id = ? AND group_id = ?`, id, a.GroupID).Scan(&subject)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := s.checkSubject(ctx, a, subject); err != nil {
			return err
		}
		_, err = s.DB.ExecContext(ctx, `DELETE FROM `+table+` WHERE id = ? AND group_id = ?`, id, a.GroupID)
		return err
	}
	return ErrNotFound
}

// load reads the rules and overrides that can apply to a subject (theirs and the group's), for profiles still in use.
func (s *Service) load(ctx context.Context, group, subject string) ([]Rule, []Override, error) {
	rr, err := s.DB.QueryContext(ctx, `SELECT r.id, r.subject_id, r.profile_id, r.weekdays, r.from_day, r.to_day, r.every_weeks, r.created_at FROM day_profile_rules r
		JOIN day_profiles p ON p.id = r.profile_id AND p.retired_at IS NULL WHERE r.group_id = ? AND r.subject_id IN ('', ?)`, group, subject)
	if err != nil {
		return nil, nil, err
	}
	defer rr.Close()
	var rules []Rule
	for rr.Next() {
		var r Rule
		if err := rr.Scan(&r.ID, &r.Subject, &r.ProfileID, &r.Weekdays, &r.From, &r.To, &r.EveryWeeks, &r.CreatedAt); err != nil {
			return nil, nil, err
		}
		rules = append(rules, r)
	}
	if err := rr.Err(); err != nil {
		return nil, nil, err
	}
	or, err := s.DB.QueryContext(ctx, `SELECT o.id, o.subject_id, o.profile_id, o.from_day, o.to_day, o.created_at FROM day_profile_overrides o
		JOIN day_profiles p ON p.id = o.profile_id AND p.retired_at IS NULL WHERE o.group_id = ? AND o.subject_id IN ('', ?)`, group, subject)
	if err != nil {
		return nil, nil, err
	}
	defer or.Close()
	var overs []Override
	for or.Next() {
		var o Override
		if err := or.Scan(&o.ID, &o.Subject, &o.ProfileID, &o.From, &o.To, &o.CreatedAt); err != nil {
			return nil, nil, err
		}
		overs = append(overs, o)
	}
	return rules, overs, or.Err()
}

// Assignments are what is set for one subject: their own rules and overrides, and the group's.
type Assignments struct {
	Rules     []Rule
	Overrides []Override
}

// Assignments lists what applies to a person. Their own, or anyone's with assign.
func (s *Service) Assignments(ctx context.Context, a records.Actor, subject string) (Assignments, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return Assignments{}, err
	}
	if !s.member(ctx, a.GroupID, subject) {
		return Assignments{}, ErrNotFound
	}
	if !s.canRead(ctx, a, me, subject) {
		return Assignments{}, ErrNotAllowed
	}
	rules, overs, err := s.load(ctx, a.GroupID, subject)
	return Assignments{Rules: rules, Overrides: overs}, err
}

const maxDays = 62

func (s *Service) span(from string, days int) ([]string, error) {
	t, err := time.Parse(day, from)
	if err != nil || days < 1 || days > maxDays {
		return nil, fmt.Errorf("%w: a first day like 2026-12-25 and 1 to %d days are needed", ErrBad, maxDays)
	}
	out := make([]string, days)
	for i := range out {
		out[i] = t.AddDate(0, 0, i).Format(day)
	}
	return out, nil
}

// Days says which kind of day each of up to 62 days is for a person.
func (s *Service) Days(ctx context.Context, a records.Actor, subject, from string, days int) ([]Resolution, error) {
	dates, err := s.span(from, days)
	if err != nil {
		return nil, err
	}
	as, err := s.Assignments(ctx, a, subject)
	if err != nil {
		return nil, err
	}
	notes := map[string]string{}
	if pr, err := s.DB.QueryContext(ctx, `SELECT id, packing FROM day_profiles WHERE group_id = ? AND packing <> '' AND retired_at IS NULL`, a.GroupID); err == nil {
		for pr.Next() {
			var id, p string
			if pr.Scan(&id, &p) == nil {
				notes[id] = p
			}
		}
		pr.Close()
	}
	out := make([]Resolution, len(dates))
	for i, d := range dates {
		out[i] = Resolve(subject, d, as.Rules, as.Overrides)
		out[i].Packing = notes[out[i].ProfileID]
	}
	return out, nil
}

// Change is a proposed rule or override, to preview.
type Change struct {
	Rule     *RuleInput
	Override *OverrideInput
	// Group previews the change for the whole group instead of the person.
	Group bool
}

// Difference is one day a proposed change would alter.
type Difference struct {
	Date          string
	Before, After Resolution
}

// Preview shows which of the next days a proposed change would alter, before it is saved. It saves nothing.
func (s *Service) Preview(ctx context.Context, a records.Actor, subject, from string, days int, c Change) ([]Difference, error) {
	if (c.Rule == nil) == (c.Override == nil) {
		return nil, fmt.Errorf("%w: preview one rule or one override", ErrBad)
	}
	dates, err := s.span(from, days)
	if err != nil {
		return nil, err
	}
	as, err := s.Assignments(ctx, a, subject)
	if err != nil {
		return nil, err
	}
	rules, overs := append([]Rule(nil), as.Rules...), append([]Override(nil), as.Overrides...)
	stamp := s.now().UTC().Format(time.RFC3339Nano)
	if c.Rule != nil {
		in := *c.Rule
		in.Subject = subject
		if c.Group {
			in.Subject = ""
		}
		if _, err := s.checkSubject(ctx, a, in.Subject); err != nil {
			return nil, err
		}
		r, err := s.toRule(in)
		if err != nil {
			return nil, err
		}
		if !s.profileOK(ctx, a.GroupID, in.ProfileID) {
			return nil, ErrNotFound
		}
		r.ID, r.CreatedAt = "proposed", stamp
		rules = append(rules, r)
	} else {
		in := *c.Override
		in.Subject = subject
		if c.Group {
			in.Subject = ""
		}
		if _, err := s.checkSubject(ctx, a, in.Subject); err != nil {
			return nil, err
		}
		o, err := s.toOverride(in)
		if err != nil {
			return nil, err
		}
		if !s.profileOK(ctx, a.GroupID, in.ProfileID) {
			return nil, ErrNotFound
		}
		o.ID, o.CreatedAt = "proposed", stamp
		overs = append(overs, o)
	}
	var out []Difference
	for _, d := range dates {
		before, after := Resolve(subject, d, as.Rules, as.Overrides), Resolve(subject, d, rules, overs)
		if before.ProfileID != after.ProfileID || before.Conflict != after.Conflict {
			out = append(out, Difference{Date: d, Before: before, After: after})
		}
	}
	return out, nil
}

// Me is the actor's own membership id, so a client can ask for "my" days.
func (s *Service) Me(ctx context.Context, a records.Actor) (string, error) { return s.me(ctx, a) }

// Abilities say what the actor may do here, for a client deciding what to offer. The server still checks each call.
func (s *Service) Abilities(ctx context.Context, a records.Actor) (canMake, canAssign, canSetMine bool) {
	return s.may(ctx, a, "create_shared"), s.may(ctx, a, "assign"), s.may(ctx, a, "edit_own")
}

// KindsFor says which kind of day each of the next days is for a person, as profile ids by date, leaving out
// days with none. It is for other modules to apply a kind as a condition (the Wake Up Clock, Timelines) and
// checks no permission itself: the caller must show only what it computes from the kind, never the kind.
func (s *Service) KindsFor(ctx context.Context, group, subject, from string, days int) (map[string]string, error) {
	dates, err := s.span(from, days)
	if err != nil {
		return nil, err
	}
	rules, overrides, err := s.load(ctx, group, subject)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, d := range dates {
		if r := Resolve(subject, d, rules, overrides); r.ProfileID != "" {
			out[d] = r.ProfileID
		}
	}
	return out, nil
}

// KindOn says which kind of day a date is for a person and who set it (a membership id), or "" for both when
// none applies. Like KindsFor it checks no permission: the caller decides what the setter's word is worth.
func (s *Service) KindOn(ctx context.Context, group, subject, date string) (kind, setBy string, err error) {
	rules, overrides, err := s.load(ctx, group, subject)
	if err != nil {
		return "", "", err
	}
	r := Resolve(subject, date, rules, overrides)
	if r.ProfileID == "" {
		return "", "", nil
	}
	table := "day_profile_rules"
	if r.Source == "override" {
		table = "day_profile_overrides"
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT created_by FROM `+table+` WHERE id = ?`, r.By).Scan(&setBy); err != nil {
		return r.ProfileID, "", nil // setter unknown: the caller treats it as untrusted
	}
	return r.ProfileID, setBy, nil
}
