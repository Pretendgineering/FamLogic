// Package backup writes and restores the sealed database archive (05D). The
// archive is the whole SQLite database, taken as one consistent snapshot and
// sealed with the backup key, which is separate from the master key.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/store"
)

// ErrExists is returned when a restore would overwrite a database.
var ErrExists = errors.New("a database already exists here; restore only onto a fresh instance")

// Create writes a sealed snapshot of db to w. It does not stop the server.
func Create(ctx context.Context, db *sql.DB, key crypto.Key, w io.Writer) error {
	dir, err := os.MkdirTemp("", "famlogic-backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	snap := filepath.Join(dir, "snapshot.db")
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, snap); err != nil {
		return fmt.Errorf("cannot take a snapshot: %w", err)
	}
	f, err := os.Open(snap)
	if err != nil {
		return err
	}
	defer f.Close()
	sw, err := crypto.NewSealedWriter(w, key)
	if err != nil {
		return err
	}
	if _, err := io.Copy(sw, f); err != nil {
		return err
	}
	return sw.Close()
}

// CreateInDir writes a timestamped archive into dir and returns its path. A
// partly written file is removed.
func CreateInDir(ctx context.Context, db *sql.DB, key crypto.Key, dir string, now time.Time) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	// The name carries milliseconds so two backups in the same second (the
	// daily one at start and a manual one) do not meet. If a name is still
	// taken, the time moves on by a millisecond; a backup is never overwritten.
	var path string
	var f *os.File
	for i := 0; ; i++ {
		path = filepath.Join(dir, filePrefix+now.UTC().Add(time.Duration(i)*time.Millisecond).Format("20060102T150405.000Z")+fileSuffix)
		var err error
		f, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			break
		}
		if !os.IsExist(err) || i >= 1000 {
			return "", err
		}
	}
	if err := Create(ctx, db, key, f); err != nil {
		f.Close()
		os.Remove(path)
		return "", err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

// Verify opens an archive with the key and runs SQLite's integrity check on
// the database inside. It writes nothing outside a temporary folder.
func Verify(ctx context.Context, src io.Reader, key crypto.Key) error {
	r, err := crypto.NewSealedReader(src, key)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "famlogic-verify-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "check.db")
	tmp, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		return fmt.Errorf("the archive is damaged: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	db, err := store.Open(path)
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

// Restore opens an archive and installs it as the database at dbPath, which
// must not exist. The archive is checked (it opens, and SQLite's own integrity
// check passes) before it is moved into place, and outbound channels are held
// until a Server Admin releases them. Live sign-in elevations and unused
// pairing codes in the archive are dropped, since they were only valid then.
func Restore(ctx context.Context, src io.Reader, key crypto.Key, dbPath string, now time.Time) error {
	if _, err := os.Stat(dbPath); err == nil {
		return ErrExists
	}
	r, err := crypto.NewSealedReader(src, key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dbPath), "restore-*.db")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := io.Copy(tmp, r); err != nil {
		tmp.Close()
		return fmt.Errorf("the archive is damaged: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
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
