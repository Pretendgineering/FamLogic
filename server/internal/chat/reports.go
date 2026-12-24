package chat

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Report states.
const (
	ReportOpen      = "open"
	ReportDismissed = "dismissed"
	ReportRemoved   = "removed"

	MaxReason = 500
)

// Report is one reported message as reviewers list it. It carries the reason but not the message.
type Report struct {
	ID           string
	MessageID    string
	Conversation string // the conversation's kind, never who is in it
	Reporter     string
	Reason       string
	CreatedAt    string
	State        string
	ResolvedBy   string
	ResolvedAt   string
	// Set only on the report just made: how many people can review it, and, when nobody can, the Group Admins
	// the reporter could talk to instead.
	Reviewers *int
	TalkTo    []string
}

// Review is a reported message as a reviewer sees it: the message and every earlier text, and who has looked.
// Nothing else in the conversation is reachable through it.
type Review struct {
	Report   Report
	Sender   string
	SentAt   string
	Text     string
	Deleted  bool
	Held     bool // the content is still held; false once the 30 days have passed and it was emptied
	Versions []Version
	Reads    []ReviewRead
}

// ReviewRead is one time a reviewer opened the report.
type ReviewRead struct{ Reviewer, At string }

func (s *Service) reportRow(ctx context.Context, group, id string) (r Report, msg, conv, reporter string, err error) {
	var reasonBlob []byte
	var reporterID, resolver string
	err = s.DB.QueryRowContext(ctx, `SELECT id, message_id, conversation_id, reporter, reason_sealed, created_at, state, resolved_by, resolved_at FROM chat_reports WHERE id = ? AND group_id = ?`, id, group).
		Scan(&r.ID, &r.MessageID, &conv, &reporterID, &reasonBlob, &r.CreatedAt, &r.State, &resolver, &r.ResolvedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, "", "", "", ErrNotFound
	}
	if err != nil {
		return r, "", "", "", err
	}
	if r.Reason, err = s.open(ctx, group, reasonBlob, raad(r.ID)); err != nil {
		return r, "", "", "", err
	}
	r.Reporter, r.ResolvedBy = s.nameOf(ctx, reporterID), s.nameOf(ctx, resolver)
	var kind string
	s.DB.QueryRowContext(ctx, `SELECT kind FROM chat_conversations WHERE id = ?`, conv).Scan(&kind)
	r.Conversation = kind
	return r, r.MessageID, conv, reporterID, nil
}

func raad(id string) []byte { return []byte("chat:report:" + id) }

func (s *Service) nameOf(ctx context.Context, membership string) string {
	var n string
	s.DB.QueryRowContext(ctx, `SELECT COALESCE(display_name, '') FROM memberships WHERE id = ?`, membership).Scan(&n)
	return n
}

// ReportMessage reports a message I can read, with a reason. I cannot report my own message. A message that
// was already deleted for everyone can still be reported while its content is held. Reviewers are told.
func (s *Service) ReportMessage(ctx context.Context, a records.Actor, messageID, reason string) (Report, error) {
	if err := s.need(ctx, a, "interact"); err != nil {
		return Report{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > MaxReason {
		return Report{}, ErrBad
	}
	r, me, c, err := s.readable(ctx, a, messageID)
	if err != nil {
		return Report{}, err
	}
	if !userKind(r.kind) || r.sender == me.id {
		return Report{}, ErrBad
	}
	var dup int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM chat_reports WHERE message_id = ? AND reporter = ? AND state = ?`, r.id, me.id, ReportOpen).Scan(&dup)
	if dup > 0 {
		return Report{}, ErrBad
	}
	if err := s.Seal.EnsureGroup(ctx, a.GroupID); err != nil {
		return Report{}, err
	}
	id := ids.New("rep", s.now())
	blob, err := s.Seal.Seal(ctx, a.GroupID, crypto.ClassSensitive, mustBody(reason), raad(id))
	if err != nil {
		return Report{}, err
	}
	at := stamp(s.now())
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO chat_reports (id, group_id, conversation_id, message_id, reporter, reason_sealed, created_at, state) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, c.ID, r.id, me.id, blob, at, ReportOpen); err != nil {
		return Report{}, err
	}
	s.tellReviewers(ctx, a.GroupID, id, me.id, r.sender)
	rep, _, _, _, err := s.reportRow(ctx, a.GroupID, id)
	if err != nil {
		return rep, err
	}
	n := len(s.reviewers(ctx, a.GroupID, me.id, r.sender))
	rep.Reviewers = &n
	rep.TalkTo = []string{}
	if n == 0 {
		rep.TalkTo = s.admins(ctx, a.GroupID, me.id, r.sender)
	}
	return rep, nil
}

// reviewers are the people a Group Admin has named to review reports, other than those given, who are still in
// the group. Being a Group Admin is not enough.
func (s *Service) reviewers(ctx context.Context, group string, not ...string) []member {
	rows, err := s.DB.QueryContext(ctx, `SELECT membership_id FROM chat_moderators WHERE group_id = ? ORDER BY named_at, membership_id`, group)
	if err != nil {
		return nil
	}
	var idl []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			idl = append(idl, id)
		}
	}
	rows.Close()
	var out []member
outer:
	for _, id := range idl {
		for _, n := range not {
			if id == n {
				continue outer
			}
		}
		if m, err := s.member(ctx, group, id); err == nil && m.removed == "" {
			out = append(out, m)
		}
	}
	return out
}

// reviewerOnly lets through someone who has been named to review reports.
func (s *Service) reviewerOnly(ctx context.Context, a records.Actor) error {
	if err := s.need(ctx, a, "view"); err != nil {
		return err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return err
	}
	for _, m := range s.reviewers(ctx, a.GroupID) {
		if m.id == me.id {
			return nil
		}
	}
	return ErrNotAllowed
}

// Moderators lists the people named to review reports, visible to everyone who can use chat so that nobody
// reports into the dark.
func (s *Service) Moderators(ctx context.Context, a records.Actor) ([]Person, error) {
	if err := s.need(ctx, a, "view"); err != nil {
		return nil, err
	}
	out := []Person{}
	for _, m := range s.reviewers(ctx, a.GroupID) {
		out = append(out, Person{MembershipID: m.id, Name: m.name})
	}
	return out, nil
}

// SetModerator names or un-names a reviewer. Only a Group Admin does this, and only for someone still in the
// group who holds chat access; naming is the explicit act the spec asks for, never a side effect of a role.
func (s *Service) SetModerator(ctx context.Context, a records.Actor, who string, on bool) error {
	if err := s.need(ctx, a, "view"); err != nil {
		return err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return err
	}
	if !me.admin {
		return ErrNotAllowed
	}
	t, err := s.member(ctx, a.GroupID, who)
	if err != nil || t.removed != "" {
		return ErrNotFound
	}
	if !on {
		_, err = s.DB.ExecContext(ctx, `DELETE FROM chat_moderators WHERE group_id = ? AND membership_id = ?`, a.GroupID, who)
		return err
	}
	if ok, err := s.can(ctx, t.account, a.GroupID, "view"); err != nil || !ok {
		return ErrBad
	}
	_, err = s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO chat_moderators (group_id, membership_id, named_by, named_at) VALUES (?, ?, ?, ?)`, a.GroupID, who, me.id, stamp(s.now()))
	return err
}

// admins are the names of the group's current Group Admins other than the people given.
func (s *Service) admins(ctx context.Context, group string, not ...string) []string {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, display_name FROM memberships WHERE group_id = ? AND is_group_admin = 1 AND removed_at IS NULL ORDER BY display_name`, group)
	if err != nil {
		return []string{}
	}
	defer rows.Close()
	out := []string{}
outer:
	for rows.Next() {
		var id, name string
		if rows.Scan(&id, &name) != nil {
			continue
		}
		for _, n := range not {
			if id == n {
				continue outer
			}
		}
		out = append(out, name)
	}
	return out
}

func (s *Service) tellReviewers(ctx context.Context, group, report string, not ...string) {
	if s.Notify == nil {
		return
	}
	for _, m := range s.reviewers(ctx, group, not...) {
		_, _, _ = s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: m.account, Category: "chat_report", RecordRef: report, Priority: notify.Important})
	}
}

// Reports lists reports for people who may review them, open ones first, newest first. It shows the reason and
// who reported, never the message.
func (s *Service) Reports(ctx context.Context, a records.Actor) ([]Report, error) {
	if err := s.reviewerOnly(ctx, a); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM chat_reports WHERE group_id = ? ORDER BY (state = 'open') DESC, created_at DESC, id DESC LIMIT 200`, a.GroupID)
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
	out := []Report{}
	for _, id := range idl {
		r, _, _, _, err := s.reportRow(ctx, a.GroupID, id)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// Review opens a report: the reported message and every earlier text, and nothing else of the conversation.
// Opening it is recorded, and the people who reviewed it are shown. Nobody reviews a report about their own
// message or one they made themselves.
func (s *Service) Review(ctx context.Context, a records.Actor, id string) (Review, error) {
	if err := s.reviewerOnly(ctx, a); err != nil {
		return Review{}, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return Review{}, err
	}
	rep, msgID, _, reporter, err := s.reportRow(ctx, a.GroupID, id)
	if err != nil {
		return Review{}, err
	}
	var m msgRow
	var sealed []byte
	err = s.DB.QueryRowContext(ctx, `SELECT sender, sent_at, deleted_at, sealed, (SELECT COUNT(*) FROM chat_message_versions v WHERE v.message_id = chat_messages.id) FROM chat_messages WHERE id = ?`, msgID).
		Scan(&m.sender, &m.sentAt, &m.deleted, &sealed, &m.version)
	if err != nil {
		return Review{}, err
	}
	if me.id == m.sender || me.id == reporter {
		return Review{}, ErrNotAllowed
	}
	out := Review{Report: rep, Sender: s.nameOf(ctx, m.sender), SentAt: m.sentAt, Deleted: m.deleted != "", Held: len(sealed) > 0, Versions: []Version{}, Reads: []ReviewRead{}}
	if out.Held {
		if out.Text, err = s.open(ctx, a.GroupID, sealed, aad(msgID)); err != nil {
			return Review{}, err
		}
		vs, err := s.allVersions(ctx, a.GroupID, msgID)
		if err != nil {
			return Review{}, err
		}
		out.Versions = vs
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO chat_report_reads (report_id, reviewer, read_at) VALUES (?, ?, ?)`, rep.ID, me.id, stamp(s.now())); err != nil {
		return Review{}, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT reviewer, read_at FROM chat_report_reads WHERE report_id = ? ORDER BY read_at, rowid`, rep.ID)
	if err != nil {
		return Review{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var who, at string
		if err := rows.Scan(&who, &at); err != nil {
			return Review{}, err
		}
		out.Reads = append(out.Reads, ReviewRead{Reviewer: s.nameOf(ctx, who), At: at})
	}
	return out, rows.Err()
}

// allVersions reads every earlier text of a message, oldest first, without the reader checks Versions makes.
func (s *Service) allVersions(ctx context.Context, group, id string) ([]Version, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT version, replaced_at, sealed FROM chat_message_versions WHERE message_id = ? ORDER BY version`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Version{}
	for rows.Next() {
		var n int
		var at string
		var sealed []byte
		if err := rows.Scan(&n, &at, &sealed); err != nil {
			return nil, err
		}
		t, err := s.open(ctx, group, sealed, vaad(id, n))
		if err != nil {
			return nil, err
		}
		out = append(out, Version{Text: t, ReplacedAt: at})
	}
	return out, rows.Err()
}

// Resolve closes an open report: dismiss it, or remove the message for everyone (a reviewer's removal, outside
// the sender's windows). Removing leaves the same placeholder and starts the 30 day hold from now.
func (s *Service) Resolve(ctx context.Context, a records.Actor, id string, remove bool) (Report, error) {
	if err := s.reviewerOnly(ctx, a); err != nil {
		return Report{}, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return Report{}, err
	}
	rep, msgID, _, reporter, err := s.reportRow(ctx, a.GroupID, id)
	if err != nil {
		return Report{}, err
	}
	var sender string
	s.DB.QueryRowContext(ctx, `SELECT sender FROM chat_messages WHERE id = ?`, msgID).Scan(&sender)
	if me.id == sender || me.id == reporter {
		return Report{}, ErrNotAllowed
	}
	if rep.State != ReportOpen {
		return Report{}, ErrBad
	}
	state := ReportDismissed
	at := stamp(s.now())
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Report{}, err
	}
	defer tx.Rollback()
	if remove {
		state = ReportRemoved
		if _, err := tx.ExecContext(ctx, `UPDATE chat_messages SET deleted_at = CASE WHEN deleted_at = '' THEN ? ELSE deleted_at END, deleted_by = CASE WHEN deleted_at = '' THEN ? ELSE deleted_by END,
			held_until = ? WHERE id = ?`, at, me.id, stamp(s.now().Add(HoldFor)), msgID); err != nil {
			return Report{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE chat_reports SET state = ?, resolved_by = ?, resolved_at = ? WHERE id = ?`, state, me.id, at, rep.ID); err != nil {
		return Report{}, err
	}
	if err := tx.Commit(); err != nil {
		return Report{}, err
	}
	if remove {
		if m, err := s.member(ctx, a.GroupID, sender); err == nil {
			_ = s.dropPoll(ctx, a.GroupID, msgID, records.Actor{AccountID: m.account, GroupID: a.GroupID})
		}
	}
	out, _, _, _, err := s.reportRow(ctx, a.GroupID, rep.ID)
	return out, err
}
