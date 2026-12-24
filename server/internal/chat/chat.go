// Package chat holds conversations and messages (S18, spec 02B to 02D, 06J, 06K).
//
// Message bodies are class sensitive and sealed per group. Messages are readable by the people in a
// conversation, from the time their history starts, and by nobody else except through Chat Supervision:
// an authorised guardian who is also a Group Admin reads, for a member they were designated for, only
// messages sent while supervision was on, and only while they still hold that authority. Being a Group
// Admin alone reads nothing.
package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/pretendgineering/famlogic/server/internal/audit"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the policy area for chat.
const Area = "chat"

// Kinds and limits.
const (
	KindChannel = "channel"
	KindDirect  = "direct"
	KindMulti   = "multi"

	MsgMessage = "message"
	MsgSystem  = "system"
	// MsgPoll is a message that carries a poll; its text is the question.
	MsgPoll = "poll"

	MaxBody      = 4000
	MaxTitle     = 60
	MaxMulti     = 10
	DefaultLimit = 50
	MaxLimit     = 200
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that chat request is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Notifier hands a notice to the outbox. Handing over is not delivery.
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// Service is chat.
type Service struct {
	DB     *sql.DB
	Allow  records.Authorize
	Seal   records.Sealer
	Notify Notifier
	Files  Files // nil turns attachments off
	Clock  func() time.Time
	// Audit, when set, is told whenever a guardian reads a conversation through Chat Supervision. It never holds anything up.
	Audit interface {
		RecordLater(ctx context.Context, e audit.Entry)
	}
	// Polls is the shared polls service; nil turns polls in Chat off.
	Polls PollService

	seen sync.Map // actor + conversation -> when a supervised read was last recorded
}

// supervisedRead puts a guardian's reading of someone else's conversation on the audit log: who, which conversation or message, never
// any text. A guardian's app asks for the same conversation again and again, so one entry covers ten minutes of reading it.
func (s *Service) supervisedRead(ctx context.Context, a records.Actor, target string) {
	if s.Audit == nil {
		return
	}
	now := s.now()
	key := a.AccountID + "|" + target
	if t, ok := s.seen.Load(key); ok && now.Sub(t.(time.Time)) < 10*time.Minute {
		return
	}
	s.seen.Store(key, now)
	s.Audit.RecordLater(ctx, audit.Entry{At: now, Group: a.GroupID, Actor: a.AccountID, Action: "chat.supervised.read", Target: target})
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z") }

// norm brings a stored time into the one fixed-width form used for comparing times as text.
func norm(v string) string {
	if v == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
		return stamp(t)
	}
	return v
}

func aad(id string) []byte { return []byte("chat:" + id) }

type member struct {
	id, account, name, joined, removed string
	admin                              bool
}

func (s *Service) member(ctx context.Context, group, id string) (member, error) {
	var m member
	var admin int
	var removed sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id, account_id, display_name, created_at, removed_at, is_group_admin FROM memberships WHERE id = ? AND group_id = ?`, id, group).
		Scan(&m.id, &m.account, &m.name, &m.joined, &removed, &admin)
	if errors.Is(err, sql.ErrNoRows) {
		return member{}, ErrNotFound
	}
	m.removed, m.admin = norm(removed.String), admin == 1
	m.joined = norm(m.joined)
	return m, err
}

func (s *Service) me(ctx context.Context, a records.Actor) (member, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return member{}, ErrNotFound
	}
	if err != nil {
		return member{}, err
	}
	// Whoever uses Chat first in a group settles default supervision before anything is read or sent, so a
	// supervised-by-default member's first message is already covered (02B).
	if err := s.ensureDefaults(ctx, a.GroupID); err != nil {
		return member{}, err
	}
	return s.member(ctx, a.GroupID, id)
}

func (s *Service) can(ctx context.Context, account, group, action string) (bool, error) {
	return s.Allow(ctx, account, group, Area, action)
}

func (s *Service) need(ctx context.Context, a records.Actor, action string) error {
	ok, err := s.can(ctx, a.AccountID, a.GroupID, action)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotAllowed
	}
	return nil
}

// Conversation is one conversation as the actor sees it.
type Conversation struct {
	ID             string
	Kind           string
	Title          string
	Participants   []Person
	Mine           bool // I take part
	ViaSupervision bool // I can read it only through Chat Supervision
	Supervised     bool // someone is supervising a person in it, shown to everyone in it
	SupervisedBy   []string
	CreatedAt      string
	LastAt         string
	Unread         int  // messages from others, readable by me, after I last read
	CanRemove      bool // I started this group conversation and may remove someone from it
}

// Person is a name and a membership id.
type Person struct {
	MembershipID string
	Name         string
}

// Message is one message or system notice.
type Message struct {
	ID       string
	SenderID string
	Sender   string
	Kind     string
	Text     string
	SentAt   string
	Mine     bool
	// Edited and EditedAt mark a message whose text was changed; Deleted marks one deleted for everyone, whose
	// text is then empty and shown as a placeholder.
	Edited    bool
	EditedAt  string
	Deleted   bool
	Reactions []Reaction
	// Attachments are the files on the message, empty once it is deleted for everyone.
	Attachments []Attachment
}

type window struct{ from, to string } // to is exclusive; "" is open

func in(ws []window, at string) bool {
	for _, w := range ws {
		if at >= w.from && (w.to == "" || at < w.to) {
			return true
		}
	}
	return false
}

func maxS(a, b string) string {
	if a > b {
		return a
	}
	return b
}

func minEnd(a, b string) string { // exclusive ends where "" is open
	switch {
	case a == "":
		return b
	case b == "":
		return a
	case a < b:
		return a
	}
	return b
}

func (s *Service) conv(ctx context.Context, group, id string) (Conversation, error) {
	var c Conversation
	err := s.DB.QueryRowContext(ctx, `SELECT id, kind, title, created_at FROM chat_conversations WHERE id = ? AND group_id = ?`, id, group).Scan(&c.ID, &c.Kind, &c.Title, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Conversation{}, ErrNotFound
	}
	return c, err
}

// participation is when a member takes part in a conversation: a window of times, or none.
func (s *Service) participation(ctx context.Context, group string, c Conversation, m member) (window, bool, error) {
	if c.Kind == KindChannel {
		to := ""
		if m.removed != "" {
			to = m.removed
		}
		return window{from: m.joined, to: to}, true, nil
	}
	var from, left string
	err := s.DB.QueryRowContext(ctx, `SELECT history_from, left_at FROM chat_participants WHERE conversation_id = ? AND membership_id = ?`, c.ID, m.id).Scan(&from, &left)
	if errors.Is(err, sql.ErrNoRows) {
		return window{}, false, nil
	}
	if err != nil {
		return window{}, false, err
	}
	to := minEnd(left, m.removed)
	return window{from: from, to: to}, true, nil
}

// authority reports whether someone may act as a guardian right now: an active Group Admin who still holds
// the supervise action. Losing either ends supervision reads, including of earlier supervised messages.
func (s *Service) authority(ctx context.Context, group string, m member) (bool, error) {
	if m.removed != "" || !m.admin {
		return false, nil
	}
	return s.can(ctx, m.account, group, "supervise")
}

// readWindows are the times the actor may read in a conversation, and how: as a participant, through
// supervision, or both.
func (s *Service) readWindows(ctx context.Context, group string, c Conversation, me member) (ws []window, mine, via bool, err error) {
	if w, ok, err := s.participation(ctx, group, c, me); err != nil {
		return nil, false, false, err
	} else if ok && me.removed == "" {
		ws, mine = append(ws, w), true
	}
	if ok, err := s.authority(ctx, group, me); err != nil || !ok {
		return ws, mine, false, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT supervised, start_at, end_at FROM chat_supervision WHERE group_id = ? AND guardian = ?`, group, me.id)
	if err != nil {
		return nil, false, false, err
	}
	type iv struct{ who, from, to string }
	var ivs []iv
	for rows.Next() {
		var v iv
		if err := rows.Scan(&v.who, &v.from, &v.to); err != nil {
			rows.Close()
			return nil, false, false, err
		}
		ivs = append(ivs, v)
	}
	rows.Close()
	for _, v := range ivs {
		sm, err := s.member(ctx, group, v.who)
		if err != nil {
			continue
		}
		p, ok, err := s.participation(ctx, group, c, sm)
		if err != nil {
			return nil, false, false, err
		}
		if !ok {
			continue
		}
		w := window{from: maxS(v.from, p.from), to: minEnd(v.to, p.to)}
		if w.to != "" && w.to <= w.from {
			continue
		}
		ws, via = append(ws, w), true
	}
	return ws, mine, via, nil
}

func (s *Service) people(ctx context.Context, c Conversation, group string) ([]Person, error) {
	var q string
	var args []any
	if c.Kind == KindChannel {
		q, args = `SELECT id, display_name FROM memberships WHERE group_id = ? AND removed_at IS NULL ORDER BY display_name, id`, []any{group}
	} else {
		q, args = `SELECT m.id, m.display_name FROM chat_participants p JOIN memberships m ON m.id = p.membership_id WHERE p.conversation_id = ? AND p.left_at = '' AND m.removed_at IS NULL ORDER BY m.display_name, m.id`, []any{c.ID}
	}
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Person{}
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.MembershipID, &p.Name); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// supervisedBy names the guardians currently supervising anyone in the conversation. It is worked out when
// read, so people who join after the notice was posted still see that it is supervised.
func (s *Service) supervisedBy(ctx context.Context, group string, people []Person) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, p := range people {
		rows, err := s.DB.QueryContext(ctx, `SELECT g.display_name FROM chat_supervision v JOIN memberships g ON g.id = v.guardian WHERE v.group_id = ? AND v.supervised = ? AND v.end_at = '' AND g.removed_at IS NULL`, group, p.MembershipID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				rows.Close()
				return nil, err
			}
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
		rows.Close()
	}
	sort.Strings(out)
	return out, nil
}

func (s *Service) view(ctx context.Context, group string, c Conversation, me member) (Conversation, bool, error) {
	_, mine, via, err := s.readWindows(ctx, group, c, me)
	if err != nil {
		return Conversation{}, false, err
	}
	if !mine && !via {
		return Conversation{}, false, nil
	}
	c.Mine, c.ViaSupervision = mine, via && !mine
	if c.Participants, err = s.people(ctx, c, group); err != nil {
		return Conversation{}, false, err
	}
	if c.SupervisedBy, err = s.supervisedBy(ctx, group, c.Participants); err != nil {
		return Conversation{}, false, err
	}
	c.Supervised = len(c.SupervisedBy) > 0
	_ = s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(sent_at), '') FROM chat_messages WHERE conversation_id = ?`, c.ID).Scan(&c.LastAt)
	return c, true, nil
}

// Channel returns the group channel, creating it the first time.
func (s *Service) Channel(ctx context.Context, a records.Actor) (Conversation, error) {
	if err := s.need(ctx, a, "view"); err != nil {
		return Conversation{}, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return Conversation{}, err
	}
	var id string
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM chat_conversations WHERE group_id = ? AND kind = ?`, a.GroupID, KindChannel).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		id = ids.New("cvs", s.now())
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO chat_conversations (id, group_id, kind, title, created_at) VALUES (?, ?, ?, ?, ?)`, id, a.GroupID, KindChannel, "Everyone", stamp(s.now())); err != nil {
			return Conversation{}, err
		}
		err = s.DB.QueryRowContext(ctx, `SELECT id FROM chat_conversations WHERE group_id = ? AND kind = ?`, a.GroupID, KindChannel).Scan(&id)
	}
	if err != nil {
		return Conversation{}, err
	}
	c, err := s.conv(ctx, a.GroupID, id)
	if err != nil {
		return Conversation{}, err
	}
	v, ok, err := s.view(ctx, a.GroupID, c, me)
	if err != nil || !ok {
		return Conversation{}, ErrNotFound
	}
	return v, nil
}

// List is the channel and every conversation I am in or may read through supervision.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Conversation, error) {
	ch, err := s.Channel(ctx, a)
	if err != nil {
		return nil, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM chat_conversations WHERE group_id = ? AND kind <> ? ORDER BY created_at, id`, a.GroupID, KindChannel)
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
	if ch.Unread, err = s.Unread(ctx, a, ch, me); err != nil {
		return nil, err
	}
	out := []Conversation{ch}
	for _, id := range idl {
		c, err := s.conv(ctx, a.GroupID, id)
		if err != nil {
			return nil, err
		}
		v, ok, err := s.view(ctx, a.GroupID, c, me)
		if err != nil {
			return nil, err
		}
		if ok {
			if v.Unread, err = s.Unread(ctx, a, c, me); err != nil {
				return nil, err
			}
			if v.Kind == KindMulti && v.Mine && len(v.Participants) > 2 {
				var starter string
				if err := s.DB.QueryRowContext(ctx, `SELECT created_by FROM chat_conversations WHERE id = ?`, c.ID).Scan(&starter); err == nil && starter == me.id && s.stillIn(ctx, c, me) {
					v.CanRemove = true
				}
			}
			out = append(out, v)
		}
	}
	sort.SliceStable(out[1:], func(i, j int) bool { return out[1+i].LastAt > out[1+j].LastAt })
	return out, nil
}

// StartInput starts a direct or private multi-person conversation.
type StartInput struct {
	Title string
	With  []string
}

// mayReach says whether I may start or join a conversation with someone: not if either of us blocked the other, and
// someone who may only message approved contacts, on either side, needs the approval first.
func (s *Service) mayReach(ctx context.Context, group string, me, o member) error {
	if b, err := s.blockedEither(ctx, group, me.id, o.id); err != nil {
		return err
	} else if b {
		return ErrNotAllowed
	}
	anyone, err := s.can(ctx, me.account, group, "message_anyone")
	if err != nil {
		return err
	}
	if !anyone {
		if ok, err := s.approved(ctx, group, me.id, o.id); err != nil {
			return err
		} else if !ok {
			return ErrNotAllowed
		}
	}
	oAny, err := s.can(ctx, o.account, group, "message_anyone")
	if err != nil {
		return err
	}
	if !oAny {
		if ok, err := s.approved(ctx, group, o.id, me.id); err != nil {
			return err
		} else if !ok {
			return ErrNotAllowed
		}
	}
	return nil
}

func pairKey(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return a + "|" + b
}

func (s *Service) approved(ctx context.Context, group, who, contact string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM chat_contacts WHERE group_id = ? AND membership_id = ? AND contact_id = ?`, group, who, contact).Scan(&n)
	return n > 0, err
}

// Start begins a conversation with the people named. Someone without the right to message anyone may only
// message approved contacts, and nobody may start a conversation with such a person unless that person has
// approved them: joining a group never opens a way to message a child.
func (s *Service) Start(ctx context.Context, a records.Actor, in StartInput) (Conversation, error) {
	if err := s.need(ctx, a, "interact"); err != nil {
		return Conversation{}, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return Conversation{}, err
	}
	title := strings.TrimSpace(in.Title)
	if utf8.RuneCountInString(title) > MaxTitle {
		return Conversation{}, ErrBad
	}
	others := []member{}
	seen := map[string]bool{me.id: true}
	for _, id := range in.With {
		if seen[id] {
			continue
		}
		seen[id] = true
		m, err := s.member(ctx, a.GroupID, id)
		if err != nil || m.removed != "" {
			return Conversation{}, ErrBad
		}
		if ok, err := s.can(ctx, m.account, a.GroupID, "view"); err != nil || !ok {
			return Conversation{}, ErrBad
		}
		others = append(others, m)
	}
	if len(others) == 0 || len(others)+1 > MaxMulti {
		return Conversation{}, ErrBad
	}
	for _, o := range others {
		if err := s.mayReach(ctx, a.GroupID, me, o); err != nil {
			return Conversation{}, err
		}
	}
	kind, key := KindMulti, ""
	if len(others) == 1 {
		kind, key = KindDirect, pairKey(me.id, others[0].id)
		var id string
		if err := s.DB.QueryRowContext(ctx, `SELECT id FROM chat_conversations WHERE group_id = ? AND kind = ? AND pair_key = ?`, a.GroupID, KindDirect, key).Scan(&id); err == nil {
			return s.get(ctx, a, me, id)
		}
		title = ""
	}
	now := s.now()
	id := ids.New("cvs", now)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Conversation{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO chat_conversations (id, group_id, kind, title, pair_key, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, id, a.GroupID, kind, title, key, me.id, stamp(now)); err != nil {
		return Conversation{}, err
	}
	for _, m := range append([]member{me}, others...) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO chat_participants (conversation_id, membership_id, joined_at, history_from) VALUES (?, ?, ?, ?)`, id, m.id, stamp(now), stamp(now)); err != nil {
			return Conversation{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Conversation{}, err
	}
	if kind == KindMulti {
		names := make([]string, 0, len(others))
		for _, o := range others {
			names = append(names, o.name)
		}
		if _, err := s.put(ctx, a.GroupID, id, "", MsgSystem, me.name+" started this conversation with "+joinNames(names)+". Everyone here sees only messages sent from now on."); err != nil {
			return Conversation{}, err
		}
	}
	return s.get(ctx, a, me, id)
}

func (s *Service) get(ctx context.Context, a records.Actor, me member, id string) (Conversation, error) {
	c, err := s.conv(ctx, a.GroupID, id)
	if err != nil {
		return Conversation{}, err
	}
	v, ok, err := s.view(ctx, a.GroupID, c, me)
	if err != nil || !ok {
		return Conversation{}, ErrNotFound
	}
	return v, nil
}

type body struct {
	Text string `json:"t"`
}

func (s *Service) put(ctx context.Context, group, conv, sender, kind, text string) (string, error) {
	if err := s.Seal.EnsureGroup(ctx, group); err != nil {
		return "", err
	}
	id := ids.New("msg", s.now())
	raw, _ := json.Marshal(body{Text: text})
	sealed, err := s.Seal.Seal(ctx, group, crypto.ClassSensitive, raw, aad(id))
	if err != nil {
		return "", err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO chat_messages (id, conversation_id, group_id, sender, kind, sent_at, sealed) VALUES (?, ?, ?, ?, ?, ?, ?)`, id, conv, group, sender, kind, stamp(s.now()), sealed)
	return id, err
}

// Send posts a message. Only someone taking part sends, and only while they take part: reading through
// supervision never lets a guardian write.
func (s *Service) Send(ctx context.Context, a records.Actor, convID, text string) (Message, error) {
	return s.send(ctx, a, convID, text, false)
}

func (s *Service) send(ctx context.Context, a records.Actor, convID, text string, hasFiles bool) (Message, error) {
	return s.sendKind(ctx, a, convID, text, hasFiles, MsgMessage)
}

// sendKind is send for a message of the given kind: an ordinary message, or the message that carries a poll.
func (s *Service) sendKind(ctx context.Context, a records.Actor, convID, text string, hasFiles bool, kind string) (Message, error) {
	if err := s.need(ctx, a, "interact"); err != nil {
		return Message{}, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return Message{}, err
	}
	text = strings.TrimSpace(text)
	if (text == "" && !hasFiles) || utf8.RuneCountInString(text) > MaxBody {
		return Message{}, ErrBad
	}
	c, err := s.conv(ctx, a.GroupID, convID)
	if err != nil {
		return Message{}, err
	}
	if _, ok, err := s.participation(ctx, a.GroupID, c, me); err != nil {
		return Message{}, err
	} else if !ok {
		return Message{}, ErrNotFound
	}
	if c.Kind != KindChannel {
		var left string
		if err := s.DB.QueryRowContext(ctx, `SELECT left_at FROM chat_participants WHERE conversation_id = ? AND membership_id = ?`, c.ID, me.id).Scan(&left); err != nil || left != "" {
			return Message{}, ErrNotFound
		}
	}
	people, err := s.people(ctx, c, a.GroupID)
	if err != nil {
		return Message{}, err
	}
	if c.Kind == KindDirect {
		for _, p := range people {
			if p.MembershipID == me.id {
				continue
			}
			if b, err := s.blockedEither(ctx, a.GroupID, me.id, p.MembershipID); err != nil {
				return Message{}, err
			} else if b {
				return Message{}, ErrNotAllowed
			}
		}
	}
	id, err := s.put(ctx, a.GroupID, c.ID, me.id, kind, text)
	if err != nil {
		return Message{}, err
	}
	if s.Notify != nil {
		for _, p := range people {
			if p.MembershipID == me.id {
				continue
			}
			if b, err := s.blockedEither(ctx, a.GroupID, me.id, p.MembershipID); err != nil || b {
				continue
			}
			if m, err := s.member(ctx, a.GroupID, p.MembershipID); err == nil {
				_, _, _ = s.Notify.Notify(ctx, notify.Notice{GroupID: a.GroupID, AccountID: m.account, Category: "chat", RecordRef: c.ID, Priority: notify.Normal})
			}
		}
	}
	return Message{ID: id, SenderID: me.id, Sender: me.name, Kind: kind, Text: text, SentAt: stamp(s.now()), Mine: true}, nil
}

// Messages reads a conversation newest first, only what the actor may read: a participant's own window, plus
// supervised intervals for a guardian. Limit defaults to 50.
func (s *Service) Messages(ctx context.Context, a records.Actor, convID string, limit int) ([]Message, error) {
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
	ws, mine, via, err := s.readWindows(ctx, a.GroupID, c, me)
	if err != nil {
		return nil, err
	}
	if len(ws) == 0 {
		return nil, ErrNotFound
	}
	if via && !mine {
		s.supervisedRead(ctx, a, c.ID)
	}
	blocked, err := s.blockedSet(ctx, a.GroupID, me.id)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	pollIDs, err := s.pollMessages(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.sender, COALESCE(x.display_name, ''), m.kind, m.sent_at, m.sealed, m.edited_at, m.deleted_at FROM chat_messages m LEFT JOIN memberships x ON x.id = m.sender
		WHERE m.conversation_id = ? AND NOT EXISTS (SELECT 1 FROM chat_hidden h WHERE h.message_id = m.id AND h.membership_id = ?) ORDER BY m.sent_at DESC, m.id DESC`, c.ID, me.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() && len(out) < limit {
		var m Message
		var sealed []byte
		var deleted string
		if err := rows.Scan(&m.ID, &m.SenderID, &m.Sender, &m.Kind, &m.SentAt, &sealed, &m.EditedAt, &deleted); err != nil {
			return nil, err
		}
		if !in(ws, m.SentAt) {
			continue
		}
		// What someone I blocked sends me is hidden, but a guardian still reads a supervised interval in full.
		if mine && blocked[m.SenderID] && in(ws[:1], m.SentAt) && !in(ws[1:], m.SentAt) {
			continue
		}
		m.Mine, m.Edited, m.Deleted = m.SenderID == me.id, m.EditedAt != "", deleted != ""
		if m.Kind == MsgMessage && pollIDs[m.ID] {
			m.Kind = MsgPoll
		}
		if !m.Deleted {
			if m.Text, err = s.open(ctx, a.GroupID, sealed, aad(m.ID)); err != nil {
				return nil, err
			}
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.fillAttachments(ctx, out); err != nil {
		return nil, err
	}
	return out, s.reactions(ctx, me, out)
}

// reactions fills in each message's reactions: how many people used each emoji and whether I did.
func (s *Service) reactions(ctx context.Context, me member, ms []Message) error {
	if len(ms) == 0 {
		return nil
	}
	at := map[string]int{}
	args := make([]any, 0, len(ms))
	marks := make([]string, 0, len(ms))
	for i, m := range ms {
		at[m.ID] = i
		args = append(args, m.ID)
		marks = append(marks, "?")
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT message_id, emoji, membership_id FROM chat_reactions WHERE message_id IN (`+strings.Join(marks, ",")+`) ORDER BY message_id, emoji`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, emoji, who string
		if err := rows.Scan(&id, &emoji, &who); err != nil {
			return err
		}
		m := &ms[at[id]]
		if m.Deleted {
			continue
		}
		found := false
		for i := range m.Reactions {
			if m.Reactions[i].Emoji == emoji {
				m.Reactions[i].Count++
				m.Reactions[i].Mine = m.Reactions[i].Mine || who == me.id
				found = true
			}
		}
		if !found {
			m.Reactions = append(m.Reactions, Reaction{Emoji: emoji, Count: 1, Mine: who == me.id})
		}
	}
	return rows.Err()
}

// one reads a single message the actor may read, as Messages would show it.
func (s *Service) one(ctx context.Context, a records.Actor, id string) (Message, error) {
	r, me, _, err := s.readable(ctx, a, id)
	if err != nil {
		return Message{}, err
	}
	var name string
	s.DB.QueryRowContext(ctx, `SELECT COALESCE(display_name, '') FROM memberships WHERE id = ?`, r.sender).Scan(&name)
	m := Message{ID: r.id, SenderID: r.sender, Sender: name, Kind: r.kind, SentAt: r.sentAt, EditedAt: r.edited, Edited: r.edited != "", Deleted: r.deleted != "", Mine: r.sender == me.id}
	if !m.Deleted {
		if m.Text, err = s.open(ctx, a.GroupID, r.sealed, aad(r.id)); err != nil {
			return Message{}, err
		}
	}
	ms := []Message{m}
	if err := s.fillAttachments(ctx, ms); err != nil {
		return Message{}, err
	}
	if err := s.reactions(ctx, me, ms); err != nil {
		return Message{}, err
	}
	return ms[0], nil
}
