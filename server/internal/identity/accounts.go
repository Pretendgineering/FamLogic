// Package identity holds accounts, passwords, devices, pairing and sessions.
// An account needs neither an email address nor a phone number (spec 06B).
package identity

import (
	"context"
	"database/sql"
	"errors"
	"github.com/pretendgineering/famlogic/server/internal/audit"
	"regexp"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Errors a caller can tell apart.
var (
	ErrInvalidUsername = errors.New("usernames are 3 to 32 letters, digits, dots, dashes or underscores")
	ErrWeakPassword    = errors.New("passwords need at least 10 characters")
	ErrUsernameTaken   = errors.New("that username is taken")
	ErrBadCredentials  = errors.New("wrong username or password")
)

// MinPasswordLength is a proposed engineering default (spec 12.3, Proposed).
const MinPasswordLength = 10

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{2,31}$`)

// Account is a person's sign-in identity. It is not a group membership.
type Account struct {
	ID        string
	Username  string
	CreatedAt time.Time
}

// Service is the identity service.
type Service struct {
	DB     *sql.DB
	Params Params
	Now    func() time.Time
	// Sealer protects authenticator-app secrets. Nil turns that option off.
	Sealer Sealer
	// Audit records Server Admin Mode and every elevated use. Nil leaves only the older tables (tests).
	Audit *audit.Service

	limiter   codeLimiter
	dummyHash string // checked when the username is unknown, so timing doesn't reveal it
}

// NewService returns a Service. A zero Params means DefaultParams.
func NewService(db *sql.DB, p Params, now func() time.Time) (*Service, error) {
	if p == (Params{}) {
		p = DefaultParams
	}
	if now == nil {
		now = time.Now
	}
	dummy, err := hashPassword("not a real password", p)
	if err != nil {
		return nil, err
	}
	return &Service{DB: db, Params: p, Now: now, dummyHash: dummy}, nil
}

func usernameKey(u string) string { return strings.ToLower(u) }

// CreateAccount makes an account with a username and password.
func (s *Service) CreateAccount(ctx context.Context, username, password string) (Account, error) {
	return s.createAccount(ctx, s.DB, username, password)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (s *Service) createAccount(ctx context.Context, db execer, username, password string) (Account, error) {
	username = strings.TrimSpace(username)
	if !usernameRe.MatchString(username) {
		return Account{}, ErrInvalidUsername
	}
	if len([]rune(password)) < MinPasswordLength {
		return Account{}, ErrWeakPassword
	}
	hash, err := hashPassword(password, s.Params)
	if err != nil {
		return Account{}, err
	}
	now := s.Now().UTC()
	a := Account{ID: ids.New("acc", now), Username: username, CreatedAt: now}
	_, err = db.ExecContext(ctx,
		`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, ?, ?)`,
		a.ID, a.Username, usernameKey(username), hash, now.Format(time.RFC3339Nano))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return Account{}, ErrUsernameTaken
		}
		return Account{}, err
	}
	return a, nil
}

// Verify checks a username and password. An unknown username and a wrong
// password give the same error and take about the same time. When the stored
// hash used weaker settings than the current ones, it is replaced.
func (s *Service) Verify(ctx context.Context, username, password string) (Account, error) {
	var a Account
	var hash, created string
	var disabled sql.NullString
	err := s.DB.QueryRowContext(ctx,
		`SELECT id, username, password_hash, created_at, disabled_at FROM accounts WHERE username_key = ?`,
		usernameKey(strings.TrimSpace(username))).Scan(&a.ID, &a.Username, &hash, &created, &disabled)
	if errors.Is(err, sql.ErrNoRows) {
		verifyPassword(password, s.dummyHash)
		return Account{}, ErrBadCredentials
	}
	if err != nil {
		return Account{}, err
	}
	ok, used, err := verifyPassword(password, hash)
	if err != nil || !ok || disabled.Valid {
		return Account{}, ErrBadCredentials
	}
	a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	if used != s.Params {
		if upgraded, err := hashPassword(password, s.Params); err == nil {
			s.DB.ExecContext(ctx, `UPDATE accounts SET password_hash = ? WHERE id = ?`, upgraded, a.ID)
		}
	}
	return a, nil
}
