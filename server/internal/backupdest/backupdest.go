// Package backupdest sends each backup to the places an admin chose (spec
// 12.11, backup destinations). A directory destination covers a second disk, a
// mounted network share and a USB drive. The archive is already sealed under
// the backup key before it leaves, so a destination never holds anything
// readable. Transfer and verification are separate outcomes, and a missing
// drive is reported as unavailable, never as a failed copy.
package backupdest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/backup"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Errors a caller can show as they are.
var (
	ErrNotFound = errors.New("there is no such destination")
	ErrInvalid  = errors.New("invalid destination")
)

// Proposed defaults (spec Proposed): daily, keep fourteen.
const (
	DefaultEveryHours = 24
	DefaultKeep       = 14
)

// States of a destination after its last attempt.
const (
	StateNever          = "never"
	StateOK             = "ok"
	StateUnavailable    = "unavailable"
	StateTransferFailed = "transfer_failed"
	StateVerifyFailed   = "verify_failed"
	StateWaiting        = "waiting"
)

// Destination is one place backups are copied to.
type Destination struct {
	ID, Name, Kind, Path string
	Keep, EveryHours     int
	Enabled              bool
	CreatedAt            time.Time
	LastAttemptAt        *time.Time
	LastState            string
	LastError            string
	LastTransferAt       *time.Time
	LastTransferOK       *bool
	LastVerifyAt         *time.Time
	LastVerifyOK         *bool
	LastGoodAt           *time.Time
	LastFile             string
}

// Input is what an admin sets.
type Input struct {
	Name       string
	Kind       string
	Path       string
	Keep       int
	EveryHours int
	Enabled    bool
}

// Service manages destinations and copies backups to them.
type Service struct {
	DB     *sql.DB
	Layout datadir.Layout
	KeyDir string
	Key    crypto.Key
	Now    func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// validate checks an input and returns it cleaned.
func (s *Service) validate(in Input) (Input, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 60 {
		return in, fmt.Errorf("%w: give it a name of up to 60 characters", ErrInvalid)
	}
	if in.Kind == "" {
		in.Kind = "directory"
	}
	if in.Kind != "directory" {
		return in, fmt.Errorf("%w: only folder destinations (a second disk, a network share or a USB drive) are available so far", ErrInvalid)
	}
	if !filepath.IsAbs(in.Path) {
		return in, fmt.Errorf("%w: the folder must be a full path such as /mnt/backup", ErrInvalid)
	}
	in.Path = filepath.Clean(in.Path)
	// A copy next to the data, or beside the keys, is not a copy at all.
	for _, d := range []string{s.Layout.Root, s.KeyDir} {
		if d != "" && (within(in.Path, filepath.Clean(d)) || within(filepath.Clean(d), in.Path)) {
			return in, fmt.Errorf("%w: choose a folder on another disk, not inside the data or key folders", ErrInvalid)
		}
	}
	if in.Keep == 0 {
		in.Keep = DefaultKeep
	}
	if in.EveryHours == 0 {
		in.EveryHours = DefaultEveryHours
	}
	if in.Keep < 1 || in.Keep > 365 {
		return in, fmt.Errorf("%w: keep between 1 and 365 backups", ErrInvalid)
	}
	if in.EveryHours < 1 || in.EveryHours > 720 {
		return in, fmt.Errorf("%w: copy every 1 to 720 hours", ErrInvalid)
	}
	return in, nil
}

const cols = `id, name, kind, path, keep, every_hours, enabled, created_at, last_attempt_at, last_state, last_error, last_transfer_at, last_transfer_ok, last_verify_at, last_verify_ok, last_good_at, last_file`

type scanner interface{ Scan(...any) error }

func scan(r scanner) (Destination, error) {
	var d Destination
	var en int
	var created string
	var att, tat, vat, gat sql.NullString
	var tok, vok sql.NullBool
	if err := r.Scan(&d.ID, &d.Name, &d.Kind, &d.Path, &d.Keep, &d.EveryHours, &en, &created, &att, &d.LastState, &d.LastError, &tat, &tok, &vat, &vok, &gat, &d.LastFile); err != nil {
		return d, err
	}
	d.Enabled = en == 1
	d.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	tp := func(n sql.NullString) *time.Time {
		if !n.Valid {
			return nil
		}
		t, err := time.Parse(time.RFC3339Nano, n.String)
		if err != nil {
			return nil
		}
		return &t
	}
	bp := func(n sql.NullBool) *bool {
		if !n.Valid {
			return nil
		}
		return &n.Bool
	}
	d.LastAttemptAt, d.LastTransferAt, d.LastVerifyAt, d.LastGoodAt = tp(att), tp(tat), tp(vat), tp(gat)
	d.LastTransferOK, d.LastVerifyOK = bp(tok), bp(vok)
	return d, nil
}

// List returns the destinations, oldest first.
func (s *Service) List(ctx context.Context) ([]Destination, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM backup_destinations ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Destination
	for rows.Next() {
		d, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) get(ctx context.Context, id string) (Destination, error) {
	d, err := scan(s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM backup_destinations WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// Create adds a destination. It does not create the folder: a missing drive
// must stay missing.
func (s *Service) Create(ctx context.Context, actor string, in Input) (Destination, error) {
	in, err := s.validate(in)
	if err != nil {
		return Destination{}, err
	}
	now := s.now()
	id := ids.New("bkd", now)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO backup_destinations (id, name, kind, path, keep, every_hours, enabled, created_at, created_by) VALUES (?,?,?,?,?,?,?,?,?)`,
		id, in.Name, in.Kind, in.Path, in.Keep, in.EveryHours, b2i(in.Enabled), now.UTC().Format(time.RFC3339Nano), actor)
	if err != nil {
		return Destination{}, err
	}
	return s.get(ctx, id)
}

// Update changes a destination's settings.
func (s *Service) Update(ctx context.Context, id string, in Input) (Destination, error) {
	if _, err := s.get(ctx, id); err != nil {
		return Destination{}, err
	}
	in, err := s.validate(in)
	if err != nil {
		return Destination{}, err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE backup_destinations SET name=?, path=?, keep=?, every_hours=?, enabled=? WHERE id=?`,
		in.Name, in.Path, in.Keep, in.EveryHours, b2i(in.Enabled), id)
	if err != nil {
		return Destination{}, err
	}
	return s.get(ctx, id)
}

// Delete forgets a destination. It never deletes the backups already there.
func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM backup_destinations WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Problem is a plain sentence about a destination that needs attention, or "".
func (d Destination) Problem(now time.Time) string {
	if !d.Enabled {
		return ""
	}
	switch d.LastState {
	case StateUnavailable:
		return d.Name + ": " + d.LastError
	case StateTransferFailed:
		return d.Name + ": the last copy did not arrive. " + d.LastError
	case StateVerifyFailed:
		return d.Name + ": the last copy arrived but could not be opened. " + d.LastError
	}
	if d.LastGoodAt == nil {
		if d.LastState == StateWaiting {
			return d.Name + ": waiting for the first backup to copy."
		}
		return ""
	}
	if now.Sub(*d.LastGoodAt) > time.Duration(2*d.EveryHours)*time.Hour+time.Hour {
		return fmt.Sprintf("%s: the last good copy is %d days old.", d.Name, int(now.Sub(*d.LastGoodAt).Hours()/24))
	}
	return ""
}

// RunDue copies to every enabled destination whose turn has come.
func (s *Service) RunDue(ctx context.Context) error {
	ds, err := s.List(ctx)
	if err != nil {
		return err
	}
	var first error
	now := s.now()
	for _, d := range ds {
		if !d.Enabled {
			continue
		}
		if d.LastAttemptAt != nil && now.Sub(*d.LastAttemptAt) < time.Duration(d.EveryHours)*time.Hour {
			continue
		}
		if _, err := s.Run(ctx, d.ID); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Run copies the newest backup to one destination now and records what
// happened. A copy that did not work is recorded, not returned as an error;
// only a database failure is.
func (s *Service) Run(ctx context.Context, id string) (Destination, error) {
	d, err := s.get(ctx, id)
	if err != nil {
		return d, err
	}
	state, transfer, verify, file, msg := s.copyNewest(ctx, d)
	now := s.now().UTC().Format(time.RFC3339Nano)
	var transferAt, verifyAt any
	if transfer != nil {
		transferAt = now
	}
	if verify != nil {
		verifyAt = now
	}
	var good any
	if state == StateOK {
		good = now
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE backup_destinations SET last_attempt_at=?, last_state=?, last_error=?,
		last_transfer_at=COALESCE(?, last_transfer_at), last_transfer_ok=COALESCE(?, last_transfer_ok),
		last_verify_at=COALESCE(?, last_verify_at), last_verify_ok=COALESCE(?, last_verify_ok),
		last_good_at=COALESCE(?, last_good_at), last_file=CASE WHEN ? <> '' THEN ? ELSE last_file END WHERE id=?`,
		now, state, msg, transferAt, nb(transfer), verifyAt, nb(verify), good, file, file, id)
	if err != nil {
		return d, err
	}
	return s.get(ctx, id)
}

func nb(b *bool) any {
	if b == nil {
		return nil
	}
	return b2i(*b)
}

func bptr(b bool) *bool { return &b }

func (s *Service) copyNewest(ctx context.Context, d Destination) (state string, transfer, verify *bool, file, msg string) {
	files, err := backup.List(s.Layout.Backups)
	if err != nil {
		return StateTransferFailed, bptr(false), nil, "", "the local backups could not be read: " + err.Error()
	}
	if len(files) == 0 {
		return StateWaiting, nil, nil, "", ""
	}
	src := files[len(files)-1]
	// Never create the folder: if a USB drive is not mounted, its mount point
	// is an empty folder on the system disk, and writing there would look like
	// a good copy that is not.
	if st, err := os.Stat(d.Path); err != nil || !st.IsDir() {
		return StateUnavailable, nil, nil, "", "the folder is not there. If it is a USB drive or a network share, check that it is connected."
	}
	if mounted, known := isMountPoint(d.Path); known && !mounted && isUnderMountRoot(d.Path) {
		return StateUnavailable, nil, nil, "", "nothing is mounted at that folder. Connect the drive or share, then try again."
	}
	name := filepath.Base(src)
	dst := filepath.Join(d.Path, name)
	if _, err := os.Stat(dst); err == nil {
		// Already there from an earlier attempt: check it rather than copy again.
		if verr := verifyFile(ctx, dst, s.Key); verr == nil {
			s.prune(d)
			return StateOK, bptr(true), bptr(true), name, ""
		}
		os.Remove(dst)
	}
	if err := copyAtomic(src, dst); err != nil {
		return StateTransferFailed, bptr(false), nil, "", err.Error()
	}
	if verr := verifyFile(ctx, dst, s.Key); verr != nil {
		os.Remove(dst)
		return StateVerifyFailed, bptr(true), bptr(false), name, verr.Error()
	}
	s.prune(d)
	return StateOK, bptr(true), bptr(true), name, ""
}

func (s *Service) prune(d Destination) { _, _ = backup.Prune(d.Path, d.Keep) }

func verifyFile(ctx context.Context, path string, key crypto.Key) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return backup.Verify(ctx, f, key)
}

// copyAtomic copies src to dst through a partial file, so a copy that is
// interrupted never looks like a finished backup.
func copyAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".partial"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// Loop runs due copies at start and then every ten minutes, until ctx ends.
func (s *Service) Loop(ctx context.Context, report func(error)) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		if err := s.RunDue(ctx); err != nil && ctx.Err() == nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Problems lists the destinations that need attention, in plain sentences.
func (s *Service) Problems(ctx context.Context) []string {
	ds, err := s.List(ctx)
	if err != nil {
		return nil
	}
	var out []string
	now := s.now()
	for _, d := range ds {
		if p := d.Problem(now); p != "" {
			out = append(out, p)
		}
	}
	return out
}
