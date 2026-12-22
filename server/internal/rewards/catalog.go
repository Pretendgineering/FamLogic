package rewards

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Approval modes for a catalog item.
const (
	ApprovalRequired = "required"
	ApprovalNone     = "none"
)

// Request statuses.
const (
	StatusPending   = "pending"
	StatusApproved  = "approved"
	StatusDeclined  = "declined"
	StatusCancelled = "cancelled"
)

// Item is one reward on offer.
type Item struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Cost     int    `json:"cost"`
	Approval string `json:"approval"`
	Retired  bool   `json:"retired"`
}

// Request is a person asking for a reward.
type Request struct {
	ID        string `json:"id"`
	MemberID  string `json:"memberId"`
	ItemID    string `json:"itemId"`
	Title     string `json:"title"`
	Cost      int    `json:"cost"`
	Status    string `json:"status"`
	DecidedBy string `json:"decidedBy,omitempty"`
	DecidedAt string `json:"decidedAt,omitempty"`
	Note      string `json:"note,omitempty"`
	At        string `json:"at"`
}

// Catalog lists the rewards, cheapest first. Retired ones show only when asked.
func (s *Service) Catalog(ctx context.Context, a Actor, withRetired bool) ([]Item, error) {
	if _, err := s.membership(ctx, a); err != nil {
		return nil, err
	}
	if ok, err := s.may(ctx, a, "view"); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotAllowed
	}
	q := `SELECT id, title, cost, approval, retired_at IS NOT NULL FROM reward_catalog WHERE group_id = ?`
	if !withRetired {
		q += ` AND retired_at IS NULL`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY cost, title, id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var i Item
		if err := rows.Scan(&i.ID, &i.Title, &i.Cost, &i.Approval, &i.Retired); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// AddItem puts a reward in the catalog. It needs the manage_catalog grant.
func (s *Service) AddItem(ctx context.Context, a Actor, title string, cost int, approval string) (Item, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Item{}, err
	}
	if ok, err := s.may(ctx, a, "manage_catalog"); err != nil {
		return Item{}, err
	} else if !ok {
		return Item{}, ErrNotAllowed
	}
	title = strings.TrimSpace(title)
	if approval == "" {
		approval = ApprovalRequired
	}
	if title == "" || utf8.RuneCountInString(title) > 100 || cost < 1 || cost > 100000 || (approval != ApprovalRequired && approval != ApprovalNone) {
		return Item{}, fmt.Errorf("%w: give a title of up to 100 characters and a cost of 1 to 100000 stars", ErrBad)
	}
	i := Item{ID: ids.New("rw", s.now()), Title: title, Cost: cost, Approval: approval}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO reward_catalog (id, group_id, title, cost, approval, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		i.ID, a.GroupID, i.Title, i.Cost, i.Approval, me, ts(s.now()))
	return i, err
}

// RetireItem takes a reward off offer. Requests already made keep their price.
func (s *Service) RetireItem(ctx context.Context, a Actor, id string) error {
	if _, err := s.membership(ctx, a); err != nil {
		return err
	}
	if ok, err := s.may(ctx, a, "manage_catalog"); err != nil {
		return err
	} else if !ok {
		return ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE reward_catalog SET retired_at = COALESCE(retired_at, ?) WHERE id = ? AND group_id = ?`, ts(s.now()), id, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Redeem asks for a reward. If nobody needs to approve it, the stars are spent
// now; otherwise it waits for an adult with the approve grant. The same change
// id returns the same request. An adult with the approve grant spends their own
// stars without waiting, and an item marked "none" needs no approval for anyone.
func (s *Service) Redeem(ctx context.Context, a Actor, itemID, changeID string) (Request, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Request{}, err
	}
	if ok, err := s.may(ctx, a, "request"); err != nil {
		return Request{}, err
	} else if !ok {
		return Request{}, ErrNotAllowed
	}
	if changeID == "" {
		return Request{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	approver, err := s.may(ctx, a, "approve")
	if err != nil {
		return Request{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Request{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO star_accounts (member_id, group_id, balance) VALUES (?, ?, 0)`, me, a.GroupID); err != nil {
		return Request{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE star_accounts SET balance = balance WHERE member_id = ?`, me); err != nil {
		return Request{}, err
	}
	var existing string
	err = tx.QueryRowContext(ctx, `SELECT id FROM reward_requests WHERE member_id = ? AND change_id = ?`, me, changeID).Scan(&existing)
	if err == nil {
		tx.Rollback()
		return s.request(ctx, existing)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Request{}, err
	}
	var it Item
	var retired sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT id, title, cost, approval, retired_at FROM reward_catalog WHERE id = ? AND group_id = ?`, itemID, a.GroupID).Scan(&it.ID, &it.Title, &it.Cost, &it.Approval, &retired)
	if errors.Is(err, sql.ErrNoRows) || retired.Valid {
		return Request{}, ErrNotFound
	}
	if err != nil {
		return Request{}, err
	}
	now := s.now()
	status := StatusPending
	instant := approver || it.Approval == ApprovalNone
	if instant {
		status = StatusApproved
	}
	id := ids.New("rq", now)
	decidedBy, decidedAt := any(nil), any(nil)
	if instant {
		decidedBy, decidedAt = "system", ts(now)
		if approver {
			decidedBy = me
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO reward_requests (id, group_id, member_id, item_id, title, cost, status, change_id, decided_by, decided_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, me, it.ID, it.Title, it.Cost, status, changeID, decidedBy, decidedAt, ts(now)); err != nil {
		return Request{}, err
	}
	if instant {
		if _, _, err := post(ctx, tx, posting{Group: a.GroupID, Member: me, Amount: -it.Cost, Kind: KindRedeem, Reason: it.Title, Actor: me, EventKey: "request:" + id, Floor: true, At: now}); err != nil {
			return Request{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Request{}, err
	}
	return s.request(ctx, id)
}

func (s *Service) request(ctx context.Context, id string) (Request, error) {
	var r Request
	var by, at sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id, member_id, item_id, title, cost, status, decided_by, decided_at, note, created_at FROM reward_requests WHERE id = ?`, id).
		Scan(&r.ID, &r.MemberID, &r.ItemID, &r.Title, &r.Cost, &r.Status, &by, &at, &r.Note, &r.At)
	r.DecidedBy, r.DecidedAt = by.String, at.String
	return r, err
}

// Requests lists reward requests: all of them for someone with the approve
// grant, otherwise only the actor's own. Status "" means every status.
func (s *Service) Requests(ctx context.Context, a Actor, status string) ([]Request, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	if ok, err := s.may(ctx, a, "view"); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotAllowed
	}
	all, err := s.may(ctx, a, "approve")
	if err != nil {
		return nil, err
	}
	q := `SELECT id FROM reward_requests WHERE group_id = ?`
	args := []any{a.GroupID}
	if !all {
		q += ` AND member_id = ?`
		args = append(args, me)
	}
	if status != "" {
		q += ` AND status = ?`
		args = append(args, status)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY created_at DESC, id DESC LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	var idl []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idl = append(idl, id)
	}
	rows.Close()
	out := []Request{}
	for _, id := range idl {
		r, err := s.request(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// Approve spends the stars and marks the request approved, once: approving an
// approved request returns it and spends nothing more. If the balance no longer
// covers it, it stays pending and the adult is told.
func (s *Service) Approve(ctx context.Context, a Actor, id string) (Request, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Request{}, err
	}
	if ok, err := s.may(ctx, a, "approve"); err != nil {
		return Request{}, err
	} else if !ok {
		return Request{}, ErrNotAllowed
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Request{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE reward_requests SET status = status WHERE id = ? AND group_id = ?`, id, a.GroupID); err != nil {
		return Request{}, err
	}
	var member, status, title string
	var cost int
	err = tx.QueryRowContext(ctx, `SELECT member_id, status, title, cost FROM reward_requests WHERE id = ? AND group_id = ?`, id, a.GroupID).Scan(&member, &status, &title, &cost)
	if errors.Is(err, sql.ErrNoRows) {
		return Request{}, ErrNotFound
	}
	if err != nil {
		return Request{}, err
	}
	switch status {
	case StatusApproved:
		tx.Rollback()
		return s.request(ctx, id)
	case StatusDeclined, StatusCancelled:
		return Request{}, ErrDecided
	}
	now := s.now()
	if _, _, err := post(ctx, tx, posting{Group: a.GroupID, Member: member, Amount: -cost, Kind: KindRedeem, Reason: title, Actor: me, EventKey: "request:" + id, Floor: true, At: now}); err != nil {
		return Request{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE reward_requests SET status = 'approved', decided_by = ?, decided_at = ? WHERE id = ?`, me, ts(now), id); err != nil {
		return Request{}, err
	}
	if err := tx.Commit(); err != nil {
		return Request{}, err
	}
	return s.request(ctx, id)
}

// Decline turns a pending request down with a reason the person can see.
func (s *Service) Decline(ctx context.Context, a Actor, id, reason string) (Request, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Request{}, err
	}
	if ok, err := s.may(ctx, a, "approve"); err != nil {
		return Request{}, err
	} else if !ok {
		return Request{}, ErrNotAllowed
	}
	if err := validReason(reason, true); err != nil {
		return Request{}, err
	}
	return s.close(ctx, a, id, StatusDeclined, me, strings.TrimSpace(reason))
}

// Cancel withdraws the actor's own pending request.
func (s *Service) Cancel(ctx context.Context, a Actor, id string) (Request, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Request{}, err
	}
	r, err := s.request(ctx, id)
	if err != nil || r.MemberID != me {
		return Request{}, ErrNotFound
	}
	return s.close(ctx, a, id, StatusCancelled, me, "")
}

func (s *Service) close(ctx context.Context, a Actor, id, status, by, note string) (Request, error) {
	var group string
	if err := s.DB.QueryRowContext(ctx, `SELECT group_id FROM reward_requests WHERE id = ?`, id).Scan(&group); err != nil || group != a.GroupID {
		return Request{}, ErrNotFound
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE reward_requests SET status = ?, decided_by = ?, decided_at = ?, note = ? WHERE id = ? AND group_id = ? AND status = 'pending'`,
		status, by, ts(s.now()), note, id, a.GroupID)
	if err != nil {
		return Request{}, err
	}
	r, err := s.request(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Request{}, ErrNotFound
	}
	if err != nil {
		return Request{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 && r.Status != status {
		return Request{}, ErrDecided
	}
	return r, nil
}
