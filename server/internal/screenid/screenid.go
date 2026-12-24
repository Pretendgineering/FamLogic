// Package screenid lets a person identify themselves at a shared screen with a
// personal PIN, for a short time (spec 04B, 06AX). A screen is never an account:
// identifying names one member of the screen's own group for a few seconds of
// inactivity, then the screen is back to its shared view. Nothing about being
// identified lasts after that, and nobody's access exceeds what they have on their
// own devices, because everything read for them goes through the same permission
// checks as their own account.
//
// Only a PIN is built here (the spec's "standard verification"). Picture selection
// for low-risk actions, symbol PINs, approval on a linked device and parent
// confirmation are not built, and voice never identifies anyone.
package screenid

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// Errors.
var (
	// ErrWrong is every failed identification: a wrong PIN, an unknown person or a person
	// with no PIN look the same, so a screen cannot be used to find out who has one.
	ErrWrong = errors.New("that did not work")
	// ErrLocked is returned while a person's PIN is locked after too many wrong tries.
	ErrLocked = errors.New("too many tries; wait a few minutes")
	// ErrBad is a PIN that cannot be used.
	ErrBad = errors.New("a PIN is 4 to 8 digits")
)

const (
	// MaxWrong wrong tries lock the person's PIN on every screen for LockFor.
	MaxWrong = 5
	LockFor  = 5 * time.Minute
	// DefaultIdle is how long a screen stays identified with nobody touching it.
	DefaultIdle = 60 * time.Second
	MinIdle     = 15 * time.Second
	MaxIdle     = 300 * time.Second
	// MaxSession is the longest anyone stays identified, however busy the screen is.
	MaxSession = 10 * time.Minute
)

// Service holds PINs and who is identified at each screen.
type Service struct {
	DB  *sql.DB
	Now func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Person is someone a screen offers to identify.
type Person struct {
	MembershipID string
	FirstName    string
	// Style is the keypad this person uses: "digits" or "pictures".
	Style string
}

// Identity is who is at a screen right now.
type Identity struct {
	MembershipID string
	FirstName    string
	AccountID    string
	Expires      time.Time
}

func hash(pin string, salt []byte) []byte { return argon2.IDKey([]byte(pin), salt, 2, 16*1024, 2, 32) }

func validPIN(pin string) bool {
	if len(pin) < 4 || len(pin) > 8 {
		return false
	}
	for _, c := range pin {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

var weak = map[string]bool{"0000": true, "1111": true, "1234": true, "4321": true, "12345": true, "123456": true, "00000000": true}

// SetPIN sets or replaces a member's own PIN. Obvious ones are refused.
func (s *Service) SetPIN(ctx context.Context, membershipID, pin string) error {
	if !validPIN(pin) || weak[pin] {
		return fmt.Errorf("%w, and not an obvious one such as 1234", ErrBad)
	}
	return s.setPIN(ctx, membershipID, pin, StyleDigits)
}

func (s *Service) setPIN(ctx context.Context, membershipID, pin, style string) error {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO member_pins (membership_id, salt, hash, updated_at, failures, locked_until, style)
		VALUES (?, ?, ?, ?, 0, NULL, ?)
		ON CONFLICT (membership_id) DO UPDATE SET salt = excluded.salt, hash = excluded.hash, updated_at = excluded.updated_at, failures = 0, locked_until = NULL, style = excluded.style`,
		membershipID, salt, hash(pin, salt), s.now().Format(time.RFC3339), style)
	if err != nil {
		return err
	}
	// A new PIN ends any identification made with the old one.
	_, err = s.DB.ExecContext(ctx, `DELETE FROM display_identities WHERE membership_id = ?`, membershipID)
	return err
}

// Picture PINs: a picture PIN is 4 to 6 pictures out of 8, each standing for one of the digits 1 to 8,
// and is kept exactly like a digit PIN. It is for people who cannot read numbers yet.
const (
	StyleDigits   = "digits"
	StylePictures = "pictures"
)

// ErrBadPictures is a picture PIN that cannot be used.
var ErrBadPictures = errors.New("a picture PIN is 4 to 6 pictures, and not all the same one")

func validPictures(pin string) bool {
	if len(pin) < 4 || len(pin) > 6 {
		return false
	}
	same := true
	for _, c := range pin {
		if c < '1' || c > '8' {
			return false
		}
		if byte(c) != pin[0] {
			same = false
		}
	}
	return !same
}

// SetPicturePIN sets or replaces a member's PIN as pictures. pin is the digits 1 to 8 the pictures stand for.
func (s *Service) SetPicturePIN(ctx context.Context, membershipID, pin string) error {
	if !validPictures(pin) {
		return ErrBadPictures
	}
	if err := s.setPIN(ctx, membershipID, pin, StylePictures); err != nil {
		return err
	}
	return nil
}

// PINStyle says which keypad a member's PIN uses; empty when they have none.
func (s *Service) PINStyle(ctx context.Context, membershipID string) (string, error) {
	var st string
	err := s.DB.QueryRowContext(ctx, `SELECT style FROM member_pins WHERE membership_id = ?`, membershipID).Scan(&st)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return st, err
}

// ClearPIN removes a member's PIN and ends any identification as them at once.
func (s *Service) ClearPIN(ctx context.Context, membershipID string) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM member_pins WHERE membership_id = ?`, membershipID); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM display_identities WHERE membership_id = ?`, membershipID)
	return err
}

// HasPIN says whether a member has set a PIN.
func (s *Service) HasPIN(ctx context.Context, membershipID string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM member_pins WHERE membership_id = ?`, membershipID).Scan(&n)
	return n > 0, err
}

// People lists the group's active members who have set a PIN, by first name.
func (s *Service) People(ctx context.Context, groupID string) ([]Person, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.display_name, p.style FROM memberships m JOIN member_pins p ON p.membership_id = m.id
		WHERE m.group_id = ? AND m.removed_at IS NULL ORDER BY m.display_name, m.id`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Person{}
	for rows.Next() {
		var p Person
		var name string
		if err := rows.Scan(&p.MembershipID, &name, &p.Style); err != nil {
			return nil, err
		}
		p.FirstName = first(name)
		out = append(out, p)
	}
	return out, rows.Err()
}

func first(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return ""
}

// Identify checks a PIN and, if right, makes that member the person at the screen,
// replacing anyone before them. idle says how long to wait with nobody touching it.
func (s *Service) Identify(ctx context.Context, groupID, displayID, membershipID, pin string, idle time.Duration) (Identity, error) {
	idle = clampIdle(idle)
	now := s.now()
	var name, account string
	var salt, want []byte
	var failures int
	var locked sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT m.display_name, m.account_id, p.salt, p.hash, p.failures, p.locked_until
		FROM memberships m JOIN member_pins p ON p.membership_id = m.id
		WHERE m.id = ? AND m.group_id = ? AND m.removed_at IS NULL`, membershipID, groupID).Scan(&name, &account, &salt, &want, &failures, &locked)
	if errors.Is(err, sql.ErrNoRows) {
		// Spend the same time as a real check so a stranger cannot tell the difference.
		hash(pin, make([]byte, 16))
		return Identity{}, ErrWrong
	}
	if err != nil {
		return Identity{}, err
	}
	if locked.Valid {
		if t, err := time.Parse(time.RFC3339, locked.String); err == nil && t.After(now) {
			return Identity{}, ErrLocked
		}
	}
	if !validPIN(pin) || subtle.ConstantTimeCompare(hash(pin, salt), want) != 1 {
		failures++
		var until any
		if failures >= MaxWrong {
			until, failures = now.Add(LockFor).Format(time.RFC3339), 0
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE member_pins SET failures = ?, locked_until = ? WHERE membership_id = ?`, failures, until, membershipID); err != nil {
			return Identity{}, err
		}
		if until != nil {
			return Identity{}, ErrLocked
		}
		return Identity{}, ErrWrong
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE member_pins SET failures = 0, locked_until = NULL WHERE membership_id = ?`, membershipID); err != nil {
		return Identity{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO display_identities (display_id, membership_id, started_at, last_seen_at, idle_seconds)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (display_id) DO UPDATE SET membership_id = excluded.membership_id, started_at = excluded.started_at, last_seen_at = excluded.last_seen_at, idle_seconds = excluded.idle_seconds`,
		displayID, membershipID, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), int(idle.Seconds())); err != nil {
		return Identity{}, err
	}
	return Identity{MembershipID: membershipID, FirstName: first(name), AccountID: account, Expires: now.Add(idle)}, nil
}

func clampIdle(d time.Duration) time.Duration {
	if d <= 0 {
		return DefaultIdle
	}
	if d < MinIdle {
		return MinIdle
	}
	if d > MaxIdle {
		return MaxIdle
	}
	return d
}

// Current says who is at a screen now. It returns false when nobody is, or when
// the time is up, the person has left the group, or their PIN is gone; any of those
// returns the screen to its shared view. touch counts the call as someone using it.
func (s *Service) Current(ctx context.Context, groupID, displayID string, touch bool) (Identity, bool, error) {
	now := s.now()
	var membershipID, name, account, started, seen string
	var idleSec int
	err := s.DB.QueryRowContext(ctx, `SELECT i.membership_id, m.display_name, m.account_id, i.started_at, i.last_seen_at, i.idle_seconds
		FROM display_identities i JOIN memberships m ON m.id = i.membership_id JOIN member_pins p ON p.membership_id = m.id
		WHERE i.display_id = ? AND m.group_id = ? AND m.removed_at IS NULL`, displayID, groupID).Scan(&membershipID, &name, &account, &started, &seen, &idleSec)
	if errors.Is(err, sql.ErrNoRows) {
		_ = s.Clear(ctx, displayID)
		return Identity{}, false, nil
	}
	if err != nil {
		return Identity{}, false, err
	}
	st, _ := time.Parse(time.RFC3339Nano, started)
	ls, _ := time.Parse(time.RFC3339Nano, seen)
	idle := time.Duration(idleSec) * time.Second
	if !now.Before(ls.Add(idle)) || !now.Before(st.Add(MaxSession)) {
		return Identity{}, false, s.Clear(ctx, displayID)
	}
	exp := ls.Add(idle)
	if touch {
		if _, err := s.DB.ExecContext(ctx, `UPDATE display_identities SET last_seen_at = ? WHERE display_id = ?`, now.Format(time.RFC3339Nano), displayID); err != nil {
			return Identity{}, false, err
		}
		exp = now.Add(idle)
	}
	if max := st.Add(MaxSession); exp.After(max) {
		exp = max
	}
	return Identity{MembershipID: membershipID, FirstName: first(name), AccountID: account, Expires: exp}, true, nil
}

// Clear returns a screen to its shared view.
func (s *Service) Clear(ctx context.Context, displayID string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM display_identities WHERE display_id = ?`, displayID)
	return err
}
