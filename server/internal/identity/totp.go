package identity

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Sealer encrypts small secrets under the server's key hierarchy (S02).
type Sealer interface {
	Seal(ctx context.Context, group, class string, plaintext, aad []byte) ([]byte, error)
	Open(ctx context.Context, group, class string, sealed, aad []byte) ([]byte, error)
}

const (
	totpGroup = "server"
	totpClass = "totp"
	totpStep  = 30
)

// TOTP errors.
var (
	ErrTOTPUnavailable = errors.New("authenticator apps are not available on this server")
	ErrNeedCode        = errors.New("enter the code from your authenticator app, or a recovery code")
	ErrBadCode         = errors.New("that code does not work")
	ErrTOTPNotStarted  = errors.New("start setting up your authenticator app first")
	ErrTOTPAlreadyOn   = errors.New("an authenticator app is already on; turn it off first")
)

// TOTPSetup is what a person scans or types into their authenticator app.
type TOTPSetup struct {
	Secret string // base32
	URL    string // otpauth:// link for a QR code
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// totpCode is RFC 6238 with HMAC-SHA1, 30-second steps and six digits.
func totpCode(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	h := hmac.New(sha1.New, secret)
	h.Write(msg[:])
	sum := h.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	n := (uint32(sum[off]&0x7f) << 24) | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	return fmt.Sprintf("%06d", n%1_000_000)
}

// TOTPAvailable says whether this server can store authenticator secrets.
func (s *Service) TOTPAvailable() bool { return s.Sealer != nil }

func (s *Service) requireSealer() error {
	if s.Sealer == nil {
		return ErrTOTPUnavailable
	}
	return nil
}

// TOTPEnabled reports whether the account has turned the second factor on.
func (s *Service) TOTPEnabled(ctx context.Context, accountID string) (bool, error) {
	var at sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT enabled_at FROM totp WHERE account_id = ?`, accountID).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return at.Valid, err
}

// TOTPBegin starts setup after the password is entered again. Nothing is
// required of the person until they confirm a code from the app.
func (s *Service) TOTPBegin(ctx context.Context, p Principal, password string) (TOTPSetup, error) {
	if err := s.requireSealer(); err != nil {
		return TOTPSetup{}, err
	}
	if _, err := s.Verify(ctx, p.Username, password); err != nil {
		return TOTPSetup{}, ErrWrongPassword
	}
	if on, err := s.TOTPEnabled(ctx, p.AccountID); err != nil || on {
		if err != nil {
			return TOTPSetup{}, err
		}
		return TOTPSetup{}, ErrTOTPAlreadyOn
	}
	secret := make([]byte, 20)
	if _, err := rand.Read(secret); err != nil {
		return TOTPSetup{}, err
	}
	sealed, err := s.Sealer.Seal(ctx, totpGroup, totpClass, secret, []byte(p.AccountID))
	if err != nil {
		return TOTPSetup{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO totp (account_id, secret_sealed, created_at) VALUES (?, ?, ?)
		ON CONFLICT (account_id) DO UPDATE SET secret_sealed = excluded.secret_sealed, created_at = excluded.created_at, enabled_at = NULL, last_step = 0`,
		p.AccountID, sealed, s.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return TOTPSetup{}, err
	}
	enc := b32.EncodeToString(secret)
	u := url.URL{Scheme: "otpauth", Host: "totp", Path: "/FamLogic:" + p.Username}
	q := url.Values{"secret": {enc}, "issuer": {"FamLogic"}, "period": {"30"}, "digits": {"6"}, "algorithm": {"SHA1"}}
	u.RawQuery = q.Encode()
	return TOTPSetup{Secret: enc, URL: u.String()}, nil
}

func (s *Service) secret(ctx context.Context, accountID string) (secret []byte, enabled bool, lastStep int64, err error) {
	var sealed []byte
	var at sql.NullString
	err = s.DB.QueryRowContext(ctx, `SELECT secret_sealed, enabled_at, last_step FROM totp WHERE account_id = ?`, accountID).Scan(&sealed, &at, &lastStep)
	if err != nil {
		return nil, false, 0, err
	}
	secret, err = s.Sealer.Open(ctx, totpGroup, totpClass, sealed, []byte(accountID))
	return secret, at.Valid, lastStep, err
}

// matchStep finds the step a code belongs to within one step either side of
// now, or 0. A step at or before last is never accepted again.
func matchStep(secret []byte, code string, now time.Time, last int64) int64 {
	code = strings.TrimSpace(code)
	cur := now.Unix() / totpStep
	for _, st := range []int64{cur, cur - 1, cur + 1} {
		if st > last && subtle.ConstantTimeCompare([]byte(totpCode(secret, st)), []byte(code)) == 1 {
			return st
		}
	}
	return 0
}

// TOTPConfirm turns the second factor on once a first code from the app is
// right, and returns ten one-time recovery codes, shown only now.
func (s *Service) TOTPConfirm(ctx context.Context, p Principal, code string) ([]string, error) {
	if err := s.requireSealer(); err != nil {
		return nil, err
	}
	secret, enabled, last, err := s.secret(ctx, p.AccountID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && enabled) {
		return nil, ErrTOTPNotStarted
	}
	if err != nil {
		return nil, err
	}
	step := matchStep(secret, code, s.Now(), last)
	if step == 0 {
		return nil, ErrBadCode
	}
	codes := make([]string, 10)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM totp_recovery_codes WHERE account_id = ?`, p.AccountID); err != nil {
		return nil, err
	}
	for i := range codes {
		raw := make([]byte, 7)
		if _, err := rand.Read(raw); err != nil {
			return nil, err
		}
		codes[i] = strings.ToLower(b32.EncodeToString(raw))[:10]
		if _, err := tx.ExecContext(ctx, `INSERT INTO totp_recovery_codes (account_id, code_hash) VALUES (?, ?)`, p.AccountID, hashRecovery(codes[i])); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE totp SET enabled_at = ?, last_step = ? WHERE account_id = ?`, s.Now().UTC().Format(time.RFC3339Nano), step, p.AccountID); err != nil {
		return nil, err
	}
	return codes, tx.Commit()
}

// TOTPDisable turns the second factor off after the password is entered
// again, and forgets the secret and recovery codes.
func (s *Service) TOTPDisable(ctx context.Context, p Principal, password string) error {
	if _, err := s.Verify(ctx, p.Username, password); err != nil {
		return ErrWrongPassword
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM totp_recovery_codes WHERE account_id = ?`, p.AccountID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM totp WHERE account_id = ?`, p.AccountID); err != nil {
		return err
	}
	return tx.Commit()
}

func hashRecovery(code string) string {
	h := sha256.Sum256([]byte(strings.ToLower(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))))
	return hex.EncodeToString(h[:])
}

// checkSecondFactor is called by Elevate. An account that has not turned the
// factor on passes with no code; one that has needs a current code or an
// unused recovery code.
func (s *Service) checkSecondFactor(ctx context.Context, accountID, code string) error {
	on, err := s.TOTPEnabled(ctx, accountID)
	if err != nil || !on {
		return err
	}
	if s.Sealer == nil {
		return ErrTOTPUnavailable
	}
	if strings.TrimSpace(code) == "" {
		return ErrNeedCode
	}
	secret, _, last, err := s.secret(ctx, accountID)
	if err != nil {
		return err
	}
	if step := matchStep(secret, code, s.Now(), last); step != 0 {
		res, err := s.DB.ExecContext(ctx, `UPDATE totp SET last_step = ? WHERE account_id = ? AND last_step < ?`, step, accountID, step)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			return nil
		}
		return ErrBadCode // another request used this step first
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE totp_recovery_codes SET used_at = ? WHERE account_id = ? AND code_hash = ? AND used_at IS NULL`,
		s.Now().UTC().Format(time.RFC3339Nano), accountID, hashRecovery(code))
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return nil
	}
	return ErrBadCode
}
