package identity

import (
	"context"
	"errors"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/groups"
)

// Setup errors.
var (
	ErrAlreadySetUp = errors.New("this server is already set up")
	ErrInvalidSetup = errors.New("the first group needs a name")
)

// BootstrapInput is what first-run setup needs.
type BootstrapInput struct {
	Username, Password string
	DisplayName        string // the first admin's name in the first group; defaults to the username
	GroupName          string
	DeviceName         string
	DeviceKind         string
}

// BootstrapResult is everything first-run setup created.
type BootstrapResult struct {
	Account    Account
	Group      groups.Group
	Membership groups.Membership
	Session    Session
}

// SetupNeeded reports whether first-run setup has not happened yet.
func (s *Service) SetupNeeded(ctx context.Context) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_meta WHERE key = 'setup_complete'`).Scan(&n)
	return n == 0, err
}

// Bootstrap is AUTH-01: one transaction creates the first server admin, the
// initial group and the admin's membership, and signs them in. Competing
// requests cannot each become the first owner: the first to commit wins and
// every other gets ErrAlreadySetUp with nothing created.
func (s *Service) Bootstrap(ctx context.Context, in BootstrapInput) (BootstrapResult, error) {
	var out BootstrapResult
	if strings.TrimSpace(in.GroupName) == "" {
		return out, ErrInvalidSetup
	}
	if in.DisplayName == "" {
		in.DisplayName = in.Username
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()

	// The marker goes first: it is a write, so competing setups take turns.
	res, err := tx.ExecContext(ctx, `INSERT INTO app_meta (key, value) VALUES ('setup_complete', ?) ON CONFLICT (key) DO NOTHING`,
		s.Now().UTC().Format("2006-01-02T15:04:05Z"))
	if err != nil {
		return out, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return out, ErrAlreadySetUp
	}
	now := s.Now()
	if out.Account, err = s.createAccount(ctx, tx, in.Username, in.Password); err != nil {
		return out, err
	}
	if out.Group, err = groups.CreateGroup(ctx, tx, in.GroupName, now); err != nil {
		return out, err
	}
	if out.Membership, err = groups.AddMembership(ctx, tx, out.Group.ID, out.Account.ID, in.DisplayName, true, now); err != nil {
		return out, err
	}
	if err = groups.AddServerAdmin(ctx, tx, out.Account.ID, now); err != nil {
		return out, err
	}
	if out.Session, err = s.startSession(ctx, tx, out.Account.ID, in.DeviceName, in.DeviceKind); err != nil {
		return out, err
	}
	return out, tx.Commit()
}
