package groups

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/journal"
)

// InvitationLifetime is how long an invitation can be accepted.
const InvitationLifetime = 7 * 24 * time.Hour

// ErrInvalidInvitation covers unknown, expired, used and revoked invitations
// alike, so a guesser learns nothing.
var ErrInvalidInvitation = errors.New("that invitation does not work")

// ErrNeedDisplayName is returned when a membership would have no name.
var ErrNeedDisplayName = errors.New("a membership needs a display name")

// ErrAlreadyMember is returned when the account is already in the group.
var ErrAlreadyMember = errors.New("you are already in that group")

// Invitation is a created invitation. Token is shown once.
type Invitation struct {
	ID        string
	GroupID   string
	Token     string
	ExpiresAt time.Time
}

// InvitationPreview says which group an invitation joins, before accepting.
type InvitationPreview struct {
	GroupName string
	ExpiresAt time.Time
}

// InvitationStatus is one row of the invitation list for Group Admins.
type InvitationStatus struct {
	ID            string
	Status        string // pending, accepted, expired or revoked
	ExpiresAt     time.Time
	Preset        string
	NeedsApproval bool
}

func tokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func (s *Service) adminMembership(ctx context.Context, q DBTX, accountID, groupID string) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, `SELECT m.id FROM memberships m JOIN groups g ON g.id = m.group_id
		WHERE m.account_id = ? AND m.group_id = ? AND m.removed_at IS NULL AND m.is_group_admin = 1 AND g.archived_at IS NULL AND g.deleted_at IS NULL AND g.deletion_requested_at IS NULL
		AND NOT (m.suspended_at IS NOT NULL AND (m.suspended_until IS NULL OR m.suspended_until > ?))`,
		accountID, groupID, stamp(s.Now())).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotAllowed
	}
	return id, err
}

// InviteOptions say what an invitation gives the person who uses it.
type InviteOptions struct {
	Preset        string // the role they start on; empty means Friend
	NeedsApproval bool   // a Group Admin must approve before they get in
}

// Invite makes a one-time invitation to start on Friend with no approval step.
func (s *Service) Invite(ctx context.Context, accountID, groupID string) (Invitation, error) {
	return s.InviteWith(ctx, accountID, groupID, InviteOptions{})
}

// InviteWith makes a one-time invitation. Only an active Group Admin of an
// active group may.
func (s *Service) InviteWith(ctx context.Context, accountID, groupID string, o InviteOptions) (Invitation, error) {
	mem, err := s.adminMembership(ctx, s.DB, accountID, groupID)
	if err != nil {
		return Invitation{}, err
	}
	if o.Preset == "" {
		o.Preset = "friend"
	}
	needs := 0
	if o.NeedsApproval {
		needs = 1
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return Invitation{}, err
	}
	now := s.Now()
	inv := Invitation{ID: ids.New("inv", now), GroupID: groupID, Token: "fli_" + base64.RawURLEncoding.EncodeToString(raw), ExpiresAt: now.Add(InvitationLifetime).UTC()}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO invitations (id, group_id, token_hash, created_by, created_at, expires_at, preset, needs_approval) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		inv.ID, groupID, tokenHash(inv.Token), mem, stamp(now), stamp(inv.ExpiresAt), o.Preset, needs)
	return inv, err
}

// Preview shows the group an invitation joins without using it up.
func (s *Service) Preview(ctx context.Context, token string) (InvitationPreview, error) {
	var name, exp string
	err := s.DB.QueryRowContext(ctx, `SELECT g.name, i.expires_at FROM invitations i JOIN groups g ON g.id = i.group_id
		WHERE i.token_hash = ? AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > ? AND g.archived_at IS NULL AND g.deleted_at IS NULL`,
		tokenHash(strings.TrimSpace(token)), stamp(s.Now())).Scan(&name, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return InvitationPreview{}, ErrInvalidInvitation
	}
	if err != nil {
		return InvitationPreview{}, err
	}
	t, _ := time.Parse(time.RFC3339Nano, exp)
	return InvitationPreview{GroupName: name, ExpiresAt: t}, nil
}

// Accept joins the signed-in account to the invitation's group. The
// invitation is used up in the same transaction, so a race has one winner.
func (s *Service) Accept(ctx context.Context, accountID, token, displayName string) (Summary, error) {
	var out Summary
	err := within(ctx, s.DB, func(tx *sql.Tx) (err error) {
		out, err = AcceptInTx(ctx, tx, accountID, token, displayName, s.Now())
		return err
	})
	return out, err
}

// AcceptInTx is Accept inside a caller's transaction, so that creating an
// account and joining a group by invitation can stand or fall together.
func AcceptInTx(ctx context.Context, tx *sql.Tx, accountID, token, displayName string, now time.Time) (Summary, error) {
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		return Summary{}, ErrNeedDisplayName
	}
	var out Summary
	var invID, groupID, preset string
	var needsApproval bool
	err := tx.QueryRowContext(ctx, `UPDATE invitations SET accepted_at = ?, accepted_account_id = ?
		WHERE token_hash = ? AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > ?
		  AND group_id IN (SELECT id FROM groups WHERE archived_at IS NULL AND deleted_at IS NULL)
		RETURNING id, group_id, preset, needs_approval`, stamp(now), accountID, tokenHash(strings.TrimSpace(token)), stamp(now)).Scan(&invID, &groupID, &preset, &needsApproval)
	if errors.Is(err, sql.ErrNoRows) {
		return out, ErrInvalidInvitation
	}
	if err != nil {
		return out, err
	}
	var memID string
	var removed sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT id, removed_at FROM memberships WHERE group_id = ? AND account_id = ?`, groupID, accountID).Scan(&memID, &removed)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		m, err := AddMembership(ctx, tx, groupID, accountID, displayName, false, now)
		if err != nil {
			return out, err
		}
		memID = m.ID
	case err != nil:
		return out, err
	case !removed.Valid:
		return out, ErrAlreadyMember // rolls back, so the invitation stays unused
	default:
		if _, err := tx.ExecContext(ctx, `UPDATE memberships SET removed_at = NULL, display_name = ?, is_group_admin = 0 WHERE id = ?`, displayName, memID); err != nil {
			return out, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE memberships SET preset = ? WHERE id = ?`, preset, memID); err != nil {
		return out, err
	}
	if needsApproval {
		if _, err := tx.ExecContext(ctx, `UPDATE memberships SET suspended_at = ?, suspended_by = NULL, suspended_reason = 'Waiting for approval', suspended_until = NULL, awaiting_approval_at = ? WHERE id = ?`,
			stamp(now), stamp(now), memID); err != nil {
			return out, err
		}
		if _, err := journal.Append(ctx, tx, groupID, "membership.awaiting_approval", memID, now); err != nil {
			return out, err
		}
	}
	err = tx.QueryRowContext(ctx, summarySQL+` AND g.id = ?`, stamp(now), accountID, groupID).
		Scan(&out.GroupID, &out.GroupName, &out.MembershipID, &out.DisplayName, &out.IsGroupAdmin, &out.Archived, &out.DeletionState, &out.Suspended)
	return out, err
}

// RevokeInvitation cancels a pending invitation. Only an active Group Admin of
// its group may.
func (s *Service) RevokeInvitation(ctx context.Context, accountID, invitationID string) error {
	var groupID string
	err := s.DB.QueryRowContext(ctx, `SELECT group_id FROM invitations WHERE id = ?`, invitationID).Scan(&groupID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := s.adminMembership(ctx, s.DB, accountID, groupID); err != nil {
		return ErrNotFound // same answer as a missing one
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE invitations SET revoked_at = ? WHERE id = ? AND accepted_at IS NULL AND revoked_at IS NULL`, stamp(s.Now()), invitationID)
	return err
}

// Invitations lists a group's invitations for its Group Admins.
func (s *Service) Invitations(ctx context.Context, accountID, groupID string) ([]InvitationStatus, error) {
	if _, err := s.adminMembership(ctx, s.DB, accountID, groupID); err != nil {
		return nil, err
	}
	now := stamp(s.Now())
	rows, err := s.DB.QueryContext(ctx, `SELECT id, expires_at, preset, needs_approval,
		CASE WHEN accepted_at IS NOT NULL THEN 'accepted' WHEN revoked_at IS NOT NULL THEN 'revoked'
		     WHEN expires_at <= ? THEN 'expired' ELSE 'pending' END
		FROM invitations WHERE group_id = ? ORDER BY created_at, id`, now, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InvitationStatus{}
	for rows.Next() {
		var x InvitationStatus
		var exp string
		if err := rows.Scan(&x.ID, &exp, &x.Preset, &x.NeedsApproval, &x.Status); err != nil {
			return nil, err
		}
		x.ExpiresAt, _ = time.Parse(time.RFC3339Nano, exp)
		out = append(out, x)
	}
	return out, rows.Err()
}
