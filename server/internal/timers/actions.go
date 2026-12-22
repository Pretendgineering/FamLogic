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

// manage loads a timer for an action that needs the manage level.
func (s *Service) manage(ctx context.Context, a records.Actor, id string) (Timer, string, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return Timer{}, "", err
	}
	if err := s.Sweep(ctx); err != nil {
		return Timer{}, "", err
	}
	t, err := s.get(ctx, a, me, id)
	if err != nil {
		return t, me, err
	}
	for _, c := range t.Can {
		if c == "manage" {
			return t, me, nil
		}
	}
	return t, me, ErrNotAllowed
}

// Act starts, pauses, resumes, resets or cancels a timer or stopwatch. A repeat
// of the same action is harmless: starting what already runs changes nothing.
func (s *Service) Act(ctx context.Context, a records.Actor, id, action string) (Timer, error) {
	t, me, err := s.manage(ctx, a, id)
	if err != nil {
		return t, err
	}
	now := s.now()
	set := func(q string, args ...any) error {
		_, err := s.DB.ExecContext(ctx, `UPDATE timers SET `+q+`, updated_at = ? WHERE id = ?`, append(args, ts(now), id)...)
		return err
	}
	switch action {
	case "start":
		switch t.State {
		case Running:
			return t, nil
		case Idle, Done:
			if t.Kind == "timer" {
				err = set(`state = 'running', started_at = ?, ends_at = ?, remaining_secs = ?, finished_at = '', paused_by_tool = 0`, ts(now), ts(now.Add(time.Duration(t.DurationSecs)*time.Second)), t.DurationSecs)
			} else {
				err = set(`state = 'running', started_at = ?, elapsed_ms = 0, finished_at = '', paused_by_tool = 0`, ts(now))
				if err == nil {
					_, err = s.DB.ExecContext(ctx, `DELETE FROM stopwatch_laps WHERE timer_id = ?`, id)
				}
			}
		default:
			return t, ErrState
		}
	case "pause":
		switch t.State {
		case Paused:
			return t, nil
		case Running:
			err = s.pause(ctx, t, now, 0)
		default:
			return t, ErrState
		}
	case "resume":
		switch t.State {
		case Running:
			return t, nil
		case Paused:
			err = s.resume(ctx, t, now)
		default:
			return t, ErrState
		}
	case "reset":
		if t.Kind == "timer" {
			err = set(`state = 'idle', started_at = '', ends_at = '', remaining_secs = ?, finished_at = '', paused_by_tool = 0`, t.DurationSecs)
		} else {
			err = set(`state = 'idle', started_at = '', elapsed_ms = 0, finished_at = '', paused_by_tool = 0`)
			if err == nil {
				_, err = s.DB.ExecContext(ctx, `DELETE FROM stopwatch_laps WHERE timer_id = ?`, id)
			}
		}
	case "cancel":
		if t.State == Cancelled {
			return t, nil
		}
		err = set(`state = 'cancelled', finished_at = ?`, ts(now))
	default:
		return t, fmt.Errorf("%w: start, pause, resume, reset or cancel", ErrBad)
	}
	if err != nil {
		return t, err
	}
	return s.get(ctx, a, me, id)
}

func (s *Service) pause(ctx context.Context, t Timer, now time.Time, byTool int) error {
	if t.Kind == "timer" {
		end, _ := time.Parse(time.RFC3339Nano, t.EndsAt)
		left := int(end.Sub(now).Round(time.Second) / time.Second)
		if left < 0 {
			left = 0
		}
		_, err := s.DB.ExecContext(ctx, `UPDATE timers SET state = 'paused', remaining_secs = ?, ends_at = '', paused_by_tool = ?, updated_at = ? WHERE id = ?`, left, byTool, ts(now), t.ID)
		return err
	}
	start, _ := time.Parse(time.RFC3339Nano, t.StartedAt)
	_, err := s.DB.ExecContext(ctx, `UPDATE timers SET state = 'paused', elapsed_ms = ?, started_at = '', paused_by_tool = ?, updated_at = ? WHERE id = ?`, t.ElapsedMs+now.Sub(start).Milliseconds(), byTool, ts(now), t.ID)
	return err
}

func (s *Service) resume(ctx context.Context, t Timer, now time.Time) error {
	if t.Kind == "timer" {
		_, err := s.DB.ExecContext(ctx, `UPDATE timers SET state = 'running', started_at = ?, ends_at = ?, paused_by_tool = 0, updated_at = ? WHERE id = ?`, ts(now), ts(now.Add(time.Duration(t.RemainingSecs)*time.Second)), ts(now), t.ID)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE timers SET state = 'running', started_at = ?, paused_by_tool = 0, updated_at = ? WHERE id = ?`, ts(now), ts(now), t.ID)
	return err
}

// Lap records a lap on a running stopwatch.
func (s *Service) Lap(ctx context.Context, a records.Actor, id string) (Timer, error) {
	t, me, err := s.manage(ctx, a, id)
	if err != nil {
		return t, err
	}
	if t.Kind != "stopwatch" || t.State != Running {
		return t, ErrState
	}
	start, _ := time.Parse(time.RFC3339Nano, t.StartedAt)
	total := t.ElapsedMs + s.now().Sub(start).Milliseconds()
	var last int64
	n := len(t.Laps) + 1
	if len(t.Laps) > 0 {
		last = t.Laps[len(t.Laps)-1].AtMs
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO stopwatch_laps (timer_id, n, at_ms, split_ms) VALUES (?, ?, ?, ?)`, id, n, total, total-last); err != nil {
		return t, err
	}
	return s.get(ctx, a, me, id)
}

// Result is a saved stopwatch result.
type Result struct {
	ID      string `json:"id"`
	TimerID string `json:"timerId"`
	Note    string `json:"note,omitempty"`
	TotalMs int64  `json:"totalMs"`
	Laps    []Lap  `json:"laps"`
	SavedAt string `json:"savedAt"`
}

// SaveResult keeps a stopwatch's time and laps. A running stopwatch is paused first.
func (s *Service) SaveResult(ctx context.Context, a records.Actor, id, note string) (Result, error) {
	t, _, err := s.manage(ctx, a, id)
	if err != nil {
		return Result{}, err
	}
	if t.Kind != "stopwatch" || t.State == Idle {
		return Result{}, ErrState
	}
	if len(note) > 200 {
		return Result{}, fmt.Errorf("%w: keep the note under 200 characters", ErrBad)
	}
	total := t.ElapsedMs
	if t.State == Running {
		start, _ := time.Parse(time.RFC3339Nano, t.StartedAt)
		total += s.now().Sub(start).Milliseconds()
	}
	laps, _ := json.Marshal(t.Laps)
	if t.Laps == nil {
		laps = []byte("[]")
	}
	me, _ := s.gate(ctx, a)
	r := Result{ID: ids.New("tr", s.now()), TimerID: id, Note: strings.TrimSpace(note), TotalMs: total, Laps: t.Laps, SavedAt: ts(s.now())}
	if r.Laps == nil {
		r.Laps = []Lap{}
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO timer_results (id, timer_id, group_id, saved_by, note, total_ms, laps, saved_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, id, a.GroupID, me, r.Note, total, string(laps), r.SavedAt)
	return r, err
}

// Results lists the saved results of a stopwatch I may see.
func (s *Service) Results(ctx context.Context, a records.Actor, id string) ([]Result, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return nil, err
	}
	if _, err := s.get(ctx, a, me, id); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, timer_id, note, total_ms, laps, saved_at FROM timer_results WHERE timer_id = ? ORDER BY saved_at DESC, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Result{}
	for rows.Next() {
		var r Result
		var laps string
		if err := rows.Scan(&r.ID, &r.TimerID, &r.Note, &r.TotalMs, &laps, &r.SavedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(laps), &r.Laps)
		if r.Laps == nil {
			r.Laps = []Lap{}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Share gives a person view or manage access to my timer, or takes it away
// with level "". Only the owner shares.
func (s *Service) Share(ctx context.Context, a records.Actor, id, member, level string) error {
	me, err := s.gate(ctx, a)
	if err != nil {
		return err
	}
	t, err := s.get(ctx, a, me, id)
	if err != nil {
		return err
	}
	if t.OwnerID != me {
		return ErrNotAllowed
	}
	if level != "" && level != "view" && level != "manage" {
		return fmt.Errorf("%w: share to view or to manage", ErrBad)
	}
	if member == me {
		return fmt.Errorf("%w: it is already yours", ErrBad)
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, member, a.GroupID).Scan(&n); err != nil || n != 1 {
		return ErrNotFound
	}
	if level == "" {
		_, err = s.DB.ExecContext(ctx, `DELETE FROM timer_shares WHERE timer_id = ? AND membership_id = ?`, id, member)
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO timer_shares (timer_id, membership_id, level) VALUES (?, ?, ?) ON CONFLICT (timer_id, membership_id) DO UPDATE SET level = excluded.level`, id, member, level)
	return err
}

// Preset is a saved duration.
type Preset struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	DurationSecs int    `json:"durationSecs"`
	Sound        string `json:"sound,omitempty"`
}

// Presets lists my saved presets.
func (s *Service) Presets(ctx context.Context, a records.Actor) ([]Preset, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, duration_secs, sound FROM timer_presets WHERE group_id = ? AND owner_id = ? ORDER BY created_at, id`, a.GroupID, me)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Preset{}
	for rows.Next() {
		var p Preset
		if err := rows.Scan(&p.ID, &p.Name, &p.DurationSecs, &p.Sound); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SavePreset keeps a duration under a name.
func (s *Service) SavePreset(ctx context.Context, a records.Actor, name string, secs int, sound string) (Preset, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return Preset{}, err
	}
	if ok, err := s.may(ctx, a, "create_personal"); err != nil {
		return Preset{}, err
	} else if !ok {
		return Preset{}, ErrNotAllowed
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 || secs < 1 || secs > 604800 {
		return Preset{}, fmt.Errorf("%w: a preset needs a name and a time", ErrBad)
	}
	p := Preset{ID: ids.New("tp", s.now()), Name: name, DurationSecs: secs, Sound: sound}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO timer_presets (id, group_id, owner_id, name, duration_secs, sound, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, p.ID, a.GroupID, me, name, secs, sound, ts(s.now()))
	return p, err
}

// DeletePreset removes one of my presets.
func (s *Service) DeletePreset(ctx context.Context, a records.Actor, id string) error {
	me, err := s.gate(ctx, a)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM timer_presets WHERE id = ? AND owner_id = ? AND group_id = ?`, id, me, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	return nil
}

// ToolChanged pauses a group's running timers when the tool is switched off and
// resumes those it paused when it is switched on again. Timers paused by a
// person stay paused, and nothing is duplicated.
func (s *Service) ToolChanged(ctx context.Context, groupID string, enabled bool) error {
	now := s.now()
	if !enabled {
		if err := s.Sweep(ctx); err != nil {
			return err
		}
		rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM timers WHERE group_id = ? AND state = 'running'`, groupID)
		if err != nil {
			return err
		}
		var running []Timer
		for rows.Next() {
			var t Timer
			var targets string
			if err := rows.Scan(&t.ID, &t.OwnerID, &t.Name, &t.Kind, &t.Audience, &t.DurationSecs, &t.Sound, &t.State, &t.StartedAt, &t.EndsAt, &t.RemainingSecs, &t.ElapsedMs, &targets, &t.SourceRef, &t.NextID, &t.FinishedAt); err != nil {
				rows.Close()
				return err
			}
			running = append(running, t)
		}
		rows.Close()
		for _, t := range running {
			if err := s.pause(ctx, t, now, 1); err != nil {
				return err
			}
		}
		return nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM timers WHERE group_id = ? AND state = 'paused' AND paused_by_tool = 1`, groupID)
	if err != nil {
		return err
	}
	var paused []Timer
	for rows.Next() {
		var t Timer
		var targets string
		if err := rows.Scan(&t.ID, &t.OwnerID, &t.Name, &t.Kind, &t.Audience, &t.DurationSecs, &t.Sound, &t.State, &t.StartedAt, &t.EndsAt, &t.RemainingSecs, &t.ElapsedMs, &targets, &t.SourceRef, &t.NextID, &t.FinishedAt); err != nil {
			rows.Close()
			return err
		}
		paused = append(paused, t)
	}
	rows.Close()
	for _, t := range paused {
		if err := s.resume(ctx, t, now); err != nil {
			return err
		}
	}
	return nil
}

var _ = sql.ErrNoRows
var _ = errors.New
