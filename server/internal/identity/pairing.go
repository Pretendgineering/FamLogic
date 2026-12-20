package identity

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// PairingCodeLifetime is fixed by the spec (06B): 15 minutes or first use,
// whichever comes first.
const PairingCodeLifetime = 15 * time.Minute

// Pairing errors.
var (
	// ErrInvalidCode covers unknown, expired, used and revoked codes alike.
	ErrInvalidCode  = errors.New("that code does not work")
	ErrNotAllowed   = errors.New("you can't pair a device for that account")
	ErrTooManyTries = errors.New("too many wrong codes; wait a minute and try again")
)

// PairingCode is a freshly made code. Code is shown once.
type PairingCode struct {
	ID        string
	Code      string // eight digits, shown as "1234 5678"
	AccountID string
	ExpiresAt time.Time
}

// codeLimiter slows down guessing: after maxFailures wrong codes within the
// window, redeeming is refused until the window passes. It is process-wide,
// because a guesser does not know whose code they are guessing.
type codeLimiter struct {
	mu       sync.Mutex
	failures []time.Time
}

const (
	maxFailures   = 10
	failureWindow = time.Minute
)

func (l *codeLimiter) blocked(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now)
	return len(l.failures) >= maxFailures
}

func (l *codeLimiter) fail(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune(now)
	l.failures = append(l.failures, now)
}

func (l *codeLimiter) prune(now time.Time) {
	keep := l.failures[:0]
	for _, t := range l.failures {
		if now.Sub(t) < failureWindow {
			keep = append(keep, t)
		}
	}
	l.failures = keep
}

func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(100_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%08d", n.Int64()), nil
}

func normalizeCode(c string) (string, bool) {
	c = strings.NewReplacer(" ", "", "-", "").Replace(c)
	if len(c) != 8 {
		return "", false
	}
	for _, r := range c {
		if r < '0' || r > '9' {
			return "", false
		}
	}
	return c, true
}

// CreatePairingCode makes a code that lets one new device sign in as
// targetAccountID. Today an account may pair devices for itself, and an
// active group admin may pair a device for an active member of the same
// group (the child's-tablet case). The policy slice (S05) refines who may.
func (s *Service) CreatePairingCode(ctx context.Context, creator Principal, targetAccountID string) (PairingCode, error) {
	if targetAccountID == "" {
		targetAccountID = creator.AccountID
	}
	if targetAccountID != creator.AccountID {
		var n int
		err := s.DB.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM memberships admin
			JOIN memberships target ON target.group_id = admin.group_id
			JOIN groups g ON g.id = admin.group_id
			WHERE admin.account_id = ? AND admin.is_group_admin = 1 AND admin.removed_at IS NULL
			  AND target.account_id = ? AND target.removed_at IS NULL AND g.archived_at IS NULL`,
			creator.AccountID, targetAccountID).Scan(&n)
		if err != nil {
			return PairingCode{}, err
		}
		if n == 0 {
			return PairingCode{}, ErrNotAllowed
		}
	}
	var disabled sql.NullString
	if err := s.DB.QueryRowContext(ctx, `SELECT disabled_at FROM accounts WHERE id = ?`, targetAccountID).Scan(&disabled); err != nil || disabled.Valid {
		return PairingCode{}, ErrNotAllowed
	}
	code, err := newCode()
	if err != nil {
		return PairingCode{}, err
	}
	now := s.Now().UTC()
	pc := PairingCode{ID: ids.New("pair", now), Code: code[:4] + " " + code[4:], AccountID: targetAccountID, ExpiresAt: now.Add(PairingCodeLifetime)}
	_, err = s.DB.ExecContext(ctx,
		`INSERT INTO pairing_codes (id, account_id, created_by, code_hash, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
		pc.ID, targetAccountID, creator.AccountID, hashToken(code), now.Format(time.RFC3339Nano), pc.ExpiresAt.Format(time.RFC3339Nano))
	return pc, err
}

// RevokePairingCode cancels an unused code. Its creator may, and so may an
// admin who could have made it.
func (s *Service) RevokePairingCode(ctx context.Context, p Principal, id string) error {
	res, err := s.DB.ExecContext(ctx,
		`UPDATE pairing_codes SET revoked_at = ? WHERE id = ? AND created_by = ? AND used_at IS NULL AND revoked_at IS NULL`,
		s.Now().UTC().Format(time.RFC3339Nano), id, p.AccountID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrInvalidCode
	}
	return nil
}

// RedeemPairingCode turns a valid code into a new device and session for the
// code's account. It creates no account and no membership. A code works once:
// when two requests race, one wins. To sign out the account's other devices
// afterwards, the new device calls LogoutOthers.
func (s *Service) RedeemPairingCode(ctx context.Context, code, deviceName, deviceKind string) (Session, error) {
	now := s.Now().UTC()
	if s.limiter.blocked(now) {
		return Session{}, ErrTooManyTries
	}
	norm, ok := normalizeCode(code)
	if !ok {
		s.limiter.fail(now)
		return Session{}, ErrInvalidCode
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback()
	stamp := now.Format(time.RFC3339Nano)
	var accountID string
	err = tx.QueryRowContext(ctx, `
		UPDATE pairing_codes SET used_at = ?
		WHERE code_hash = ? AND used_at IS NULL AND revoked_at IS NULL AND expires_at > ?
		  AND account_id IN (SELECT id FROM accounts WHERE disabled_at IS NULL)
		RETURNING account_id`, stamp, hashToken(norm), stamp).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		s.limiter.fail(now)
		return Session{}, ErrInvalidCode
	}
	if err != nil {
		return Session{}, err
	}
	sess, err := s.startSession(ctx, tx, accountID, deviceName, deviceKind)
	if err != nil {
		return Session{}, err
	}
	return sess, tx.Commit()
}
