package chat

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"encoding/json"
	"github.com/pretendgineering/famlogic/server/internal/blobs"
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
	// Repeat is "", daily, weekly or monthly; RepeatUntil is when a repeating message stops. Files are the files
	// it carries, which a repeating message never has.
	Repeat      string
	RepeatUntil string
	Files       []Attachment
}

// ScheduleInput is everything that can be said about a scheduled message.
type ScheduleInput struct {
	ConversationID string
	Text           string
	SendAt         string
	Repeat         string
	RepeatUntil    string // optional; a repeating message stops after a year at most
	Files          []string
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
	return s.ScheduleWith(ctx, a, ScheduleInput{ConversationID: convID, Text: text, SendAt: sendAt})
}

var repeats = map[string]bool{"": true, "daily": true, "weekly": true, "monthly": true}

// next is the time after t that a repeating message goes again.
func next(t time.Time, repeat string) time.Time {
	switch repeat {
	case "daily":
		return t.AddDate(0, 0, 1)
	case "weekly":
		return t.AddDate(0, 0, 7)
	}
	y, m, d := t.Date()
	first := time.Date(y, m+1, 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	if d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
}

// untilFor checks and fills in when a repeating message stops: at most a year after it first goes.
func (s *Service) untilFor(when time.Time, repeat, until string) (string, error) {
	if repeat == "" {
		if until != "" {
			return "", ErrBad
		}
		return "", nil
	}
	limit := when.Add(ScheduleMaxDays * 24 * time.Hour)
	if until == "" {
		return stamp(limit), nil
	}
	t, err := time.Parse(time.RFC3339, until)
	if err != nil || !t.After(when) || t.After(limit) {
		return "", ErrBad
	}
	return stamp(t), nil
}

// ScheduleWith holds a message, optionally with files or repeating (never both), to be sent later.
func (s *Service) ScheduleWith(ctx context.Context, a records.Actor, in ScheduleInput) (Scheduled, error) {
	if err := s.need(ctx, a, "interact"); err != nil {
		return Scheduled{}, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return Scheduled{}, err
	}
	text := strings.TrimSpace(in.Text)
	if (text == "" && len(in.Files) == 0) || utf8.RuneCountInString(text) > MaxBody || !repeats[in.Repeat] || (in.Repeat != "" && len(in.Files) > 0) {
		return Scheduled{}, ErrBad
	}
	when, err := s.parseWhen(in.SendAt)
	if err != nil {
		return Scheduled{}, err
	}
	first, _ := time.Parse(time.RFC3339Nano, when)
	until, err := s.untilFor(first, in.Repeat, in.RepeatUntil)
	if err != nil {
		return Scheduled{}, err
	}
	c, err := s.conv(ctx, a.GroupID, in.ConversationID)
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
	var infos []blobs.Blob
	if len(in.Files) > 0 {
		if infos, err = s.checkFiles(ctx, a, in.Files); err != nil {
			return Scheduled{}, err
		}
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
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO chat_scheduled (id, group_id, conversation_id, sender, send_at, sealed, audience, state, reason, created_at, sent_message_id, repeat, repeat_until) VALUES (?, ?, ?, ?, ?, ?, ?, 'pending', '', ?, '', ?, ?)`,
		id, a.GroupID, c.ID, me.id, when, sealed, aud, stamp(s.now()), in.Repeat, until); err != nil {
		return Scheduled{}, err
	}
	out := Scheduled{ID: id, ConversationID: c.ID, Text: text, SendAt: when, State: SchedPending, Repeat: in.Repeat, RepeatUntil: until}
	for i, b := range infos {
		// the files now belong to the scheduled message, so they are kept until it goes and not swept as unused uploads
		if err := s.Files.AttachTo(ctx, a, b.ID, id); err != nil {
			_ = s.dropScheduled(ctx, a.GroupID, id)
			return Scheduled{}, ErrBad
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO chat_scheduled_files (scheduled_id, blob_id, position, name, content_type, size) VALUES (?, ?, ?, ?, ?, ?)`, id, b.ID, i, b.Name, b.ContentType, b.Size); err != nil {
			_ = s.dropScheduled(ctx, a.GroupID, id)
			return Scheduled{}, err
		}
		out.Files = append(out.Files, Attachment{ID: b.ID, Name: b.Name, ContentType: b.ContentType, Size: b.Size})
	}
	return out, nil
}

// dropScheduled removes a scheduled message that never went and destroys the files it held.
func (s *Service) dropScheduled(ctx context.Context, group, id string) error {
	if s.Files != nil {
		if err := s.Files.ForgetRecord(ctx, group, id); err != nil {
			return err
		}
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM chat_scheduled_files WHERE scheduled_id = ?`, id); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM chat_scheduled WHERE id = ? AND state IN ('pending', 'held') AND sent_message_id = ''`, id)
	return err
}

type schedRow struct {
	id, group, conv, sender, sendAt, audience, state, reason string
	repeat, until                                            string
	sealed                                                   []byte
}

func (s *Service) load(ctx context.Context, where string, args ...any) ([]schedRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, group_id, conversation_id, sender, send_at, audience, state, reason, repeat, repeat_until, sealed FROM chat_scheduled WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []schedRow
	for rows.Next() {
		var r schedRow
		if err := rows.Scan(&r.id, &r.group, &r.conv, &r.sender, &r.sendAt, &r.audience, &r.state, &r.reason, &r.repeat, &r.until, &r.sealed); err != nil {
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
		sc := Scheduled{ID: r.id, ConversationID: r.conv, Text: txt, SendAt: r.sendAt, State: r.state, Reason: r.reason, Repeat: r.repeat, RepeatUntil: r.until}
		if sc.Files, err = s.scheduledFiles(ctx, r.id); err != nil {
			return nil, err
		}
		out = append(out, sc)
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

func (s *Service) scheduledFiles(ctx context.Context, id string) ([]Attachment, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT blob_id, name, content_type, size FROM chat_scheduled_files WHERE scheduled_id = ? ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Attachment
	for rows.Next() {
		var at Attachment
		if err := rows.Scan(&at.ID, &at.Name, &at.ContentType, &at.Size); err != nil {
			return nil, err
		}
		out = append(out, at)
	}
	return out, rows.Err()
}

// EditScheduled changes the words or the time of a message that has not gone, keeping any repeat and files.
func (s *Service) EditScheduled(ctx context.Context, a records.Actor, id, text, sendAt string) (Scheduled, error) {
	r, _, err := s.mine(ctx, a, id)
	if err != nil {
		return Scheduled{}, err
	}
	return s.EditScheduledWith(ctx, a, id, ScheduleInput{Text: text, SendAt: sendAt, Repeat: r.repeat, RepeatUntil: ""})
}

// EditScheduledWith changes the words, the time and the repeat of a message that has not gone. Its files stay as
// they were; a message with files cannot repeat. The audience is taken afresh, so looking at a held message and
// saving it is what lets it go.
func (s *Service) EditScheduledWith(ctx context.Context, a records.Actor, id string, in ScheduleInput) (Scheduled, error) {
	r, me, err := s.mine(ctx, a, id)
	if err != nil {
		return Scheduled{}, err
	}
	if r.state != SchedPending && r.state != SchedHeld {
		return Scheduled{}, ErrNotFound
	}
	files, err := s.scheduledFiles(ctx, id)
	if err != nil {
		return Scheduled{}, err
	}
	text := strings.TrimSpace(in.Text)
	if (text == "" && len(files) == 0) || utf8.RuneCountInString(text) > MaxBody || !repeats[in.Repeat] || (in.Repeat != "" && len(files) > 0) {
		return Scheduled{}, ErrBad
	}
	when, err := s.parseWhen(in.SendAt)
	if err != nil {
		return Scheduled{}, err
	}
	first, _ := time.Parse(time.RFC3339Nano, when)
	until, err := s.untilFor(first, in.Repeat, in.RepeatUntil)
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
	if _, err := s.DB.ExecContext(ctx, `UPDATE chat_scheduled SET sealed = ?, send_at = ?, audience = ?, state = 'pending', reason = '', repeat = ?, repeat_until = ? WHERE id = ?`, sealed, when, aud, in.Repeat, until, id); err != nil {
		return Scheduled{}, err
	}
	return Scheduled{ID: id, ConversationID: r.conv, Text: text, SendAt: when, State: SchedPending, Repeat: in.Repeat, RepeatUntil: until, Files: files}, nil
}

// CancelScheduled stops a message that has not gone, for good. Its files are destroyed, nothing is sent and nobody
// is told. For a repeating message it ends every repeat to come.
func (s *Service) CancelScheduled(ctx context.Context, a records.Actor, id string) error {
	r, _, err := s.mine(ctx, a, id)
	if err != nil {
		return err
	}
	if r.state != SchedPending && r.state != SchedHeld && r.state != SchedFailed {
		return ErrNotFound
	}
	if err := s.forgetFiles(ctx, r.group, id); err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE chat_scheduled SET state = 'cancelled', sealed = x'' WHERE id = ?`, id)
	return err
}

// forgetFiles destroys what a scheduled message held.
func (s *Service) forgetFiles(ctx context.Context, group, id string) error {
	if s.Files != nil {
		if err := s.Files.ForgetRecord(ctx, group, id); err != nil {
			return err
		}
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM chat_scheduled_files WHERE scheduled_id = ?`, id)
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
	fail := func(reason string) {
		_, _ = s.DB.ExecContext(ctx, `UPDATE chat_scheduled SET state = 'failed', reason = ? WHERE id = ?`, reason, r.id)
		_ = s.forgetFiles(ctx, r.group, r.id) // it will never go, so what it held is destroyed
	}
	sender, err := s.member(ctx, r.group, r.sender)
	if err != nil || sender.removed != "" {
		fail("You are no longer in this group.")
		return Message{}, "gone"
	}
	c, err := s.conv(ctx, r.group, r.conv)
	if err != nil {
		fail("That conversation is no longer there.")
		return Message{}, "gone"
	}
	if !s.stillIn(ctx, c, sender) {
		fail("You are no longer in this conversation.")
		return Message{}, "gone"
	}
	aud, err := s.audience(ctx, r.group, c)
	if err != nil {
		return Message{}, "error"
	}
	if !confirmed && aud != r.audience {
		_, _ = s.DB.ExecContext(ctx, `UPDATE chat_scheduled SET state = 'held', reason = ? WHERE id = ?`, "The people who would receive this changed since you scheduled it. Look at it and send it, change it or cancel it.", r.id)
		return Message{}, "held"
	}
	text, err := s.open(ctx, r.group, r.sealed, aad(r.id))
	if err != nil {
		return Message{}, "error"
	}
	files, err := s.scheduledFiles(ctx, r.id)
	if err != nil {
		return Message{}, "error"
	}
	actor := records.Actor{AccountID: sender.account, GroupID: r.group}
	if len(files) > 0 {
		okImages, okPDFs, err := s.kindsOf(ctx, sender.id)
		if err != nil {
			return Message{}, "error"
		}
		okVoice, err := s.voiceOK(ctx, sender.id)
		if err != nil {
			return Message{}, "error"
		}
		for _, f := range files {
			if (f.ContentType == "application/pdf" && !okPDFs) || (strings.HasPrefix(f.ContentType, "image/") && !okImages) || (isVoice(f.ContentType) && !okVoice) {
				fail("You can no longer send this kind of file.")
				return Message{}, "failed"
			}
		}
	}
	m, err := s.send(ctx, actor, r.conv, text, len(files) > 0)
	if err != nil {
		if errors.Is(err, ErrNotAllowed) {
			fail("You can no longer send this message here.")
		} else {
			fail("This message could not be sent.")
		}
		return Message{}, "failed"
	}
	for _, f := range files {
		if err := s.Files.MoveAttached(ctx, r.group, r.id, m.ID, f.ID); err != nil {
			continue
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO chat_attachments (message_id, blob_id, position, name, content_type, size) VALUES (?, ?, (SELECT COALESCE(MAX(position) + 1, 0) FROM chat_attachments WHERE message_id = ?), ?, ?, ?)`, m.ID, f.ID, m.ID, f.Name, f.ContentType, f.Size); err == nil {
			m.Attachments = append(m.Attachments, f)
		}
	}
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM chat_scheduled_files WHERE scheduled_id = ?`, r.id)
	if r.repeat != "" {
		// a repeating message goes again at its next time after now, until it stops; times missed while the server was
		// off are skipped, not sent in a burst
		at, perr := time.Parse(time.RFC3339Nano, r.sendAt)
		until, uerr := time.Parse(time.RFC3339Nano, r.until)
		if perr == nil && uerr == nil {
			n := next(at, r.repeat)
			for !n.After(s.now()) {
				n = next(n, r.repeat)
			}
			if !n.After(until) {
				_, _ = s.DB.ExecContext(ctx, `UPDATE chat_scheduled SET send_at = ?, audience = ?, sent_message_id = ?, state = 'pending', reason = '' WHERE id = ?`, stamp(n), aud, m.ID, r.id)
				return m, ""
			}
		}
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
