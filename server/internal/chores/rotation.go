package chores

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
)

// Sources of an assignment, as the preview reports them.
const (
	SourceRotation   = "rotation"
	SourceRandom     = "random"
	SourceSubstitute = "substitute"
	SourceFixed      = "fixed"
	SourceNobody     = "nobody"
)

// sequence is one cycle of the rotation with weights applied. Weights are
// spread by rounds (A:2 B:1 gives A B A) so a heavier member's turns are not
// bunched together.
func sequence(members []string, weights map[string]int) []string {
	max := 1
	for _, m := range members {
		if weights[m] > max {
			max = weights[m]
		}
	}
	var seq []string
	for round := 1; round <= max; round++ {
		for _, m := range members {
			w := weights[m]
			if w == 0 {
				w = 1
			}
			if w >= round {
				seq = append(seq, m)
			}
		}
	}
	return seq
}

// away says whether a member is away on a calendar date (YYYY-MM-DD).
func away(absent map[string][][2]string, member, date string) bool {
	for _, r := range absent[member] {
		if date >= r[0] && date <= r[1] {
			return true
		}
	}
	return false
}

func (s *Service) absences(ctx context.Context, q interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}, group string) (map[string][][2]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT member_id, from_date, until_date FROM chore_absences WHERE group_id = ?`, group)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][][2]string{}
	for rows.Next() {
		var m, f, u string
		if err := rows.Scan(&m, &f, &u); err != nil {
			return nil, err
		}
		out[m] = append(out[m], [2]string{f, u})
	}
	return out, rows.Err()
}

// pick chooses who an occurrence goes to under the rotating or random modes.
// pos is the rotation's turn before this occurrence; after is the turn after it.
// Nobody comes back when every candidate is away.
func pick(set Settings, key string, pos int, absent map[string][][2]string, fits ...func(member string) bool) (member string, after int) {
	seq := sequence(set.Members, set.Weights)
	if len(seq) == 0 {
		return "", pos
	}
	date := key
	if len(date) > 10 {
		date = date[:10]
	}
	ok := func(m string) bool {
		if len(fits) > 0 && fits[0] != nil && !fits[0](m) {
			return false
		}
		return !set.SkipUnavailable || !away(absent, m, date)
	}
	if set.Mode == ModeRandom {
		// Deterministic from the chore and the occurrence, so a retried handler
		// makes the same choice.
		sum := sha256.Sum256([]byte(set.ChoreID + "|" + key))
		// Choose among the people who are available, so someone away does not double the
		// chance of whoever comes next in the list.
		var avail []string
		for _, m := range seq {
			if ok(m) {
				avail = append(avail, m)
			}
		}
		if len(avail) > 0 {
			return avail[int(binary.BigEndian.Uint64(sum[:8])%uint64(len(avail)))], pos
		}
		return "", pos
	}
	for i := 0; i < len(seq); i++ {
		if m := seq[(pos+i)%len(seq)]; ok(m) {
			return m, pos + i + 1
		}
	}
	return "", pos
}

// handleRotating makes the one occurrence of a rotating or random chore, in one
// transaction with the turn, so a retried run cannot move the turn twice.
func (s *Service) handleRotating(ctx context.Context, set Settings, r jobs.Run, due time.Time) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE chore_settings SET rotation_pos = rotation_pos WHERE chore_id = ?`, set.ChoreID); err != nil {
		return err
	}
	var pos int
	if err := tx.QueryRowContext(ctx, `SELECT rotation_pos FROM chore_settings WHERE chore_id = ?`, set.ChoreID).Scan(&pos); err != nil {
		return err
	}
	absent, err := s.absences(ctx, tx, r.GroupID)
	if err != nil {
		return err
	}
	date := dateOf(r.OccurrenceKey)
	chosen, after := pick(set, r.OccurrenceKey, pos, absent, func(m string) bool { return s.dayFits(ctx, r.GroupID, set, m, date) })
	if chosen == "" && (len(set.OnlyKinds) > 0 || len(set.ExceptKinds) > 0) {
		if open, _ := pick(set, r.OccurrenceKey, pos, absent); open != "" {
			// Somebody could have had it, but nobody's own day fits: skipped, and the turn does not move.
			if err := s.makeSkipped(ctx, tx, set, r.GroupID, r.OccurrenceKey, "", r.Start, due, pos, pos); err != nil {
				return err
			}
			return tx.Commit()
		}
	}
	assignee := chosen
	var sub string
	if err := tx.QueryRowContext(ctx, `SELECT member_id FROM chore_substitutes WHERE chore_id = ? AND occurrence_key = ?`, set.ChoreID, r.OccurrenceKey).Scan(&sub); err == nil {
		assignee = sub
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	id := ids.New("co", s.now())
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO chore_occurrences (id, chore_id, group_id, occurrence_key, assignee, starts_at, due_at, status, status_at, rot_member, rot_before, rot_after)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'open', ?, ?, ?, ?)`, id, set.ChoreID, r.GroupID, r.OccurrenceKey, assignee, ts(r.Start), ts(due), ts(s.now()), chosen, pos, after)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		if set.Mode == ModeRotating && set.Advance == "schedule" && after != pos {
			if _, err := tx.ExecContext(ctx, `UPDATE chore_settings SET rotation_pos = ? WHERE chore_id = ?`, after, set.ChoreID); err != nil {
				return err
			}
		}
		note := ""
		if sub != "" && sub != chosen {
			note = "a substitute was set for this one"
		}
		if err := s.note(ctx, tx, id, "system", "created", note); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PreviewEntry is one upcoming occurrence and who it would go to.
type PreviewEntry struct {
	Key      string `json:"key"`
	StartsAt string `json:"startsAt"`
	Assignee string `json:"assignee,omitempty"`
	Source   string `json:"source"`
}

// Preview lists the next occurrences and who gets each, without changing
// anything. When the turn passes on completion it assumes each is done in turn.
func (s *Service) Preview(ctx context.Context, a Actor, taskID string, count int) ([]PreviewEntry, error) {
	if count < 1 || count > 60 {
		return nil, fmt.Errorf("%w: ask for 1 to 60 occurrences", ErrBad)
	}
	set, err := s.Settings(ctx, a, taskID)
	if err != nil {
		return nil, err
	}
	if set.Retired {
		return []PreviewEntry{}, nil
	}
	src := jobs.Source{Zone: set.Zone, Start: set.Start, Rule: set.Rule}
	sc, err := schedule(src)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBad, err)
	}
	occ, err := sc.Occurrences(s.now(), s.now().Add(5*366*24*time.Hour), count)
	if err != nil {
		return nil, err
	}
	var pos int
	if err := s.DB.QueryRowContext(ctx, `SELECT rotation_pos FROM chore_settings WHERE chore_id = ?`, taskID).Scan(&pos); err != nil {
		return nil, err
	}
	absent, err := s.absences(ctx, s.DB, a.GroupID)
	if err != nil {
		return nil, err
	}
	subs := map[string]string{}
	rows, err := s.DB.QueryContext(ctx, `SELECT occurrence_key, member_id FROM chore_substitutes WHERE chore_id = ?`, taskID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var k, m string
		if err := rows.Scan(&k, &m); err != nil {
			rows.Close()
			return nil, err
		}
		subs[k] = m
	}
	rows.Close()
	out := make([]PreviewEntry, 0, len(occ))
	for _, o := range occ {
		e := PreviewEntry{Key: o.Key, StartsAt: ts(o.Start)}
		switch set.Mode {
		case ModeRotating, ModeRandom:
			key := o.Key
			m, after := pick(set, key, pos, absent, func(m string) bool { return s.dayFits(ctx, a.GroupID, set, m, dateOf(key)) })
			pos = after
			e.Assignee, e.Source = m, SourceRotation
			if set.Mode == ModeRandom {
				e.Source = SourceRandom
			}
			if m == "" {
				e.Source = SourceNobody
			}
		case ModeFixed:
			e.Assignee, e.Source = set.Members[0], SourceFixed
		default:
			e.Source = SourceNobody
		}
		if sub, ok := subs[o.Key]; ok && (set.Mode == ModeRotating || set.Mode == ModeRandom || set.Mode == ModeFixed) {
			e.Assignee, e.Source = sub, SourceSubstitute
		}
		out = append(out, e)
	}
	return out, nil
}

func schedule(src jobs.Source) (jobs.Schedule, error) {
	loc, err := jobs.LoadZone(src.Zone)
	if err != nil {
		return jobs.Schedule{}, err
	}
	start, err := jobs.ParseLocal(src.Start)
	if err != nil {
		return jobs.Schedule{}, err
	}
	sc := jobs.Schedule{Start: start, Zone: loc}
	if strings.TrimSpace(src.Rule) != "" {
		if sc.Rule, err = jobs.ParseRule(src.Rule); err != nil {
			return jobs.Schedule{}, err
		}
	}
	return sc, nil
}

// Substitute hands one occurrence to someone else for this time only, without
// changing the rotation: the substitute gets the credit and the turn stays
// where it was. An empty member takes the substitute back. It works before the
// occurrence exists (the substitute is remembered) and while it is still open.
func (s *Service) Substitute(ctx context.Context, a Actor, taskID, key, member string) error {
	me, err := s.membership(ctx, a)
	if err != nil {
		return err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return err
	} else if !ok {
		return ErrNotAllowed
	}
	t, err := s.Tasks.Get(ctx, a, taskID)
	if err != nil {
		return err
	}
	set, err := s.load(ctx, s.DB, taskID)
	if err != nil {
		return err
	}
	if set.Mode != ModeRotating && set.Mode != ModeRandom && set.Mode != ModeFixed {
		return fmt.Errorf("%w: only rotating, random and fixed chores take a one-off substitute", ErrBad)
	}
	if member != "" {
		if set.Mode != ModeFixed && !s.eligible(set, member) {
			return fmt.Errorf("%w: that person is not on this chore", ErrBad)
		}
		if err := s.Tasks.CheckVisible(ctx, a.GroupID, t, me, []string{member}); err != nil {
			return err
		}
	}
	if len(key) < 10 || utf8.RuneCountInString(key) > 40 {
		return fmt.Errorf("%w: name the occurrence by its key", ErrBad)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE chore_settings SET rotation_pos = rotation_pos WHERE chore_id = ?`, taskID); err != nil {
		return err
	}
	var occID, status, current, rot string
	err = tx.QueryRowContext(ctx, `SELECT id, status, assignee, rot_member FROM chore_occurrences WHERE chore_id = ? AND occurrence_key = ?`, taskID, key).Scan(&occID, &status, &current, &rot)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if exists && status != StatusOpen {
		return fmt.Errorf("%w: that one is already %s", ErrBad, status)
	}
	if member == "" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM chore_substitutes WHERE chore_id = ? AND occurrence_key = ?`, taskID, key); err != nil {
			return err
		}
		if exists && set.Mode != ModeFixed {
			member = rot
		} else if exists {
			member = set.Members[0]
		}
	} else if _, err := tx.ExecContext(ctx, `INSERT INTO chore_substitutes (chore_id, occurrence_key, member_id, set_by, set_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (chore_id, occurrence_key) DO UPDATE SET member_id = excluded.member_id, set_by = excluded.set_by, set_at = excluded.set_at`, taskID, key, member, me, ts(s.now())); err != nil {
		return err
	}
	if exists && member != current {
		if _, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET assignee = ? WHERE id = ?`, member, occID); err != nil {
			return err
		}
		if err := s.note(ctx, tx, occID, me, "reassigned", "one time only"); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Absence is a stretch of days a member is away.
type Absence struct {
	ID       string `json:"id"`
	MemberID string `json:"memberId"`
	From     string `json:"from"`
	Until    string `json:"until"`
	Reason   string `json:"reason,omitempty"`
}

func validDate(d string) bool {
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}

// AddAbsence records that a member is away. It needs the assign grant. Rotation
// passes over them for those days (if the chore skips unavailable members) and
// the days are not counted against them.
func (s *Service) AddAbsence(ctx context.Context, a Actor, member, from, until, reason string) (Absence, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Absence{}, err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return Absence{}, err
	} else if !ok {
		return Absence{}, ErrNotAllowed
	}
	if !validDate(from) || !validDate(until) || until < from {
		return Absence{}, fmt.Errorf("%w: give dates like 2026-12-24, ending on or after the start", ErrBad)
	}
	if utf8.RuneCountInString(reason) > 200 {
		return Absence{}, fmt.Errorf("%w: the reason is too long", ErrBad)
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, member, a.GroupID).Scan(&n); err != nil {
		return Absence{}, err
	} else if n == 0 {
		return Absence{}, fmt.Errorf("%w: that person is not in this group", ErrBad)
	}
	ab := Absence{ID: ids.New("ca", s.now()), MemberID: member, From: from, Until: until, Reason: reason}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO chore_absences (id, group_id, member_id, from_date, until_date, reason, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		ab.ID, a.GroupID, member, from, until, reason, me, ts(s.now()))
	return ab, err
}

// AwayHousehold records that everyone in the group is away for the same days, except the people listed.
// It is the household Away mode: the same absences as one by one, so nothing else reads a second place and
// each person can still come back early alone. It needs the assign grant, like any absence. It returns how
// many people were set away.
func (s *Service) AwayHousehold(ctx context.Context, a Actor, from, until, reason string, except []string) (int, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return 0, err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return 0, err
	} else if !ok {
		return 0, ErrNotAllowed
	}
	if !validDate(from) || !validDate(until) || until < from {
		return 0, fmt.Errorf("%w: give dates like 2026-12-24, ending on or after the start", ErrBad)
	}
	if utf8.RuneCountInString(reason) > 200 {
		return 0, fmt.Errorf("%w: the reason is too long", ErrBad)
	}
	skip := map[string]bool{}
	for _, m := range except {
		skip[m] = true
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND removed_at IS NULL ORDER BY id`, a.GroupID)
	if err != nil {
		return 0, err
	}
	var who []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		if !skip[id] {
			who = append(who, id)
		}
	}
	rows.Close()
	if len(who) == 0 {
		return 0, fmt.Errorf("%w: nobody is left to be away", ErrBad)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for _, m := range who {
		if _, err := tx.ExecContext(ctx, `INSERT INTO chore_absences (id, group_id, member_id, from_date, until_date, reason, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			ids.New("ca", s.now()), a.GroupID, m, from, until, reason, me, ts(s.now())); err != nil {
			return 0, err
		}
	}
	return len(who), tx.Commit()
}

// RemoveAbsence takes one back.
func (s *Service) RemoveAbsence(ctx context.Context, a Actor, id string) error {
	if _, err := s.membership(ctx, a); err != nil {
		return err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return err
	} else if !ok {
		return ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM chore_absences WHERE id = ? AND group_id = ?`, id, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ReturnEarly ends time away from the given day (today when empty): that day and the days after are
// normal again, and the days already gone stay as they were. An absence that had not started yet is taken
// back. The person who is away may do this for themselves; otherwise it needs the assign grant. Nothing about
// the reason changes.
func (s *Service) ReturnEarly(ctx context.Context, a Actor, id, day string) error {
	me, err := s.membership(ctx, a)
	if err != nil {
		return err
	}
	if day == "" {
		day = s.today(ctx, a.GroupID, me)
	}
	if !validDate(day) {
		return fmt.Errorf("%w: give a date like 2026-12-24", ErrBad)
	}
	var member, from, until string
	if err := s.DB.QueryRowContext(ctx, `SELECT member_id, from_date, until_date FROM chore_absences WHERE id = ? AND group_id = ?`, id, a.GroupID).Scan(&member, &from, &until); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if member != me {
		if ok, err := s.may(ctx, a, "assign"); err != nil {
			return err
		} else if !ok {
			return ErrNotAllowed
		}
	}
	if day > until {
		return fmt.Errorf("%w: that time away has already ended", ErrBad)
	}
	if day <= from {
		_, err = s.DB.ExecContext(ctx, `DELETE FROM chore_absences WHERE id = ? AND group_id = ?`, id, a.GroupID)
		return err
	}
	d, _ := time.Parse("2006-01-02", day)
	_, err = s.DB.ExecContext(ctx, `UPDATE chore_absences SET until_date = ? WHERE id = ? AND group_id = ?`, d.AddDate(0, 0, -1).Format("2006-01-02"), id, a.GroupID)
	return err
}

// Absences lists who is away, soonest first. Everyone in the group sees the dates, because the rotation
// shows who is passed over. The reason (an illness, a custody week) is seen only by the person themselves and
// by people who may set absences (assign).
func (s *Service) Absences(ctx context.Context, a Actor) ([]Absence, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	seeReasons, err := s.may(ctx, a, "assign")
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, member_id, from_date, until_date, reason FROM chore_absences WHERE group_id = ? ORDER BY from_date, id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Absence{}
	for rows.Next() {
		var x Absence
		if err := rows.Scan(&x.ID, &x.MemberID, &x.From, &x.Until, &x.Reason); err != nil {
			return nil, err
		}
		if !seeReasons && x.MemberID != me {
			x.Reason = ""
		}
		out = append(out, x)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].From < out[j].From })
	return out, rows.Err()
}

// PreviewTurns says who the rotation of a chore would pick for each date, in order,
// without moving the turn. Another feature that wants to share this rotation (the meal
// plan's cooks) asks here, so there is one rotation and one place to edit it. The chore
// must be one the actor can read in their group, and not retired.
func (s *Service) PreviewTurns(ctx context.Context, a Actor, choreID string, dates []string) ([]string, error) {
	if _, err := s.Tasks.Get(ctx, a, choreID); err != nil {
		return nil, ErrNotFound
	}
	set, err := s.load(ctx, s.DB, choreID)
	if err != nil {
		return nil, err
	}
	if set.Retired {
		return nil, fmt.Errorf("%w: that chore is retired", ErrBad)
	}
	var pos int
	if err := s.DB.QueryRowContext(ctx, `SELECT rotation_pos FROM chore_settings WHERE chore_id = ?`, choreID).Scan(&pos); err != nil {
		return nil, err
	}
	absent, err := s.absences(ctx, s.DB, a.GroupID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(dates))
	for _, d := range dates {
		who, after := pick(set, choreID+"|"+d, pos, absent)
		out = append(out, who)
		pos = after
	}
	return out, nil
}

// today is the person's own date in their home time zone, UTC when unknown.
func (s *Service) today(ctx context.Context, group, member string) string {
	loc := time.UTC
	if s.Zone != nil {
		if z := s.Zone(ctx, group, member); z != "" {
			if l, err := time.LoadLocation(z); err == nil {
				loc = l
			}
		}
	}
	return s.now().In(loc).Format("2006-01-02")
}
