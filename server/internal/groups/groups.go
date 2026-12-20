// Package groups holds groups, memberships and the administrative floors.
// S03 needs only the first group and the admin floors (AUTH-01, ADM-01); S04
// extends this package.
package groups

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Floors: a server must always keep a server admin, and every active group
// must always keep a group admin. Anything that would leave none is refused.
var (
	ErrLastServerAdmin = errors.New("that would leave the server with no server admin")
	ErrLastGroupAdmin  = errors.New("that would leave the group with no group admin")
	ErrNotFound        = errors.New("not found")
)

// Group and Membership are the rows S03 creates.
type Group struct {
	ID, Name string
	Created  time.Time
}

type Membership struct {
	ID, GroupID, AccountID, DisplayName string
	IsGroupAdmin                        bool
}

// DBTX is satisfied by *sql.DB and *sql.Tx.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// CreateGroup adds a group.
func CreateGroup(ctx context.Context, db DBTX, name string, now time.Time) (Group, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Group{}, errors.New("a group needs a name")
	}
	g := Group{ID: ids.New("grp", now), Name: name, Created: now.UTC()}
	_, err := db.ExecContext(ctx, `INSERT INTO groups (id, name, created_at) VALUES (?, ?, ?)`, g.ID, g.Name, stamp(now))
	return g, err
}

// AddMembership puts an account in a group.
func AddMembership(ctx context.Context, db DBTX, groupID, accountID, displayName string, admin bool, now time.Time) (Membership, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return Membership{}, errors.New("a membership needs a display name")
	}
	m := Membership{ID: ids.New("mem", now), GroupID: groupID, AccountID: accountID, DisplayName: displayName, IsGroupAdmin: admin}
	a := 0
	if admin {
		a = 1
	}
	// A founder starts on Adult; anyone else on the narrowest preset (Friend)
	// until a Group Admin chooses another, so joining never widens access.
	preset := "friend"
	if admin {
		preset = "adult"
	}
	_, err := db.ExecContext(ctx,
		`INSERT INTO memberships (id, group_id, account_id, display_name, is_group_admin, preset, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		m.ID, groupID, accountID, displayName, a, preset, stamp(now))
	return m, err
}

// AddServerAdmin makes an account a server admin.
func AddServerAdmin(ctx context.Context, db DBTX, accountID string, now time.Time) error {
	_, err := db.ExecContext(ctx,
		`INSERT INTO server_admins (account_id, created_at) VALUES (?, ?)
		 ON CONFLICT (account_id) DO UPDATE SET removed_at = NULL`, accountID, stamp(now))
	return err
}

// Begin is the part of *sql.DB the floor checks need.
type Begin interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

// within runs fn in a transaction that starts with a write, so competing
// changes take turns and each one sees the other's result.
func within(ctx context.Context, db Begin, fn func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// RemoveServerAdmin takes server-admin rights away, unless that would leave
// none. Nothing is changed when it is refused.
func RemoveServerAdmin(ctx context.Context, db Begin, accountID string, now time.Time) error {
	return within(ctx, db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE server_admins SET removed_at = ? WHERE account_id = ? AND removed_at IS NULL`, stamp(now), accountID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		var left int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM server_admins sa JOIN accounts a ON a.id = sa.account_id
			 WHERE sa.removed_at IS NULL AND a.disabled_at IS NULL`).Scan(&left); err != nil {
			return err
		}
		if left == 0 {
			return ErrLastServerAdmin
		}
		return nil
	})
}

// SetGroupAdmin grants or removes group-admin rights for a membership, unless
// removing them would leave the group with none.
func SetGroupAdmin(ctx context.Context, db Begin, membershipID string, admin bool) error {
	return within(ctx, db, func(tx *sql.Tx) error {
		v := 0
		if admin {
			v = 1
		}
		res, err := tx.ExecContext(ctx, `UPDATE memberships SET is_group_admin = ? WHERE id = ? AND removed_at IS NULL`, v, membershipID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return checkGroupFloor(ctx, tx, membershipID)
	})
}

// RemoveMembership removes a member from a group, unless they are the last
// group admin.
func RemoveMembership(ctx context.Context, db Begin, membershipID string, now time.Time) error {
	return within(ctx, db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE memberships SET removed_at = ? WHERE id = ? AND removed_at IS NULL`, stamp(now), membershipID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return checkGroupFloor(ctx, tx, membershipID)
	})
}

func checkGroupFloor(ctx context.Context, tx *sql.Tx, membershipID string) error {
	var left int
	err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM memberships m
		JOIN accounts a ON a.id = m.account_id
		WHERE m.group_id = (SELECT group_id FROM memberships WHERE id = ?)
		  AND m.is_group_admin = 1 AND m.removed_at IS NULL AND a.disabled_at IS NULL`, membershipID).Scan(&left)
	if err != nil {
		return err
	}
	if left == 0 {
		return ErrLastGroupAdmin
	}
	return nil
}
