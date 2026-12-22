// Package recoverykit makes the recovery kit on request and records that the
// kit was saved (spec 05C, OPEN-07). The kit is never stored; only the fact
// that someone gave back a file that opens and holds this server's keys.
package recoverykit

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
)

const stateKey = "recovery_kit_saved"

// ErrNotThisServer is returned when a kit opens but holds other keys.
var ErrNotThisServer = errors.New("this kit opens, but it holds different keys from this server. Make a new kit with Make recovery kit")

// Service holds the server's two keys and the database that records the state.
type Service struct {
	DB     *sql.DB
	Master crypto.Key
	Backup crypto.Key
	Now    func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Export returns the kit file sealed under the passphrase.
func (s *Service) Export(passphrase string) ([]byte, error) {
	return crypto.ExportKit(s.Master, s.Backup, passphrase, s.now())
}

// Confirm opens the saved file with its passphrase, checks it holds this
// server's keys, and records the time.
func (s *Service) Confirm(ctx context.Context, file []byte, passphrase string) error {
	kit, err := crypto.OpenKit(file, passphrase)
	if err != nil {
		return err
	}
	if !kit.Matches(s.Master, s.Backup) {
		return ErrNotThisServer
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO instance_state (key, value, changed_at) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, changed_at = excluded.changed_at`,
		stateKey, "saved", s.now().UTC().Format(time.RFC3339Nano))
	return err
}

// Saved reports whether a kit has been confirmed, and when.
func (s *Service) Saved(ctx context.Context) (bool, time.Time, error) {
	var at string
	err := s.DB.QueryRowContext(ctx, `SELECT changed_at FROM instance_state WHERE key = ?`, stateKey).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return false, time.Time{}, nil
	}
	if err != nil {
		return false, time.Time{}, err
	}
	t, _ := time.Parse(time.RFC3339Nano, at)
	return true, t, nil
}
