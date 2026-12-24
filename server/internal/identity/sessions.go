package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// SessionLifetime is how long a session lasts without being renewed by a new
// sign-in. Proposed engineering default (spec 12.3).
const SessionLifetime = 90 * 24 * time.Hour

// ErrNotSignedIn covers a missing, unknown, revoked or expired token, and a
// revoked device. Callers should not say which.
var ErrNotSignedIn = errors.New("not signed in")

// Principal is who a request is acting as.
type Principal struct {
	AccountID string
	Username  string
	DeviceID  string
	SessionID string
}

// Session is a freshly created sign-in. Token is shown once.
type Session struct {
	Token     string
	ExpiresAt time.Time
	AccountID string
	DeviceID  string
	SessionID string
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "fls_" + base64.RawURLEncoding.EncodeToString(b), nil
}

// Login checks the password and starts a session on a new device.
func (s *Service) Login(ctx context.Context, username, password, deviceName, deviceKind string) (Session, error) {
	a, err := s.Verify(ctx, username, password)
	if err != nil {
		return Session{}, err
	}
	return s.StartSession(ctx, a.ID, deviceName, deviceKind)
}

// StartSession creates a device and a session for an authenticated account.
// Callers must have authenticated the account first (password, pairing code).
func (s *Service) StartSession(ctx context.Context, accountID, deviceName, deviceKind string) (Session, error) {
	return s.startSession(ctx, s.DB, accountID, deviceName, deviceKind)
}

func (s *Service) startSession(ctx context.Context, db execer, accountID, deviceName, deviceKind string) (Session, error) {
	if strings.TrimSpace(deviceName) == "" {
		deviceName = "Unnamed device"
	}
	if deviceKind == "" {
		deviceKind = "other"
	}
	token, err := newToken()
	if err != nil {
		return Session{}, err
	}
	now := s.Now().UTC()
	out := Session{
		Token: token, ExpiresAt: now.Add(SessionLifetime), AccountID: accountID,
		DeviceID: ids.New("dev", now), SessionID: ids.New("ses", now),
	}
	stamp := now.Format(time.RFC3339Nano)
	if _, err := db.ExecContext(ctx,
		`INSERT INTO devices (id, account_id, name, kind, created_at) VALUES (?, ?, ?, ?, ?)`,
		out.DeviceID, accountID, strings.TrimSpace(deviceName), deviceKind, stamp); err != nil {
		return Session{}, err
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO sessions (id, account_id, device_id, token_hash, created_at, expires_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		out.SessionID, accountID, out.DeviceID, hashToken(token), stamp, out.ExpiresAt.Format(time.RFC3339Nano), stamp); err != nil {
		return Session{}, err
	}
	return out, nil
}

// Authenticate turns a bearer token into a Principal. Revoked or expired
// sessions, revoked devices and disabled accounts are refused.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	if !strings.HasPrefix(token, "fls_") {
		return Principal{}, ErrNotSignedIn
	}
	var p Principal
	var expires string
	var sessRevoked, devRevoked, accDisabled sql.NullString
	err := s.DB.QueryRowContext(ctx, `
		SELECT s.id, s.account_id, s.device_id, a.username, s.expires_at, s.revoked_at, d.revoked_at, a.disabled_at
		FROM sessions s
		JOIN devices  d ON d.id = s.device_id
		JOIN accounts a ON a.id = s.account_id
		WHERE s.token_hash = ?`, hashToken(token)).
		Scan(&p.SessionID, &p.AccountID, &p.DeviceID, &p.Username, &expires, &sessRevoked, &devRevoked, &accDisabled)
	if errors.Is(err, sql.ErrNoRows) {
		return Principal{}, ErrNotSignedIn
	}
	if err != nil {
		return Principal{}, err
	}
	exp, _ := time.Parse(time.RFC3339Nano, expires)
	now := s.Now().UTC()
	if sessRevoked.Valid || devRevoked.Valid || accDisabled.Valid || !now.Before(exp) {
		return Principal{}, ErrNotSignedIn
	}
	s.DB.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE id = ? AND last_seen_at < ?`,
		now.Format(time.RFC3339Nano), p.SessionID, now.Add(-time.Minute).Format(time.RFC3339Nano))
	return p, nil
}

// Logout revokes one session and its device.
func (s *Service) Logout(ctx context.Context, p Principal) error {
	if err := s.EndElevation(ctx, p); err != nil {
		return err
	}
	return revokeSessions(ctx, s.DB, s.Now(), `s.id = ?`, p.SessionID)
}

// LogoutOthers revokes every other session, and its device, of the same
// account. Other accounts' sessions are not touched. It returns how many
// sessions were revoked.
func (s *Service) LogoutOthers(ctx context.Context, p Principal) (int, error) {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE sessions SET revoked_at = ? WHERE account_id = ? AND id <> ? AND revoked_at IS NULL`,
		s.Now().UTC().Format(time.RFC3339Nano), p.AccountID, p.SessionID)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	_, err = s.DB.ExecContext(ctx,
		`UPDATE devices SET revoked_at = ? WHERE account_id = ? AND id <> ? AND revoked_at IS NULL`,
		s.Now().UTC().Format(time.RFC3339Nano), p.AccountID, p.DeviceID)
	return int(n), err
}

// RevokeDevice revokes a device and all its sessions. The device must belong
// to accountID, so an account can only revoke its own devices here.
func (s *Service) RevokeDevice(ctx context.Context, accountID, deviceID string) error {
	stamp := s.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.DB.ExecContext(ctx,
		`UPDATE devices SET revoked_at = ? WHERE id = ? AND account_id = ? AND revoked_at IS NULL`, stamp, deviceID, accountID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE device_id = ? AND revoked_at IS NULL`, stamp, deviceID)
	return err
}

func revokeSessions(ctx context.Context, db execer, now time.Time, where string, arg any) error {
	stamp := now.UTC().Format(time.RFC3339Nano)
	if _, err := db.ExecContext(ctx,
		`UPDATE devices SET revoked_at = ? WHERE revoked_at IS NULL AND id IN (SELECT s.device_id FROM sessions s WHERE `+where+`)`, stamp, arg); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `UPDATE sessions AS s SET revoked_at = ? WHERE `+where+` AND s.revoked_at IS NULL`, stamp, arg)
	return err
}

// MyDevice is one device an account is signed in on.
type MyDevice struct {
	ID       string
	Name     string
	Kind     string
	Added    time.Time
	LastSeen time.Time
	// App and Version are what the app on the device last reported, empty until it does.
	App, Version string
}

// ErrBadApp is returned for an app name or version that is not plain text of a sensible length.
var ErrBadApp = errors.New("the app name and version must be plain text of at most 40 characters")

var plainApp = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+ \-]{0,39}$`)

// ReportApp records which app and version a device is running. It touches only the caller's own device.
func (s *Service) ReportApp(ctx context.Context, accountID, deviceID, app, version string) error {
	app, version = strings.TrimSpace(app), strings.TrimSpace(version)
	if !plainApp.MatchString(app) || !plainApp.MatchString(version) {
		return ErrBadApp
	}
	res, err := s.DB.ExecContext(ctx,
		`UPDATE devices SET app = ?, app_version = ?, app_reported_at = ? WHERE id = ? AND account_id = ? AND revoked_at IS NULL`,
		app, version, s.Now().UTC().Format(time.RFC3339Nano), deviceID, accountID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// MyDevices lists the account's devices that are still signed in, most
// recently used first. It never lists another account's devices.
func (s *Service) MyDevices(ctx context.Context, accountID string) ([]MyDevice, error) {
	rows, err := s.DB.QueryContext(ctx,
		`SELECT d.id, d.name, d.kind, d.created_at, COALESCE(MAX(s.last_seen_at), d.created_at), COALESCE(d.app, ''), COALESCE(d.app_version, '')
		   FROM devices d LEFT JOIN sessions s ON s.device_id = d.id AND s.revoked_at IS NULL
		  WHERE d.account_id = ? AND d.revoked_at IS NULL
		  GROUP BY d.id ORDER BY 5 DESC, d.id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MyDevice
	for rows.Next() {
		var d MyDevice
		var added, seen string
		if err := rows.Scan(&d.ID, &d.Name, &d.Kind, &added, &seen, &d.App, &d.Version); err != nil {
			return nil, err
		}
		d.Added, _ = time.Parse(time.RFC3339Nano, added)
		d.LastSeen, _ = time.Parse(time.RFC3339Nano, seen)
		out = append(out, d)
	}
	return out, rows.Err()
}
