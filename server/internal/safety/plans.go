package safety

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// PlanInput is an expected arrival: on these days (0 is Sunday), the subject should check in
// between Start and End (minutes after midnight in Zone).
type PlanInput struct {
	Subject     string // empty for myself
	Label       string
	Days        []int
	StartMin    int
	EndMin      int
	Zone        string
	GraceMin    int
	EscalateMin int // 0 for no escalation
	Practice    bool
}

// Plan is an arrival window as it is shown.
type Plan struct {
	ID          string `json:"id"`
	Subject     string `json:"subject"`
	SubjectID   string `json:"subjectId"`
	SetBy       string `json:"setBy"`
	SetByID     string `json:"setById"`
	Label       string `json:"label"`
	Days        []int  `json:"days"`
	StartMin    int    `json:"startMin"`
	EndMin      int    `json:"endMin"`
	Zone        string `json:"zone"`
	GraceMin    int    `json:"graceMin"`
	EscalateMin int    `json:"escalateMin"`
	Practice    bool   `json:"practice"`
	Today       string `json:"today"` // today's state: waiting, nudged, arrived, missed, escalated, or "" when not today
}

func joinDays(d []int) string {
	parts := make([]string, len(d))
	for i, x := range d {
		parts[i] = strconv.Itoa(x)
	}
	return strings.Join(parts, ",")
}

func splitDays(v string) []int {
	out := []int{}
	for _, p := range strings.Split(v, ",") {
		if n, err := strconv.Atoi(p); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// CreatePlan sets an arrival window. Anyone who may interact can set one for themselves; setting one
// for someone else needs the assign action.
func (s *Service) CreatePlan(ctx context.Context, a records.Actor, in PlanInput) (Plan, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Plan{}, err
	}
	subject := in.Subject
	if subject == "" || subject == me {
		subject = me
		if err := s.can(ctx, a, "interact"); err != nil {
			return Plan{}, err
		}
	} else {
		if err := s.can(ctx, a, "assign"); err != nil {
			return Plan{}, err
		}
		if _, _, err := s.account(ctx, a.GroupID, subject); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return Plan{}, ErrBad
			}
			return Plan{}, err
		}
	}
	label := strings.TrimSpace(in.Label)
	if label == "" || utf8.RuneCountInString(label) > maxLabel || in.StartMin < 0 || in.StartMin > 1439 || in.EndMin <= in.StartMin || in.EndMin > 1440 ||
		in.GraceMin < 0 || in.GraceMin > 240 || in.EscalateMin < 0 || in.EscalateMin > 720 || len(in.Days) == 0 || len(in.Days) > 7 {
		return Plan{}, ErrBad
	}
	seen := map[int]bool{}
	for _, d := range in.Days {
		if d < 0 || d > 6 || seen[d] {
			return Plan{}, ErrBad
		}
		seen[d] = true
	}
	if _, err := time.LoadLocation(in.Zone); err != nil || in.Zone == "" {
		return Plan{}, ErrBad
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM safety_plans WHERE group_id = ? AND subject = ? AND removed_at IS NULL`, a.GroupID, subject).Scan(&n); err != nil {
		return Plan{}, err
	}
	if n >= maxPlans {
		return Plan{}, ErrBad
	}
	now := s.now()
	id := ids.New("sfp", now)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO safety_plans (id, group_id, subject, set_by, label, days, start_min, end_min, zone, grace_min, escalate_min, practice, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, a.GroupID, subject, me, label, joinDays(in.Days), in.StartMin, in.EndMin, in.Zone, in.GraceMin, in.EscalateMin, b(in.Practice), stamp(now)); err != nil {
		return Plan{}, err
	}
	return s.plan(ctx, id)
}

func (s *Service) plan(ctx context.Context, id string) (Plan, error) {
	ps, err := s.queryPlans(ctx, `p.id = ?`, id)
	if err != nil || len(ps) == 0 {
		if err == nil {
			err = ErrNotFound
		}
		return Plan{}, err
	}
	return ps[0], nil
}

func (s *Service) queryPlans(ctx context.Context, where string, args ...any) ([]Plan, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, sm.display_name, p.subject, bm.display_name, p.set_by, p.label, p.days, p.start_min, p.end_min, p.zone, p.grace_min, p.escalate_min, p.practice
		FROM safety_plans p JOIN memberships sm ON sm.id = p.subject JOIN memberships bm ON bm.id = p.set_by WHERE p.removed_at IS NULL AND `+where+` ORDER BY p.start_min, p.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Plan{}
	for rows.Next() {
		var p Plan
		var days string
		var pr int
		if err := rows.Scan(&p.ID, &p.Subject, &p.SubjectID, &p.SetBy, &p.SetByID, &p.Label, &days, &p.StartMin, &p.EndMin, &p.Zone, &p.GraceMin, &p.EscalateMin, &pr); err != nil {
			return nil, err
		}
		p.Days, p.Practice = splitDays(days), pr == 1
		out = append(out, p)
	}
	return out, rows.Err()
}

// Plans lists the windows that cover me and the ones I set for others, with today's state.
func (s *Service) Plans(ctx context.Context, a records.Actor) ([]Plan, error) {
	if err := s.can(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	ps, err := s.queryPlans(ctx, `p.group_id = ? AND (p.subject = ? OR p.set_by = ?)`, a.GroupID, me, me)
	if err != nil {
		return nil, err
	}
	for i := range ps {
		loc, _ := time.LoadLocation(ps[i].Zone)
		day := s.now().In(loc).Format("2006-01-02")
		_ = s.DB.QueryRowContext(ctx, `SELECT state FROM safety_plan_days WHERE plan_id = ? AND day = ?`, ps[i].ID, day).Scan(&ps[i].Today)
	}
	return ps, nil
}

// RemovePlan ends a window. The person who set it can; so can the subject when they set it themselves.
func (s *Service) RemovePlan(ctx context.Context, a records.Actor, id string) error {
	if err := s.can(ctx, a, "interact"); err != nil {
		return err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE safety_plans SET removed_at = ? WHERE id = ? AND group_id = ? AND set_by = ? AND removed_at IS NULL`, stamp(s.now()), id, a.GroupID, me)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

type dbPlan struct {
	id, group, subject, setBy, label, zone string
	days                                   []int
	start, end, grace, escalate            int
	practice                               bool
}

// Sweep moves every arrival window forward: nudge the subject at the start, mark the day arrived when
// they check in, tell the contacts when the end plus the grace period passes with no check-in, and tell
// the escalation contacts if nobody acknowledged in time. Running it again changes nothing already done.
func (s *Service) Sweep(ctx context.Context) error {
	if err := s.sweepRides(ctx); err != nil {
		return err
	}
	if err := s.sweepJourneys(ctx); err != nil {
		return err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, group_id, subject, set_by, label, zone, days, start_min, end_min, grace_min, escalate_min, practice FROM safety_plans WHERE removed_at IS NULL`)
	if err != nil {
		return err
	}
	var plans []dbPlan
	for rows.Next() {
		var p dbPlan
		var days string
		var pr int
		if err := rows.Scan(&p.id, &p.group, &p.subject, &p.setBy, &p.label, &p.zone, &days, &p.start, &p.end, &p.grace, &p.escalate, &pr); err != nil {
			rows.Close()
			return err
		}
		p.days, p.practice = splitDays(days), pr == 1
		plans = append(plans, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	now := s.now()
	for _, p := range plans {
		loc, err := time.LoadLocation(p.zone)
		if err != nil {
			continue
		}
		local := now.In(loc)
		for back := 1; back >= 0; back-- {
			d := local.AddDate(0, 0, -back)
			if !contains(p.days, int(d.Weekday())) {
				continue
			}
			midnight := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
			if err := s.step(ctx, p, midnight.Format("2006-01-02"), midnight, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func contains(l []int, v int) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Service) step(ctx context.Context, p dbPlan, day string, midnight, now time.Time) error {
	start := midnight.Add(time.Duration(p.start) * time.Minute)
	end := midnight.Add(time.Duration(p.end) * time.Minute)
	missedAt := end.Add(time.Duration(p.grace) * time.Minute)
	if now.Before(start) {
		return nil
	}
	state, alertID, nudged := "", "", ""
	err := s.DB.QueryRowContext(ctx, `SELECT state, alert_id, nudged_at FROM safety_plan_days WHERE plan_id = ? AND day = ?`, p.id, day).Scan(&state, &alertID, &nudged)
	if errors.Is(err, sql.ErrNoRows) {
		state = DayWaiting
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO safety_plan_days (plan_id, day, state) VALUES (?, ?, ?)`, p.id, day, state); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if state == DayArrived || state == DayEscalated {
		return nil
	}
	set := func(st, alert string) error {
		resolved := ""
		if st == DayArrived {
			resolved = stamp(now)
		}
		_, err := s.DB.ExecContext(ctx, `UPDATE safety_plan_days SET state = ?, alert_id = CASE WHEN ? <> '' THEN ? ELSE alert_id END, resolved_at = CASE WHEN ? <> '' THEN ? ELSE resolved_at END WHERE plan_id = ? AND day = ?`, st, alert, alert, resolved, resolved, p.id, day)
		return err
	}
	if state == DayWaiting || state == DayNudged {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM safety_checkins WHERE membership_id = ? AND practice = ? AND at >= ?`, p.subject, b(p.practice), stamp(start)).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return set(DayArrived, "")
		}
		if state == DayWaiting && now.Before(end) {
			if !p.practice && s.Notify != nil {
				if acc, _, err := s.account(ctx, p.group, p.subject); err == nil {
					_, _, _ = s.Notify.Notify(ctx, notify.Notice{GroupID: p.group, AccountID: acc, Category: "safety", RecordRef: p.id, Priority: notify.Normal})
				}
			}
			if _, err := s.DB.ExecContext(ctx, `UPDATE safety_plan_days SET nudged_at = ? WHERE plan_id = ? AND day = ?`, stamp(now), p.id, day); err != nil {
				return err
			}
			return set(DayNudged, "")
		}
		if now.Before(missedAt) {
			return nil
		}
		all, err := s.contactsOf(ctx, p.group, p.subject)
		if err != nil {
			return err
		}
		who := []Contact{}
		for _, c := range all {
			if c.Role == RolePrimary {
				who = append(who, c)
			}
		}
		if p.setBy != p.subject && !hasContact(who, p.setBy) {
			if _, name, err := s.account(ctx, p.group, p.setBy); err == nil {
				who = append(who, Contact{MembershipID: p.setBy, Name: name, Role: RolePrimary})
			}
		}
		alert, err := s.raise(ctx, p.group, p.subject, AlertMissedArrival, p.id, p.practice, notify.Important, who)
		if err != nil {
			return err
		}
		return set(DayMissed, alert)
	}
	// missed: a late check-in ends the escalation; otherwise escalate when nobody acknowledged in time.
	if state == DayMissed {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM safety_checkins WHERE membership_id = ? AND practice = ? AND at >= ?`, p.subject, b(p.practice), stamp(start)).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return set(DayArrived, "")
		}
	}
	if state == DayMissed && p.escalate > 0 && !now.Before(missedAt.Add(time.Duration(p.escalate)*time.Minute)) {
		var acked int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM safety_alert_recipients WHERE alert_id = ? AND acknowledged_at <> ''`, alertID).Scan(&acked); err != nil {
			return err
		}
		if acked > 0 {
			return nil
		}
		all, err := s.contactsOf(ctx, p.group, p.subject)
		if err != nil {
			return err
		}
		who := []Contact{}
		for _, c := range all {
			if c.Role == RoleEscalation {
				who = append(who, c)
			}
		}
		if len(who) > 0 {
			if err := s.tell(ctx, p.group, alertID, p.practice, notify.Urgent, who); err != nil {
				return err
			}
		}
		return set(DayEscalated, "")
	}
	return nil
}

func hasContact(l []Contact, id string) bool {
	for _, c := range l {
		if c.MembershipID == id {
			return true
		}
	}
	return false
}

// Job names for the sweep.
const (
	JobKind = "safety.sweep"
	JobKey  = "safety:sweep"
)

// Register adds the sweep handler. Call it before the engine's loop starts.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(JobKind, func(ctx context.Context, r jobs.Run) error { return s.Sweep(ctx) })
}

// EnsureSource keeps the sweep running every five minutes. Missed runs collapse into one.
func (s *Service) EnsureSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: JobKey, Kind: JobKind, Start: "2026-01-01T00:00:00", Zone: "UTC", Rule: "FREQ=DAILY;BYHOUR=0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23;BYMINUTE=0,5,10,15,20,25,30,35,40,45,50,55", CatchUp: jobs.RunOnce, Grace: 10 * time.Minute})
}
