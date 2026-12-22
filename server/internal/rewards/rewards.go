// Package rewards keeps the star ledger, the reward catalog and redemption
// requests (spec 06Y). The ledger is append-only: every entry says who it is
// for, who did it and which event caused it, and a mistake is corrected by a
// linked reversal, never an edit. An event key is unique, so one event can only
// ever pay once however often it is retried, replayed or sent from a second
// device. A balance can only be spent down to zero; each spend is a single
// compare-and-set on the account, so two devices going for the last affordable
// reward leave one winner.
package rewards

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area (spec 06Y).
const Area = "rewards"

// Entry kinds.
const (
	KindEarn     = "earn"
	KindBonus    = "bonus"
	KindRedeem   = "redeem"
	KindAdjust   = "adjust"
	KindReversal = "reversal"
)

// Errors, safe to show.
var (
	ErrBad          = errors.New("that is not valid")
	ErrNotAllowed   = records.ErrNotAllowed
	ErrNotFound     = records.ErrNotFound
	ErrInsufficient = errors.New("there are not enough stars for that")
	ErrDecided      = errors.New("that has already been decided")
)

// DB is what the ledger needs from a database or a transaction.
type DB interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

// Actor is who is acting, in one group.
type Actor = records.Actor

// Service runs rewards.
type Service struct {
	DB    *sql.DB
	Allow records.Authorize
	Now   func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func (s *Service) may(ctx context.Context, a Actor, action string) (bool, error) {
	return s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
}

func (s *Service) membership(ctx context.Context, a Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// Entry is one line of the ledger.
type Entry struct {
	ID         string `json:"id"`
	MemberID   string `json:"memberId"`
	Amount     int    `json:"amount"`
	Kind       string `json:"kind"`
	Reason     string `json:"reason,omitempty"`
	Actor      string `json:"actor"`
	ReversesID string `json:"reversesId,omitempty"`
	ReversedBy string `json:"reversedBy,omitempty"`
	// HabitID and HabitTitle say the entry came from a habit, so a manual
	// deduction is told apart from everything else.
	HabitID    string `json:"habitId,omitempty"`
	HabitTitle string `json:"habitTitle,omitempty"`
	At         string `json:"at"`
}

type posting struct {
	Group, Member string
	Amount        int
	Kind, Reason  string
	Actor         string
	EventKey      string
	Reverses      string
	Habit         string
	// Floor refuses a posting that would take the balance below zero.
	Floor bool
	At    time.Time
}

// post appends one entry and moves the balance, inside the caller's
// transaction. It returns the entry's id and whether it was new: an event key
// that was already posted returns the earlier entry and changes nothing.
func post(ctx context.Context, db DB, p posting) (string, bool, error) {
	if p.Amount == 0 {
		return "", false, fmt.Errorf("%w: an entry moves at least one star", ErrBad)
	}
	if _, err := db.ExecContext(ctx, `INSERT OR IGNORE INTO star_accounts (member_id, group_id, balance) VALUES (?, ?, 0)`, p.Member, p.Group); err != nil {
		return "", false, err
	}
	// Take the account's write lock before looking, so two postings queue.
	if _, err := db.ExecContext(ctx, `UPDATE star_accounts SET balance = balance WHERE member_id = ?`, p.Member); err != nil {
		return "", false, err
	}
	if p.EventKey != "" {
		var id string
		err := db.QueryRowContext(ctx, `SELECT id FROM star_ledger WHERE group_id = ? AND event_key = ?`, p.Group, p.EventKey).Scan(&id)
		if err == nil {
			return id, false, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", false, err
		}
	}
	q := `UPDATE star_accounts SET balance = balance + ? WHERE member_id = ?`
	args := []any{p.Amount, p.Member}
	if p.Floor && p.Amount < 0 {
		q += ` AND balance + ? >= 0`
		args = append(args, p.Amount)
	}
	res, err := db.ExecContext(ctx, q, args...)
	if err != nil {
		return "", false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", false, ErrInsufficient
	}
	id := ids.New("sl", p.At)
	var rev, key any
	if p.Reverses != "" {
		rev = p.Reverses
	}
	if p.EventKey != "" {
		key = p.EventKey
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO star_ledger (id, group_id, member_id, amount, kind, reason, actor_id, event_key, reverses_id, habit_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, p.Group, p.Member, p.Amount, p.Kind, p.Reason, p.Actor, key, rev, nilIfEmpty(p.Habit), ts(p.At)); err != nil {
		return "", false, err
	}
	return id, true, nil
}

// Earn credits stars for an event once. Chores call it when a completion is
// verified. kind is earn or bonus; key names the event ("completion:<id>:<member>").
func (s *Service) Earn(ctx context.Context, db DB, group, member, key string, amount int, kind, reason string) error {
	if kind != KindEarn && kind != KindBonus {
		return fmt.Errorf("%w: only earnings are posted this way", ErrBad)
	}
	if amount <= 0 {
		return nil
	}
	_, _, err := post(ctx, db, posting{Group: group, Member: member, Amount: amount, Kind: kind, Reason: reason, Actor: "system", EventKey: key, At: s.now()})
	return err
}

// ReverseEvent reverses every earning whose key starts with prefix and that has
// not been reversed. It is how undoing a completion takes its stars back, and it
// is never refused for a low balance: a correction must always be possible.
func (s *Service) ReverseEvent(ctx context.Context, db DB, group, prefix, by, reason string) error {
	rows, err := db.QueryContext(ctx, `SELECT id, member_id, amount FROM star_ledger WHERE group_id = ? AND event_key LIKE ? ESCAPE '\' AND (kind IN ('earn', 'bonus') OR (kind = 'adjust' AND event_key LIKE 'completion:%'))
		AND id NOT IN (SELECT reverses_id FROM star_ledger WHERE reverses_id IS NOT NULL)`, group, strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix)+"%")
	if err != nil {
		return err
	}
	type row struct {
		id, member string
		amount     int
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.member, &r.amount); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()
	for _, r := range list {
		if _, _, err := post(ctx, db, posting{Group: group, Member: r.member, Amount: -r.amount, Kind: KindReversal, Reason: reason, Actor: by, Reverses: r.id, At: s.now()}); err != nil {
			return err
		}
	}
	return nil
}

func validReason(r string, required bool) error {
	r = strings.TrimSpace(r)
	if required && r == "" {
		return fmt.Errorf("%w: give a reason", ErrBad)
	}
	if utf8.RuneCountInString(r) > 300 || strings.ContainsRune(r, 0) {
		return fmt.Errorf("%w: the reason is too long", ErrBad)
	}
	return nil
}

// inGroup checks that a membership belongs to the actor's group.
func (s *Service) inGroup(ctx context.Context, group, member string) error {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, member, group).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: that person is not in this group", ErrBad)
	}
	return nil
}

// target resolves whose ledger the actor means. Their own needs the view grant;
// someone else's needs view_all.
func (s *Service) target(ctx context.Context, a Actor, member string) (string, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return "", err
	}
	if member == "" || member == me {
		if ok, err := s.may(ctx, a, "view"); err != nil {
			return "", err
		} else if !ok {
			return "", ErrNotAllowed
		}
		return me, nil
	}
	if ok, err := s.may(ctx, a, "view_all"); err != nil {
		return "", err
	} else if !ok {
		return "", ErrNotAllowed
	}
	if err := s.inGroup(ctx, a.GroupID, member); err != nil {
		return "", err
	}
	return member, nil
}

// Balance is a member's stars. The ledger is the truth; the account row is a
// running total kept in step with it.
func (s *Service) Balance(ctx context.Context, a Actor, member string) (string, int, error) {
	who, err := s.target(ctx, a, member)
	if err != nil {
		return "", 0, err
	}
	var b int
	err = s.DB.QueryRowContext(ctx, `SELECT balance FROM star_accounts WHERE member_id = ?`, who).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return who, 0, nil
	}
	return who, b, err
}

// Ledger is a member's history, newest first.
func (s *Service) Ledger(ctx context.Context, a Actor, member string, limit int) ([]Entry, error) {
	who, err := s.target(ctx, a, member)
	if err != nil {
		return nil, err
	}
	if limit < 1 || limit > 500 {
		limit = 100
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.member_id, l.amount, l.kind, l.reason, l.actor_id, COALESCE(l.reverses_id, ''), COALESCE(r.id, ''), COALESCE(l.habit_id, ''), COALESCE(h.title, ''), l.created_at
		FROM star_ledger l LEFT JOIN star_ledger r ON r.reverses_id = l.id LEFT JOIN habits h ON h.id = l.habit_id WHERE l.member_id = ? ORDER BY l.created_at DESC, l.id DESC LIMIT ?`, who, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.MemberID, &e.Amount, &e.Kind, &e.Reason, &e.Actor, &e.ReversesID, &e.ReversedBy, &e.HabitID, &e.HabitTitle, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Adjust adds or removes stars by hand. It needs the adjust grant and a reason,
// is audited as its own entry, and cannot take the balance below zero. The same
// change id never applies twice.
func (s *Service) Adjust(ctx context.Context, a Actor, member string, amount int, reason, changeID string) (Entry, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Entry{}, err
	}
	if ok, err := s.may(ctx, a, "adjust"); err != nil {
		return Entry{}, err
	} else if !ok {
		return Entry{}, ErrNotAllowed
	}
	if changeID == "" || amount == 0 || amount > 100000 || amount < -100000 {
		return Entry{}, fmt.Errorf("%w: give a change id and an amount up to 100000 stars", ErrBad)
	}
	if err := validReason(reason, true); err != nil {
		return Entry{}, err
	}
	if err := s.inGroup(ctx, a.GroupID, member); err != nil {
		return Entry{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Entry{}, err
	}
	defer tx.Rollback()
	id, _, err := post(ctx, tx, posting{Group: a.GroupID, Member: member, Amount: amount, Kind: KindAdjust, Reason: strings.TrimSpace(reason), Actor: me,
		EventKey: "adjust:" + me + ":" + changeID, Floor: true, At: s.now()})
	if err != nil {
		return Entry{}, err
	}
	if err := tx.Commit(); err != nil {
		return Entry{}, err
	}
	return s.entry(ctx, id)
}

// Reverse corrects an earlier entry with a linked opposite one. It needs the
// adjust grant and a reason, works once per entry, and is never refused for a
// low balance, so a correction always restores the exact earlier balance.
func (s *Service) Reverse(ctx context.Context, a Actor, entryID, reason string) (Entry, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Entry{}, err
	}
	if ok, err := s.may(ctx, a, "adjust"); err != nil {
		return Entry{}, err
	} else if !ok {
		return Entry{}, ErrNotAllowed
	}
	if err := validReason(reason, true); err != nil {
		return Entry{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Entry{}, err
	}
	defer tx.Rollback()
	var member, kind string
	var amount int
	err = tx.QueryRowContext(ctx, `SELECT member_id, amount, kind FROM star_ledger WHERE id = ? AND group_id = ?`, entryID, a.GroupID).Scan(&member, &amount, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, ErrNotFound
	}
	if err != nil {
		return Entry{}, err
	}
	if kind == KindReversal {
		return Entry{}, fmt.Errorf("%w: a reversal cannot be reversed; make a new adjustment", ErrBad)
	}
	var done string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT id FROM star_ledger WHERE reverses_id = ?), '')`, entryID).Scan(&done); err != nil {
		return Entry{}, err
	}
	if done != "" {
		tx.Rollback()
		return s.entry(ctx, done) // already reversed: show that one
	}
	id, _, err := post(ctx, tx, posting{Group: a.GroupID, Member: member, Amount: -amount, Kind: KindReversal, Reason: strings.TrimSpace(reason), Actor: me, Reverses: entryID, At: s.now()})
	if err != nil {
		return Entry{}, err
	}
	if err := tx.Commit(); err != nil {
		return Entry{}, err
	}
	return s.entry(ctx, id)
}

func (s *Service) entry(ctx context.Context, id string) (Entry, error) {
	var e Entry
	err := s.DB.QueryRowContext(ctx, `SELECT l.id, l.member_id, l.amount, l.kind, l.reason, l.actor_id, COALESCE(l.reverses_id, ''), COALESCE(r.id, ''), COALESCE(l.habit_id, ''), COALESCE(h.title, ''), l.created_at
		FROM star_ledger l LEFT JOIN star_ledger r ON r.reverses_id = l.id LEFT JOIN habits h ON h.id = l.habit_id WHERE l.id = ?`, id).
		Scan(&e.ID, &e.MemberID, &e.Amount, &e.Kind, &e.Reason, &e.Actor, &e.ReversesID, &e.ReversedBy, &e.HabitID, &e.HabitTitle, &e.At)
	return e, err
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Transfer moves stars from one member to another as one event: a debit that
// cannot take the balance below zero, and a matching credit. The key makes it
// happen once. Undoing the event reverses both. It returns ErrInsufficient when
// the payer does not have the stars.
func (s *Service) Transfer(ctx context.Context, db DB, group, from, to, key string, amount int, reason string) error {
	if amount < 1 {
		return fmt.Errorf("%w: a transfer moves at least one star", ErrBad)
	}
	if _, _, err := post(ctx, db, posting{Group: group, Member: from, Amount: -amount, Kind: KindAdjust, Reason: reason, Actor: "system", EventKey: key + ":out", Floor: true, At: s.now()}); err != nil {
		return err
	}
	_, _, err := post(ctx, db, posting{Group: group, Member: to, Amount: amount, Kind: KindEarn, Reason: reason, Actor: "system", EventKey: key + ":in", At: s.now()})
	return err
}
