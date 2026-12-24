package chat

import (
	"context"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// MaxAttachments is how many files one message may carry.
const MaxAttachments = 5

// Files is where chat keeps attached files: sealed, owned by the message, opened only through chat so the same
// rules as for the message's words apply (its reading window, supervision, hiding, deleting).
type Files interface {
	Info(ctx context.Context, a records.Actor, id string) (blobs.Blob, error)
	AttachTo(ctx context.Context, a records.Actor, id, ownerID string) error
	OpenAttachedFor(ctx context.Context, groupID, ownerID, id string) (blobs.Blob, io.ReadCloser, error)
	ForgetRecord(ctx context.Context, groupID, ownerID string) error
	MoveAttached(ctx context.Context, groupID, fromOwner, toOwner, id string) error
}

// Attachment is a file on a message.
type Attachment struct {
	ID          string
	Name        string
	ContentType string
	Size        int64
}

// acceptable kinds in chat: pictures and PDFs (Proposed; the per-membership file type setting of 06J is a later
// addition and will only narrow this list).
var chatKinds = map[string]bool{"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true, "application/pdf": true,
	"audio/webm": true, "audio/ogg": true, "audio/mp4": true, "audio/mpeg": true}

// MaxVoiceBytes is the largest voice message: about ten minutes of speech, small enough to play on a slow link.
// A voice message is a message of its own: one recording and nothing else.
const MaxVoiceBytes = 10 << 20

func isVoice(contentType string) bool { return strings.HasPrefix(contentType, "audio/") }

// SendWith posts a message with files. The files were uploaded for chat first (and cleaned of location and
// camera details on the way in); they must be the sender's own, not yet used.
func (s *Service) SendWith(ctx context.Context, a records.Actor, convID, text string, files []string) (Message, error) {
	if len(files) == 0 {
		return s.Send(ctx, a, convID, text)
	}
	if s.Files == nil || len(files) > MaxAttachments {
		return Message{}, ErrBad
	}
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > MaxBody {
		return Message{}, ErrBad
	}
	infos, err := s.checkFiles(ctx, a, files)
	if err != nil {
		return Message{}, err
	}
	m, err := s.send(ctx, a, convID, text, len(files) > 0)
	if err != nil {
		return Message{}, err
	}
	for i, b := range infos {
		if err := s.Files.AttachTo(ctx, a, b.ID, m.ID); err != nil {
			if errors.Is(err, blobs.ErrNotFound) || errors.Is(err, blobs.ErrNotPending) {
				return Message{}, ErrBad
			}
			return Message{}, err
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO chat_attachments (message_id, blob_id, position, name, content_type, size) VALUES (?, ?, ?, ?, ?, ?)`, m.ID, b.ID, i, b.Name, b.ContentType, b.Size); err != nil {
			return Message{}, err
		}
		m.Attachments = append(m.Attachments, Attachment{ID: b.ID, Name: b.Name, ContentType: b.ContentType, Size: b.Size})
	}
	return m, nil
}

// checkFiles makes sure each file is the sender's own, uploaded for chat, not used yet, of a kind Chat accepts and
// one this member may send. It returns what was uploaded.
func (s *Service) checkFiles(ctx context.Context, a records.Actor, files []string) ([]blobs.Blob, error) {
	if s.Files == nil || len(files) > MaxAttachments {
		return nil, ErrBad
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return nil, err
	}
	okImages, okPDFs, err := s.kindsOf(ctx, me.id)
	if err != nil {
		return nil, err
	}
	okVoice, err := s.voiceOK(ctx, me.id)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	infos := make([]blobs.Blob, 0, len(files))
	for _, id := range files {
		if seen[id] {
			return nil, ErrBad
		}
		seen[id] = true
		b, err := s.Files.Info(ctx, a, id)
		if err != nil || b.State != "pending" || b.Uploader != a.AccountID || b.Purpose != blobs.PurposeChat || !chatKinds[b.ContentType] {
			return nil, ErrBad
		}
		if (b.ContentType == "application/pdf" && !okPDFs) || (strings.HasPrefix(b.ContentType, "image/") && !okImages) || (isVoice(b.ContentType) && !okVoice) {
			return nil, ErrNotAllowed
		}
		if isVoice(b.ContentType) && (len(files) != 1 || b.Size > MaxVoiceBytes) {
			return nil, ErrBad
		}
		infos = append(infos, b)
	}
	return infos, nil
}

// fillAttachments adds each message's files. A message deleted for everyone shows none.
func (s *Service) fillAttachments(ctx context.Context, ms []Message) error {
	if len(ms) == 0 {
		return nil
	}
	idx := map[string]int{}
	args := []any{}
	marks := []string{}
	for i, m := range ms {
		if m.Deleted || m.Kind != MsgMessage {
			continue
		}
		idx[m.ID] = i
		args = append(args, m.ID)
		marks = append(marks, "?")
	}
	if len(args) == 0 {
		return nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT message_id, blob_id, name, content_type, size FROM chat_attachments WHERE message_id IN (`+strings.Join(marks, ",")+`) ORDER BY message_id, position`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var mid string
		var at Attachment
		if err := rows.Scan(&mid, &at.ID, &at.Name, &at.ContentType, &at.Size); err != nil {
			return err
		}
		ms[idx[mid]].Attachments = append(ms[idx[mid]].Attachments, at)
	}
	return rows.Err()
}

// OpenAttachment opens a file on a message, for someone who may read that message right now. Anyone who cannot
// read the message, or any message deleted for everyone, gets "not found".
func (s *Service) OpenAttachment(ctx context.Context, a records.Actor, messageID, fileID string) (blobs.Blob, io.ReadCloser, error) {
	if s.Files == nil {
		return blobs.Blob{}, nil, ErrNotFound
	}
	if err := s.need(ctx, a, "view"); err != nil {
		return blobs.Blob{}, nil, err
	}
	r, _, _, err := s.readable(ctx, a, messageID)
	if err != nil {
		return blobs.Blob{}, nil, err
	}
	if r.deleted != "" || r.kind != MsgMessage {
		return blobs.Blob{}, nil, ErrNotFound
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM chat_attachments WHERE message_id = ? AND blob_id = ?`, messageID, fileID).Scan(&n); err != nil || n == 0 {
		return blobs.Blob{}, nil, ErrNotFound
	}
	b, rc, err := s.Files.OpenAttachedFor(ctx, a.GroupID, messageID, fileID)
	if errors.Is(err, blobs.ErrNotFound) {
		return blobs.Blob{}, nil, ErrNotFound
	}
	return b, rc, err
}
