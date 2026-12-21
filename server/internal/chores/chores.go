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
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// Area is the permission area, shared with tasks (a chore is a task).
const Area = tasks.Family

// JobKind names the occurrence handler registered with the jobs engine.
const JobKind = "chores.occur"

// Assignment modes (06W). Rotating and random need the rotation engine and are
// refused until it exists, rather than accepted and then ignored.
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
	ID         string      `json:"id"`
	ChoreID    string      `json:"choreId"`
	Title      string      `json:"title"`
	Key        string      `json:"key"`
	Assignee   string      `json:"assignee,omitempty"`
	Status     string      `json:"status"`
	StartsAt   string      `json:"startsAt"`
	DueAt      string      `json:"dueAt"`
	OpensAt    string      `json:"opensAt"`
	Completion *Completion `json:"completion,omitempty"`
	History    []Entry     `json:"history,omitempty"`
}

// Service runs chores.
type Service struct {
	DB    *sql.DB
	Tasks *tasks.Service
	Jobs  *jobs.Engine
	Allow records.Authorize
	Now   func() time.Time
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
	switch in.Mode {
	case ModeFixed, ModeIndividual, ModeShared, ModeCollaborative, ModeOpen:
	case ModeRotating, ModeRandom:
		return fmt.Errorf("%w: rotating and random assignment are still being built", ErrBad)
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
	members, _ := json.Marshal(nonNil(in.Members))
	now := ts(s.now())
	_, err = s.DB.ExecContext(ctx, `INSERT INTO chore_settings (chore_id, group_id, mode, members, zone, start, rule, opens_before_min, due_after_min, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (chore_id) DO UPDATE SET mode = excluded.mode, members = excluded.members, zone = excluded.zone, start = excluded.start,
		  rule = excluded.rule, opens_before_min = excluded.opens_before_min, due_after_min = excluded.due_after_min, retired_at = NULL, updated_at = excluded.updated_at`,
		taskID, a.GroupID, in.Mode, string(members), in.Zone, strings.TrimSpace(in.Start), strings.TrimSpace(in.Rule), in.OpensBeforeMin, in.DueAfterMin, me, now, now)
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
	var members string
	var retired sql.NullString
	err := q.QueryRowContext(ctx, `SELECT chore_id, mode, members, zone, start, rule, opens_before_min, due_after_min, retired_at, updated_at FROM chore_settings WHERE chore_id = ?`, taskID).
		Scan(&in.ChoreID, &in.Mode, &members, &in.Zone, &in.Start, &in.Rule, &in.OpensBeforeMin, &in.DueAfterMin, &retired, &in.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{}, ErrNotFound
	}
	if err != nil {
		return Settings{}, err
	}
	_ = json.Unmarshal([]byte(members), &in.Members)
	in.Members = nonNil(in.Members)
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
	var who []string
	switch set.Mode {
	case ModeFixed:
		who = set.Members[:1]
	case ModeIndividual:
		who = set.Members
	default:
		who = []string{""}
	}
	due := r.Start.Add(time.Duration(set.DueAfterMin) * time.Minute)
	for _, w := range who {
		id := ids.New("co", s.now())
		res, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO chore_occurrences (id, chore_id, group_id, occurrence_key, assignee, starts_at, due_at, status, status_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'open', ?)`, id, set.ChoreID, r.GroupID, r.OccurrenceKey, w, ts(r.Start), ts(due), ts(s.now()))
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
	return nil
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
