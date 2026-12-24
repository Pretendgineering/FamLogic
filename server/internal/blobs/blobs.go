// Package blobs is the one place files are stored: photos, documents and
// attachments for every module (spec 12.2).
//
// Every file is sealed on disk with its own random key. The key is wrapped by
// the group's data key and kept in the database, so deleting a file clears its
// key and the bytes can never be read again, whatever copies of them remain in
// old backups. The server decides what kind of file it is from the bytes, never
// from what the client claims, and only a short list of kinds is accepted: no
// HTML, SVG or script can be stored and later served back to a browser.
//
// A file starts pending, visible only to whoever uploaded it. A module attaches
// it to one of its records; from then on whoever may read that record may read
// the file, and no one else (a record they cannot read is "not found"). The
// module decides who may attach, so there is no way to attach a file to a
// record from outside.
package blobs

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Errors a caller can tell apart.
var (
	ErrNotFound    = errors.New("not found")
	ErrTooLarge    = errors.New("that file is too large")
	ErrType        = errors.New("that kind of file is not accepted")
	ErrBad         = errors.New("that is not valid")
	ErrTooManyOpen = errors.New("too many uploads are waiting to be used; use or delete some first")
	ErrNotPending  = errors.New("that file is already in use")
)

const (
	// DefaultMaxBytes is the largest file accepted (Proposed: 25 MiB, enough for a phone
	// photo or a scanned manual, small enough that one upload cannot fill a home server).
	DefaultMaxBytes int64 = 25 << 20
	// MaxPending is how many uploads one person can have waiting to be attached.
	MaxPending = 20
	// PendingFor is how long an unused upload is kept.
	PendingFor = 24 * time.Hour

	keyClass = "blob"

	// PurposeChat marks a file uploaded to go in a chat message.
	PurposeChat = "chat"
	tmpDir      = ".tmp"
)

// selfManaged lists the purposes whose files belong to something that is not a row in records (a chat message, a
// scheduled message). The module that owns them destroys them itself, so Sweep must never treat them as orphans, and
// AttachTo only accepts these. A new kind of owner that is not a record has to be added here on purpose, with a line
// in the sweep test; it cannot be attached by accident and then lost to the daily purge.
var selfManaged = []string{PurposeChat}

func isSelfManaged(purpose string) bool {
	for _, p := range selfManaged {
		if p == purpose {
			return true
		}
	}
	return false
}

var purposePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,40}$`)

// idPattern is what an id made here looks like; anything else never reaches the disk.
var idPattern = regexp.MustCompile(`^blob_[0-9A-Za-z]{20,40}$`)

// Sealer wraps and unwraps the per-file keys under the group's data key.
type Sealer interface {
	EnsureGroup(ctx context.Context, group string) error
	Seal(ctx context.Context, group, class string, plaintext, aad []byte) ([]byte, error)
	Open(ctx context.Context, group, class string, sealed, aad []byte) ([]byte, error)
}

// RecordReader says whether an actor may read a record.
type RecordReader interface {
	Get(ctx context.Context, a records.Actor, id string) (records.Record, error)
}

// Service stores and serves files.
type Service struct {
	DB       *sql.DB
	Dir      string // the blobs folder
	Seal     Sealer
	Records  RecordReader
	MaxBytes int64 // 0 means DefaultMaxBytes
	Now      func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) max() int64 {
	if s.MaxBytes > 0 {
		return s.MaxBytes
	}
	return DefaultMaxBytes
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// Blob is what is known about a stored file.
type Blob struct {
	ID          string
	GroupID     string
	Uploader    string
	Purpose     string
	ContentType string
	Name        string
	Size        int64
	SHA256      string
	RecordID    string // empty while pending
	State       string
	CreatedAt   time.Time
}

func (s *Service) path(id string) string { return filepath.Join(s.Dir, id[len(id)-2:], id) }

// kinds is every accepted kind of file, and whether a browser may show it in
// the page. The kind comes from the bytes; the client's claim is not used.
var kinds = map[string]bool{
	"image/jpeg":      true,
	"image/png":       true,
	"image/gif":       true,
	"image/webp":      true,
	"application/pdf": true,
	"text/plain":      false,
	// Voice recordings, accepted only for Chat (see sniffVoice). Never shown in the page, only played by the app.
	"audio/webm": false,
	"audio/ogg":  false,
	"audio/mp4":  false,
	"audio/mpeg": false,
}

// sniffVoice recognises a voice recording from its first bytes: what a browser or phone makes when it records
// (WebM or Ogg with Opus, MP4 audio) and plain MP3. The kind comes from the bytes, never from the client's claim.
func sniffVoice(head []byte) (string, bool) {
	switch {
	case len(head) >= 4 && head[0] == 0x1A && head[1] == 0x45 && head[2] == 0xDF && head[3] == 0xA3:
		return "audio/webm", true
	case len(head) >= 4 && string(head[:4]) == "OggS":
		return "audio/ogg", true
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		return "audio/mp4", true
	case len(head) >= 3 && string(head[:3]) == "ID3", len(head) >= 2 && head[0] == 0xFF && head[1]&0xE0 == 0xE0:
		return "audio/mpeg", true
	}
	return "", false
}

// Inline reports whether a kind may be shown in the page (rather than saved).
func Inline(contentType string) bool { return kinds[contentType] }

func sniff(head []byte) (string, bool) {
	t := http.DetectContentType(head)
	if i := strings.Index(t, ";"); i >= 0 {
		t = t[:i]
	}
	switch t {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "application/pdf":
		return t, true
	case "text/plain":
		// Anything that opens like markup (HTML, SVG, XML) is refused, whatever it is called.
		if strings.HasPrefix(strings.TrimSpace(string(head)), "<") {
			return "", false
		}
		// Plain text must be valid UTF-8 with no control bytes, so a binary
		// file cannot pass as text.
		if utf8.Valid(head) {
			for _, b := range head {
				if b < 0x20 && b != '\n' && b != '\r' && b != '\t' && b != '\f' {
					return "", false
				}
			}
			return "text/plain", true
		}
	}
	return "", false
}

func cleanName(n string) string {
	n = filepath.Base(strings.ReplaceAll(n, "\\", "/"))
	var b strings.Builder
	for _, r := range n {
		if r >= 0x20 && r != 0x7f {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "." || out == ".." || out == "/" {
		out = ""
	}
	if len([]rune(out)) > 120 {
		out = string([]rune(out)[:120])
	}
	return out
}

// Put stores an upload as a pending file belonging to the uploader. The actor
// must already have been checked as an active member of the group.
func (s *Service) Put(ctx context.Context, a records.Actor, purpose, name string, src io.Reader) (Blob, error) {
	if !purposePattern.MatchString(purpose) {
		return Blob{}, fmt.Errorf("%w: purpose", ErrBad)
	}
	var open int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM blobs WHERE uploader = ? AND state = 'pending'`, a.AccountID).Scan(&open); err != nil {
		return Blob{}, err
	}
	if open >= MaxPending {
		return Blob{}, ErrTooManyOpen
	}
	br := bufio.NewReaderSize(src, 4096)
	head, err := br.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, bufio.ErrBufferFull) {
		return Blob{}, err
	}
	if len(head) == 0 {
		return Blob{}, fmt.Errorf("%w: the file is empty", ErrBad)
	}
	kind, ok := sniff(head)
	if !ok && purpose == PurposeChat {
		kind, ok = sniffVoice(head)
	}
	if !ok {
		return Blob{}, ErrType
	}
	// A picture shared in Chat leaves with no location, time or camera details: they are cut out of the bytes
	// before anything is stored, and a picture that cannot be cleaned is refused.
	if purpose == PurposeChat {
		if raw, ok := map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}[kind]; ok && raw {
			all, err := io.ReadAll(io.LimitReader(br, s.max()+1))
			if err != nil {
				return Blob{}, err
			}
			if int64(len(all)) > s.max() {
				return Blob{}, ErrTooLarge
			}
			clean, err := StripMetadata(kind, all)
			if err != nil {
				return Blob{}, err
			}
			br = bufio.NewReaderSize(bytes.NewReader(clean), 4096)
		}
	}
	now := s.now()
	id := ids.New("blob", now)
	key, err := crypto.NewKey()
	if err != nil {
		return Blob{}, err
	}
	if err := s.Seal.EnsureGroup(ctx, a.GroupID); err != nil {
		return Blob{}, err
	}
	wrapped, err := s.Seal.Seal(ctx, a.GroupID, keyClass, key[:], []byte(id))
	if err != nil {
		return Blob{}, err
	}
	if err := os.MkdirAll(filepath.Join(s.Dir, tmpDir), 0o700); err != nil {
		return Blob{}, err
	}
	tmp, err := os.CreateTemp(filepath.Join(s.Dir, tmpDir), "up-*")
	if err != nil {
		return Blob{}, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // a no-op after the rename
	sw, err := crypto.NewSealedWriter(tmp, key)
	if err != nil {
		tmp.Close()
		return Blob{}, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(sw, h), io.LimitReader(br, s.max()+1))
	if err == nil && n > s.max() {
		err = ErrTooLarge
	}
	if cerr := sw.Close(); err == nil {
		err = cerr
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return Blob{}, err
	}
	final := s.path(id)
	if err := os.MkdirAll(filepath.Dir(final), 0o700); err != nil {
		return Blob{}, err
	}
	if err := os.Rename(tmpName, final); err != nil {
		return Blob{}, err
	}
	b := Blob{ID: id, GroupID: a.GroupID, Uploader: a.AccountID, Purpose: purpose, ContentType: kind, Name: cleanName(name), Size: n, SHA256: hex.EncodeToString(h.Sum(nil)), State: "pending", CreatedAt: now}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO blobs (id, group_id, uploader, purpose, content_type, name, size, sha256, wrapped_key, state, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?)`, b.ID, b.GroupID, b.Uploader, b.Purpose, b.ContentType, b.Name, b.Size, b.SHA256, wrapped, stamp(now)); err != nil {
		os.Remove(final)
		return Blob{}, err
	}
	return b, nil
}

func (s *Service) load(ctx context.Context, id string) (Blob, []byte, error) {
	if !idPattern.MatchString(id) {
		return Blob{}, nil, ErrNotFound
	}
	var b Blob
	var rec sql.NullString
	var wrapped []byte
	var created string
	err := s.DB.QueryRowContext(ctx, `SELECT id, group_id, uploader, purpose, content_type, name, size, sha256, record_id, state, created_at, wrapped_key
		FROM blobs WHERE id = ?`, id).Scan(&b.ID, &b.GroupID, &b.Uploader, &b.Purpose, &b.ContentType, &b.Name, &b.Size, &b.SHA256, &rec, &b.State, &created, &wrapped)
	if errors.Is(err, sql.ErrNoRows) {
		return Blob{}, nil, ErrNotFound
	}
	if err != nil {
		return Blob{}, nil, err
	}
	b.RecordID = rec.String
	b.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return b, wrapped, nil
}

// readable reports whether the actor may read the file.
func (s *Service) readable(ctx context.Context, a records.Actor, b Blob) (bool, error) {
	if b.GroupID != a.GroupID || b.State == "deleted" {
		return false, nil
	}
	if b.State == "pending" {
		return b.Uploader == a.AccountID, nil
	}
	if _, err := s.Records.Get(ctx, a, b.RecordID); err != nil {
		if errors.Is(err, records.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Info returns a file's details if the actor may read it; otherwise it is "not found".
func (s *Service) Info(ctx context.Context, a records.Actor, id string) (Blob, error) {
	b, _, err := s.load(ctx, id)
	if err != nil {
		return Blob{}, err
	}
	ok, err := s.readable(ctx, a, b)
	if err != nil {
		return Blob{}, err
	}
	if !ok {
		return Blob{}, ErrNotFound
	}
	return b, nil
}

// Open returns the file's details and its plain bytes, if the actor may read it.
// The bytes are checked as they are read: damage shows as an error at the end.
func (s *Service) Open(ctx context.Context, a records.Actor, id string) (Blob, io.ReadCloser, error) {
	b, wrapped, err := s.load(ctx, id)
	if err != nil {
		return Blob{}, nil, err
	}
	ok, err := s.readable(ctx, a, b)
	if err != nil {
		return Blob{}, nil, err
	}
	if !ok || wrapped == nil {
		return Blob{}, nil, ErrNotFound
	}
	return s.open(ctx, b, wrapped)
}

// OpenAttachedFor opens an attached file for a caller that is not a signed-in
// person, such as a paired screen. The caller says which record the file must
// belong to; if the file is not attached to that record in that group, it is
// "not found". The calling module must already have checked that the caller may
// read the record.
func (s *Service) OpenAttachedFor(ctx context.Context, groupID, recordID, id string) (Blob, io.ReadCloser, error) {
	b, wrapped, err := s.load(ctx, id)
	if err != nil {
		return Blob{}, nil, err
	}
	if b.GroupID != groupID || b.State != "attached" || b.RecordID != recordID || wrapped == nil {
		return Blob{}, nil, ErrNotFound
	}
	return s.open(ctx, b, wrapped)
}

func (s *Service) open(ctx context.Context, b Blob, wrapped []byte) (Blob, io.ReadCloser, error) {
	raw, err := s.Seal.Open(ctx, b.GroupID, keyClass, wrapped, []byte(b.ID))
	if err != nil || len(raw) != crypto.KeySize {
		return Blob{}, nil, fmt.Errorf("cannot open this file's key")
	}
	var key crypto.Key
	copy(key[:], raw)
	f, err := os.Open(s.path(b.ID))
	if err != nil {
		return Blob{}, nil, err
	}
	r, err := crypto.NewSealedReader(f, key)
	if err != nil {
		f.Close()
		return Blob{}, nil, err
	}
	return b, readCloser{r, f}, nil
}

type readCloser struct {
	io.Reader
	c io.Closer
}

func (r readCloser) Close() error { return r.c.Close() }

// Attach gives a pending file to a record. Only the uploader can do it, and
// only for a record they can read; the calling module must already have
// checked that they may change that record.
func (s *Service) Attach(ctx context.Context, a records.Actor, id, recordID string) error {
	b, _, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if b.GroupID != a.GroupID || b.Uploader != a.AccountID {
		return ErrNotFound
	}
	if b.State != "pending" {
		return ErrNotPending
	}
	if _, err := s.Records.Get(ctx, a, recordID); err != nil {
		if errors.Is(err, records.ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE blobs SET state = 'attached', record_id = ?, attached_at = ? WHERE id = ? AND state = 'pending'`, recordID, stamp(s.now()), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotPending
	}
	return nil
}

// AttachTo gives a pending file to something that is not a record, such as a chat message. Only the uploader can
// do it. The calling module must already have checked that the person may add to that thing; nobody may open the
// file afterwards except through the module, with OpenAttachedFor.
func (s *Service) AttachTo(ctx context.Context, a records.Actor, id, ownerID string) error {
	b, _, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if b.GroupID != a.GroupID || b.Uploader != a.AccountID {
		return ErrNotFound
	}
	if b.State != "pending" {
		return ErrNotPending
	}
	if !isSelfManaged(b.Purpose) {
		return fmt.Errorf("%w: a file of purpose %q belongs to a record, not to something else", ErrBad, b.Purpose)
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE blobs SET state = 'attached', record_id = ?, attached_at = ? WHERE id = ? AND state = 'pending'`, ownerID, stamp(s.now()), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotPending
	}
	return nil
}

// MoveAttached hands a file that belongs to one owner (such as a scheduled chat message) to another (the message
// it became), without anyone being able to open it in between. It does nothing for a file owned by someone else.
func (s *Service) MoveAttached(ctx context.Context, groupID, fromOwner, toOwner, id string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE blobs SET record_id = ? WHERE id = ? AND group_id = ? AND record_id = ? AND state = 'attached'`, toOwner, id, groupID, fromOwner)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// Forget deletes a file: its key is cleared first (so it can never be read
// again), then the bytes are removed. A person can forget their own pending
// upload; a module forgets the files of a record it has removed with
// ForgetRecord.
func (s *Service) Forget(ctx context.Context, a records.Actor, id string) error {
	b, _, err := s.load(ctx, id)
	if err != nil {
		return err
	}
	if b.GroupID != a.GroupID || b.Uploader != a.AccountID || b.State != "pending" {
		return ErrNotFound
	}
	return s.destroy(ctx, id)
}

// ForgetAttached deletes one file attached to a record, for a module that
// replaces or removes a single file (a new profile photo). It does nothing for
// a file attached to another record or group.
func (s *Service) ForgetAttached(ctx context.Context, groupID, recordID, id string) error {
	b, _, err := s.load(ctx, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	if b.GroupID != groupID || b.RecordID != recordID || b.State != "attached" {
		return nil
	}
	return s.destroy(ctx, id)
}

// ForgetRecord deletes every file attached to a record that has been removed for good.
func (s *Service) ForgetRecord(ctx context.Context, groupID, recordID string) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM blobs WHERE group_id = ? AND record_id = ? AND state = 'attached'`, groupID, recordID)
	if err != nil {
		return err
	}
	var all []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		all = append(all, id)
	}
	rows.Close()
	for _, id := range all {
		if err := s.destroy(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) destroy(ctx context.Context, id string) error {
	if _, err := s.DB.ExecContext(ctx, `UPDATE blobs SET state = 'deleted', wrapped_key = NULL, deleted_at = ? WHERE id = ? AND state <> 'deleted'`, stamp(s.now()), id); err != nil {
		return err
	}
	if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Sweep removes what nobody can reach any more: uploads never used, files of
// closed groups, files on disk with no row, and leftovers of interrupted uploads.
// Sweep destroys uploads nobody used, files of groups that no longer exist, and files whose record is gone. Files
// uploaded for Chat belong to a chat message or a scheduled message, not a record, so Chat looks after them itself
// (its own sweep destroys them when a deleted message's hold ends) and this never treats them as orphans.
func (s *Service) Sweep(ctx context.Context) (int, error) {
	n := 0
	cutoff := stamp(s.now().Add(-PendingFor))
	args := []any{cutoff}
	marks := make([]string, len(selfManaged))
	for i, p := range selfManaged {
		marks[i] = "?"
		args = append(args, p)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM blobs WHERE state = 'pending' AND created_at < ?
		UNION SELECT b.id FROM blobs b WHERE b.state <> 'deleted' AND NOT EXISTS (SELECT 1 FROM groups g WHERE g.id = b.group_id)
		UNION SELECT b.id FROM blobs b WHERE b.state = 'attached' AND b.record_id IS NOT NULL AND b.purpose NOT IN (`+strings.Join(marks, ",")+`) AND NOT EXISTS (SELECT 1 FROM records r WHERE r.id = b.record_id)`, args...)
	if err != nil {
		return 0, err
	}
	var gone []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		gone = append(gone, id)
	}
	rows.Close()
	for _, id := range gone {
		if err := s.destroy(ctx, id); err != nil {
			return n, err
		}
		n++
	}
	// A file whose row is missing or deleted, older than an hour so an upload in progress is safe.
	old := s.now().Add(-time.Hour)
	err = filepath.WalkDir(s.Dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		fi, ierr := d.Info()
		if ierr != nil || fi.ModTime().After(old) {
			return nil
		}
		if filepath.Base(filepath.Dir(p)) == tmpDir {
			if os.Remove(p) == nil {
				n++
			}
			return nil
		}
		id := d.Name()
		var live int
		if !idPattern.MatchString(id) {
			return nil
		}
		if s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM blobs WHERE id = ? AND state <> 'deleted'`, id).Scan(&live) == nil && live == 0 {
			if os.Remove(p) == nil {
				n++
			}
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return n, err
}
