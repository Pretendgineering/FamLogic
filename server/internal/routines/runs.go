package routines

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
)

// handle starts a run for each person on the routine at a scheduled time. It may
// be called again for the same run, so every insert ignores what already exists.
func (s *Service) handle(ctx context.Context, r jobs.Run) error {
	var p struct {
		RoutineID string `json:"routineId"`
	}
	if err := json.Unmarshal(r.Payload, &p); err != nil || p.RoutineID == "" {
		return nil
	}
	rt, err := scanRoutine(s.DB.QueryRowContext(ctx, `SELECT `+routineCols+` FROM routines WHERE id = ?`, p.RoutineID))
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (rt.Retired || rt.Kind != KindRoutine)) {
		return nil
	}
	if err != nil {
		return err
	}
	if rt.Steps, err = s.steps(ctx, rt.ID); err != nil {
		return err
	}
	loc := time.UTC
	if l, err := time.LoadLocation(rt.Zone); err == nil && rt.Zone != "" {
		loc = l
	}
	for _, m := range rt.Members {
		if !s.eligible(ctx, r.GroupID, rt, m, r.Start.In(loc)) {
			continue
		}
		if err := s.begin(ctx, r.GroupID, rt, m, r.OccurrenceKey, SourceScheduled, r.Start); err != nil {
			return err
		}
	}
	return s.Sweep(ctx)
}

// eligible says whether a person's run of the routine should begin at that moment: not while they are away (unless the routine is
// essential), and only on the kinds of day the routine follows.
func (s *Service) eligible(ctx context.Context, group string, rt Routine, member string, at time.Time) bool {
	if !rt.Essential && s.Away != nil && s.Away(ctx, group, member, at) {
		return false
	}
	if len(rt.OnlyKinds) > 0 || len(rt.ExceptKinds) > 0 {
		kind := ""
		if s.Kind != nil {
			if k, _, err := s.Kind(ctx, group, member, at.Format("2006-01-02")); err == nil {
				kind = k
			}
		}
		if !rt.followsDay(kind) {
			return false
		}
	}
	return true
}

// ArriveAgainAfter is the least time between two runs started by arriving, so standing at the edge of a place never restarts a routine.
const ArriveAgainAfter = 30 * time.Minute

// Arrived starts, for a person who has just settled at a saved place, each routine set to begin there that is for them. It does not
// start one while they are away (unless it is essential), when it does not follow their kind of day, while a run of it is still going, or
// within half an hour of their last run of it. The run is a one-off, so it never closes or carries over a scheduled run.
func (s *Service) Arrived(ctx context.Context, group, member, place string) error {
	if place == "" {
		return nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+routineCols+` FROM routines WHERE group_id = ? AND starts_on_arriving = ? AND kind = ? AND retired_at IS NULL ORDER BY id`, group, place, KindRoutine)
	if err != nil {
		return err
	}
	var found []Routine
	for rows.Next() {
		rt, err := scanRoutine(rows)
		if err != nil {
			rows.Close()
			return err
		}
		found = append(found, rt)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	now := s.now()
	for _, rt := range found {
		if !contains(rt.Members, member) || !s.eligible(ctx, group, rt, member, now) {
			continue
		}
		var recent int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM routine_runs WHERE routine_id = ? AND member_id = ? AND (closed_at = '' OR started_at > ?)`,
			rt.ID, member, ts(now.Add(-ArriveAgainAfter))).Scan(&recent); err != nil {
			return err
		}
		if recent > 0 {
			continue
		}
		if rt.Steps, err = s.steps(ctx, rt.ID); err != nil {
			return err
		}
		if err := s.begin(ctx, group, rt, member, SourceOnce+":"+ids.New("k", now), SourceOnce, now); err != nil {
			return err
		}
	}
	return nil
}

// begin makes one run with its own copy of the steps. The next scheduled start
// closes the person's earlier run of the same routine.
func (s *Service) begin(ctx context.Context, group string, rt Routine, member, key, source string, at time.Time) error {
	var exists int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM routine_runs WHERE routine_id = ? AND member_id = ? AND run_key = ?`, rt.ID, member, key).Scan(&exists); err != nil || exists > 0 {
		return err
	}
	var prev, prevClosed sql.NullString
	_ = s.DB.QueryRowContext(ctx, `SELECT id, NULLIF(closed_at, '') FROM routine_runs WHERE routine_id = ? AND member_id = ? AND source = 'scheduled' ORDER BY started_at DESC, id DESC LIMIT 1`, rt.ID, member).Scan(&prev, &prevClosed)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if source == SourceScheduled {
		if _, err := tx.ExecContext(ctx, `UPDATE routine_runs SET closed_at = ?, close_reason = 'next_start' WHERE routine_id = ? AND member_id = ? AND source = 'scheduled' AND closed_at = ''`, ts(s.now()), rt.ID, member); err != nil {
			return err
		}
	}
	ends := ""
	if rt.EndsAfterMin > 0 {
		ends = ts(at.Add(time.Duration(rt.EndsAfterMin) * time.Minute))
	}
	id := ids.New("rr", s.now())
	if _, err := tx.ExecContext(ctx, `INSERT INTO routine_runs (id, routine_id, group_id, member_id, run_key, source, title, emoji, started_at, ends_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, rt.ID, group, member, key, source, rt.Title, rt.Emoji, ts(at), ends); err != nil {
		return err
	}
	missed := map[string]bool{}
	var carried []RunStep
	if source == SourceScheduled && prev.Valid {
		rows, err := tx.QueryContext(ctx, `SELECT step_id, text, picture, duration_kind, duration_secs FROM routine_run_steps WHERE run_id = ? AND done_at = '' ORDER BY position`, prev.String)
		if err != nil {
			return err
		}
		for rows.Next() {
			var sid string
			var st RunStep
			if err := rows.Scan(&sid, &st.Text, &st.Picture, &st.DurationKind, &st.DurationSecs); err != nil {
				rows.Close()
				return err
			}
			missed[sid] = true
			st.Carried = true
			carried = append(carried, st)
		}
		rows.Close()
	}
	pos := 0
	current := map[string]bool{}
	for _, st := range rt.Steps {
		current[st.ID] = true
		kind := st.DurationKind
		if kind == "" {
			kind = "none"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO routine_run_steps (run_id, position, step_id, text, picture, duration_kind, duration_secs, missed_before) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, pos, st.ID, st.Text, st.Picture, kind, st.DurationSecs, b2i(missed[st.ID])); err != nil {
			return err
		}
		pos++
	}
	// Optional carryover: steps left undone last time that are no longer in the
	// routine come along at the end, marked as carried.
	if rt.Carryover {
		for _, st := range carried {
			dup := false
			for _, cur := range rt.Steps {
				if cur.Text == st.Text {
					dup = true
				}
			}
			if dup {
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO routine_run_steps (run_id, position, step_id, text, picture, duration_kind, duration_secs, carried, missed_before) VALUES (?, ?, '', ?, ?, ?, ?, 1, 1)`,
				id, pos, st.Text, st.Picture, st.DurationKind, st.DurationSecs); err != nil {
				return err
			}
			pos++
		}
	}
	return tx.Commit()
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Sweep closes runs whose end time has passed. Unfinished steps stay incomplete.
func (s *Service) Sweep(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE routine_runs SET closed_at = ?, close_reason = 'scheduled_end' WHERE closed_at = '' AND ends_at <> '' AND ends_at <= ?`, ts(s.now()), ts(s.now()))
	return err
}

// Start begins a run by hand. A person starts their own with the complete grant;
// starting for someone else needs assign. once marks a run of a routine that is
// not the person's usual one; it changes nothing about the original.
func (s *Service) Start(ctx context.Context, a Actor, routineID, member string, once bool) (Run, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Run{}, err
	}
	if member == "" {
		member = me
	}
	action := "complete"
	if member != me {
		action = "assign"
	}
	if ok, err := s.may(ctx, a, action); err != nil {
		return Run{}, err
	} else if !ok {
		return Run{}, ErrNotAllowed
	}
	rt, err := s.Get(ctx, a, routineID)
	if err != nil {
		return Run{}, err
	}
	if rt.Retired {
		return Run{}, ErrNotFound
	}
	if rt.Kind != KindRoutine {
		return Run{}, fmt.Errorf("%w: a reference is read, not run", ErrBad)
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, member, a.GroupID).Scan(&n); err != nil || n != 1 {
		return Run{}, ErrNotFound
	}
	source := SourceManual
	if once {
		source = SourceOnce
	}
	key := source + ":" + ids.New("k", s.now())
	if err := s.begin(ctx, a.GroupID, rt, member, key, source, s.now()); err != nil {
		return Run{}, err
	}
	var id string
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM routine_runs WHERE routine_id = ? AND member_id = ? AND run_key = ?`, routineID, member, key).Scan(&id); err != nil {
		return Run{}, err
	}
	return s.run(ctx, id)
}

func (s *Service) run(ctx context.Context, id string) (Run, error) {
	var r Run
	err := s.DB.QueryRowContext(ctx, `SELECT id, routine_id, member_id, source, title, emoji, started_at, ends_at, closed_at, close_reason FROM routine_runs WHERE id = ?`, id).
		Scan(&r.ID, &r.RoutineID, &r.MemberID, &r.Source, &r.Title, &r.Emoji, &r.StartedAt, &r.EndsAt, &r.ClosedAt, &r.CloseReason)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	if err != nil {
		return r, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT position, text, picture, duration_kind, duration_secs, extra_secs, carried, missed_before, done_at, done_by FROM routine_run_steps WHERE run_id = ? ORDER BY position`, id)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	r.Steps = []RunStep{}
	done := 0
	for rows.Next() {
		var st RunStep
		var c, m int
		if err := rows.Scan(&st.Position, &st.Text, &st.Picture, &st.DurationKind, &st.DurationSecs, &st.ExtraSecs, &c, &m, &st.DoneAt, &st.DoneBy); err != nil {
			return r, err
		}
		st.Carried, st.MissedBefore = c == 1, m == 1
		if st.DoneAt != "" {
			done++
		}
		r.Steps = append(r.Steps, st)
	}
	r.Complete = len(r.Steps) > 0 && done == len(r.Steps)
	return r, rows.Err()
}

// canSee says whether the actor may read or act on a run: their own, or any with assign.
func (s *Service) access(ctx context.Context, a Actor, runID string, action string) (Run, string, error) {
	if err := s.Sweep(ctx); err != nil {
		return Run{}, "", err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Run{}, "", err
	}
	var group string
	if err := s.DB.QueryRowContext(ctx, `SELECT group_id FROM routine_runs WHERE id = ?`, runID).Scan(&group); err != nil || group != a.GroupID {
		return Run{}, "", ErrNotFound
	}
	r, err := s.run(ctx, runID)
	if err != nil {
		return r, "", err
	}
	need := action
	if r.MemberID != me {
		need = "assign"
	} else if action == "view" {
		need = "view"
	}
	if ok, err := s.may(ctx, a, need); err != nil {
		return r, "", err
	} else if !ok {
		return r, "", ErrNotAllowed
	}
	return r, me, nil
}

// Runs lists runs. Everyone sees their own; all=true needs assign and shows the group's.
func (s *Service) Runs(ctx context.Context, a Actor, all, openOnly bool) ([]Run, error) {
	if err := s.Sweep(ctx); err != nil {
		return nil, err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	need := "view"
	if all {
		need = "assign"
	}
	if ok, err := s.may(ctx, a, need); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotAllowed
	}
	q := `SELECT id FROM routine_runs WHERE group_id = ?`
	args := []any{a.GroupID}
	if !all {
		q += ` AND member_id = ?`
		args = append(args, me)
	}
	if openOnly {
		q += ` AND closed_at = ''`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY started_at DESC, id DESC LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	var idList []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idList = append(idList, id)
	}
	rows.Close()
	out := []Run{}
	for _, id := range idList {
		r, err := s.run(ctx, id)
		if err != nil {
			return nil, err
		}
		if r.Help, err = s.help(ctx, id, true); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// GetRun returns one run with its open help requests.
func (s *Service) GetRun(ctx context.Context, a Actor, id string) (Run, error) {
	r, _, err := s.access(ctx, a, id, "view")
	if err != nil {
		return r, err
	}
	r.Help, err = s.help(ctx, id, true)
	return r, err
}

// CompleteStep ticks a step; doing it again changes nothing. Ticking the last
// step closes the run when the routine ends when done.
func (s *Service) CompleteStep(ctx context.Context, a Actor, runID string, pos int) (Run, error) {
	r, me, err := s.access(ctx, a, runID, "complete")
	if err != nil {
		return r, err
	}
	if r.ClosedAt != "" {
		return r, ErrClosed
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE routine_run_steps SET done_at = ?, done_by = ? WHERE run_id = ? AND position = ? AND done_at = ''`, ts(s.now()), me, runID, pos)
	if err != nil {
		return r, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var c int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM routine_run_steps WHERE run_id = ? AND position = ?`, runID, pos).Scan(&c); err != nil || c == 0 {
			return r, ErrNotFound
		}
	}
	// Answer any open help for a step that is now done.
	if _, err := s.DB.ExecContext(ctx, `UPDATE routine_help SET answered_at = ?, answered_by = ? WHERE run_id = ? AND position = ? AND answered_at = ''`, ts(s.now()), me, runID, pos); err != nil {
		return r, err
	}
	r, err = s.run(ctx, runID)
	if err != nil {
		return r, err
	}
	if r.Complete && s.Done != nil {
		var group string
		if s.DB.QueryRowContext(ctx, `SELECT group_id FROM routines WHERE id = ?`, r.RoutineID).Scan(&group) == nil {
			_ = s.Done(ctx, group, r.MemberID, r.RoutineID, r.ID, s.now())
		}
	}
	var endDone int
	if err := s.DB.QueryRowContext(ctx, `SELECT end_when_done FROM routines WHERE id = ?`, r.RoutineID).Scan(&endDone); err != nil {
		return r, err
	}
	if r.Complete && endDone == 1 {
		if _, err := s.DB.ExecContext(ctx, `UPDATE routine_runs SET closed_at = ?, close_reason = 'all_done' WHERE id = ? AND closed_at = ''`, ts(s.now()), runID); err != nil {
			return r, err
		}
		return s.run(ctx, runID)
	}
	return r, nil
}

// UndoStep unticks a step of an open run.
func (s *Service) UndoStep(ctx context.Context, a Actor, runID string, pos int) (Run, error) {
	r, _, err := s.access(ctx, a, runID, "complete")
	if err != nil {
		return r, err
	}
	if r.ClosedAt != "" {
		return r, ErrClosed
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE routine_run_steps SET done_at = '', done_by = '' WHERE run_id = ? AND position = ?`, runID, pos); err != nil {
		return r, err
	}
	return s.run(ctx, runID)
}

// End closes a run by hand. Unfinished steps stay incomplete, with no penalty.
func (s *Service) End(ctx context.Context, a Actor, runID string) (Run, error) {
	r, _, err := s.access(ctx, a, runID, "complete")
	if err != nil {
		return r, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE routine_runs SET closed_at = ?, close_reason = 'manual' WHERE id = ? AND closed_at = ''`, ts(s.now()), runID); err != nil {
		return r, err
	}
	return s.run(ctx, runID)
}

func (s *Service) help(ctx context.Context, runID string, openOnly bool) ([]Help, error) {
	q := `SELECT id, run_id, position, member_id, kind, created_at, answered_by, answered_at, extra_secs FROM routine_help WHERE run_id = ?`
	if openOnly {
		q += ` AND answered_at = ''`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY created_at, id`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Help
	for rows.Next() {
		var h Help
		if err := rows.Scan(&h.ID, &h.RunID, &h.Position, &h.MemberID, &h.Kind, &h.CreatedAt, &h.AnsweredBy, &h.AnsweredAt, &h.ExtraSecs); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// RequestHelp asks for more time or help on a step. A repeat of an open request
// is the same request. A timer running out never completes or penalises a step.
func (s *Service) RequestHelp(ctx context.Context, a Actor, runID string, pos int, kind string) (Help, error) {
	if kind != "more_time" && kind != "help" {
		return Help{}, fmt.Errorf("%w: ask for more time or for help", ErrBad)
	}
	r, me, err := s.access(ctx, a, runID, "complete")
	if err != nil {
		return Help{}, err
	}
	if r.ClosedAt != "" {
		return Help{}, ErrClosed
	}
	if pos < 0 || pos >= len(r.Steps) || r.Steps[pos].DoneAt != "" {
		return Help{}, ErrNotFound
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO routine_help (id, run_id, position, group_id, member_id, kind, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ids.New("rh", s.now()), runID, pos, a.GroupID, me, kind, ts(s.now())); err != nil {
		return Help{}, err
	}
	var h Help
	err = s.DB.QueryRowContext(ctx, `SELECT id, run_id, position, member_id, kind, created_at, answered_by, answered_at, extra_secs FROM routine_help WHERE run_id = ? AND position = ? AND kind = ? AND answered_at = ''`, runID, pos, kind).
		Scan(&h.ID, &h.RunID, &h.Position, &h.MemberID, &h.Kind, &h.CreatedAt, &h.AnsweredBy, &h.AnsweredAt, &h.ExtraSecs)
	return h, err
}

// OpenHelp lists the help requests waiting for a grown-up, for people with assign.
func (s *Service) OpenHelp(ctx context.Context, a Actor) ([]Help, error) {
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotAllowed
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT h.id, h.run_id, h.position, h.member_id, h.kind, h.created_at, h.answered_by, h.answered_at, h.extra_secs
		FROM routine_help h JOIN routine_runs r ON r.id = h.run_id WHERE h.group_id = ? AND h.answered_at = '' AND r.closed_at = '' ORDER BY h.created_at, h.id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Help{}
	for rows.Next() {
		var h Help
		if err := rows.Scan(&h.ID, &h.RunID, &h.Position, &h.MemberID, &h.Kind, &h.CreatedAt, &h.AnsweredBy, &h.AnsweredAt, &h.ExtraSecs); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// AnswerHelp answers a request. Extra time adds to the step's allowance.
func (s *Service) AnswerHelp(ctx context.Context, a Actor, id string, extraSecs int) (Help, error) {
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return Help{}, err
	} else if !ok {
		return Help{}, ErrNotAllowed
	}
	if extraSecs < 0 || extraSecs > 3600 {
		return Help{}, fmt.Errorf("%w: extra time is up to an hour", ErrBad)
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Help{}, err
	}
	var h Help
	err = s.DB.QueryRowContext(ctx, `SELECT id, run_id, position, member_id, kind, created_at, answered_by, answered_at, extra_secs FROM routine_help WHERE id = ? AND group_id = ?`, id, a.GroupID).
		Scan(&h.ID, &h.RunID, &h.Position, &h.MemberID, &h.Kind, &h.CreatedAt, &h.AnsweredBy, &h.AnsweredAt, &h.ExtraSecs)
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrNotFound
	}
	if err != nil {
		return h, err
	}
	if h.AnsweredAt != "" {
		return h, nil
	}
	if h.Kind != "more_time" {
		extraSecs = 0
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return h, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE routine_help SET answered_by = ?, answered_at = ?, extra_secs = ? WHERE id = ? AND answered_at = ''`, me, ts(s.now()), extraSecs, id); err != nil {
		return h, err
	}
	if extraSecs > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE routine_run_steps SET extra_secs = extra_secs + ? WHERE run_id = ? AND position = ?`, extraSecs, h.RunID, h.Position); err != nil {
			return h, err
		}
	}
	if err := tx.Commit(); err != nil {
		return h, err
	}
	h.AnsweredBy, h.AnsweredAt, h.ExtraSecs = me, ts(s.now()), extraSecs
	return h, nil
}

// Departed closes this person's open runs of routines that end when they leave this place. It is told only of
// a settled departure (two readings, outside every private zone) by the fences service, so a flicker at the
// edge of a place never ends a routine. The first applicable end wins: a run that is already closed stays as
// it was closed, and the reason is recorded as leaving the place.
func (s *Service) Departed(ctx context.Context, group, member, place string) error {
	if place == "" {
		return nil
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE routine_runs SET closed_at = ?, close_reason = 'left_place'
		WHERE closed_at = '' AND member_id = ? AND routine_id IN (SELECT id FROM routines WHERE group_id = ? AND ends_on_leaving = ?)`, ts(s.now()), member, group, place)
	return err
}

func contains(list []string, x string) bool {
	for _, v := range list {
		if v == x {
			return true
		}
	}
	return false
}
