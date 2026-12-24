// Package backup writes and restores the sealed archive (05D). The archive
// holds the whole SQLite database, taken as one consistent snapshot, and the
// vault and blob folders when there are any, all sealed with the backup key,
// which is separate from the master key. Archives made before the vault
// existed hold the bare database; they still restore.
package backup

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/store"
)

// ErrExists is returned when a restore would overwrite a database.
var ErrExists = errors.New("a database already exists here; restore only onto a fresh instance")

// Sources are the folders that go into an archive next to the database. An
// empty path leaves that part out.
type Sources struct {
	Vault string
	Blobs string
}

// Archive entry names. The database is always first.
const (
	entryDB    = "db/famlogic.db"
	entryVault = "vault/"
	entryBlobs = "blobs/"
)

// Create writes a sealed archive of db and the source folders to w. It does
// not stop the server.
func Create(ctx context.Context, db *sql.DB, key crypto.Key, w io.Writer, src Sources) error {
	dir, err := os.MkdirTemp("", "famlogic-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	snap := filepath.Join(dir, "snapshot.db")
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, snap); err != nil {
		return fmt.Errorf("cannot take a snapshot: %w", err)
	}
	sw, err := crypto.NewSealedWriter(w, key)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(sw)
	if err := addFile(tw, snap, entryDB); err != nil {
		return err
	}
	for _, d := range []struct{ path, prefix string }{{src.Vault, entryVault}, {src.Blobs, entryBlobs}} {
		if err := addTree(tw, d.path, d.prefix); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return sw.Close()
}

func addFile(tw *tar.Writer, path, name string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: fi.Size(), ModTime: fi.ModTime(), Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	// A file that grows while it is read (a note being saved) is cut to the
	// size already written to the header, so the archive stays well formed.
	_, err = io.CopyN(tw, f, fi.Size())
	return err
}

// addTree adds the regular files under root. A missing folder adds nothing.
// Links and special files are skipped.
func addTree(tw *tar.Writer, root, prefix string) error {
	if root == "" {
		return nil
	}
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return nil
	}
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil // removed while the walk was running
			}
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if err := addFile(tw, p, prefix+filepath.ToSlash(rel)); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	})
}

// CreateInDir writes a timestamped archive into dir and returns its path. A
// partly written file is removed.
func CreateInDir(ctx context.Context, db *sql.DB, key crypto.Key, dir string, now time.Time, src Sources) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// The name carries milliseconds so two backups in the same second (the
	// daily one at start and a manual one) do not meet. If a name is still
	// taken, the time moves on by a millisecond; a backup is never overwritten.
	// The archive is written under a name List does not match and renamed when whole, so the
	// monthly check, the console and a restore never meet a backup that is still being written
	// (a new install makes its first backup at start, just as the check first looks).
	sweepUnfinished(dir, now)
	var path, tmp string
	var f *os.File
	for i := 0; ; i++ {
		path = filepath.Join(dir, filePrefix+now.UTC().Add(time.Duration(i)*time.Millisecond).Format("20060102T150405.000Z")+fileSuffix)
		tmp = filepath.Join(dir, unfinishedPrefix+filepath.Base(path))
		if _, err := os.Stat(path); err == nil {
			continue
		}
		var err error
		f, err = os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			break
		}
		if !os.IsExist(err) || i >= 1000 {
			return "", err
		}
	}
	if duringWrite != nil {
		duringWrite(dir)
	}
	if err := Create(ctx, db, key, f, src); err != nil {
		f.Close()
		os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return path, nil
}

// unfinishedPrefix names an archive that is still being written; List does not match it.
const unfinishedPrefix = ".writing-"

// duringWrite is set only by tests, to look at the folder while an archive is half made.
var duringWrite func(dir string)

// sweepUnfinished removes what a stopped server left half written, once it is over an hour old.
func sweepUnfinished(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), unfinishedPrefix) {
			continue
		}
		if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > time.Hour {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

var sqliteMagic = []byte("SQLite format 3\x00")

// stageDB is the database's name inside a staging folder.
const stageDB = "famlogic.db"

// unpack reads a sealed archive into the staging folder: the database as
// stageDB, the vault under vault/ and the blobs under blobs/. It reads the
// whole archive, so a changed, cut-short or reordered one fails here. An
// archive from before the vault existed is a bare database and unpacks to
// stageDB alone. It refuses any entry that is not a plain file under one of
// the three known names, or that tries to leave the staging folder.
func unpack(src io.Reader, key crypto.Key, stage string) error {
	sealed, err := crypto.NewSealedReader(src, key)
	if err != nil {
		return err
	}
	br := bufio.NewReader(sealed)
	head, err := br.Peek(len(sqliteMagic))
	if err != nil {
		return fmt.Errorf("the archive is damaged: %w", err)
	}
	if bytes.Equal(head, sqliteMagic) {
		return writeStaged(filepath.Join(stage, stageDB), br)
	}
	tr := tar.NewReader(br)
	sawDB := false
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("the archive is damaged: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			return fmt.Errorf("the archive holds an entry (%q) that is not a plain file", h.Name)
		}
		var dest string
		switch {
		case h.Name == entryDB:
			dest, sawDB = filepath.Join(stage, stageDB), true
		case strings.HasPrefix(h.Name, entryVault) || strings.HasPrefix(h.Name, entryBlobs):
			if !fs.ValidPath(h.Name) {
				return fmt.Errorf("the archive holds an unsafe path (%q)", h.Name)
			}
			dest = filepath.Join(stage, filepath.FromSlash(h.Name))
		default:
			return fmt.Errorf("the archive holds an unexpected entry (%q)", h.Name)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return err
		}
		if err := writeStaged(dest, tr); err != nil {
			return err
		}
	}
	// Drain so the seal's last-chunk check runs.
	if _, err := io.Copy(io.Discard, br); err != nil {
		return fmt.Errorf("the archive is damaged: %w", err)
	}
	if !sawDB {
		return errors.New("the archive holds no database")
	}
	return nil
}

func writeStaged(path string, r io.Reader) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return fmt.Errorf("the archive is damaged: %w", err)
	}
	return f.Close()
}

// Verify opens an archive with the key, reads all of it, and runs SQLite's
// integrity check on the database inside. It writes nothing outside a
// temporary folder.
func Verify(ctx context.Context, src io.Reader, key crypto.Key) error {
	dir, err := os.MkdirTemp("", "famlogic-verify-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := unpack(src, key, dir); err != nil {
		return err
	}
	db, err := store.Open(filepath.Join(dir, stageDB))
	if err != nil {
		return err
	}
	defer db.Close()
	var res string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&res); err != nil || res != "ok" {
		return fmt.Errorf("the database inside failed its integrity check: %s %v", res, err)
	}
	return nil
}

func nonEmptyDir(p string) bool {
	entries, err := os.ReadDir(p)
	return err == nil && len(entries) > 0
}

// Restore opens an archive and installs the database at dbPath, which must
// not exist, and the vault and blobs into the folders in dest (which must be
// empty or missing; an empty path skips that part). The archive is checked (it
// opens, every chunk is authentic, and SQLite's own integrity check passes)
// before anything is moved into place, and outbound channels are held until a
// Server Admin releases them. Live sign-in elevations and unused pairing codes
// in the archive are dropped, since they were only valid then.
func Restore(ctx context.Context, src io.Reader, key crypto.Key, dbPath string, dest Sources, now time.Time) error {
	if _, err := os.Stat(dbPath); err == nil {
		return ErrExists
	}
	for _, d := range []string{dest.Vault, dest.Blobs} {
		if d != "" && nonEmptyDir(d) {
			return ErrExists
		}
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(filepath.Dir(dbPath), "restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err := unpack(src, key, stage); err != nil {
		return err
	}
	tmpPath := filepath.Join(stage, stageDB)
	db, err := store.Open(tmpPath)
	if err != nil {
		return err
	}
	if err := reconcile(ctx, db, now); err != nil {
		db.Close()
		return err
	}
	if _, err := db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		db.Close()
		return err
	}
	if err := db.Close(); err != nil {
		return err
	}
	// The database goes last: its existence is what stops a second restore.
	for _, m := range []struct{ from, to string }{{filepath.Join(stage, "vault"), dest.Vault}, {filepath.Join(stage, "blobs"), dest.Blobs}} {
		if m.to == "" {
			continue
		}
		if _, err := os.Stat(m.from); err != nil {
			continue // the archive had none
		}
		if err := os.MkdirAll(filepath.Dir(m.to), 0o700); err != nil {
			return err
		}
		if err := os.Remove(m.to); err != nil && !os.IsNotExist(err) { // an empty folder may be in the way
			return err
		}
		if err := os.Rename(m.from, m.to); err != nil {
			return err
		}
	}
	return os.Rename(tmpPath, dbPath)
}

func reconcile(ctx context.Context, db *sql.DB, now time.Time) error {
	var res string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&res); err != nil || res != "ok" {
		return fmt.Errorf("the restored database failed its integrity check: %s %v", res, err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{`DELETE FROM elevations`} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO instance_state (key, value, changed_at) VALUES ('outbound_hold', 'restored', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, changed_at = excluded.changed_at`, now.UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	return tx.Commit()
}

// OutboundHeld reports whether outbound channels are held after a restore.
func OutboundHeld(ctx context.Context, db *sql.DB) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM instance_state WHERE key = 'outbound_hold'`).Scan(&n)
	return n > 0, err
}

// ReleaseOutbound ends the hold once a Server Admin has reviewed the restore.
func ReleaseOutbound(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `DELETE FROM instance_state WHERE key = 'outbound_hold'`)
	return err
}
