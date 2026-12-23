// Package timers is Timers & Stopwatches (spec Q09). The server holds the truth
// as instants, so any device reads the same state and handing a timer to another
// device needs no restart. Viewing and managing are separate grants. Expiry only
// marks a timer done; it never completes a task, step, chore or check-in.
package timers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area; Tool is the id in the Tools catalog.
const (
	Area = "timers"
	Tool = "timers"
)

// States.
const (
	Idle      = "idle"
	Running   = "running"
	Paused    = "paused"
	Done      = "done"
	Cancelled = "cancelled"
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that timer is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	// ErrOff means the group has switched the tool off.
	ErrOff = errors.New("Timers are switched off for this group.")
	// ErrState means the action does not fit the timer's state.
	ErrState = errors.New("that cannot be done to a timer in this state")
)

// Timer is a timer or stopwatch as a person sees it.
type Timer struct {
	ID            string   `json:"id"`
	OwnerID       string   `json:"ownerId"`
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Audience      string   `json:"audience"`
	DurationSecs  int      `json:"durationSecs"`
	Sound         string   `json:"sound,omitempty"`
	State         string   `json:"state"`
	StartedAt     string   `json:"startedAt,omitempty"`
	EndsAt        string   `json:"endsAt,omitempty"`
	RemainingSecs int      `json:"remainingSecs"`
	ElapsedMs     int64    `json:"elapsedMs"`
	Targets       []string `json:"targets"`
	SourceRef     string   `json:"sourceRef,omitempty"`
	NextID        string   `json:"nextId,omitempty"`
	FinishedAt    string   `json:"finishedAt,omitempty"`
	Laps          []Lap    `json:"laps,omitempty"`
	// Can lists what I may do with it: view, manage, share.
	Can []string `json:"can"`
}

// Lap is one lap of a stopwatch.
type Lap struct {
	N       int   `json:"n"`
	AtMs    int64 `json:"atMs"`
	SplitMs int64 `json:"splitMs"`
}

// Input makes a timer.
type Input struct {
	Name         string
	Kind         string
	DurationSecs int
	Shared       bool
	Sound        string
	Targets      []string
	SourceRef    string
	NextID       string
}

// Service runs timers.
type Service struct {
	DB    *sql.DB
	Allow records.Authorize
	// Enabled says whether the group has the tool on. Nil means always on.
	Enabled func(ctx context.Context, groupID, toolID string) (bool, error)
	// OnExpire is told when a timer ends, to alert its targets. Optional.
	OnExpire func(ctx context.Context, t Timer) error
	Now      func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func (s *Service) may(ctx context.Context, a records.Actor, action string) (bool, error) {
	return s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
}

func (s *Service) gate(ctx context.Context, a records.Actor) (string, error) {
	if s.Enabled != nil {
		on, err := s.Enabled(ctx, a.GroupID, Tool)
		if err != nil {
			return "", err
		}
		if !on {
			return "", ErrOff
		}
	}
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (in Input) check() error {
	if n := strings.TrimSpace(in.Name); n == "" || len(n) > 80 {
		return fmt.Errorf("%w: give it a name of up to 80 characters", ErrBad)
	}
	switch in.Kind {
	case "timer":
		if in.DurationSecs < 1 || in.DurationSecs > 604800 {
			return fmt.Errorf("%w: a timer runs from a second to a week", ErrBad)
		}
	case "stopwatch":
		if in.DurationSecs != 0 || in.NextID != "" {
			return fmt.Errorf("%w: a stopwatch has no duration and no next timer", ErrBad)
		}
	default:
		return fmt.Errorf("%w: it is a timer or a stopwatch", ErrBad)
	}
	if len(in.Targets) > 50 || len(in.SourceRef) > 200 || len(in.Sound) > 40 {
		return fmt.Errorf("%w: too much to keep", ErrBad)
	}
	return nil
}

// Create makes an idle timer or stopwatch. Personal ones need create_personal,
// shared ones create_shared.
func (s *Service) Create(ctx context.Context, a records.Actor, in Input) (Timer, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return Timer{}, err
	}
	need := "create_personal"
	if in.Shared {
		need = "create_shared"
	}
	if ok, err := s.may(ctx, a, need); err != nil {
		return Timer{}, err
	} else if !ok {
		return Timer{}, ErrNotAllowed
	}
	in.Name = strings.TrimSpace(in.Name)
	if err := in.check(); err != nil {
		return Timer{}, err
	}
	if in.NextID != "" {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM timers WHERE id = ? AND group_id = ? AND owner_id = ? AND kind = 'timer'`, in.NextID, a.GroupID, me).Scan(&n); err != nil || n != 1 {
			return Timer{}, fmt.Errorf("%w: the next timer must be one of your own timers", ErrBad)
		}
	}
	aud := "private"
	if in.Shared {
		aud = "group"
	}
	targets, _ := json.Marshal(in.Targets)
	if in.Targets == nil {
		targets = []byte("[]")
	}
	id := ids.New("tm", s.now())
	now := ts(s.now())
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO timers (id, group_id, owner_id, name, kind, audience, duration_secs, sound, state, remaining_secs, targets, source_ref, next_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'idle', ?, ?, ?, ?, ?, ?)`, id, a.GroupID, me, in.Name, in.Kind, aud, in.DurationSecs, in.Sound, in.DurationSecs, string(targets), in.SourceRef, in.NextID, now, now); err != nil {
		return Timer{}, err
	}
	return s.get(ctx, a, me, id)
}

// level is what a member may do with a timer: "", "view", "manage".
func (s *Service) level(ctx context.Context, a records.Actor, me string, owner, audience, id string) (string, error) {
	if owner == me {
		return "manage", nil
	}
	var lv string
	err := s.DB.QueryRowContext(ctx, `SELECT level FROM timer_shares WHERE timer_id = ? AND membership_id = ?`, id, me).Scan(&lv)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if lv == "manage" {
		return "manage", nil
	}
	if audience == "group" {
		if ok, err := s.may(ctx, a, "edit_shared"); err != nil {
			return "", err
		} else if ok {
			return "manage", nil
		}
	}
	if lv == "view" {
		return "view", nil
	}
	if audience == "group" {
		if ok, err := s.may(ctx, a, "view"); err != nil {
			return "", err
		} else if ok {
			return "view", nil
		}
	}
	return "", nil
}

const cols = `id, owner_id, name, kind, audience, duration_secs, sound, state, started_at, ends_at, remaining_secs, elapsed_ms, targets, source_ref, next_id, finished_at`

func (s *Service) scan(ctx context.Context, a records.Actor, me string, row interface{ Scan(...any) error }) (Timer, error) {
	var t Timer
	var targets string
	if err := row.Scan(&t.ID, &t.OwnerID, &t.Name, &t.Kind, &t.Audience, &t.DurationSecs, &t.Sound, &t.State, &t.StartedAt, &t.EndsAt, &t.RemainingSecs, &t.ElapsedMs, &targets, &t.SourceRef, &t.NextID, &t.FinishedAt); err != nil {
		return t, err
	}
	_ = json.Unmarshal([]byte(targets), &t.Targets)
	if t.Targets == nil {
		t.Targets = []string{}
	}
	lv, err := s.level(ctx, a, me, t.OwnerID, t.Audience, t.ID)
	if err != nil {
		return t, err
	}
	if lv == "" {
		return t, ErrNotFound
	}
	t.Can = []string{"view"}
	if lv == "manage" {
		t.Can = append(t.Can, "manage")
	}
	if t.OwnerID == me {
		t.Can = append(t.Can, "share")
	} else {
		t.SourceRef = "" // a shared timer shows its own name only, never its source
	}
	if t.Kind == "stopwatch" {
		rows, err := s.DB.QueryContext(ctx, `SELECT n, at_ms, split_ms FROM stopwatch_laps WHERE timer_id = ? ORDER BY n`, t.ID)
		if err != nil {
			return t, err
		}
		defer rows.Close()
		for rows.Next() {
			var l Lap
			if err := rows.Scan(&l.N, &l.AtMs, &l.SplitMs); err != nil {
				return t, err
			}
			t.Laps = append(t.Laps, l)
		}
	}
	return t, nil
}

func (s *Service) get(ctx context.Context, a records.Actor, me, id string) (Timer, error) {
	var group string
	if err := s.DB.QueryRowContext(ctx, `SELECT group_id FROM timers WHERE id = ?`, id).Scan(&group); err != nil || group != a.GroupID {
		return Timer{}, ErrNotFound
	}
	return s.scan(ctx, a, me, s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM timers WHERE id = ?`, id))
}

// Sweep ends running timers whose time has come. If one has a next timer, that
// starts at the instant the first ended, so the chain has no gap.
func (s *Service) Sweep(ctx context.Context) error {
	for {
		var id, next, group, owner string
		var ends string
		err := s.DB.QueryRowContext(ctx, `SELECT id, next_id, group_id, owner_id, ends_at FROM timers WHERE state = 'running' AND kind = 'timer' AND ends_at <= ? ORDER BY ends_at LIMIT 1`, ts(s.now())).Scan(&id, &next, &group, &owner, &ends)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		endAt, _ := time.Parse(time.RFC3339Nano, ends)
		if _, err := s.DB.ExecContext(ctx, `UPDATE timers SET state = 'done', finished_at = ?, remaining_secs = 0, updated_at = ? WHERE id = ? AND state = 'running'`, ends, ts(s.now()), id); err != nil {
			return err
		}
		if next != "" {
			if err := s.begin(ctx, next, group, endAt); err != nil {
				return err
			}
		}
		if s.OnExpire != nil {
			if t, err := s.scan(ctx, records.Actor{AccountID: "", GroupID: group}, owner, s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM timers WHERE id = ?`, id)); err == nil || errors.Is(err, ErrNotFound) {
				t.ID = id
				_ = s.OnExpire(ctx, t)
			}
		}
	}
}

// begin starts an idle or done timer from an instant (used for chains).
func (s *Service) begin(ctx context.Context, id, group string, at time.Time) error {
	var dur int
	if err := s.DB.QueryRowContext(ctx, `SELECT duration_secs FROM timers WHERE id = ? AND group_id = ? AND kind = 'timer' AND state IN ('idle', 'done')`, id, group).Scan(&dur); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE timers SET state = 'running', started_at = ?, ends_at = ?, remaining_secs = ?, finished_at = '', updated_at = ? WHERE id = ?`,
		ts(at), ts(at.Add(time.Duration(dur)*time.Second)), dur, ts(s.now()), id)
	return err
}

// List shows my timers and those shared with me or with the group.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Timer, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return nil, err
	}
	if ok, err := s.may(ctx, a, "view"); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotAllowed
	}
	if err := s.Sweep(ctx); err != nil {
		return nil, err
	}
	list := []string{}
	r2, err := s.DB.QueryContext(ctx, `SELECT id FROM timers WHERE group_id = ? AND state <> 'cancelled' ORDER BY created_at, id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	for r2.Next() {
		var id string
		if err := r2.Scan(&id); err != nil {
			r2.Close()
			return nil, err
		}
		list = append(list, id)
	}
	r2.Close()
	out := []Timer{}
	for _, id := range list {
		t, err := s.get(ctx, a, me, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// Get returns one timer I may see.
func (s *Service) Get(ctx context.Context, a records.Actor, id string) (Timer, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return Timer{}, err
	}
	if err := s.Sweep(ctx); err != nil {
		return Timer{}, err
	}
	return s.get(ctx, a, me, id)
}
