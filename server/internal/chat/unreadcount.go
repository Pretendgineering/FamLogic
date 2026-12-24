package chat

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// UnreadSummary says how many messages from other people are waiting in one conversation for one person, and
// when the newest of them was sent. It carries no message text, names or sender, so the alerts service can
// group and quiet chat alerts without reading anything private.
type UnreadSummary struct {
	Count  int
	Latest string // RFC 3339 time of the newest unread message, empty when there is none
}

// UnreadFor is the hook the alerts service calls. It counts only what that person may read, so a message
// outside a window they could never see (before they joined, or before supervision started) never counts. An
// account that is not in the conversation, or a conversation that does not exist, gets a zero summary and no
// error: there is nothing to alert about.
func (s *Service) UnreadFor(ctx context.Context, group, account, conversation string) (UnreadSummary, error) {
	a := records.Actor{AccountID: account, GroupID: group}
	me, err := s.me(ctx, a)
	if errors.Is(err, ErrNotFound) {
		return UnreadSummary{}, nil
	}
	if err != nil {
		return UnreadSummary{}, err
	}
	c, err := s.conv(ctx, group, conversation)
	if errors.Is(err, ErrNotFound) {
		return UnreadSummary{}, nil
	}
	if err != nil {
		return UnreadSummary{}, err
	}
	ws, mine, _, err := s.readWindows(ctx, group, c, me)
	if err != nil || !mine {
		return UnreadSummary{}, err
	}
	var through string
	if err := s.DB.QueryRowContext(ctx, `SELECT read_through FROM chat_reads WHERE conversation_id = ? AND membership_id = ?`, c.ID, me.id).Scan(&through); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return UnreadSummary{}, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT sent_at FROM chat_messages m WHERE conversation_id = ? AND kind IN (?, 'poll') AND sender <> ? AND sent_at > ?
		AND deleted_at = '' AND NOT EXISTS (SELECT 1 FROM chat_hidden h WHERE h.message_id = m.id AND h.membership_id = ?)`, c.ID, MsgMessage, me.id, through, me.id)
	if err != nil {
		return UnreadSummary{}, err
	}
	defer rows.Close()
	var out UnreadSummary
	for rows.Next() {
		var at string
		if err := rows.Scan(&at); err != nil {
			return UnreadSummary{}, err
		}
		if in(ws, at) {
			out.Count++
			if at > out.Latest {
				out.Latest = at
			}
		}
	}
	return out, rows.Err()
}
