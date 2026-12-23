package chat

import (
	"context"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Limits on pins (Proposed).
const (
	MaxSharedPins   = 10
	MaxPersonalPins = 25
	MaxPinDays      = 365
)

// Pin is a pinned message, as the person asking sees it. Shared says everyone in the conversation sees it.
type Pin struct {
	ID        string
	Message   Message
	Shared    bool
	PinnedBy  string
	CreatedAt string
	ExpiresAt string
}

// PinInput says what to pin. Shared pins are for everyone in the conversation; ExpiresAt is optional.
type PinInput struct {
	MessageID string
	Shared    bool
	ExpiresAt string
}

// mayShare says who may pin for everyone: in a direct or group conversation anyone still taking part, in the
// family channel a Group Admin (Proposed).
func (s *Service) mayShare(ctx context.Context, c Conversation, me member) bool {
	if c.Kind == KindChannel {
		return me.admin && me.removed == ""
	}
	return s.stillIn(ctx, c, me)
}

// PinMessage pins a message I can read. It is a pointer, never a copy.
func (s *Service) PinMessage(ctx context.Context, a records.Actor, in PinInput) (string, error) {
	if err := s.need(ctx, a, "interact"); err != nil {
		return "", err
	}
	r, me, c, err := s.readable(ctx, a, in.MessageID)
	if err != nil {
		return "", err
	}
	if r.kind != MsgMessage || r.deleted != "" {
		return "", ErrBad
	}
	expires := ""
	if in.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, in.ExpiresAt)
		if err != nil || !t.After(s.now()) || t.After(s.now().Add(MaxPinDays*24*time.Hour)) {
			return "", ErrBad
		}
		expires = stamp(t)
	}
	owner, limit := me.id, MaxPersonalPins
	if in.Shared {
		if !s.mayShare(ctx, c, me) {
			return "", ErrNotAllowed
		}
		owner, limit = "", MaxSharedPins
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM chat_pins WHERE conversation_id = ? AND owner_id = ? AND (expires_at = '' OR expires_at > ?)`, c.ID, owner, stamp(s.now())).Scan(&n); err != nil {
		return "", err
	}
	if n >= limit {
		return "", ErrBad
	}
	id := ids.New("pin", s.now())
	// pinning the same message again replaces the earlier pin, so an expiry can be changed
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM chat_pins WHERE message_id = ? AND owner_id = ?`, r.id, owner); err != nil {
		return "", err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO chat_pins (id, group_id, conversation_id, message_id, owner_id, pinned_by, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, a.GroupID, c.ID, r.id, owner, me.id, stamp(s.now()), expires)
	return id, err
}

// Unpin removes a pin. My own personal pin, one I made for everyone, or, where I may pin for everyone, any shared one.
func (s *Service) Unpin(ctx context.Context, a records.Actor, pinID string) error {
	me, err := s.me(ctx, a)
	if err != nil {
		return err
	}
	var conv, owner, by string
	if err := s.DB.QueryRowContext(ctx, `SELECT conversation_id, owner_id, pinned_by FROM chat_pins WHERE id = ? AND group_id = ?`, pinID, a.GroupID).Scan(&conv, &owner, &by); err != nil {
		return ErrNotFound
	}
	c, err := s.conv(ctx, a.GroupID, conv)
	if err != nil {
		return err
	}
	if _, ok, err := s.participation(ctx, a.GroupID, c, me); err != nil {
		return err
	} else if !ok {
		return ErrNotFound
	}
	if owner != "" {
		if owner != me.id {
			return ErrNotFound // someone else's personal pin does not exist for me
		}
	} else if by != me.id && !s.mayShare(ctx, c, me) {
		return ErrNotAllowed
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM chat_pins WHERE id = ?`, pinID)
	return err
}

// Pins lists the pins in a conversation that I can see now: mine and the shared ones, only where I can still
// read the message, never for a message deleted for everyone, and never past an expiry.
func (s *Service) Pins(ctx context.Context, a records.Actor, convID string) ([]Pin, error) {
	if err := s.need(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return nil, err
	}
	c, err := s.conv(ctx, a.GroupID, convID)
	if err != nil {
		return nil, err
	}
	ws, mine, _, err := s.readWindows(ctx, a.GroupID, c, me)
	if err != nil {
		return nil, err
	}
	if len(ws) == 0 {
		return nil, ErrNotFound
	}
	blocked, err := s.blockedSet(ctx, a.GroupID, me.id)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.message_id, p.owner_id, COALESCE(x.display_name, ''), p.created_at, p.expires_at FROM chat_pins p LEFT JOIN memberships x ON x.id = p.pinned_by
		WHERE p.conversation_id = ? AND (p.owner_id = '' OR p.owner_id = ?) AND (p.expires_at = '' OR p.expires_at > ?) ORDER BY p.created_at DESC, p.id DESC`, c.ID, me.id, stamp(s.now()))
	if err != nil {
		return nil, err
	}
	type raw struct{ id, msg, owner, by, created, expires string }
	var all []raw
	for rows.Next() {
		var r raw
		if err := rows.Scan(&r.id, &r.msg, &r.owner, &r.by, &r.created, &r.expires); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, r)
	}
	rows.Close()
	out := []Pin{}
	for _, r := range all {
		m, err := s.one(ctx, a, r.msg)
		if err != nil || m.Deleted {
			continue // no longer readable by me, or deleted: the pin shows nothing
		}
		if mine && blocked[m.SenderID] && in(ws[:1], m.SentAt) && !in(ws[1:], m.SentAt) {
			continue // someone I blocked stays hidden here too
		}
		out = append(out, Pin{ID: r.id, Message: m, Shared: r.owner == "", PinnedBy: r.by, CreatedAt: r.created, ExpiresAt: r.expires})
	}
	return out, nil
}
