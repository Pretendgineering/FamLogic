package identity

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// App passwords let a calendar app sign in without the person's own password.
// Each is a long random secret (so a fast hash is enough), shown once, kept
// only as a hash, tied to one app by name, and stoppable on its own.
const (
	AppPasswordPrefix = "ap_"
	// ScopeCalendar is the only scope for now: calendars and their events.
	ScopeCalendar   = "calendar"
	MaxAppPasswords = 20
)

// ErrAppPassword covers a wrong, unknown or stopped app password and a wrong
// username: callers must not say which.
var ErrAppPassword = errors.New("not signed in")

// ErrBadAppPassword is a name or limit that cannot be used; ErrNoAppPassword is
// an app password that is not there.
var (
	ErrBadAppPassword = errors.New("that app password cannot be made")
	ErrNoAppPassword  = errors.New("no such app password")
)

// AppPassword is a stored app password, without its secret.
type AppPassword struct {
	ID         string
	Name       string
	Scope      string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

// CreateAppPassword makes an app password and returns its secret, once.
func (s *Service) CreateAppPassword(ctx context.Context, accountID, name string) (AppPassword, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 80 {
		return AppPassword{}, "", fmt.Errorf("%w: name the app, in up to 80 characters", ErrBadAppPassword)
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_passwords WHERE account_id = ? AND revoked_at IS NULL`, accountID).Scan(&n); err != nil {
		return AppPassword{}, "", err
	}
	if n >= MaxAppPasswords {
		return AppPassword{}, "", fmt.Errorf("%w: up to %d app passwords; stop one you no longer use", ErrBadAppPassword, MaxAppPasswords)
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return AppPassword{}, "", err
	}
	secret := AppPasswordPrefix + base64.RawURLEncoding.EncodeToString(raw)
	now := s.Now()
	ap := AppPassword{ID: ids.New("app", now), Name: name, Scope: ScopeCalendar, CreatedAt: now}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO app_passwords (id, account_id, name, scope, secret_hash, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		ap.ID, accountID, name, ScopeCalendar, hashToken(secret), now.UTC().Format(time.RFC3339Nano)); err != nil {
		return AppPassword{}, "", err
	}
	return ap, secret, nil
}

// AppPasswords lists a person's live app passwords.
func (s *Service) AppPasswords(ctx context.Context, accountID string) ([]AppPassword, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, scope, created_at, last_used_at FROM app_passwords WHERE account_id = ? AND revoked_at IS NULL ORDER BY created_at, id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AppPassword{}
	for rows.Next() {
		var a AppPassword
		var created string
		var used sql.NullString
		if err := rows.Scan(&a.ID, &a.Name, &a.Scope, &created, &used); err != nil {
			return nil, err
		}
		a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		if used.Valid {
			if t, err := time.Parse(time.RFC3339Nano, used.String); err == nil {
				a.LastUsedAt = &t
			}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// RevokeAppPassword stops one of a person's app passwords.
func (s *Service) RevokeAppPassword(ctx context.Context, accountID, id string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE app_passwords SET revoked_at = ? WHERE id = ? AND account_id = ? AND revoked_at IS NULL`, s.Now().UTC().Format(time.RFC3339Nano), id, accountID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoAppPassword
	}
	return nil
}

// AuthenticateAppPassword checks a username and an app password for a scope.
// It does the same work whether the username or the secret is wrong.
func (s *Service) AuthenticateAppPassword(ctx context.Context, username, secret, scope string) (Account, error) {
	var a Account
	var created string
	var storedHash string
	var apID string
	err := s.DB.QueryRowContext(ctx, `SELECT a.id, a.username, a.created_at, p.secret_hash, p.id
		FROM app_passwords p JOIN accounts a ON a.id = p.account_id
		WHERE p.secret_hash = ? AND p.scope = ? AND p.revoked_at IS NULL AND a.disabled_at IS NULL`, hashToken(secret), scope).Scan(&a.ID, &a.Username, &created, &storedHash, &apID)
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrAppPassword
	}
	if err != nil {
		return Account{}, err
	}
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(strings.TrimSpace(username))), []byte(usernameKey(a.Username))) != 1 {
		return Account{}, ErrAppPassword
	}
	a.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	_, _ = s.DB.ExecContext(ctx, `UPDATE app_passwords SET last_used_at = ? WHERE id = ?`, s.Now().UTC().Format(time.RFC3339Nano), apID)
	return a, nil
}
