package records

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/journal"
)

// ErrNotConfirmed means permanent deletion was asked for without confirming.
var ErrNotConfirmed = errors.New("confirm permanent deletion first")

// Deleted is a record sitting in the recycle bin.
type Deleted struct {
	ID, Family, Class string
	DeletedAt         time.Time
	DeletedBy         string
}

// binRow loads a deleted record the actor may act on. A record they could not
// have read when it was live stays invisible: a private record is its owner's
// alone, so a Group Admin never sees it in the bin either (02N).
func (s *Service) binRow(ctx context.Context, tx *sql.Tx, a Actor, id string, needDeleted bool) (member, row, error) {
	m, err := s.member(ctx, tx, a)
	if err != nil {
		return m, row{}, ErrNotFound
	}
	r, err := s.loadRow(ctx, tx, id)
	if err != nil || r.group != a.GroupID || (needDeleted && !r.deleted.Valid) || (!needDeleted && r.deleted.Valid) {
		return m, r, ErrNotFound
	}
	if r.owner != m.id {
		if r.class == ClassPrivate {
			return m, r, ErrNotFound
		}
		if ok, err := s.canRead(ctx, tx, m, r); err != nil || !ok {
			if err != nil {
				return m, r, err
			}
			return m, r, ErrNotFound
		}
	}
	return m, r, nil
}

// Delete moves a record to the recycle bin. Owners delete their own records;
// others need the delete_shared grant and a shared (non-private) record.
func (s *Service) Delete(ctx context.Context, a Actor, id string) error {
	return s.deleteAs(ctx, a, id, "delete_own")
}

// DeleteOwnGranted is Delete where a narrower grant than delete_own lets a
// person take back what they added, such as un-reacting to a post. Removing
// someone else's record still needs delete_shared.
func (s *Service) DeleteOwnGranted(ctx context.Context, a Actor, id, ownAction string) error {
	if ownAction == "" {
		return ErrBadInput
	}
	return s.deleteAs(ctx, a, id, ownAction)
}

func (s *Service) deleteAs(ctx context.Context, a Actor, id, ownAction string) error {
	now := s.now()
	return s.write(ctx, a.GroupID, func(tx *sql.Tx) error {
		m, r, err := s.binRow(ctx, tx, a, id, false)
		if err != nil {
			return err
		}
		action := "delete_shared"
		if r.owner == m.id {
			action = ownAction
		}
		if ok, err := s.allowed(ctx, a, r.family, action); err != nil || !ok {
			if err != nil {
				return err
			}
			return ErrNotAllowed
		}
		if _, err := tx.ExecContext(ctx, `UPDATE records SET deleted_at = ?, deleted_by = ? WHERE id = ?`, stamp(now), m.id, id); err != nil {
			return err
		}
		_, err = journal.Append(ctx, tx, r.group, r.family+".deleted", id, now)
		return err
	})
}

// canRestore: people restore their own records; a Group Admin restores shared
// records in their group, never someone's private one (02N).
func (s *Service) canRestore(ctx context.Context, a Actor, m member, r row) (bool, error) {
	if r.owner == m.id {
		return s.allowed(ctx, a, r.family, "restore")
	}
	return m.admin && r.class != ClassPrivate, nil
}

// GetDeleted returns a record that is in the recycle bin, for someone who could restore it: the person who
// owns it, or a Group Admin for a record that was not private. Anyone else gets ErrNotFound.
func (s *Service) GetDeleted(ctx context.Context, a Actor, id string) (Record, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Record{}, err
	}
	defer tx.Rollback()
	m, r, err := s.binRow(ctx, tx, a, id, true)
	if err != nil {
		return Record{}, err
	}
	if ok, err := s.canRestore(ctx, a, m, r); err != nil || !ok {
		if err != nil {
			return Record{}, err
		}
		return Record{}, ErrNotFound
	}
	return s.toRecord(ctx, r)
}

// Restore takes a record back out of the recycle bin.
func (s *Service) Restore(ctx context.Context, a Actor, id string) error {
	now := s.now()
	return s.write(ctx, a.GroupID, func(tx *sql.Tx) error {
		m, r, err := s.binRow(ctx, tx, a, id, true)
		if err != nil {
			return err
		}
		if ok, err := s.canRestore(ctx, a, m, r); err != nil || !ok {
			if err != nil {
				return err
			}
			return ErrNotAllowed
		}
		if _, err := tx.ExecContext(ctx, `UPDATE records SET deleted_at = NULL, deleted_by = NULL, updated_at = ? WHERE id = ?`, stamp(now), id); err != nil {
			return err
		}
		_, err = journal.Append(ctx, tx, r.group, r.family+".restored", id, now)
		return err
	})
}

// PermanentDelete removes a record that is already in the bin, with all its
// versions and conflicts, after explicit confirmation. The same people who may
// restore it may remove it.
func (s *Service) PermanentDelete(ctx context.Context, a Actor, id string, confirmed bool) error {
	if !confirmed {
		return ErrNotConfirmed
	}
	return s.write(ctx, a.GroupID, func(tx *sql.Tx) error {
		m, r, err := s.binRow(ctx, tx, a, id, true)
		if err != nil {
			return err
		}
		if ok, err := s.canRestore(ctx, a, m, r); err != nil || !ok {
			if err != nil {
				return err
			}
			return ErrNotAllowed
		}
		return purgeRecord(ctx, tx, id)
	})
}

func purgeRecord(ctx context.Context, tx *sql.Tx, id string) error {
	for _, q := range []string{
		`DELETE FROM poll_votes WHERE poll_id = ?`,
		`DELETE FROM poll_closed_notices WHERE poll_id = ?`,
		`DELETE FROM poll_sent WHERE poll_id = ?`,
		`DELETE FROM record_shares WHERE record_id = ?`,
		`DELETE FROM calendar_invites WHERE event_id = ?`,
		`DELETE FROM calendar_reminders_sent WHERE event_id = ?`,
		`DELETE FROM record_conflicts WHERE record_id = ?`,
		`DELETE FROM record_changes WHERE record_id = ?`,
		`DELETE FROM record_revisions WHERE record_id = ?`,
		`DELETE FROM records WHERE id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

// RecycleBin lists the deleted records the actor could restore.
func (s *Service) RecycleBin(ctx context.Context, a Actor) ([]Deleted, error) {
	m, err := s.member(ctx, s.DB, a)
	if err != nil {
		return nil, ErrNotFound
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, family, class, owner_id, deleted_at, deleted_by FROM records
		WHERE group_id = ? AND deleted_at IS NOT NULL ORDER BY deleted_at DESC, id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Deleted{}
	var check []int
	for rows.Next() {
		var d Deleted
		var owner, at string
		if err := rows.Scan(&d.ID, &d.Family, &d.Class, &owner, &at, &d.DeletedBy); err != nil {
			return nil, err
		}
		if owner != m.id && !(m.admin && d.Class != ClassPrivate) {
			continue
		}
		d.DeletedAt, _ = time.Parse(time.RFC3339Nano, at)
		if owner != m.id {
			check = append(check, len(out))
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	// A Group Admin is told about someone else's deleted record only when they could read it: a sealed record
	// with its own audience (a health entry, a booking) does not show up in an admin's bin just for existing.
	keep := out[:0]
	skip := map[int]bool{}
	for _, i := range check {
		r, err := s.loadRow(ctx, s.DB, out[i].ID)
		if err != nil {
			return nil, err
		}
		if ok, err := s.canRead(ctx, s.DB, m, r); err != nil {
			return nil, err
		} else if !ok {
			skip[i] = true
		}
	}
	for i, d := range out {
		if !skip[i] {
			keep = append(keep, d)
		}
	}
	return keep, nil
}

// Version is one saved version of a record.
type Version struct {
	Revision  int
	ChangedBy string
	ChangedAt time.Time
}

// Versions lists a record's saved versions, newest first, for someone who may
// read it.
func (s *Service) Versions(ctx context.Context, a Actor, id string) ([]Version, error) {
	if _, err := s.Get(ctx, a, id); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT revision, changed_by, changed_at FROM record_revisions WHERE record_id = ? ORDER BY revision DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Version
	for rows.Next() {
		var v Version
		var at string
		if err := rows.Scan(&v.Revision, &v.ChangedBy, &at); err != nil {
			return nil, err
		}
		v.ChangedAt, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, v)
	}
	return out, rows.Err()
}

// RestoreVersion makes an earlier version the current one, as a new revision
// so nothing is lost. Owners restore their own records' versions; a Group
// Admin restores shared ones.
func (s *Service) RestoreVersion(ctx context.Context, a Actor, id string, revision int, changeID string) (Result, error) {
	return s.RestoreVersionKeeping(ctx, a, id, revision, changeID, nil, nil)
}

// RestoreVersionKeeping is RestoreVersion for a module whose record carries a
// running history that an old version must not erase, such as completions. The
// fields named in keep stay as they are now, and extra is written on top.
func (s *Service) RestoreVersionKeeping(ctx context.Context, a Actor, id string, revision int, changeID string, keep []string, extra map[string]any) (Result, error) {
	rec, err := s.Get(ctx, a, id)
	if err != nil {
		return Result{}, err
	}
	m, err := s.member(ctx, s.DB, a)
	if err != nil {
		return Result{}, ErrNotFound
	}
	if ok, err := s.canRestore(ctx, a, m, row{owner: rec.OwnerID, class: rec.Class, family: rec.Family}); err != nil || !ok {
		if err != nil {
			return Result{}, err
		}
		return Result{}, ErrNotAllowed
	}
	var old map[string]any
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, err
	}
	var blob []byte
	err = tx.QueryRowContext(ctx, `SELECT payload FROM record_revisions WHERE record_id = ? AND revision = ?`, id, revision).Scan(&blob)
	tx.Rollback()
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, ErrNotFound
	}
	if err != nil {
		return Result{}, err
	}
	if old, err = s.decode(ctx, rec.GroupID, rec.Class, id, revision, blob); err != nil {
		return Result{}, err
	}
	// Every field is set to its old value; fields added since are cleared.
	kept := map[string]bool{}
	for _, k := range keep {
		kept[k] = true
	}
	patch := map[string]any{}
	for k, v := range old {
		if !kept[k] {
			patch[k] = v
		}
	}
	for k := range rec.Payload {
		if _, ok := old[k]; !ok && !kept[k] {
			patch[k] = nil
		}
	}
	for k, v := range extra {
		patch[k] = v
	}
	// The restore is a save against the current revision, made with the
	// owner's or admin's own edit rights bypassed deliberately: restoring is
	// its own grant (02N).
	return s.saveRestored(ctx, a, id, rec.Revision, patch, changeID)
}

// saveRestored writes a restore as a new revision. The restore grant was
// checked by the caller, so the edit grant is not asked again.
func (s *Service) saveRestored(ctx context.Context, a Actor, id string, base int, patch map[string]any, changeID string) (Result, error) {
	return s.update(ctx, a, id, base, patch, changeID, "-", false)
}
