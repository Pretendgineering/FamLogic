package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Default windows (spec 06L): a sender edits within 30 minutes and deletes for everyone within 24 hours.
// They are values here until a per-group setting exists; that setting is future work and the defaults are
// the spec's own.
const (
	EditWindow   = 30 * time.Minute
	DeleteWindow = 24 * time.Hour
	// HoldFor is how long deleted content is kept for reports before it is emptied (Proposed).
	HoldFor = 30 * 24 * time.Hour
	// MaxEmoji bounds a reaction; MaxReactions bounds the different ones on a message.
	MaxEmoji     = 16
	MaxReactions = 12
)

// ErrTooLate is an edit or delete outside its window.
var ErrTooLate = errors.New("it is too late to change that message")

// Reaction is one emoji on a message with how many people used it.
type Reaction struct {
	Emoji string
	Count int
	Mine  bool
}

// Version is a previous text of an edited message.
type Version struct {
	Text       string
	ReplacedAt string
}

func vaad(id string, n int) []byte { return []byte("chat:" + id + ":v" + itoa(n)) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

type msgRow struct {
	id, conv, group, sender, kind, sentAt, edited, deleted string
	sealed                                                 []byte
	version                                                int
}

// readable loads a message the actor may read in the conversation it is in, by the same windows Messages uses.
func (s *Service) readable(ctx context.Context, a records.Actor, id string) (msgRow, member, Conversation, error) {
	var r msgRow
	err := s.DB.QueryRowContext(ctx, `SELECT id, conversation_id, group_id, sender, kind, sent_at, edited_at, deleted_at, sealed,
		(SELECT COUNT(*) FROM chat_message_versions v WHERE v.message_id = chat_messages.id) FROM chat_messages WHERE id = ? AND group_id = ?`, id, a.GroupID).
		Scan(&r.id, &r.conv, &r.group, &r.sender, &r.kind, &r.sentAt, &r.edited, &r.deleted, &r.sealed, &r.version)
	if errors.Is(err, sql.ErrNoRows) {
		return r, member{}, Conversation{}, ErrNotFound
	}
	if err != nil {
		return r, member{}, Conversation{}, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return r, member{}, Conversation{}, err
	}
	c, err := s.conv(ctx, a.GroupID, r.conv)
	if err != nil {
		return r, member{}, Conversation{}, err
	}
	ws, mine, via, err := s.readWindows(ctx, a.GroupID, c, me)
	if err != nil {
		return r, member{}, Conversation{}, err
	}
	if !in(ws, r.sentAt) {
		return r, member{}, Conversation{}, ErrNotFound
	}
	if via && !mine {
		s.supervisedRead(ctx, a, r.id)
	}
	var hidden int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM chat_hidden WHERE message_id = ? AND membership_id = ?`, id, me.id).Scan(&hidden)
	if hidden > 0 {
		return r, member{}, Conversation{}, ErrNotFound
	}
	return r, me, c, nil
}

func (s *Service) open(ctx context.Context, group string, sealed []byte, aadb []byte) (string, error) {
	raw, err := s.Seal.Open(ctx, group, crypto.ClassSensitive, sealed, aadb)
	if err != nil {
		return "", err
	}
	var b body
	if err := json.Unmarshal(raw, &b); err != nil {
		return "", err
	}
	return b.Text, nil
}

// stillIn reports whether a person still takes part in a non-channel conversation (leaving ends writing).
func (s *Service) stillIn(ctx context.Context, c Conversation, me member) bool {
	if c.Kind == KindChannel {
		return true
	}
	var left string
	if err := s.DB.QueryRowContext(ctx, `SELECT left_at FROM chat_participants WHERE conversation_id = ? AND membership_id = ?`, c.ID, me.id).Scan(&left); err != nil {
		return false
	}
	return left == ""
}

// Edit replaces the text of my own message within the edit window. The previous text is kept, sealed, and
// shown to people who can read the message. The sent time does not change, so supervision still applies.
func (s *Service) Edit(ctx context.Context, a records.Actor, id, text string) (Message, error) {
	if err := s.need(ctx, a, "interact"); err != nil {
		return Message{}, err
	}
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > MaxBody {
		return Message{}, ErrBad
	}
	r, me, c, err := s.readable(ctx, a, id)
	if err != nil {
		return Message{}, err
	}
	if r.kind != MsgMessage || r.sender != me.id || r.deleted != "" || !s.stillIn(ctx, c, me) {
		return Message{}, ErrNotAllowed
	}
	sent, err := time.Parse(time.RFC3339Nano, r.sentAt)
	win, werr := s.Windows(ctx, a.GroupID)
	if err != nil || werr != nil || s.now().Sub(sent) > time.Duration(win.EditMinutes)*time.Minute {
		return Message{}, ErrTooLate
	}
	old, err := s.open(ctx, a.GroupID, r.sealed, aad(r.id))
	if err != nil {
		return Message{}, err
	}
	if old == text {
		return Message{}, ErrBad
	}
	n := r.version + 1
	keep, err := s.Seal.Seal(ctx, a.GroupID, crypto.ClassSensitive, mustBody(old), vaad(r.id, n))
	if err != nil {
		return Message{}, err
	}
	now, err := s.Seal.Seal(ctx, a.GroupID, crypto.ClassSensitive, mustBody(text), aad(r.id))
	if err != nil {
		return Message{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Message{}, err
	}
	defer tx.Rollback()
	at := stamp(s.now())
	if _, err := tx.ExecContext(ctx, `INSERT INTO chat_message_versions (message_id, version, replaced_at, sealed) VALUES (?, ?, ?, ?)`, r.id, n, at, keep); err != nil {
		return Message{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE chat_messages SET sealed = ?, edited_at = ? WHERE id = ?`, now, at, r.id); err != nil {
		return Message{}, err
	}
	if err := tx.Commit(); err != nil {
		return Message{}, err
	}
	return s.one(ctx, a, r.id)
}

func mustBody(t string) []byte {
	b, _ := json.Marshal(body{Text: t})
	return b
}

// Versions lists the earlier texts of an edited message, oldest first, to anyone who can read the message.
// A message deleted for everyone shows none.
func (s *Service) Versions(ctx context.Context, a records.Actor, id string) ([]Version, error) {
	if err := s.need(ctx, a, "view"); err != nil {
		return nil, err
	}
	r, _, _, err := s.readable(ctx, a, id)
	if err != nil {
		return nil, err
	}
	out := []Version{}
	if r.deleted != "" {
		return out, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT version, replaced_at, sealed FROM chat_message_versions WHERE message_id = ? ORDER BY version`, r.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var n int
		var at string
		var sealed []byte
		if err := rows.Scan(&n, &at, &sealed); err != nil {
			return nil, err
		}
		t, err := s.open(ctx, a.GroupID, sealed, vaad(r.id, n))
		if err != nil {
			return nil, err
		}
		out = append(out, Version{Text: t, ReplacedAt: at})
	}
	return out, rows.Err()
}

// Delete removes a message. For me hides only my copy, at any time. For everyone is the sender's own message
// within the delete window and leaves a placeholder; the content is held for reports until HoldFor has passed.
// Nobody removes someone else's message for others: Group Admin alone gives no moderation of private chat.
func (s *Service) Delete(ctx context.Context, a records.Actor, id string, everyone bool) error {
	if err := s.need(ctx, a, "interact"); err != nil {
		return err
	}
	r, me, _, err := s.readable(ctx, a, id)
	if err != nil {
		return err
	}
	if !everyone {
		_, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO chat_hidden (message_id, membership_id) VALUES (?, ?)`, r.id, me.id)
		return err
	}
	if !userKind(r.kind) || r.sender != me.id {
		return ErrNotAllowed
	}
	if r.deleted != "" {
		return nil
	}
	sent, err := time.Parse(time.RFC3339Nano, r.sentAt)
	win, werr := s.Windows(ctx, a.GroupID)
	if err != nil || werr != nil || s.now().Sub(sent) > time.Duration(win.DeleteMinutes)*time.Minute {
		return ErrTooLate
	}
	if _, err = s.DB.ExecContext(ctx, `UPDATE chat_messages SET deleted_at = ?, deleted_by = ?, held_until = ? WHERE id = ?`, stamp(s.now()), me.id, stamp(s.now().Add(HoldFor)), r.id); err != nil {
		return err
	}
	return s.dropPoll(ctx, a.GroupID, r.id, a)
}

// Sweep empties the content of messages deleted for everyone once their hold has passed, together with their
// earlier versions. The placeholder stays. It never touches a message that was not deleted.
func (s *Service) Sweep(ctx context.Context) error {
	now := stamp(s.now())
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM chat_pins WHERE expires_at <> '' AND expires_at <= ?`, now); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM chat_message_versions WHERE message_id IN (SELECT id FROM chat_messages WHERE deleted_at <> '' AND held_until <> '' AND held_until <= ? AND NOT EXISTS (SELECT 1 FROM chat_reports r WHERE r.message_id = chat_messages.id AND r.state = 'open'))`, now); err != nil {
		return err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, group_id FROM chat_messages WHERE deleted_at <> '' AND held_until <> '' AND held_until <= ? AND length(sealed) > 0 AND NOT EXISTS (SELECT 1 FROM chat_reports r WHERE r.message_id = chat_messages.id AND r.state = 'open')`, now)
	if err != nil {
		return err
	}
	type gone struct{ id, group string }
	var all []gone
	for rows.Next() {
		var g gone
		if err := rows.Scan(&g.id, &g.group); err != nil {
			rows.Close()
			return err
		}
		all = append(all, g)
	}
	rows.Close()
	for _, g := range all {
		if s.Files != nil {
			if err := s.Files.ForgetRecord(ctx, g.group, g.id); err != nil {
				return err
			}
		}
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM chat_attachments WHERE message_id = ?`, g.id); err != nil {
			return err
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE chat_messages SET sealed = x'' WHERE id = ?`, g.id); err != nil {
			return err
		}
	}
	return nil
}

// React adds or removes my emoji on a message I can read. One person may use several, up to MaxReactions
// different ones on a message.
func (s *Service) React(ctx context.Context, a records.Actor, id, emoji string, on bool) (Message, error) {
	if err := s.need(ctx, a, "interact"); err != nil {
		return Message{}, err
	}
	emoji = strings.TrimSpace(emoji)
	if emoji == "" || len(emoji) > MaxEmoji*4 || utf8.RuneCountInString(emoji) > MaxEmoji {
		return Message{}, ErrBad
	}
	r, me, c, err := s.readable(ctx, a, id)
	if err != nil {
		return Message{}, err
	}
	if !userKind(r.kind) || r.deleted != "" {
		return Message{}, ErrBad
	}
	if _, ok, err := s.participation(ctx, a.GroupID, c, me); err != nil || !ok || !s.stillIn(ctx, c, me) {
		if err != nil {
			return Message{}, err
		}
		return Message{}, ErrNotAllowed
	}
	if on {
		var kinds int
		s.DB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT emoji) FROM chat_reactions WHERE message_id = ? AND emoji <> ?`, r.id, emoji).Scan(&kinds)
		if kinds >= MaxReactions {
			return Message{}, ErrBad
		}
		_, err = s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO chat_reactions (message_id, membership_id, emoji) VALUES (?, ?, ?)`, r.id, me.id, emoji)
	} else {
		_, err = s.DB.ExecContext(ctx, `DELETE FROM chat_reactions WHERE message_id = ? AND membership_id = ? AND emoji = ?`, r.id, me.id, emoji)
	}
	if err != nil {
		return Message{}, err
	}
	return s.one(ctx, a, r.id)
}

// MarkRead records that I have read a conversation up to its newest message I can see.
func (s *Service) MarkRead(ctx context.Context, a records.Actor, conv string) error {
	if err := s.need(ctx, a, "view"); err != nil {
		return err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return err
	}
	c, err := s.conv(ctx, a.GroupID, conv)
	if err != nil {
		return err
	}
	ws, mine, _, err := s.readWindows(ctx, a.GroupID, c, me)
	if err != nil {
		return err
	}
	if len(ws) == 0 || !mine {
		return ErrNotFound
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO chat_reads (conversation_id, membership_id, read_through) VALUES (?, ?, ?)
		ON CONFLICT(conversation_id, membership_id) DO UPDATE SET read_through = excluded.read_through`, c.ID, me.id, stamp(s.now()))
	return err
}

// Unread counts the messages from other people, sent after I last read, that I can read.
func (s *Service) Unread(ctx context.Context, a records.Actor, c Conversation, me member) (int, error) {
	ws, mine, _, err := s.readWindows(ctx, a.GroupID, c, me)
	if err != nil || !mine {
		return 0, err
	}
	var through string
	s.DB.QueryRowContext(ctx, `SELECT read_through FROM chat_reads WHERE conversation_id = ? AND membership_id = ?`, c.ID, me.id).Scan(&through)
	rows, err := s.DB.QueryContext(ctx, `SELECT sent_at FROM chat_messages m WHERE conversation_id = ? AND kind IN (?, 'poll') AND sender <> ? AND sent_at > ?
		AND deleted_at = '' AND NOT EXISTS (SELECT 1 FROM chat_hidden h WHERE h.message_id = m.id AND h.membership_id = ?)`, c.ID, MsgMessage, me.id, through, me.id)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var at string
		if err := rows.Scan(&at); err != nil {
			return 0, err
		}
		if in(ws, at) {
			n++
		}
	}
	return n, rows.Err()
}

// Job names for emptying held deleted content.
const (
	JobKind = "chat.sweep"
	JobKey  = "chat:sweep"
)

// Register adds the sweep handler. Call it before the engine's loop starts.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(JobKind, func(ctx context.Context, r jobs.Run) error { return s.Sweep(ctx) })
	registerScheduled(e, s)
}

// EnsureSource keeps the sweep running hourly. Missed runs collapse into one.
func (s *Service) EnsureSource(ctx context.Context, e *jobs.Engine) error {
	if err := s.ensureScheduledSource(ctx, e); err != nil {
		return err
	}
	return e.Put(ctx, jobs.Source{Key: JobKey, Kind: JobKind, Start: "2026-01-01T00:00:00", Zone: "UTC", Rule: "FREQ=DAILY;BYHOUR=0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23;BYMINUTE=17", CatchUp: jobs.RunOnce, Grace: time.Hour})
}
