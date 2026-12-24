// Package chores runs recurring chores (spec 06W). A chore is a recurring task
// (one record structure, 06T) plus settings kept here: who does it and when it
// is due. The jobs engine makes one occurrence per scheduled time, each keyed
// so a restart or a second server never makes it twice. Completions are kept
// apart from occurrences and guarded by a unique index, so a retry, an offline
// replay or a second device can never complete the same occurrence twice, and
// whoever did the work is the one credited.
package chores

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/pretendgineering/famlogic/server/internal/season"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/rewards"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// Area is the permission area, shared with tasks (a chore is a task).
const Area = tasks.Family

// JobKind names the occurrence handler registered with the jobs engine.
const JobKind = "chores.occur"

// Assignment modes (06W).
const (
	ModeFixed         = "fixed"
	ModeIndividual    = "individual"
	ModeShared        = "shared"
	ModeCollaborative = "collaborative"
	ModeOpen          = "open"
	ModeRandom        = "random"
	ModeRotating      = "rotating"
)

// Occurrence statuses. Skipped, missed and completed are separate states, and
// undoing a completion puts the occurrence back to open.
const (
	StatusOpen      = "open"
	StatusCompleted = "completed"
	StatusSkipped   = "skipped"
	StatusMissed    = "missed"
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that chore is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	// ErrNotYet means the occurrence cannot be done before its window opens.
	ErrNotYet = errors.New("this chore is not open yet")
	// ErrClosed means the occurrence was skipped or missed.
	ErrClosed = errors.New("this chore is no longer open")
	// ErrTaken means someone else already completed it (shared, open and fixed chores).
	ErrTaken = errors.New("someone already did this one")
)

// Settings are a chore's settings as its reader sees them.
type Settings struct {
	ChoreID        string   `json:"choreId"`
	Mode           string   `json:"mode"`
	Members        []string `json:"members"`
	Zone           string   `json:"zone"`
	Start          string   `json:"start"`
	Rule           string   `json:"rule"`
	OpensBeforeMin int      `json:"opensBeforeMinutes"`
	DueAfterMin    int      `json:"dueAfterMinutes"`
	Retired        bool     `json:"retired"`
	UpdatedAt      string   `json:"updatedAt"`
	// Weights say how many turns each member takes per cycle (default 1).
	Weights map[string]int `json:"weights,omitempty"`
	// Advance is "schedule" (the turn passes when an occurrence is made) or
	// "completion" (it passes when the person whose turn it was has done it).
	Advance string `json:"advance"`
	// SkipUnavailable passes over a member who is away on the occurrence's date.
	SkipUnavailable bool `json:"skipUnavailable"`
	// OnlyKinds and ExceptKinds are day profile ids: an occurrence is made only for a person whose own day is
	// one of these kinds, or never for one whose day is. Both empty means every day. Essential chores (animal
	// care, medication) ignore them. An occurrence nobody's day fits is made as skipped, with a note, so it
	// shows to people who manage chores and is not counted as missed.
	OnlyKinds   []string `json:"onlyKinds"`
	ExceptKinds []string `json:"exceptKinds"`
	Essential   bool     `json:"essential"`
	// Bonus is an optional extra for an open chore: it starts at Base stars, grows
	// by Step every EveryMin minutes after the start up to Max, and is locked in
	// when someone claims it. Paying it out needs an adult's approval (rewards).
	BonusBase, BonusStep, BonusEveryMin, BonusMax int
	// FallbackAfterMin hands an unclaimed open chore to the next person in the
	// order after this long (0 never).
	FallbackAfterMin int
	// Stars each performer earns for a completion (0 none). RequiresApproval holds
	// them until an adult with the approve grant verifies the chore.
	// A yearly active range as month-day pairs ("06-01" to "08-31") in the chore's
	// time zone; it may wrap the new year. Both empty means all year.
	SeasonFrom string `json:"seasonFrom"`
	SeasonTo   string `json:"seasonTo"`
	// What the chore weighs in the fairness view: estimated minutes and a weight.
	EffortMin        int  `json:"effortMin"`
	EffortWeight     int  `json:"effortWeight"`
	Stars            int  `json:"stars"`
	RequiresApproval bool `json:"requiresApproval"`
}

// Completion is one counted (or undone) completion.
type Completion struct {
	ID         string   `json:"id"`
	Performers []string `json:"performers"`
	RecordedBy string   `json:"recordedBy"`
	// OnBehalf is true when someone other than the performers recorded it.
	OnBehalf bool   `json:"onBehalf"`
	Note     string `json:"note,omitempty"`
	At       string `json:"at"`
	// BonusStars is the bonus this completion earned (open chores), not yet paid:
	// paying it is an adult's approval in the rewards ledger.
	BonusStars int `json:"bonusStars,omitempty"`
	// Stars each performer earns, and where the pay stands (none, pending, paid,
	// declined) for the stars and for the bonus.
	Stars      int    `json:"stars,omitempty"`
	StarsState string `json:"starsState,omitempty"`
	BonusState string `json:"bonusState,omitempty"`
}

// Entry is one line of an occurrence's history.
type Entry struct {
	At     string `json:"at"`
	By     string `json:"by"`
	Action string `json:"action"`
	Note   string `json:"note,omitempty"`
}

// Occurrence is one scheduled time of a chore.
type Occurrence struct {
	ID       string `json:"id"`
	ChoreID  string `json:"choreId"`
	Title    string `json:"title"`
	Key      string `json:"key"`
	Assignee string `json:"assignee,omitempty"`
	// Mode is how the chore is assigned, and Stars what each performer earns.
	Mode  string `json:"mode"`
	Stars int    `json:"stars,omitempty"`
	// Bonus is the bonus on offer now, or the amount locked in by a claim.
	Bonus int `json:"bonus,omitempty"`
	// AssignedVia is "claim" or "fallback" when the assignee did not come from the settings.
	AssignedVia string `json:"assignedVia,omitempty"`
	// SubstituteFor names whose turn it was when someone else is doing it this time.
	SubstituteFor string      `json:"substituteFor,omitempty"`
	Status        string      `json:"status"`
	StartsAt      string      `json:"startsAt"`
	DueAt         string      `json:"dueAt"`
	OpensAt       string      `json:"opensAt"`
	Completion    *Completion `json:"completion,omitempty"`
	History       []Entry     `json:"history,omitempty"`
	// Note says why an occurrence the system skipped was skipped, so it reads in the list without opening the
	// history. It never names a kind of day.
	Note string `json:"note,omitempty"`
}

// Service runs chores.
type Service struct {
	DB    *sql.DB
	Tasks *tasks.Service
	Jobs  *jobs.Engine
	Allow records.Authorize
	// Rewards pays stars for completions. Nil turns paying off.
	Rewards *rewards.Service
	// Done is told after a completion is saved, once for each performer, and Undone after it is taken back. A failure
	// in either never stops the completion or the undo.
	Done   func(ctx context.Context, group, member, choreID, completionID string, at time.Time) error
	Undone func(ctx context.Context, completionID string) error
	Now    func() time.Time
	// Kind says which kind of day (a day profile id) a date is for a person, or "" when none applies. Nil
	// means none ever does, so a chore limited to some kinds of day is never made.
	Kind func(ctx context.Context, group, subject, date string) (string, string, error)
	// Zone is a person's home time zone, used to work out their today; nil means UTC.
	Zone func(ctx context.Context, group, member string) string
}

// Actor is who is acting, in one group.
type Actor = records.Actor

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func (s *Service) membership(ctx context.Context, a Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (s *Service) may(ctx context.Context, a Actor, action string) (bool, error) {
	return s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
}

// Register adds the occurrence handler to the jobs engine.
func (s *Service) Register() { s.Jobs.Register(JobKind, s.handle) }

func sourceKey(choreID string) string { return "chore:" + choreID }

// check validates the settings a person sent.
func (in Settings) check() error {
	if (in.SeasonFrom == "") != (in.SeasonTo == "") || (in.SeasonFrom != "" && (!validMD(in.SeasonFrom) || !validMD(in.SeasonTo))) {
		return fmt.Errorf("%w: give both ends of the season as month-day, such as 06-01 and 08-31", ErrBad)
	}
	if in.EffortMin < 0 || in.EffortMin > 1440 || in.EffortWeight < 1 || in.EffortWeight > 10 {
		return fmt.Errorf("%w: effort is 0 to 1440 minutes and a weight of 1 to 10", ErrBad)
	}
	switch in.Mode {
	case ModeFixed, ModeIndividual, ModeShared, ModeCollaborative, ModeOpen:
	case ModeRotating, ModeRandom:
		if len(in.Members) == 0 {
			return fmt.Errorf("%w: choose who is in the rotation", ErrBad)
		}
	default:
		return fmt.Errorf("%w: pick fixed, individual, shared, collaborative or open", ErrBad)
	}
	seen := map[string]bool{}
	for _, m := range in.Members {
		if m == "" || seen[m] {
			return fmt.Errorf("%w: each person can be listed once", ErrBad)
		}
		seen[m] = true
	}
	if in.Mode == ModeFixed && len(in.Members) != 1 {
		return fmt.Errorf("%w: a fixed chore belongs to exactly one person", ErrBad)
	}
	if in.Mode == ModeIndividual && len(in.Members) == 0 {
		return fmt.Errorf("%w: choose who does their own copy", ErrBad)
	}
	if in.Stars < 0 || in.Stars > 1000 {
		return fmt.Errorf("%w: a chore pays 0 to 1000 stars", ErrBad)
	}
	for _, v := range []int{in.BonusBase, in.BonusStep, in.BonusEveryMin, in.BonusMax} {
		if v < 0 || v > 10000 {
			return fmt.Errorf("%w: a bonus is 0 to 10000 stars", ErrBad)
		}
	}
	if in.BonusStep > 0 && in.BonusEveryMin == 0 {
		return fmt.Errorf("%w: say how often the bonus grows", ErrBad)
	}
	if in.BonusMax != 0 && in.BonusMax < in.BonusBase {
		return fmt.Errorf("%w: the most it can reach is below where it starts", ErrBad)
	}
	if (in.BonusBase|in.BonusStep|in.BonusMax) > 0 && in.Mode != ModeOpen {
		return fmt.Errorf("%w: only an open chore can carry a bonus", ErrBad)
	}
	if in.FallbackAfterMin != 0 && (in.Mode != ModeOpen || len(in.Members) == 0 || in.FallbackAfterMin < 1 || in.FallbackAfterMin >= in.DueAfterMin) {
		return fmt.Errorf("%w: falling back needs an open chore with named people, and a time before its deadline", ErrBad)
	}
	if in.Advance != "schedule" && in.Advance != "completion" {
		return fmt.Errorf("%w: the turn passes by schedule or by completion", ErrBad)
	}
	for m, w := range in.Weights {
		if !seen[m] || w < 1 || w > 10 {
			return fmt.Errorf("%w: a weight is 1 to 10 and belongs to someone on the chore", ErrBad)
		}
	}
	if strings.TrimSpace(in.Rule) == "" || strings.TrimSpace(in.Start) == "" {
		return fmt.Errorf("%w: a chore needs a start and a repeat rule", ErrBad)
	}
	if _, err := time.LoadLocation(in.Zone); err != nil || in.Zone == "" {
		return fmt.Errorf("%w: the time zone is not one I know", ErrBad)
	}
	if in.OpensBeforeMin < 0 || in.OpensBeforeMin > 30*24*60 || in.DueAfterMin < 1 || in.DueAfterMin > 366*24*60 {
		return fmt.Errorf("%w: the window is out of range", ErrBad)
	}
	if _, err := jobs.ParseRule(in.Rule); err != nil {
		return fmt.Errorf("%w: %v", ErrBad, err)
	}
	return nil
}

// Configure turns a recurring task into a chore, or changes its settings. It
// needs the assign grant (who does what is an adult's call), and everyone named
// must be able to see the task. The task itself keeps the repeat rule, so its
// kind stays derived (06T).
func (s *Service) Configure(ctx context.Context, a Actor, taskID string, in Settings) (Settings, error) {
	if in.DueAfterMin == 0 {
		in.DueAfterMin = 24 * 60
	}
	if in.Zone == "" {
		in.Zone = "UTC"
	}
	if in.Advance == "" {
		in.Advance = "schedule"
	}
	if in.EffortWeight == 0 {
		in.EffortWeight = 1
	}
	if err := in.check(); err != nil {
		return Settings{}, err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return Settings{}, err
	} else if !ok {
		return Settings{}, ErrNotAllowed
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Settings{}, err
	}
	t, err := s.Tasks.Get(ctx, a, taskID)
	if err != nil {
		return Settings{}, err
	}
	if len(t.Items) > 0 {
		return Settings{}, fmt.Errorf("%w: a task with steps is a routine, not a chore", ErrBad)
	}
	if err := s.Tasks.CheckVisible(ctx, a.GroupID, t, me, in.Members); err != nil {
		return Settings{}, err
	}
	// Keep the task's own rule in step so its kind comes out as a chore.
	if t.Recurrence == nil || strings.TrimSpace(t.Recurrence.Rule) != strings.TrimSpace(in.Rule) {
		rec := &tasks.Recurrence{Rule: strings.TrimSpace(in.Rule)}
		if _, err := s.Tasks.Edit(ctx, a, taskID, t.Revision, tasks.EditInput{Recurrence: &rec}, ids.New("chg", s.now())); err != nil {
			return Settings{}, err
		}
	}
	for _, k := range append(append([]string{}, in.OnlyKinds...), in.ExceptKinds...) {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM day_profiles WHERE id = ? AND group_id = ? AND retired_at IS NULL`, k, a.GroupID).Scan(&n); err != nil || n != 1 {
			return Settings{}, fmt.Errorf("%w: that kind of day is not in this group", ErrBad)
		}
	}
	onlyJSON, _ := json.Marshal(nonNil(in.OnlyKinds))
	exceptJSON, _ := json.Marshal(nonNil(in.ExceptKinds))
	members, _ := json.Marshal(nonNil(in.Members))
	weights, _ := json.Marshal(nonNilW(in.Weights))
	skip := 0
	if in.SkipUnavailable {
		skip = 1
	}
	now := ts(s.now())
	_, err = s.DB.ExecContext(ctx, `INSERT INTO chore_settings (chore_id, group_id, mode, members, zone, start, rule, opens_before_min, due_after_min, weights, advance, skip_unavailable, bonus_base, bonus_step, bonus_every_min, bonus_max, fallback_after_min, stars, requires_approval, season_from, season_to, effort_min, effort_weight, only_kinds, except_kinds, essential, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (chore_id) DO UPDATE SET mode = excluded.mode, members = excluded.members, zone = excluded.zone, start = excluded.start,
		  rule = excluded.rule, opens_before_min = excluded.opens_before_min, due_after_min = excluded.due_after_min, weights = excluded.weights,
		  advance = excluded.advance, skip_unavailable = excluded.skip_unavailable, bonus_base = excluded.bonus_base, bonus_step = excluded.bonus_step,
		  bonus_every_min = excluded.bonus_every_min, bonus_max = excluded.bonus_max, fallback_after_min = excluded.fallback_after_min, stars = excluded.stars, requires_approval = excluded.requires_approval, season_from = excluded.season_from, season_to = excluded.season_to, effort_min = excluded.effort_min, effort_weight = excluded.effort_weight, only_kinds = excluded.only_kinds, except_kinds = excluded.except_kinds, essential = excluded.essential, retired_at = NULL, updated_at = excluded.updated_at`,
		taskID, a.GroupID, in.Mode, string(members), in.Zone, strings.TrimSpace(in.Start), strings.TrimSpace(in.Rule), in.OpensBeforeMin, in.DueAfterMin, string(weights), in.Advance, skip, in.BonusBase, in.BonusStep, in.BonusEveryMin, in.BonusMax, in.FallbackAfterMin, in.Stars, boolInt(in.RequiresApproval), in.SeasonFrom, in.SeasonTo, in.EffortMin, in.EffortWeight, string(onlyJSON), string(exceptJSON), boolInt(in.Essential), me, now, now)
	if err != nil {
		return Settings{}, err
	}
	payload, _ := json.Marshal(map[string]string{"choreId": taskID})
	if err := s.Jobs.Put(ctx, jobs.Source{Key: sourceKey(taskID), GroupID: a.GroupID, Kind: JobKind, Start: strings.TrimSpace(in.Start),
		Zone: in.Zone, Rule: strings.TrimSpace(in.Rule), CatchUp: jobs.RunAll, Payload: payload}); err != nil {
		return Settings{}, fmt.Errorf("%w: %v", ErrBad, err)
	}
	return s.Settings(ctx, a, taskID)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nonNilW(in map[string]int) map[string]int {
	if in == nil {
		return map[string]int{}
	}
	return in
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// Settings returns a chore's settings, if the actor can see the task.
func (s *Service) Settings(ctx context.Context, a Actor, taskID string) (Settings, error) {
	if _, err := s.Tasks.Get(ctx, a, taskID); err != nil {
		return Settings{}, err
	}
	return s.load(ctx, s.DB, taskID)
}

type queryer interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

func (s *Service) load(ctx context.Context, q queryer, taskID string) (Settings, error) {
	var in Settings
	var members, weights, onlyK, exceptK string
	var essential int
	var retired sql.NullString
	var skip, reqApproval int
	err := q.QueryRowContext(ctx, `SELECT chore_id, mode, members, zone, start, rule, opens_before_min, due_after_min, retired_at, updated_at, weights, advance, skip_unavailable, bonus_base, bonus_step, bonus_every_min, bonus_max, fallback_after_min, stars, requires_approval, season_from, season_to, effort_min, effort_weight, only_kinds, except_kinds, essential FROM chore_settings WHERE chore_id = ?`, taskID).
		Scan(&in.ChoreID, &in.Mode, &members, &in.Zone, &in.Start, &in.Rule, &in.OpensBeforeMin, &in.DueAfterMin, &retired, &in.UpdatedAt, &weights, &in.Advance, &skip, &in.BonusBase, &in.BonusStep, &in.BonusEveryMin, &in.BonusMax, &in.FallbackAfterMin, &in.Stars, &reqApproval, &in.SeasonFrom, &in.SeasonTo, &in.EffortMin, &in.EffortWeight, &onlyK, &exceptK, &essential)
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{}, ErrNotFound
	}
	if err != nil {
		return Settings{}, err
	}
	_ = json.Unmarshal([]byte(members), &in.Members)
	in.Members = nonNil(in.Members)
	_ = json.Unmarshal([]byte(weights), &in.Weights)
	in.SkipUnavailable = skip == 1
	_ = json.Unmarshal([]byte(onlyK), &in.OnlyKinds)
	_ = json.Unmarshal([]byte(exceptK), &in.ExceptKinds)
	in.OnlyKinds, in.ExceptKinds, in.Essential = nonNil(in.OnlyKinds), nonNil(in.ExceptKinds), essential == 1
	in.RequiresApproval = reqApproval == 1
	in.Retired = retired.Valid
	return in, nil
}

// Retire stops a chore making new occurrences without deleting it or its history
// ("avoid deleting a schedule to pause it", 06W).
func (s *Service) Retire(ctx context.Context, a Actor, taskID string) error {
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return err
	} else if !ok {
		return ErrNotAllowed
	}
	if _, err := s.Tasks.Get(ctx, a, taskID); err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE chore_settings SET retired_at = ?, updated_at = ? WHERE chore_id = ? AND retired_at IS NULL`, ts(s.now()), ts(s.now()), taskID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.load(ctx, s.DB, taskID); err != nil {
			return err
		}
		return nil // already retired
	}
	return s.Jobs.SetEnabled(ctx, sourceKey(taskID), false)
}

// MakeNow makes the occurrence for a chore at a start time in its own zone's wall clock, without
// waiting for the schedule. The demo family uses it, because a demo holds scheduled work back and
// would otherwise show no chores. It is safe to call twice for the same time.
func (s *Service) MakeNow(ctx context.Context, groupID, choreID string, start time.Time) error {
	payload, err := json.Marshal(map[string]string{"choreId": choreID})
	if err != nil {
		return err
	}
	return s.handle(ctx, jobs.Run{SourceKey: sourceKey(choreID), OccurrenceKey: start.Format("2006-01-02T15:04:05"), Kind: JobKind, GroupID: groupID, Start: start, Payload: payload})
}

// handle makes the occurrence rows for one scheduled time. It may be called
// again for the same run, so every insert ignores what already exists.
func (s *Service) handle(ctx context.Context, r jobs.Run) error {
	var p struct {
		ChoreID string `json:"choreId"`
	}
	if err := json.Unmarshal(r.Payload, &p); err != nil || p.ChoreID == "" {
		return nil
	}
	set, err := s.load(ctx, s.DB, p.ChoreID)
	if errors.Is(err, ErrNotFound) || (err == nil && set.Retired) {
		return nil
	}
	if err != nil {
		return err
	}
	var gone sql.NullString
	if err := s.DB.QueryRowContext(ctx, `SELECT deleted_at FROM records WHERE id = ?`, p.ChoreID).Scan(&gone); err != nil || gone.Valid {
		return nil // deleted or missing: no new work for a chore in the bin
	}
	if !InSeason(set.SeasonFrom, set.SeasonTo, r.OccurrenceKey) {
		return s.Sweep(ctx) // out of season: nothing is made, and what exists keeps its history
	}
	due := r.Start.Add(time.Duration(set.DueAfterMin) * time.Minute)
	if set.Mode == ModeRotating || set.Mode == ModeRandom {
		if err := s.handleRotating(ctx, set, r, due); err != nil {
			return err
		}
		return s.Sweep(ctx)
	}
	var who []string
	switch set.Mode {
	case ModeFixed:
		who = set.Members[:1]
	case ModeIndividual:
		who = set.Members
	default:
		who = []string{""}
	}
	for _, w := range who {
		id := ids.New("co", s.now())
		rot := ""
		if set.Mode == ModeFixed {
			var sub string
			if err := s.DB.QueryRowContext(ctx, `SELECT member_id FROM chore_substitutes WHERE chore_id = ? AND occurrence_key = ?`, set.ChoreID, r.OccurrenceKey).Scan(&sub); err == nil {
				rot, w = w, sub
			}
		}
		if !s.dayFits(ctx, r.GroupID, set, w, dateOf(r.OccurrenceKey)) {
			if err := s.makeSkipped(ctx, s.DB, set, r.GroupID, r.OccurrenceKey, w, r.Start, due, 0, 0); err != nil {
				return err
			}
			continue
		}
		res, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO chore_occurrences (id, chore_id, group_id, occurrence_key, assignee, starts_at, due_at, status, status_at, rot_member)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'open', ?, ?)`, id, set.ChoreID, r.GroupID, r.OccurrenceKey, w, ts(r.Start), ts(due), ts(s.now()), rot)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			if err := s.note(ctx, s.DB, id, "system", "created", ""); err != nil {
				return err
			}
		}
	}
	return s.Sweep(ctx)
}

type execer interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

func (s *Service) note(ctx context.Context, x execer, occ, by, action, text string) error {
	_, err := x.ExecContext(ctx, `INSERT INTO chore_history (occurrence_id, seq, at, by, action, note)
		VALUES (?, COALESCE((SELECT MAX(seq) FROM chore_history WHERE occurrence_id = ?), 0) + 1, ?, ?, ?, ?)`,
		occ, occ, ts(s.now()), by, action, text)
	return err
}

// Sweep marks every open occurrence whose deadline has passed as missed. It is
// idempotent, so it can run from the job handler, from a timer and from a read.
func (s *Service) Sweep(ctx context.Context) error {
	now := ts(s.now())
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM chore_occurrences WHERE status = 'open' AND due_at <= ?`, now)
	if err != nil {
		return err
	}
	var due []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		due = append(due, id)
	}
	rows.Close()
	for _, id := range due {
		res, err := s.DB.ExecContext(ctx, `UPDATE chore_occurrences SET status = 'missed', status_at = ? WHERE id = ? AND status = 'open' AND due_at <= ?`, now, id, now)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			if err := s.note(ctx, s.DB, id, "system", "missed", ""); err != nil {
				return err
			}
		}
	}
	if err := s.expireTrades(ctx); err != nil {
		return err
	}
	return s.fallbacks(ctx)
}

// Loop sweeps for missed occurrences every interval until ctx ends. The sweep
// is also done on every read and after every occurrence is made, so the timer
// only keeps stored states current when nobody is looking.
func (s *Service) Loop(ctx context.Context, every time.Duration, report func(error)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Sweep(ctx); err != nil && ctx.Err() == nil && report != nil {
				report(err)
			}
		}
	}
}

// validMD reports whether s is a month-day such as "06-01". 29 February is fine.
func validMD(s string) bool { return season.Valid(s) }

// InSeason reports whether a local date (or wall-clock key starting with one,
// "2026-12-20T09:00:00") falls in the yearly range from..to, both as month-day
// and both inclusive. The range may wrap the new year, as 11-01 to 02-28 does.
// No range means all year. Seasonal maintenance jobs use the same rule.
func InSeason(from, to, date string) bool { return season.In(from, to, date) }
