package chat

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/polls"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// HostKind is the name Chat registers with the shared polls service: a poll is hosted by the chat message that
// carries it.
const HostKind = "chat"

// PollService is the part of the shared polls service Chat uses.
type PollService interface {
	Create(ctx context.Context, a records.Actor, in polls.Input) (polls.Poll, error)
	ReadOnlyOn(ctx context.Context, group, kind, hostID string) ([]polls.Poll, error)
	DropFromAudience(ctx context.Context, group, hostID, membership string) error
	RemoveOn(ctx context.Context, group, hostID string, as polls.Actor) error
}

// userKind is a message a person wrote, which can be reacted to, reported and deleted: a message or a poll.
func userKind(kind string) bool { return kind == MsgMessage }

// CreatePoll asks a poll in a conversation. It is a message first, so everything that applies to a message applies
// to it (who may send there, history, supervision, blocking, reports, deleting), and a poll on the shared polls
// service that hangs off that message, readable by the people in the conversation now and nobody else: people who
// join later do not see it, which matches how history works for messages.
func (s *Service) CreatePoll(ctx context.Context, a records.Actor, convID string, in polls.Input) (Message, polls.Poll, error) {
	if s.Polls == nil {
		return Message{}, polls.Poll{}, ErrNotAllowed
	}
	m, err := s.send(ctx, a, convID, in.Question, false)
	if err != nil {
		return Message{}, polls.Poll{}, err
	}
	// The row reserves the message as the host of exactly one poll; nobody can hang a poll on any other message.
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO chat_polls (message_id, conversation_id, group_id, done) VALUES (?, ?, ?, 0)`, m.ID, convID, a.GroupID); err != nil {
		return Message{}, polls.Poll{}, err
	}
	in.HostKind, in.HostID = HostKind, m.ID
	p, err := s.Polls.Create(ctx, a, in)
	if err != nil {
		// The poll did not take, so the message that announced it must not stay behind.
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM chat_polls WHERE message_id = ?`, m.ID)
		_, _ = s.DB.ExecContext(ctx, `UPDATE chat_messages SET deleted_at = ?, deleted_by = sender, held_until = ? WHERE id = ?`, stamp(s.now()), stamp(s.now()), m.ID)
		return Message{}, polls.Poll{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE chat_polls SET done = 1 WHERE message_id = ?`, m.ID); err != nil {
		return Message{}, polls.Poll{}, err
	}
	m.Kind = MsgPoll
	return m, p, nil
}

// Host lets the shared polls service ask who may see a poll that hangs off a chat message. Only the sender of a
// poll message, who may still write in the conversation, can put a poll on it, and only once.
func (s *Service) Host(ctx context.Context, a records.Actor, id string) (polls.HostInfo, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return polls.HostInfo{}, records.ErrNotFound
	}
	var conv, sender, deleted string
	if err := s.DB.QueryRowContext(ctx, `SELECT m.conversation_id, m.sender, m.deleted_at FROM chat_messages m JOIN chat_polls p ON p.message_id = m.id AND p.done = 0 WHERE m.id = ? AND m.group_id = ?`, id, a.GroupID).Scan(&conv, &sender, &deleted); err != nil {
		return polls.HostInfo{}, records.ErrNotFound
	}
	if sender != me.id || deleted != "" {
		return polls.HostInfo{}, records.ErrNotFound
	}
	c, err := s.conv(ctx, a.GroupID, conv)
	if err != nil {
		return polls.HostInfo{}, records.ErrNotFound
	}
	if _, ok, err := s.participation(ctx, a.GroupID, c, me); err != nil || !ok || !s.stillIn(ctx, c, me) {
		return polls.HostInfo{}, records.ErrNotFound
	}
	if c.Kind == KindChannel {
		return polls.HostInfo{Owner: me.id, Class: records.ClassSensitive, Audience: policy.Audience{Kind: policy.AudienceEveryone}}, nil
	}
	people, err := s.people(ctx, c, a.GroupID)
	if err != nil {
		return polls.HostInfo{}, err
	}
	ids := make([]string, 0, len(people))
	for _, p := range people {
		ids = append(ids, p.MembershipID)
	}
	return polls.HostInfo{Owner: me.id, Class: records.ClassSensitive, Audience: policy.Audience{Kind: policy.AudienceSelected, IDs: ids}}, nil
}

// SupervisedPoll is a poll a guardian reads in a supervised conversation, with the message that carries it.
type SupervisedPoll struct {
	MessageID string
	SentAt    string
	Poll      polls.Poll
}

// SupervisedPolls lists the polls in a conversation that a guardian may read through Chat Supervision: the ones
// made while supervision was on, and no others, read-only, with an anonymous poll staying anonymous. Reading is
// put on the audit log like reading the messages. It answers for no one else: the people in the conversation use
// the shared polls service itself.
func (s *Service) SupervisedPolls(ctx context.Context, a records.Actor, convID string) ([]SupervisedPoll, error) {
	if err := s.need(ctx, a, "view"); err != nil {
		return nil, err
	}
	if s.Polls == nil {
		return nil, ErrNotAllowed
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return nil, err
	}
	c, err := s.conv(ctx, a.GroupID, convID)
	if err != nil {
		return nil, err
	}
	ws, mine, via, err := s.readWindows(ctx, a.GroupID, c, me)
	if err != nil {
		return nil, err
	}
	if len(ws) == 0 || mine || !via {
		return nil, ErrNotFound
	}
	s.supervisedRead(ctx, a, c.ID)
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.sent_at FROM chat_polls p JOIN chat_messages m ON m.id = p.message_id WHERE p.conversation_id = ? AND p.done = 1 AND m.deleted_at = '' ORDER BY m.sent_at, m.id`, c.ID)
	if err != nil {
		return nil, err
	}
	type row struct{ id, sent string }
	var rs []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.sent); err != nil {
			rows.Close()
			return nil, err
		}
		if in(ws, r.sent) {
			rs = append(rs, r)
		}
	}
	rows.Close()
	out := []SupervisedPoll{}
	for _, r := range rs {
		ps, err := s.Polls.ReadOnlyOn(ctx, a.GroupID, HostKind, r.id)
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			out = append(out, SupervisedPoll{MessageID: r.id, SentAt: r.sent, Poll: p})
		}
	}
	return out, nil
}

// dropPoll removes the poll that hangs off a message that was deleted for everyone.
func (s *Service) dropPoll(ctx context.Context, group, messageID string, owner records.Actor) error {
	if s.Polls == nil {
		return nil
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM chat_polls WHERE message_id = ?`, messageID).Scan(&n); err != nil || n == 0 {
		return err
	}
	err := s.Polls.RemoveOn(ctx, group, messageID, owner)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, records.ErrNotFound) {
		return nil
	}
	return err
}

// leavePolls takes someone who left a conversation out of the audience of every poll in it.
func (s *Service) leavePolls(ctx context.Context, group, convID, membership string) error {
	if s.Polls == nil {
		return nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT message_id FROM chat_polls WHERE conversation_id = ?`, convID)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if err := s.Polls.DropFromAudience(ctx, group, id, membership); err != nil {
			return err
		}
	}
	return nil
}

// pollMessages is the set of messages in a conversation that carry a poll.
func (s *Service) pollMessages(ctx context.Context, convID string) (map[string]bool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT message_id FROM chat_polls WHERE conversation_id = ? AND done = 1`, convID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
