package identity

import (
	"context"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/groups"
)

// JoinInput is what a new person gives to create an account and join the group
// an invitation is for.
type JoinInput struct {
	Token              string
	Username, Password string
	DisplayName        string // the person's name in the group; defaults to the username
	DeviceName         string
	DeviceKind         string
}

// JoinResult is everything joining created.
type JoinResult struct {
	Account    Account
	Membership groups.Summary
	Session    Session
}

// JoinWithInvitation creates an account, uses up the invitation, adds the
// membership and signs the person in, in one transaction. If any part fails,
// for example because the username is taken or the invitation was used a
// moment earlier, nothing is created and the invitation stays usable.
func (s *Service) JoinWithInvitation(ctx context.Context, in JoinInput) (JoinResult, error) {
	var out JoinResult
	if strings.TrimSpace(in.DisplayName) == "" {
		in.DisplayName = strings.TrimSpace(in.Username)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if out.Account, err = s.createAccount(ctx, tx, in.Username, in.Password); err != nil {
		return out, err
	}
	if out.Membership, err = groups.AcceptInTx(ctx, tx, out.Account.ID, in.Token, in.DisplayName, s.Now()); err != nil {
		return out, err
	}
	if out.Session, err = s.startSession(ctx, tx, out.Account.ID, in.DeviceName, in.DeviceKind); err != nil {
		return out, err
	}
	return out, tx.Commit()
}
