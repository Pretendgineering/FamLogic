package agents

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Why a use of a credential was refused. The values are for diagnostics and the owner's
// history; a caller outside never learns which one applied.
const (
	DenyUnknown   = "unknown"   // no such secret
	DenyRevoked   = "revoked"   // ended for good
	DenySuspended = "suspended" // paused by its owner
	DenyExpired   = "expired"   // past its expiry
	DenyAccount   = "account"   // its maker's account is turned off
	DenyGroup     = "group"     // the request is for another group
	DenyScope     = "scope"     // the credential was never given this
	DenyMaker     = "maker"     // its maker no longer holds this right
)

// Decision is the answer to "may this credential do this, now?".
type Decision struct {
	Allowed      bool
	Reason       string // empty when allowed
	CredentialID string
	Name         string // the credential's name, for the record of what it did
	AccountID    string // the person it acts for, for the record
	GroupID      string
}

// Authorize answers, on every use, whether the credential holding secret may do action in area
// of groupID right now. All of these must hold, and none is remembered between uses:
//   - the credential exists, is not revoked, not paused and not expired;
//   - its maker's account is active;
//   - the request is for the one group it was made for;
//   - the credential was given exactly this area and action;
//   - its maker holds that right in that group at this moment, as an ordinary member. A Group
//     Admin or Server Admin elevation never carries over, because Allow answers for ordinary
//     rights only.
//
// Nothing in the server calls this yet: no route accepts a credential.
func (s *Service) Authorize(ctx context.Context, secret, groupID, area, action string) (Decision, error) {
	return s.decide(ctx, "c.secret_hash = ?", hash(secret), groupID, area, action)
}

// AuthorizeByID asks the same question for a credential already known by id, in its own group,
// for work done on its behalf later (a webhook delivery), when no secret is in hand.
func (s *Service) AuthorizeByID(ctx context.Context, credentialID, area, action string) (Decision, error) {
	return s.decide(ctx, "c.id = ?", credentialID, "", area, action)
}

func (s *Service) decide(ctx context.Context, where string, arg any, groupID, area, action string) (Decision, error) {
	var d Decision
	var grants, expires string
	var susp, rev sql.NullString
	var disabled sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT c.id, c.name, c.account_id, c.group_id, c.grants, c.expires_at, c.suspended_at, c.revoked_at, a.disabled_at
		FROM agent_credentials c JOIN accounts a ON a.id = c.account_id WHERE `+where, arg).
		Scan(&d.CredentialID, &d.Name, &d.AccountID, &d.GroupID, &grants, &expires, &susp, &rev, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		return Decision{Reason: DenyUnknown}, nil
	}
	if err != nil {
		return Decision{}, err
	}
	deny := func(why string) (Decision, error) { return Decision{Reason: why, CredentialID: d.CredentialID}, nil }
	exp, _ := time.Parse(time.RFC3339Nano, expires)
	switch {
	case rev.Valid:
		return deny(DenyRevoked)
	case susp.Valid:
		return deny(DenySuspended)
	case !exp.After(s.now()):
		return deny(DenyExpired)
	case disabled.Valid:
		return deny(DenyAccount)
	case groupID != "" && d.GroupID != groupID:
		return deny(DenyGroup)
	}
	var gs []Grant
	if err := json.Unmarshal([]byte(grants), &gs); err != nil {
		return Decision{}, err
	}
	given := false
	for _, g := range gs {
		if g.Area == area && g.Action == action {
			given = true
		}
	}
	if !given || !grantable(Grant{Area: area, Action: action}) {
		return deny(DenyScope)
	}
	ok, err := s.Allow(ctx, d.AccountID, d.GroupID, area, action)
	if err != nil {
		return Decision{}, err
	}
	if !ok {
		return deny(DenyMaker)
	}
	d.Allowed = true
	return d, nil
}

// Touch records that a credential was used, for the owner's "last used".
func (s *Service) Touch(ctx context.Context, credentialID string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE agent_credentials SET last_used_at = ? WHERE id = ?`, stamp(s.now()), credentialID)
	return err
}

// GroupOf says which group the credential holding secret was made for, without deciding anything:
// a caller that does not name a group (MCP, which has one URL for every group) needs it to ask Authorize.
// An unknown secret answers false.
func (s *Service) GroupOf(ctx context.Context, secret string) (string, bool) {
	var g string
	err := s.DB.QueryRowContext(ctx, `SELECT group_id FROM agent_credentials WHERE secret_hash = ?`, hash(secret)).Scan(&g)
	return g, err == nil
}
