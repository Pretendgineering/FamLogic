package chat

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Limits for the windows a group may choose (Proposed).
const (
	MinEditMinutes   = 1
	MaxEditMinutes   = 24 * 60
	MinDeleteMinutes = 1
	MaxDeleteMinutes = 7 * 24 * 60
)

// Settings is how Chat behaves in a group.
type Settings struct {
	EditMinutes   int
	DeleteMinutes int
}

// Windows returns the group's edit and delete windows; 30 minutes and 24 hours until a Group Admin changes them.
func (s *Service) Windows(ctx context.Context, group string) (Settings, error) {
	out := Settings{EditMinutes: int(EditWindow / time.Minute), DeleteMinutes: int(DeleteWindow / time.Minute)}
	err := s.DB.QueryRowContext(ctx, `SELECT edit_minutes, delete_minutes FROM chat_group_settings WHERE group_id = ?`, group).Scan(&out.EditMinutes, &out.DeleteMinutes)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	return out, err
}

// SetWindows changes the group's edit and delete windows. Only a Group Admin. It applies to messages from now on and
// to earlier ones by the same clock: shortening it can make an old message too late to change, never the reverse for
// a message already deleted.
func (s *Service) SetWindows(ctx context.Context, a records.Actor, in Settings) (Settings, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return Settings{}, err
	}
	if !me.admin {
		return Settings{}, ErrNotAllowed
	}
	if in.EditMinutes < MinEditMinutes || in.EditMinutes > MaxEditMinutes || in.DeleteMinutes < MinDeleteMinutes || in.DeleteMinutes > MaxDeleteMinutes {
		return Settings{}, ErrBad
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO chat_group_settings (group_id, edit_minutes, delete_minutes, changed_by, changed_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(group_id) DO UPDATE SET edit_minutes = excluded.edit_minutes, delete_minutes = excluded.delete_minutes, changed_by = excluded.changed_by, changed_at = excluded.changed_at`,
		a.GroupID, in.EditMinutes, in.DeleteMinutes, me.id, stamp(s.now()))
	return in, err
}

// FileKinds is which kinds of file a member may send.
type FileKinds struct {
	MembershipID string
	Name         string
	Images       bool
	PDFs         bool
	Voice        bool
}

// kindsOf returns what a member may send; both until a Group Admin limits them.
func (s *Service) kindsOf(ctx context.Context, membership string) (images, pdfs bool, err error) {
	images, pdfs = true, true
	var i, p int
	err = s.DB.QueryRowContext(ctx, `SELECT images, pdfs FROM chat_member_files WHERE membership_id = ?`, membership).Scan(&i, &p)
	if errors.Is(err, sql.ErrNoRows) {
		return true, true, nil
	}
	return i == 1, p == 1, err
}

// voiceOK says whether a member may send voice messages; yes until a Group Admin switches it off for them.
func (s *Service) voiceOK(ctx context.Context, membership string) (bool, error) {
	var v int
	err := s.DB.QueryRowContext(ctx, `SELECT voice FROM chat_member_files WHERE membership_id = ?`, membership).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return v == 1, err
}

// SetVoice switches voice messages on or off for one member. Only a Group Admin.
func (s *Service) SetVoice(ctx context.Context, a records.Actor, who string, on bool) error {
	me, err := s.me(ctx, a)
	if err != nil {
		return err
	}
	if !me.admin {
		return ErrNotAllowed
	}
	w, err := s.member(ctx, a.GroupID, who)
	if err != nil || w.removed != "" {
		return ErrBad
	}
	v := 0
	if on {
		v = 1
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO chat_member_files (membership_id, group_id, images, pdfs, voice, changed_by, changed_at) VALUES (?, ?, 1, 1, ?, ?, ?)
		ON CONFLICT(membership_id) DO UPDATE SET voice = excluded.voice, changed_by = excluded.changed_by, changed_at = excluded.changed_at`,
		w.id, a.GroupID, v, me.id, stamp(s.now()))
	return err
}

// FileKindsList lists every active member with what they may send, for Group Admins.
func (s *Service) FileKindsList(ctx context.Context, a records.Actor) ([]FileKinds, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return nil, err
	}
	if !me.admin {
		return nil, ErrNotAllowed
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.display_name, COALESCE(f.images, 1), COALESCE(f.pdfs, 1), COALESCE(f.voice, 1) FROM memberships m LEFT JOIN chat_member_files f ON f.membership_id = m.id
		WHERE m.group_id = ? AND m.removed_at IS NULL ORDER BY m.display_name, m.id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FileKinds{}
	for rows.Next() {
		var k FileKinds
		var i, p, v int
		if err := rows.Scan(&k.MembershipID, &k.Name, &i, &p, &v); err != nil {
			return nil, err
		}
		k.Images, k.PDFs, k.Voice = i == 1, p == 1, v == 1
		out = append(out, k)
	}
	return out, rows.Err()
}

// SetFileKinds limits which kinds of file one member may send. Only a Group Admin. It only narrows what Chat
// allows; it never lets anyone send a kind Chat does not accept.
func (s *Service) SetFileKinds(ctx context.Context, a records.Actor, who string, images, pdfs bool) error {
	me, err := s.me(ctx, a)
	if err != nil {
		return err
	}
	if !me.admin {
		return ErrNotAllowed
	}
	w, err := s.member(ctx, a.GroupID, who)
	if err != nil || w.removed != "" {
		return ErrBad
	}
	b := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO chat_member_files (membership_id, group_id, images, pdfs, changed_by, changed_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(membership_id) DO UPDATE SET images = excluded.images, pdfs = excluded.pdfs, changed_by = excluded.changed_by, changed_at = excluded.changed_at`,
		w.id, a.GroupID, b(images), b(pdfs), me.id, stamp(s.now()))
	return err
}
