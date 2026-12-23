package chat

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"encoding/json"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Limits on scheduled messages (Proposed).
const (
	MaxScheduled    = 50
	ScheduleMinLead = time.Minute
	ScheduleMaxDays = 365
)

// States of a scheduled message.
const (
	SchedPending   = "pending"
	SchedHeld      = "held" // waiting for the sender to look at it
	SchedSent      = "sent"
	SchedCancelled = "cancelled"
	SchedFailed    = "failed" // could not be sent and never will be, with the reason
)

// Scheduled is a message waiting for its time.
type Scheduled struct {
	ID             string
	ConversationID string
	Text           string
	SendAt         string
	State          string
	Reason         string
}

// audience is who would receive a message now and who is supervising them. If it differs from what it was when
// the message was scheduled, the change is material and the sender looks again before it goes.
func (s *Service) audience(ctx context.Context, group string, c Conversation) (string, error) {
	if c.Kind == KindChannel {
		return "channel", nil // people joining or leaving the family channel is not a change of audience
	}
	people, err := s.people(ctx, c, group)
	if err != nil {
		return "", err
	}
	ids := make([]string, 0, len(people))
	for _, p := range people {
		ids = append(ids, p.MembershipID)
	}
	guards, err := s.supervisedBy(ctx, group, people)
	if err != nil {
		return "", err
	}
	return strings.Join(ids, ",") + "|" + strings.Join(guards, ","), nil
}

func (s *Service) parseWhen(at string) (string, error) {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil || t.Before(s.now().Add(ScheduleMinLead)) || t.After(s.now().Add(ScheduleMaxDays*24*time.Hour)) {
		return "", ErrBad
	}
	return stamp(t), nil
}

// Schedule holds a message to be sent later into a conversation I take part in.
func (s *Service) Schedule(ctx context.Context, a records.Actor, convID, text, sendAt string) (Scheduled, error) {
	if err := s.need(ctx, a, "interact"); err != nil {
		return Scheduled{}, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return Scheduled{}, err
	}
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > MaxBody {
		return Scheduled{}, ErrBad
	}
	when, err := s.parseWhen(sendAt)
	if err != nil {
		return Scheduled{}, err
	}
	c, err := s.conv(ctx, a.GroupID, convID)
	if err != nil {
		return Scheduled{}, err
	}
	if _, ok, err := s.participation(ctx, a.GroupID, c, me); err != nil {
		return Scheduled{}, err
	} else if !ok || !s.stillIn(ctx, c, me) {
		return Scheduled{}, ErrNotFound
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM chat_scheduled WHERE sender = ? AND state IN ('pending', 'held')`, me.id).Scan(&n); err != nil {
		return Scheduled{}, err
	}
	if n >= MaxScheduled {
		return Scheduled{}, ErrBad
	}
	aud, err := s.audience(ctx, a.GroupID, c)
	if err != nil {
		return Scheduled{}, err
	}
	if err := s.Seal.EnsureGroup(ctx, a.GroupID); err != nil {
		return Scheduled{}, err
	}
	id := ids.New("sch", s.now())
	raw, _ := json.Marshal(body{Text: text})
	sealed, err := s.Seal.Seal(ctx, a.GroupID, crypto.ClassSensitive, raw, aad(id))
	if err != nil {
		return Scheduled{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO chat_scheduled (id, group_id, conversation_id, sender, send_at, sealed, audience, state, reason, created_at, sent_message_id) VALUES (?, ?, ?, ?, ?, ?, ?, 'pending', '', ?, '')`,
		id, a.GroupID, c.ID, me.id, when, sealed, aud, stamp(s.now())); err != nil {
		return Scheduled{}, err
	}
	return Scheduled{ID: id, ConversationID: c.ID, Text: text, SendAt: when, State: SchedPending}, nil
}

type schedRow struct {
	id, group, conv, sender, sendAt, audience, state, reason string
	sealed                                                   []byte
}

func (s *Service) load(ctx context.Context, where string, args ...any) ([]schedRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, group_id, conversation_id, sender, send_at, audience, state, reason, sealed FROM chat_scheduled WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []schedRow
	for rows.Next() {
		var r schedRow
		if err := rows.Scan(&r.id, &r.group, &r.conv, &r.sender, &r.sendAt, &r.audience, &r.state, &r.reason, &r.sealed); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Scheduled lists my messages waiting for their time, held for my review, or that could not be sent.
func (s *Service) Scheduled(ctx context.Context, a records.Actor) ([]Scheduled, error) {
	if err := s.need(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return nil, err
	}
	rs, err := s.load(ctx, `group_id = ? AND sender = ? AND state IN ('pending', 'held', 'failed') ORDER BY send_at, id`, a.GroupID, me.id)
	if err != nil {
		return nil, err
	}
	out := []Scheduled{}
	for _, r := range rs {
		txt, err := s.open(ctx, a.GroupID, r.sealed, aad(r.id))
		if err != nil {
			return nil, err
		}
		out = append(out, Scheduled{ID: r.id, ConversationID: r.conv, Text: txt, SendAt: r.sendAt, State: r.state, Reason: r.reason})
	}
	return out, nil
}

func (s *Service) mine(ctx context.Context, a records.Actor, id string) (schedRow, member, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return schedRow{}, member{}, err
	}
	rs, err := s.load(ctx, `id = ? AND group_id = ? AND sender = ?`, id, a.GroupID, me.id)
	if err != nil || len(rs) == 0 {
		if err == nil {
			err = ErrNotFound
		}
		return schedRow{}, member{}, err
	}
	return rs[0], me, nil
}

// EditScheduled changes the words or the time of a message that has not gone. The audience is taken afresh, so
// looking at a held message and saving it is what lets it go.
func (s *Service) EditScheduled(ctx context.Context, a records.Actor, id, text, sendAt string) (Scheduled, error) {
	r, me, err := s.mine(ctx, a, id)
	if err != nil {
		return Scheduled{}, err
	}
	if r.state != SchedPending && r.state != SchedHeld {
		return Scheduled{}, ErrNotFound
	}
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > MaxBody {
		return Scheduled{}, ErrBad
	}
	when, err := s.parseWhen(sendAt)
	if err != nil {
		return Scheduled{}, err
	}
	c, err := s.conv(ctx, a.GroupID, r.conv)
	if err != nil {
		return Scheduled{}, err
	}
	if !s.stillIn(ctx, c, me) {
		return Scheduled{}, ErrNotFound
	}
	aud, err := s.audience(ctx, a.GroupID, c)
	if err != nil {
		return Scheduled{}, err
	}
	raw, _ := json.Marshal(body{Text: text})
	sealed, err := s.Seal.Seal(ctx, a.GroupID, crypto.ClassSensitive, raw, aad(id))
	if err != nil {
		return Scheduled{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE chat_scheduled SET sealed = ?, send_at = ?, audience = ?, state = 'pending', reason = '' WHERE id = ?`, sealed, when, aud, id); err != nil {
		return Scheduled{}, err
	}
	return Scheduled{ID: id, ConversationID: r.conv, Text: text, SendAt: when, State: SchedPending}, nil
}

// CancelScheduled stops a message that has not gone. Nothing is sent and nobody is told.
func (s *Service) CancelScheduled(ctx context.Context, a records.Actor, id string) error {
	r, _, err := s.mine(ctx, a, id)
	if err != nil {
		return err
	}
	if r.state != SchedPending && r.state != SchedHeld && r.state != SchedFailed {
		return ErrNotFound
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE chat_scheduled SET state = 'cancelled', sealed = x'' WHERE id = ?`, id)
	return err
}

// SendHeld sends a held message now, after the sender has looked at who would receive it.
func (s *Service) SendHeld(ctx context.Context, a records.Actor, id string) (Message, error) {
	r, _, err := s.mine(ctx, a, id)
	if err != nil {
		return Message{}, err
	}
	if r.state != SchedHeld {
		return Message{}, ErrNotFound
	}
	m, reason := s.deliver(ctx, r, true)
	if reason != "" {
		return Message{}, ErrNotAllowed
	}
	return m, nil
}

// deliver sends one scheduled message after checking it again. It returns the message, or the plain reason it
// was held or failed. A held message stays for the sender; a failed one never will go.
func (s *Service) deliver(ctx context.Context, r schedRow, confirmed bool) (Message, string) {
	set := func(state, reason string) {
		_, _ = s.DB.ExecContext(ctx, `UPDATE chat_scheduled SET state = ?, reason = ? WHERE id = ?`, state, reason, r.id)
	}
	sender, err := s.member(ctx, r.group, r.sender)
	if err != nil || sender.removed != "" {
		set(SchedFailed, "You are no longer in this group.")
		return Message{}, "gone"
	}
	c, err := s.conv(ctx, r.group, r.conv)
	if err != nil {
		set(SchedFailed, "That conversation is no longer there.")
		return Message{}, "gone"
	}
	if !s.stillIn(ctx, c, sender) {
		set(SchedFailed, "You are no longer in this conversation.")
		return Message{}, "gone"
	}
	if !confirmed {
		aud, err := s.audience(ctx, r.group, c)
		if err != nil {
			return Message{}, "error"
		}
		if aud != r.audience {
			set(SchedHeld, "The people who would receive this changed since you scheduled it. Look at it and send it, change it or cancel it.")
			return Message{}, "held"
		}
	}
	text, err := s.open(ctx, r.group, r.sealed, aad(r.id))
	if err != nil {
		return Message{}, "error"
	}
	m, err := s.send(ctx, records.Actor{AccountID: sender.account, GroupID: r.group}, r.conv, text, false)
	if err != nil {
		if errors.Is(err, ErrNotAllowed) {
			set(SchedFailed, "You can no longer send this message here.")
		} else {
			set(SchedFailed, "This message could not be sent.")
		}
		return Message{}, "failed"
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE chat_scheduled SET state = 'sent', sent_message_id = ?, sealed = x'' WHERE id = ?`, m.ID, r.id)
	return m, ""
}

// SendDue sends every scheduled message whose time has come.
func (s *Service) SendDue(ctx context.Context) error {
	rs, err := s.load(ctx, `state = 'pending' AND send_at <= ? ORDER BY send_at, id`, stamp(s.now()))
	if err != nil {
		return err
	}
	for _, r := range rs {
		s.deliver(ctx, r, false)
	}
	return nil
}

// Job names for sending what is due.
const (
	ScheduledJobKind = "chat.scheduled"
	ScheduledJobKey  = "chat:scheduled"
)

func registerScheduled(e *jobs.Engine, s *Service) {
	e.Register(ScheduledJobKind, func(ctx context.Context, r jobs.Run) error { return s.SendDue(ctx) })
}

func (s *Service) ensureScheduledSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: ScheduledJobKey, Kind: ScheduledJobKind, Start: "2026-01-01T00:00:00", Zone: "UTC", Rule: "FREQ=DAILY;BYHOUR=0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23;BYMINUTE=0,5,10,15,20,25,30,35,40,45,50,55", CatchUp: jobs.RunOnce, Grace: 10 * time.Minute})
}
