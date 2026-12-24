package chores

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/rewards"
)

// CompleteInput is a completion request. Performers are the people who did the
// work (empty means the actor). Recording for someone else needs the assign
// grant, and the record says so (06W).
type CompleteInput struct {
	Performers []string
	Note       string
	ChangeID   string
}

type occRow struct {
	Occurrence
	set                 Settings
	rotMember           string
	rotBefore, rotAfter int
	bonusLocked         sql.NullInt64
}

func (s *Service) loadOcc(ctx context.Context, q queryer, id string) (occRow, error) {
	var o occRow
	err := q.QueryRowContext(ctx, `SELECT id, chore_id, occurrence_key, assignee, status, starts_at, due_at, rot_member, rot_before, rot_after, assigned_via, bonus_locked FROM chore_occurrences WHERE id = ?`, id).
		Scan(&o.ID, &o.ChoreID, &o.Key, &o.Assignee, &o.Status, &o.StartsAt, &o.DueAt, &o.rotMember, &o.rotBefore, &o.rotAfter, &o.AssignedVia, &o.bonusLocked)
	if errors.Is(err, sql.ErrNoRows) {
		return o, ErrNotFound
	}
	if err != nil {
		return o, err
	}
	o.set, err = s.load(ctx, q, o.ChoreID)
	if err != nil {
		return o, err
	}
	if o.rotMember != "" && o.rotMember != o.Assignee {
		o.SubstituteFor = o.rotMember
	}
	st, _ := time.Parse(time.RFC3339, o.StartsAt)
	o.OpensAt = ts(st.Add(-time.Duration(o.set.OpensBeforeMin) * time.Minute))
	return o, nil
}

// open loads an occurrence the actor may see: the chore is a task, and a task
// the actor cannot read does not exist for them.
func (s *Service) open(ctx context.Context, a Actor, id string) (occRow, string, error) {
	o, err := s.loadOcc(ctx, s.DB, id)
	if err != nil {
		return o, "", err
	}
	var group string
	if err := s.DB.QueryRowContext(ctx, `SELECT group_id FROM chore_occurrences WHERE id = ?`, id).Scan(&group); err != nil {
		return o, "", err
	}
	if group != a.GroupID {
		return o, "", ErrNotFound
	}
	t, err := s.Tasks.Get(ctx, a, o.ChoreID)
	if err != nil {
		return o, "", ErrNotFound
	}
	o.Title = t.Title
	return o, group, nil
}

func (s *Service) eligible(set Settings, who string) bool {
	if len(set.Members) == 0 {
		return true
	}
	for _, m := range set.Members {
		if m == who {
			return true
		}
	}
	return false
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]bool{}
	for _, x := range a {
		m[x] = true
	}
	for _, x := range b {
		if !m[x] {
			return false
		}
	}
	return true
}

func subset(a, b []string) bool {
	m := map[string]bool{}
	for _, x := range b {
		m[x] = true
	}
	for _, x := range a {
		if !m[x] {
			return false
		}
	}
	return true
}

// Complete records a completion. Doing the same thing twice (a retry, a replay
// from the offline queue, a second screen) returns the one completion that
// counts; a different person trying to complete a one-person chore that is
// already done is told it is taken.
func (s *Service) Complete(ctx context.Context, a Actor, occID string, in CompleteInput) (Occurrence, error) {
	if in.ChangeID == "" {
		return Occurrence{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	if utf8.RuneCountInString(in.Note) > 2000 || strings.ContainsRune(in.Note, 0) {
		return Occurrence{}, fmt.Errorf("%w: the note is too long", ErrBad)
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Occurrence{}, err
	}
	if ok, err := s.may(ctx, a, "complete"); err != nil {
		return Occurrence{}, err
	} else if !ok {
		return Occurrence{}, ErrNotAllowed
	}
	if err := s.Sweep(ctx); err != nil {
		return Occurrence{}, err
	}
	o, _, err := s.open(ctx, a, occID)
	if err != nil {
		return Occurrence{}, err
	}
	perf := dedupe(in.Performers)
	if len(perf) == 0 {
		perf = []string{me}
	}
	onBehalf := !(len(perf) == 1 && perf[0] == me)
	if onBehalf {
		if ok, err := s.may(ctx, a, "assign"); err != nil {
			return Occurrence{}, err
		} else if !ok {
			return Occurrence{}, ErrNotAllowed
		}
	}
	switch o.set.Mode {
	case ModeFixed, ModeIndividual:
		if len(perf) != 1 || perf[0] != o.Assignee {
			return Occurrence{}, fmt.Errorf("%w: this one belongs to someone else", ErrNotAllowed)
		}
	case ModeShared, ModeOpen:
		if len(perf) != 1 {
			return Occurrence{}, fmt.Errorf("%w: one person does this one", ErrBad)
		}
		if o.set.Mode == ModeOpen && o.Assignee != "" && perf[0] != o.Assignee {
			return Occurrence{}, fmt.Errorf("%w: someone has claimed this one", ErrNotAllowed)
		}
	}
	for _, p := range perf {
		if !s.eligible(o.set, p) && p != o.Assignee {
			return Occurrence{}, fmt.Errorf("%w: that person is not on this chore", ErrNotAllowed)
		}
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, p, a.GroupID).Scan(&n); err != nil {
			return Occurrence{}, err
		} else if n == 0 {
			return Occurrence{}, fmt.Errorf("%w: that person is not in this group", ErrBad)
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Occurrence{}, err
	}
	defer tx.Rollback()
	// Take the write lock before reading, so two completions queue up rather
	// than both seeing "open".
	if _, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET status_at = status_at WHERE id = ?`, occID); err != nil {
		return Occurrence{}, err
	}
	cur, err := s.loadOcc(ctx, tx, occID)
	if err != nil {
		return Occurrence{}, err
	}
	now := s.now()
	if live, ok, err := s.liveTx(ctx, tx, occID); err != nil {
		return Occurrence{}, err
	} else if ok {
		if subset(perf, live.Performers) {
			return s.commitGet(ctx, a, tx, occID)
		}
		return Occurrence{}, ErrTaken
	}
	var replay int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM chore_completions WHERE occurrence_id = ? AND change_id = ?`, occID, in.ChangeID).Scan(&replay); err != nil {
		return Occurrence{}, err
	}
	if replay > 0 {
		// The same request again after its completion was undone: that undo
		// stands, and a replay never reverses it.
		return s.commitGet(ctx, a, tx, occID)
	}
	switch cur.Status {
	case StatusSkipped, StatusMissed:
		return Occurrence{}, ErrClosed
	}
	if opens, _ := time.Parse(time.RFC3339, o.OpensAt); now.Before(opens) {
		return Occurrence{}, ErrNotYet
	}
	pj, _ := json.Marshal(perf)
	bonus := 0
	if cur.set.Mode == ModeOpen {
		bonus = bonusFor(cur.set, cur.bonusLocked, cur.StartsAt, now)
	}
	cid := ids.New("cc", now)
	starsState, bonusState, stars := "none", "none", 0
	if s.Rewards != nil && cur.set.Stars > 0 {
		stars, starsState = cur.set.Stars, "pending"
		if !cur.set.RequiresApproval {
			starsState = "paid"
		} else if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, rewards.Area, "approve"); err != nil {
			return Occurrence{}, err
		} else if ok {
			starsState = "paid" // an adult who does or records it has verified it
		}
	}
	if s.Rewards != nil && bonus > 0 {
		bonusState = "pending" // a bonus always waits for an adult
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO chore_completions (id, occurrence_id, performers, recorded_by, note, change_id, completed_at, bonus_stars, stars, stars_state, bonus_state) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cid, occID, string(pj), me, in.Note, in.ChangeID, ts(now), bonus, stars, starsState, bonusState); err != nil {
		return Occurrence{}, err
	}
	if starsState == "paid" {
		for _, p := range perf {
			if err := s.Rewards.Earn(ctx, tx, a.GroupID, p, "completion:"+cid+":"+p+":earn", stars, rewards.KindEarn, o.Title+" done"); err != nil {
				return Occurrence{}, err
			}
		}
	}
	if starsState != "pending" {
		if err := s.payTrade(ctx, tx, a.GroupID, occID, cid, perf, o.Title); err != nil {
			return Occurrence{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET status = 'completed', status_at = ? WHERE id = ?`, ts(now), occID); err != nil {
		return Occurrence{}, err
	}
	if cur.set.Mode == ModeRotating && cur.set.Advance == "completion" && cur.rotMember != "" && contains(perf, cur.rotMember) {
		if _, err := tx.ExecContext(ctx, `UPDATE chore_settings SET rotation_pos = MAX(rotation_pos, ?) WHERE chore_id = ?`, cur.rotAfter, cur.ChoreID); err != nil {
			return Occurrence{}, err
		}
	}
	note := in.Note
	if onBehalf {
		note = strings.TrimSpace("recorded for someone else. " + note)
	}
	if err := s.note(ctx, tx, occID, me, "completed", note); err != nil {
		return Occurrence{}, err
	}
	res, err := s.commitGet(ctx, a, tx, occID)
	if err == nil && s.Done != nil {
		for _, p := range perf {
			_ = s.Done(ctx, a.GroupID, p, cur.ChoreID, cid, now)
		}
	}
	return res, err
}

func (s *Service) commitGet(ctx context.Context, a Actor, tx *sql.Tx, occID string) (Occurrence, error) {
	if err := tx.Commit(); err != nil {
		return Occurrence{}, err
	}
	return s.Get(ctx, a, occID)
}

type liveRow struct {
	ID         string
	Performers []string
}

func (s *Service) liveTx(ctx context.Context, q queryer, occID string) (liveRow, bool, error) {
	var l liveRow
	var pj string
	err := q.QueryRowContext(ctx, `SELECT id, performers FROM chore_completions WHERE occurrence_id = ? AND undone_at IS NULL`, occID).Scan(&l.ID, &pj)
	if errors.Is(err, sql.ErrNoRows) {
		return l, false, nil
	}
	if err != nil {
		return l, false, err
	}
	_ = json.Unmarshal([]byte(pj), &l.Performers)
	return l, true, nil
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range in {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// Undo takes back the counting completion. The performer, whoever recorded it
// or an adult with the assign grant may. Undoing twice does nothing the second time.
func (s *Service) Undo(ctx context.Context, a Actor, occID string) (Occurrence, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Occurrence{}, err
	}
	if _, _, err := s.open(ctx, a, occID); err != nil {
		return Occurrence{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Occurrence{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET status_at = status_at WHERE id = ?`, occID); err != nil {
		return Occurrence{}, err
	}
	var cid, rec, pj string
	err = tx.QueryRowContext(ctx, `SELECT id, recorded_by, performers FROM chore_completions WHERE occurrence_id = ? AND undone_at IS NULL`, occID).Scan(&cid, &rec, &pj)
	if errors.Is(err, sql.ErrNoRows) {
		tx.Rollback()
		return s.Get(ctx, a, occID)
	}
	if err != nil {
		return Occurrence{}, err
	}
	var perf []string
	_ = json.Unmarshal([]byte(pj), &perf)
	allowed := rec == me
	for _, p := range perf {
		allowed = allowed || p == me
	}
	if !allowed {
		if ok, err := s.may(ctx, a, "assign"); err != nil {
			return Occurrence{}, err
		} else if !ok {
			return Occurrence{}, ErrNotAllowed
		}
	}
	cur, err := s.loadOcc(ctx, tx, occID)
	if err != nil {
		return Occurrence{}, err
	}
	if s.Rewards != nil {
		if err := s.Rewards.ReverseEvent(ctx, tx, a.GroupID, "completion:"+cid+":", me, "the chore was undone"); err != nil {
			return Occurrence{}, err
		}
	}
	if cur.set.Mode == ModeRotating && cur.set.Advance == "completion" && cur.rotMember != "" && contains(perf, cur.rotMember) {
		if _, err := tx.ExecContext(ctx, `UPDATE chore_settings SET rotation_pos = ? WHERE chore_id = ? AND rotation_pos = ?`, cur.rotBefore, cur.ChoreID, cur.rotAfter); err != nil {
			return Occurrence{}, err
		}
	}
	now := ts(s.now())
	if _, err := tx.ExecContext(ctx, `UPDATE chore_completions SET undone_at = ?, undone_by = ? WHERE id = ?`, now, me, cid); err != nil {
		return Occurrence{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET status = 'open', status_at = ? WHERE id = ?`, now, occID); err != nil {
		return Occurrence{}, err
	}
	if err := s.note(ctx, tx, occID, me, "undone", ""); err != nil {
		return Occurrence{}, err
	}
	if err := tx.Commit(); err != nil {
		return Occurrence{}, err
	}
	if s.Undone != nil {
		_ = s.Undone(ctx, cid)
	}
	if err := s.Sweep(ctx); err != nil {
		return Occurrence{}, err
	}
	return s.Get(ctx, a, occID)
}

// Skip sets one occurrence aside with a reason. It needs the assign grant. A
// completed occurrence must be undone first, and a missed one stays missed.
func (s *Service) Skip(ctx context.Context, a Actor, occID, reason string) (Occurrence, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Occurrence{}, err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return Occurrence{}, err
	} else if !ok {
		return Occurrence{}, ErrNotAllowed
	}
	if utf8.RuneCountInString(reason) > 500 {
		return Occurrence{}, fmt.Errorf("%w: the reason is too long", ErrBad)
	}
	if _, _, err := s.open(ctx, a, occID); err != nil {
		return Occurrence{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Occurrence{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET status_at = status_at WHERE id = ?`, occID); err != nil {
		return Occurrence{}, err
	}
	var st string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM chore_occurrences WHERE id = ?`, occID).Scan(&st); err != nil {
		return Occurrence{}, err
	}
	switch st {
	case StatusSkipped:
		tx.Rollback()
		return s.Get(ctx, a, occID)
	case StatusCompleted:
		return Occurrence{}, fmt.Errorf("%w: undo the completion before skipping it", ErrBad)
	case StatusMissed:
		return Occurrence{}, ErrClosed
	}
	if _, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET status = 'skipped', status_at = ? WHERE id = ?`, ts(s.now()), occID); err != nil {
		return Occurrence{}, err
	}
	if err := s.note(ctx, tx, occID, me, "skipped", reason); err != nil {
		return Occurrence{}, err
	}
	if err := tx.Commit(); err != nil {
		return Occurrence{}, err
	}
	return s.Get(ctx, a, occID)
}

// Get returns one occurrence with its counting completion and history.
func (s *Service) Get(ctx context.Context, a Actor, occID string) (Occurrence, error) {
	if err := s.Sweep(ctx); err != nil {
		return Occurrence{}, err
	}
	o, _, err := s.open(ctx, a, occID)
	if err != nil {
		return Occurrence{}, err
	}
	return s.hydrate(ctx, o.Occurrence, true)
}

func (s *Service) hydrate(ctx context.Context, o Occurrence, history bool) (Occurrence, error) {
	var c Completion
	var pj string
	err := s.DB.QueryRowContext(ctx, `SELECT id, performers, recorded_by, note, completed_at, bonus_stars, stars, stars_state, bonus_state FROM chore_completions WHERE occurrence_id = ? AND undone_at IS NULL`, o.ID).
		Scan(&c.ID, &pj, &c.RecordedBy, &c.Note, &c.At, &c.BonusStars, &c.Stars, &c.StarsState, &c.BonusState)
	switch {
	case err == nil:
		_ = json.Unmarshal([]byte(pj), &c.Performers)
		c.OnBehalf = !(len(c.Performers) == 1 && c.Performers[0] == c.RecordedBy)
		o.Completion = &c
	case !errors.Is(err, sql.ErrNoRows):
		return o, err
	}
	if history {
		rows, err := s.DB.QueryContext(ctx, `SELECT at, by, action, note FROM chore_history WHERE occurrence_id = ? ORDER BY seq`, o.ID)
		if err != nil {
			return o, err
		}
		defer rows.Close()
		for rows.Next() {
			var e Entry
			if err := rows.Scan(&e.At, &e.By, &e.Action, &e.Note); err != nil {
				return o, err
			}
			o.History = append(o.History, e)
		}
		if err := rows.Err(); err != nil {
			return o, err
		}
	}
	if st, err := time.Parse(time.RFC3339, o.StartsAt); err == nil {
		var before int
		_ = s.DB.QueryRowContext(ctx, `SELECT opens_before_min FROM chore_settings WHERE chore_id = ?`, o.ChoreID).Scan(&before)
		o.OpensAt = ts(st.Add(-time.Duration(before) * time.Minute))
	}
	if set, err := s.load(ctx, s.DB, o.ChoreID); err == nil {
		o.Mode, o.Stars = set.Mode, set.Stars
		if set.Mode == ModeOpen {
			var locked sql.NullInt64
			_ = s.DB.QueryRowContext(ctx, `SELECT bonus_locked FROM chore_occurrences WHERE id = ?`, o.ID).Scan(&locked)
			switch {
			case o.Completion != nil:
				o.Bonus = o.Completion.BonusStars
			case o.Status == StatusOpen:
				o.Bonus = bonusFor(set, locked, o.StartsAt, s.now())
			}
		}
	}
	return o, nil
}

// List returns occurrences the actor can see. Tab "open" is what is still to do,
// soonest deadline first; tab "done" is recent history (completed, skipped and
// missed), newest first. Mine keeps what is theirs or open to them.
func (s *Service) List(ctx context.Context, a Actor, tab string, mine bool) ([]Occurrence, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	if tab != "open" && tab != "done" {
		return nil, fmt.Errorf("%w: tab is open or done", ErrBad)
	}
	if err := s.Sweep(ctx); err != nil {
		return nil, err
	}
	q := `SELECT o.id, o.chore_id, o.occurrence_key, o.assignee, o.status, o.starts_at, o.due_at, s.members, o.rot_member, o.assigned_via
		FROM chore_occurrences o JOIN chore_settings s ON s.chore_id = o.chore_id WHERE o.group_id = ? `
	if tab == "open" {
		q += `AND o.status = 'open' ORDER BY o.due_at, o.id LIMIT 500`
	} else {
		q += `AND o.status <> 'open' ORDER BY o.status_at DESC, o.id LIMIT 200`
	}
	rows, err := s.DB.QueryContext(ctx, q, a.GroupID)
	if err != nil {
		return nil, err
	}
	type cand struct {
		o       Occurrence
		rot     string
		via     string
		members []string
	}
	var cands []cand
	for rows.Next() {
		var c cand
		var mj string
		if err := rows.Scan(&c.o.ID, &c.o.ChoreID, &c.o.Key, &c.o.Assignee, &c.o.Status, &c.o.StartsAt, &c.o.DueAt, &mj, &c.rot, &c.via); err != nil {
			rows.Close()
			return nil, err
		}
		_ = json.Unmarshal([]byte(mj), &c.members)
		c.o.AssignedVia = c.via
		if c.rot != "" && c.rot != c.o.Assignee {
			c.o.SubstituteFor = c.rot
		}
		cands = append(cands, c)
	}
	rows.Close()
	titles := map[string]string{} // empty: not visible
	var out []Occurrence
	for _, c := range cands {
		title, seen := titles[c.o.ChoreID]
		if !seen {
			if t, err := s.Tasks.Get(ctx, a, c.o.ChoreID); err == nil {
				title = t.Title
			}
			titles[c.o.ChoreID] = title
		}
		if title == "" {
			continue
		}
		if mine && !(c.o.Assignee == me || (c.o.Assignee == "" && (len(c.members) == 0 || contains(c.members, me)))) {
			continue
		}
		c.o.Title = title
		h, err := s.hydrate(ctx, c.o, false)
		if err != nil {
			return nil, err
		}
		if h.Status == StatusSkipped {
			// A skip the system made says why, in the list. A person's own reason stays in the history.
			_ = s.DB.QueryRowContext(ctx, `SELECT note FROM chore_history WHERE occurrence_id = ? AND action = 'skipped' AND by = 'system' ORDER BY seq DESC LIMIT 1`, h.ID).Scan(&h.Note)
		}
		out = append(out, h)
	}
	return out, nil
}

func contains(list []string, x string) bool {
	for _, v := range list {
		if v == x {
			return true
		}
	}
	return false
}
