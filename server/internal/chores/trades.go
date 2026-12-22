package chores

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/rewards"
)

// Trade statuses. Until a trade is effective the original assignment stands.
const (
	TradeOffered   = "offered"   // waiting for the other person
	TradeAccepted  = "accepted"  // both agree; waiting for a guardian
	TradeEffective = "effective" // the occurrence now belongs to the recipient
	TradeDeclined  = "declined"  // the recipient said no
	TradeWithdrawn = "withdrawn" // the offerer took it back
	TradeExpired   = "expired"   // nobody answered in time
	TradeRejected  = "rejected"  // a guardian said no
	TradeVoid      = "void"      // the occurrence changed before it could take effect
	TradeReversed  = "reversed"  // an adult gave it back
)

// offerLife is how long an offer stays open if the deadline is further off.
const offerLife = 48 * time.Hour

// Trade is an offer to swap one occurrence.
type Trade struct {
	ID            string `json:"id"`
	OccurrenceID  string `json:"occurrenceId"`
	ChoreID       string `json:"choreId"`
	Title         string `json:"title"`
	Offerer       string `json:"offerer"`
	Recipient     string `json:"recipient"`
	Amount        int    `json:"amount,omitempty"`
	Status        string `json:"status"`
	NeedsGuardian bool   `json:"needsGuardian"`
	Note          string `json:"note,omitempty"`
	CreatedAt     string `json:"createdAt"`
	ExpiresAt     string `json:"expiresAt"`
	DecidedBy     string `json:"decidedBy,omitempty"`
	DecidedAt     string `json:"decidedAt,omitempty"`
	// Responsible is who holds the occurrence right now: the offerer until the
	// trade is effective.
	Responsible string `json:"responsible"`
}

const tradeCols = `t.id, t.occurrence_id, o.chore_id, t.offerer, t.recipient, t.amount, t.status, t.needs_guardian, t.note, t.created_at, t.expires_at, t.decided_by, t.decided_at, o.assignee`

func scanTrade(sc interface{ Scan(...any) error }) (Trade, error) {
	var t Trade
	var g int
	err := sc.Scan(&t.ID, &t.OccurrenceID, &t.ChoreID, &t.Offerer, &t.Recipient, &t.Amount, &t.Status, &g, &t.Note, &t.CreatedAt, &t.ExpiresAt, &t.DecidedBy, &t.DecidedAt, &t.Responsible)
	t.NeedsGuardian = g == 1
	return t, err
}

func (s *Service) accountOf(ctx context.Context, q queryer, member string) (string, error) {
	var acc string
	err := q.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ?`, member).Scan(&acc)
	return acc, err
}

// managed reports whether a member needs a guardian: anyone without the assign
// grant, since roles are only presets of settings.
func (s *Service) managed(ctx context.Context, group, member string) (bool, error) {
	acc, err := s.accountOf(ctx, s.DB, member)
	if err != nil {
		return false, err
	}
	ok, err := s.Allow(ctx, acc, group, "tasks", "assign")
	return !ok, err
}

func (s *Service) trade(ctx context.Context, q queryer, group, id string) (Trade, error) {
	t, err := scanTrade(q.QueryRowContext(ctx, `SELECT `+tradeCols+` FROM chore_trades t JOIN chore_occurrences o ON o.id = t.occurrence_id WHERE t.id = ? AND t.group_id = ?`, id, group))
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

func (s *Service) withTitle(ctx context.Context, a Actor, t Trade) Trade {
	if tk, err := s.Tasks.Get(ctx, a, t.ChoreID); err == nil {
		t.Title = tk.Title
	}
	return t
}

// Offer puts one occurrence you hold up for a swap. The recipient must be able
// to do the chore. The same change id gives the same offer back.
func (s *Service) Offer(ctx context.Context, a Actor, occID, recipient string, amount int, note, changeID string) (Trade, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Trade{}, err
	}
	if ok, err := s.may(ctx, a, "complete"); err != nil {
		return Trade{}, err
	} else if !ok {
		return Trade{}, ErrNotAllowed
	}
	note = strings.TrimSpace(note)
	if changeID == "" || amount < 0 || amount > 1000 || utf8.RuneCountInString(note) > 300 {
		return Trade{}, fmt.Errorf("%w: give a change id, up to 1000 stars and a note of up to 300 characters", ErrBad)
	}
	if recipient == me {
		return Trade{}, fmt.Errorf("%w: you cannot trade with yourself", ErrBad)
	}
	if err := s.Sweep(ctx); err != nil {
		return Trade{}, err
	}
	var prior string
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM chore_trades WHERE offerer = ? AND change_id = ?`, me, changeID).Scan(&prior)
	if err == nil {
		t, err := s.trade(ctx, s.DB, a.GroupID, prior)
		return s.withTitle(ctx, a, t), err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Trade{}, err
	}
	o, _, err := s.open(ctx, a, occID)
	if err != nil {
		return Trade{}, err
	}
	if o.Status != StatusOpen {
		return Trade{}, ErrClosed
	}
	if o.set.Mode == ModeIndividual || o.set.Mode == ModeShared || o.set.Mode == ModeCollaborative {
		return Trade{}, fmt.Errorf("%w: only a chore with one named person can be traded", ErrBad)
	}
	if o.Assignee != me {
		return Trade{}, fmt.Errorf("%w: you can only offer a chore that is yours", ErrNotAllowed)
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, recipient, a.GroupID).Scan(&n); err != nil {
		return Trade{}, err
	}
	if n == 0 || !s.eligible(o.set, recipient) {
		return Trade{}, fmt.Errorf("%w: that person cannot take this chore", ErrBad)
	}
	due, _ := time.Parse(time.RFC3339, o.DueAt)
	exp := s.now().Add(offerLife)
	if due.Before(exp) {
		exp = due
	}
	id := ids.New("tr", s.now())
	_, err = s.DB.ExecContext(ctx, `INSERT INTO chore_trades (id, group_id, occurrence_id, offerer, recipient, amount, status, change_id, note, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, 'offered', ?, ?, ?, ?)`,
		id, a.GroupID, occID, me, recipient, amount, changeID, note, ts(s.now()), ts(exp))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return Trade{}, fmt.Errorf("%w: this chore already has an offer", ErrTaken)
		}
		return Trade{}, err
	}
	_ = s.note(ctx, s.DB, occID, me, "trade offered", "")
	t, err := s.trade(ctx, s.DB, a.GroupID, id)
	return s.withTitle(ctx, a, t), err
}

// close moves a trade from one of the from statuses to another in one step, so
// two answers cannot both win. It reports ErrClosed if the trade had already
// moved on.
func (s *Service) closeTrade(ctx context.Context, x execer, id, to, by string, from ...string) error {
	q := `UPDATE chore_trades SET status = ?, decided_by = ?, decided_at = ? WHERE id = ? AND status IN ('` + strings.Join(from, `','`) + `')`
	res, err := x.ExecContext(ctx, q, to, by, ts(s.now()), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrClosed
	}
	return nil
}

// apply gives the occurrence to the recipient, if it is still open and still the
// offerer's. Otherwise the trade is void and nothing changes.
func (s *Service) applyTrade(ctx context.Context, tx *sql.Tx, t Trade, by string) error {
	res, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET assignee = ?, assigned_via = '', bonus_locked = NULL, status_at = ? WHERE id = ? AND status = 'open' AND assignee = ?`,
		t.Recipient, ts(s.now()), t.OccurrenceID, t.Offerer)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrClosed
	}
	if err := s.closeTrade(ctx, tx, t.ID, TradeEffective, by, TradeOffered, TradeAccepted); err != nil {
		return err
	}
	return s.note(ctx, tx, t.OccurrenceID, by, "trade effective", t.Offerer+" to "+t.Recipient)
}

// Accept is the recipient agreeing. Both agreeing is enough between people who
// do not need a guardian; otherwise the trade waits for one and the original
// assignment stands until then.
func (s *Service) AcceptTrade(ctx context.Context, a Actor, id string) (Trade, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Trade{}, err
	}
	if ok, err := s.may(ctx, a, "complete"); err != nil {
		return Trade{}, err
	} else if !ok {
		return Trade{}, ErrNotAllowed
	}
	if err := s.Sweep(ctx); err != nil {
		return Trade{}, err
	}
	t, err := s.trade(ctx, s.DB, a.GroupID, id)
	if err != nil {
		return Trade{}, err
	}
	if t.Recipient != me {
		return Trade{}, ErrNotFound
	}
	if t.Status == TradeAccepted || t.Status == TradeEffective {
		return s.withTitle(ctx, a, t), nil // a second tap or a second device
	}
	if t.Status != TradeOffered {
		return Trade{}, ErrClosed
	}
	if t.Amount > 0 && s.Rewards != nil {
		_, bal, err := s.Rewards.Balance(ctx, Actor{AccountID: mustAcc(s, ctx, t.Offerer), GroupID: a.GroupID}, t.Offerer)
		if err == nil && bal < t.Amount {
			return Trade{}, fmt.Errorf("%w: %s does not have the stars to pay for it", ErrBad, "the person offering")
		}
	}
	m1, err := s.managed(ctx, a.GroupID, t.Offerer)
	if err != nil {
		return Trade{}, err
	}
	m2, err := s.managed(ctx, a.GroupID, t.Recipient)
	if err != nil {
		return Trade{}, err
	}
	guardian := m1 || m2
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Trade{}, err
	}
	defer tx.Rollback()
	if guardian {
		if _, err := tx.ExecContext(ctx, `UPDATE chore_trades SET needs_guardian = 1 WHERE id = ?`, id); err != nil {
			return Trade{}, err
		}
		if err := s.closeTrade(ctx, tx, id, TradeAccepted, me, TradeOffered); err != nil {
			return Trade{}, err
		}
		if err := s.note(ctx, tx, t.OccurrenceID, me, "trade accepted", "waiting for a guardian"); err != nil {
			return Trade{}, err
		}
	} else if err := s.applyTrade(ctx, tx, t, me); err != nil {
		if errors.Is(err, ErrClosed) {
			tx.Rollback()
			_ = s.closeTrade(ctx, s.DB, id, TradeVoid, "system", TradeOffered)
			return Trade{}, ErrClosed
		}
		return Trade{}, err
	}
	if err := tx.Commit(); err != nil {
		return Trade{}, err
	}
	t, err = s.trade(ctx, s.DB, a.GroupID, id)
	return s.withTitle(ctx, a, t), err
}

func mustAcc(s *Service, ctx context.Context, member string) string {
	acc, _ := s.accountOf(ctx, s.DB, member)
	return acc
}

// DeclineTrade is the recipient saying no.
func (s *Service) DeclineTrade(ctx context.Context, a Actor, id string) (Trade, error) {
	return s.answer(ctx, a, id, TradeDeclined, func(t Trade, me string) bool { return t.Recipient == me }, TradeOffered)
}

// WithdrawTrade is the offerer taking the offer back, before or after the
// recipient agreed, as long as it has not taken effect.
func (s *Service) WithdrawTrade(ctx context.Context, a Actor, id string) (Trade, error) {
	return s.answer(ctx, a, id, TradeWithdrawn, func(t Trade, me string) bool { return t.Offerer == me }, TradeOffered, TradeAccepted)
}

func (s *Service) answer(ctx context.Context, a Actor, id, to string, who func(Trade, string) bool, from ...string) (Trade, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Trade{}, err
	}
	if err := s.Sweep(ctx); err != nil {
		return Trade{}, err
	}
	t, err := s.trade(ctx, s.DB, a.GroupID, id)
	if err != nil {
		return Trade{}, err
	}
	if !who(t, me) {
		return Trade{}, ErrNotFound
	}
	if t.Status == to {
		return s.withTitle(ctx, a, t), nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Trade{}, err
	}
	defer tx.Rollback()
	if err := s.closeTrade(ctx, tx, id, to, me, from...); err != nil {
		return Trade{}, err
	}
	if err := s.note(ctx, tx, t.OccurrenceID, me, "trade "+to, ""); err != nil {
		return Trade{}, err
	}
	if err := tx.Commit(); err != nil {
		return Trade{}, err
	}
	t, err = s.trade(ctx, s.DB, a.GroupID, id)
	return s.withTitle(ctx, a, t), err
}

// ApproveTrade is a guardian letting an accepted trade take effect. The
// occurrence is checked again first: if it is no longer open or no longer the
// offerer's, the trade is void and nothing moves. It needs the assign grant.
func (s *Service) ApproveTrade(ctx context.Context, a Actor, id string) (Trade, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Trade{}, err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return Trade{}, err
	} else if !ok {
		return Trade{}, ErrNotAllowed
	}
	if err := s.Sweep(ctx); err != nil {
		return Trade{}, err
	}
	t, err := s.trade(ctx, s.DB, a.GroupID, id)
	if err != nil {
		return Trade{}, err
	}
	if t.Status == TradeEffective {
		return s.withTitle(ctx, a, t), nil
	}
	if t.Status != TradeAccepted {
		return Trade{}, ErrClosed
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Trade{}, err
	}
	defer tx.Rollback()
	if err := s.applyTrade(ctx, tx, t, me); err != nil {
		if errors.Is(err, ErrClosed) {
			tx.Rollback()
			_ = s.closeTrade(ctx, s.DB, id, TradeVoid, "system", TradeAccepted)
			return Trade{}, ErrClosed
		}
		return Trade{}, err
	}
	if err := tx.Commit(); err != nil {
		return Trade{}, err
	}
	t, err = s.trade(ctx, s.DB, a.GroupID, id)
	return s.withTitle(ctx, a, t), err
}

// RejectTrade is a guardian turning down an accepted trade. The original
// assignment and every balance stand. A reason is required.
func (s *Service) RejectTrade(ctx context.Context, a Actor, id, reason string) (Trade, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Trade{}, err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return Trade{}, err
	} else if !ok {
		return Trade{}, ErrNotAllowed
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 300 {
		return Trade{}, fmt.Errorf("%w: give a reason of up to 300 characters", ErrBad)
	}
	t, err := s.trade(ctx, s.DB, a.GroupID, id)
	if err != nil {
		return Trade{}, err
	}
	if t.Status == TradeRejected {
		return s.withTitle(ctx, a, t), nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Trade{}, err
	}
	defer tx.Rollback()
	if err := s.closeTrade(ctx, tx, id, TradeRejected, me, TradeAccepted); err != nil {
		return Trade{}, err
	}
	if err := s.note(ctx, tx, t.OccurrenceID, me, "trade rejected", reason); err != nil {
		return Trade{}, err
	}
	if err := tx.Commit(); err != nil {
		return Trade{}, err
	}
	t, err = s.trade(ctx, s.DB, a.GroupID, id)
	return s.withTitle(ctx, a, t), err
}

// ReverseTrade gives an effective trade back to the offerer while the occurrence
// is still open. It needs the assign grant and a reason.
func (s *Service) ReverseTrade(ctx context.Context, a Actor, id, reason string) (Trade, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Trade{}, err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return Trade{}, err
	} else if !ok {
		return Trade{}, ErrNotAllowed
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 300 {
		return Trade{}, fmt.Errorf("%w: give a reason of up to 300 characters", ErrBad)
	}
	t, err := s.trade(ctx, s.DB, a.GroupID, id)
	if err != nil {
		return Trade{}, err
	}
	if t.Status == TradeReversed {
		return s.withTitle(ctx, a, t), nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Trade{}, err
	}
	defer tx.Rollback()
	if err := s.closeTrade(ctx, tx, id, TradeReversed, me, TradeEffective); err != nil {
		return Trade{}, err
	}
	res, err := tx.ExecContext(ctx, `UPDATE chore_occurrences SET assignee = ?, assigned_via = '', status_at = ? WHERE id = ? AND status = 'open' AND assignee = ?`, t.Offerer, ts(s.now()), t.OccurrenceID, t.Recipient)
	if err != nil {
		return Trade{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Trade{}, ErrClosed // it is done or missed: nothing to give back
	}
	if err := s.note(ctx, tx, t.OccurrenceID, me, "trade reversed", reason); err != nil {
		return Trade{}, err
	}
	if err := tx.Commit(); err != nil {
		return Trade{}, err
	}
	t, err = s.trade(ctx, s.DB, a.GroupID, id)
	return s.withTitle(ctx, a, t), err
}

// Trades lists trades newest first. Everyone sees the ones they are part of;
// someone with the assign grant sees all of them.
func (s *Service) Trades(ctx context.Context, a Actor) ([]Trade, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	if err := s.Sweep(ctx); err != nil {
		return nil, err
	}
	all, err := s.may(ctx, a, "assign")
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+tradeCols+` FROM chore_trades t JOIN chore_occurrences o ON o.id = t.occurrence_id WHERE t.group_id = ? AND (? = 1 OR t.offerer = ? OR t.recipient = ?) ORDER BY t.created_at DESC, t.id DESC LIMIT 100`,
		a.GroupID, b2i(all), me, me)
	if err != nil {
		return nil, err
	}
	var list []Trade
	for rows.Next() {
		t, err := scanTrade(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, t)
	}
	rows.Close()
	out := []Trade{}
	for _, t := range list {
		if _, err := s.Tasks.Get(ctx, a, t.ChoreID); err != nil {
			continue // a chore I cannot see is not mine to follow
		}
		out = append(out, s.withTitle(ctx, a, t))
	}
	return out, nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// expireTrades closes offers nobody answered in time, and offers whose
// occurrence is no longer open or no longer the offerer's. Sweep runs it.
func (s *Service) expireTrades(ctx context.Context) error {
	now := ts(s.now())
	if _, err := s.DB.ExecContext(ctx, `UPDATE chore_trades SET status = 'expired', decided_by = 'system', decided_at = ? WHERE status IN ('offered', 'accepted') AND expires_at <= ?`, now, now); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE chore_trades SET status = 'void', decided_by = 'system', decided_at = ? WHERE status IN ('offered', 'accepted')
		AND occurrence_id IN (SELECT o.id FROM chore_occurrences o WHERE o.status <> 'open' OR o.assignee <> chore_trades.offerer)`, now)
	return err
}

// payTrade moves the agreed stars from the offerer to the person who did the
// chore, once, when the completion is verified. If the offerer no longer has
// them nothing moves and the history says so.
func (s *Service) payTrade(ctx context.Context, tx *sql.Tx, group, occID, completionID string, performers []string, title string) error {
	if s.Rewards == nil {
		return nil
	}
	var t Trade
	var g int
	err := tx.QueryRowContext(ctx, `SELECT id, offerer, recipient, amount FROM chore_trades WHERE occurrence_id = ? AND status = 'effective' AND amount > 0`, occID).Scan(&t.ID, &t.Offerer, &t.Recipient, &t.Amount)
	_ = g
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	did := false
	for _, p := range performers {
		if p == t.Recipient {
			did = true
		}
	}
	if !did {
		return nil
	}
	err = s.Rewards.Transfer(ctx, tx, group, t.Offerer, t.Recipient, "completion:"+completionID+":trade", t.Amount, title+" (traded)")
	if errors.Is(err, rewards.ErrInsufficient) {
		return s.note(ctx, tx, occID, "system", "trade payment skipped", "not enough stars")
	}
	return err
}
