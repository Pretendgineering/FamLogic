package chores

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// bonusFor is the bonus on an open chore at a moment: the locked amount once it
// is claimed, otherwise the base grown by the step for every full interval since
// the start, up to the cap.
func bonusFor(set Settings, locked sql.NullInt64, startsAt string, now time.Time) int {
	if locked.Valid {
		return int(locked.Int64)
	}
	b := set.BonusBase
	if set.BonusStep > 0 && set.BonusEveryMin > 0 {
		if st, err := time.Parse(time.RFC3339, startsAt); err == nil && now.After(st) {
			b += set.BonusStep * int(now.Sub(st)/(time.Duration(set.BonusEveryMin)*time.Minute))
		}
	}
	if set.BonusMax > 0 && b > set.BonusMax {
		b = set.BonusMax
	}
	return b
}

// Claim reserves an open chore for the actor. Who gets it is decided by one
// compare-and-set in the database, so two people claiming at once leave one
// winner and the other is told it is taken; claiming what is already yours does
// nothing. The bonus is locked at what it was when the claim was made.
func (s *Service) Claim(ctx context.Context, a Actor, occID string) (Occurrence, error) {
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
	if o.set.Mode != ModeOpen {
		return Occurrence{}, fmt.Errorf("%w: only an open chore can be claimed", ErrBad)
	}
	if !s.eligible(o.set, me) {
		return Occurrence{}, fmt.Errorf("%w: you are not on this chore", ErrNotAllowed)
	}
	if opens, _ := time.Parse(time.RFC3339, o.OpensAt); s.now().Before(opens) {
		return Occurrence{}, ErrNotYet
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Occurrence{}, err
	}
	defer tx.Rollback()
	// The compare-and-set: it succeeds only while nobody holds the occurrence.
	locked := bonusFor(o.set, sql.NullInt64{}, o.StartsAt, s.now())
	res, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET assignee = ?, assigned_via = 'claim', bonus_locked = ?, status_at = ? WHERE id = ? AND status = 'open' AND assignee = ''`,
		me, locked, ts(s.now()), occID)
	if err != nil {
		return Occurrence{}, err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		if err := s.note(ctx, tx, occID, me, "claimed", ""); err != nil {
			return Occurrence{}, err
		}
		return s.commitGet(ctx, a, tx, occID)
	}
	var holder, status string
	if err := tx.QueryRowContext(ctx, `SELECT assignee, status FROM chore_occurrences WHERE id = ?`, occID).Scan(&holder, &status); err != nil {
		return Occurrence{}, err
	}
	tx.Rollback()
	switch {
	case holder == me && status == StatusOpen:
		return s.Get(ctx, a, occID) // claiming your own again
	case status == StatusMissed || status == StatusSkipped:
		return Occurrence{}, ErrClosed
	default:
		return Occurrence{}, ErrTaken
	}
}

// Release gives a claimed or fallen-back chore up so someone else can take it.
// The claimant may, or an adult with the assign grant. The bonus lock goes with
// it, so the bonus carries on growing for the next person.
func (s *Service) Release(ctx context.Context, a Actor, occID string) (Occurrence, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Occurrence{}, err
	}
	o, _, err := s.open(ctx, a, occID)
	if err != nil {
		return Occurrence{}, err
	}
	if o.set.Mode != ModeOpen {
		return Occurrence{}, fmt.Errorf("%w: only an open chore can be released", ErrBad)
	}
	if o.Assignee == "" && o.Status == StatusOpen {
		return s.Get(ctx, a, occID) // nobody holds it, so there is nothing to give up
	}
	if o.Assignee != me {
		if ok, err := s.may(ctx, a, "assign"); err != nil {
			return Occurrence{}, err
		} else if !ok {
			return Occurrence{}, ErrNotAllowed
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Occurrence{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET assignee = '', assigned_via = '', bonus_locked = NULL, status_at = ? WHERE id = ? AND status = 'open' AND assignee <> ''`, ts(s.now()), occID)
	if err != nil {
		return Occurrence{}, err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		if err := s.note(ctx, tx, occID, me, "released", ""); err != nil {
			return Occurrence{}, err
		}
		return s.commitGet(ctx, a, tx, occID)
	}
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM chore_occurrences WHERE id = ?`, occID).Scan(&status); err != nil {
		return Occurrence{}, err
	}
	tx.Rollback()
	if status == StatusOpen {
		return s.Get(ctx, a, occID) // nobody held it: nothing to release
	}
	return Occurrence{}, ErrClosed
}

// fallbacks hands each open chore nobody claimed in time to the next person in
// the order, once. Sweep runs it.
func (s *Service) fallbacks(ctx context.Context) error {
	now := s.now()
	rows, err := s.DB.QueryContext(ctx, `SELECT o.id, o.chore_id, o.group_id, o.occurrence_key, o.starts_at, s.fallback_after_min
		FROM chore_occurrences o JOIN chore_settings s ON s.chore_id = o.chore_id
		WHERE o.status = 'open' AND o.assignee = '' AND o.fell_back = 0 AND s.mode = 'open' AND s.fallback_after_min > 0 AND s.retired_at IS NULL`)
	if err != nil {
		return err
	}
	type due struct{ id, chore, group, key string }
	var list []due
	for rows.Next() {
		var d due
		var st string
		var after int
		if err := rows.Scan(&d.id, &d.chore, &d.group, &d.key, &st, &after); err != nil {
			rows.Close()
			return err
		}
		if t, err := time.Parse(time.RFC3339, st); err == nil && !now.Before(t.Add(time.Duration(after)*time.Minute)) {
			list = append(list, d)
		}
	}
	rows.Close()
	for _, d := range list {
		if err := s.fallBack(ctx, d.id, d.chore, d.group, d.key); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) fallBack(ctx context.Context, occID, choreID, group, key string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE chore_settings SET rotation_pos = rotation_pos WHERE chore_id = ?`, choreID); err != nil {
		return err
	}
	set, err := s.load(ctx, tx, choreID)
	if err != nil {
		return err
	}
	var pos int
	if err := tx.QueryRowContext(ctx, `SELECT rotation_pos FROM chore_settings WHERE chore_id = ?`, choreID).Scan(&pos); err != nil {
		return err
	}
	absent, err := s.absences(ctx, tx, group)
	if err != nil {
		return err
	}
	rot := set
	rot.Mode = ModeRotating
	who, after := pick(rot, key, pos, absent)
	if who == "" {
		return nil // everyone is away: leave it open and try again later
	}
	res, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET assignee = ?, assigned_via = 'fallback', fell_back = 1, rot_member = ?, bonus_locked = NULL, status_at = ?
		WHERE id = ? AND status = 'open' AND assignee = '' AND fell_back = 0`, who, who, ts(s.now()), occID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		if _, err := tx.ExecContext(ctx, `UPDATE chore_settings SET rotation_pos = ? WHERE chore_id = ?`, after, choreID); err != nil {
			return err
		}
		if err := s.note(ctx, tx, occID, "system", "fallback", "nobody claimed it, so it went to the next person in the order"); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	return tx.Commit()
}
