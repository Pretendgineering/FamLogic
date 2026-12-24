// Package serverstatus answers the admin console's questions about the server
// itself (spec 06BD): how old the newest backup is, whether one has been
// opened lately, how much disk is left, whether work is stuck. It never reads
// family records.
package serverstatus

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/backup"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
)

const (
	// VerifyEvery is how often the newest backup is opened and checked by
	// itself (the monthly restore test); VerifyStale is when the console
	// starts to say that no check has happened.
	VerifyEvery = 30 * 24 * time.Hour
	VerifyStale = 40 * 24 * time.Hour

	keyVerified = "backup_verified" // value "ok" or an error; changed_at is when
	keyReleased = "outbound_released_by"
)

// ErrDemo is returned when something asks a demo to send things out.
var ErrDemo = errors.New("this is a demo: nothing is ever sent out")

// Service reads the server's own state.
type Service struct {
	DB     *sql.DB
	Layout datadir.Layout
	Backup crypto.Key
	Keep   int // daily backups kept; 0 means the daily backup is off
	// Demo is demo mode: no backups, kit or release to talk about, and nothing may release the hold.
	Demo    bool
	Version string
	Started time.Time
	Now     func() time.Time
	// Extra adds problems from other parts, such as backup destinations.
	Extra func(ctx context.Context) []string
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Status is the console's one page of facts. Problems are plain sentences.
// AppCount is how many signed-in devices run one version of one app.
type AppCount struct {
	App, Version string
	Devices      int
}

type Status struct {
	Version           string
	StartedAt         time.Time
	UptimeSeconds     int64
	SchemaVersion     int
	DiskTotalBytes    uint64
	DiskFreeBytes     uint64
	DatabaseBytes     int64
	BackupsOn         bool
	BackupsKept       int
	BackupCount       int
	NewestBackupAt    *time.Time
	NewestBackupBytes int64
	LastVerifiedAt    *time.Time
	LastVerifiedOK    bool
	LastVerifiedNote  string
	KitSaved          bool
	OutboundHeld      bool
	JobsFailed        int
	JobsOverdue       int
	OldestOverdueSecs int64
	Undelivered7d     int
	Problems          []string
	// Apps counts signed-in devices by the app and version they report. It names no person and no device.
	Apps []AppCount
	Demo bool
}

func (s *Service) state(ctx context.Context, key string) (string, time.Time, bool, error) {
	var v, at string
	err := s.DB.QueryRowContext(ctx, `SELECT value, changed_at FROM instance_state WHERE key = ?`, key).Scan(&v, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return "", time.Time{}, false, nil
	}
	if err != nil {
		return "", time.Time{}, false, err
	}
	t, _ := time.Parse(time.RFC3339Nano, at)
	return v, t, true, nil
}

// Status gathers the facts.
func (s *Service) Status(ctx context.Context) (Status, error) {
	now := s.now()
	st := Status{Version: s.Version, StartedAt: s.Started, UptimeSeconds: int64(now.Sub(s.Started).Seconds()), BackupsOn: s.Keep > 0, BackupsKept: s.Keep}
	var err error
	if st.SchemaVersion, err = migrate.Version(s.DB); err != nil {
		return st, err
	}
	st.DiskTotalBytes, st.DiskFreeBytes, _ = diskUsage(s.Layout.Root)
	if fi, err := os.Stat(filepath.Join(s.Layout.DB, "famlogic.db")); err == nil {
		st.DatabaseBytes = fi.Size()
	}
	if rows, err := s.DB.QueryContext(ctx, `SELECT app, app_version, COUNT(*) FROM devices WHERE revoked_at IS NULL AND app IS NOT NULL GROUP BY app, app_version ORDER BY app, app_version`); err == nil {
		for rows.Next() {
			var c AppCount
			if rows.Scan(&c.App, &c.Version, &c.Devices) == nil {
				st.Apps = append(st.Apps, c)
			}
		}
		rows.Close()
	}
	files, err := backup.List(s.Layout.Backups)
	if err != nil {
		return st, err
	}
	st.BackupCount = len(files)
	if n := len(files); n > 0 {
		if fi, err := os.Stat(files[n-1]); err == nil {
			t := fi.ModTime().UTC()
			st.NewestBackupAt, st.NewestBackupBytes = &t, fi.Size()
		}
	}
	if v, at, ok, err := s.state(ctx, keyVerified); err != nil {
		return st, err
	} else if ok {
		st.LastVerifiedAt, st.LastVerifiedOK, st.LastVerifiedNote = &at, v == "ok", v
		if v == "ok" {
			st.LastVerifiedNote = ""
		}
	}
	if _, _, ok, err := s.state(ctx, "recovery_kit_saved"); err != nil {
		return st, err
	} else {
		st.KitSaved = ok
	}
	if st.OutboundHeld, err = backup.OutboundHeld(ctx, s.DB); err != nil {
		return st, err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM job_runs WHERE status = 'failed'`).Scan(&st.JobsFailed); err != nil {
		return st, err
	}
	var oldest sql.NullString
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*), MIN(start_utc) FROM job_runs WHERE status = 'pending' AND start_utc < ?`, now.Add(-10*time.Minute).UTC().Format(time.RFC3339)).Scan(&st.JobsOverdue, &oldest); err != nil {
		return st, err
	}
	if oldest.Valid {
		if t, err := time.Parse(time.RFC3339, oldest.String); err == nil {
			st.OldestOverdueSecs = int64(now.Sub(t).Seconds())
		}
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox WHERE state = 'expired' AND created_at >= ?`, now.Add(-7*24*time.Hour).UTC().Format(time.RFC3339)).Scan(&st.Undelivered7d); err != nil {
		return st, err
	}
	st.Demo = s.Demo
	st.Problems = problems(st, now)
	if s.Extra != nil {
		st.Problems = append(st.Problems, s.Extra(ctx)...)
	}
	return st, nil
}

func problems(st Status, now time.Time) []string {
	var p []string
	if st.Demo {
		// A demo has no backups, kit or hold to worry about.
		if st.DiskTotalBytes > 0 && st.DiskFreeBytes*10 < st.DiskTotalBytes {
			p = append(p, "Less than a tenth of the disk is free.")
		}
		return p
	}
	switch {
	case !st.BackupsOn && st.NewestBackupAt == nil:
		p = append(p, "Daily backups are turned off and there is no backup yet.")
	case st.NewestBackupAt == nil:
		p = append(p, "There is no backup yet. The first one is made within a day of starting.")
	case now.Sub(*st.NewestBackupAt) > 48*time.Hour:
		p = append(p, fmt.Sprintf("The newest backup is %d days old.", int(now.Sub(*st.NewestBackupAt).Hours()/24)))
	}
	if !st.KitSaved {
		p = append(p, "The recovery kit has not been saved. Without it a backup cannot be opened after a disk failure.")
	}
	if st.LastVerifiedAt != nil && !st.LastVerifiedOK {
		p = append(p, "The last backup check failed: "+st.LastVerifiedNote)
	}
	if st.LastVerifiedAt == nil && st.NewestBackupAt != nil {
		p = append(p, "No backup has been opened and checked yet. It is checked automatically about once a month; use Check newest backup to do it now.")
	}
	if st.LastVerifiedAt != nil && now.Sub(*st.LastVerifiedAt) > VerifyStale {
		p = append(p, fmt.Sprintf("No backup has been opened and checked for %d days.", int(now.Sub(*st.LastVerifiedAt).Hours()/24)))
	}
	if st.OutboundHeld {
		p = append(p, "Reminders and notifications are on hold after a restore. Review the restored data, then release them.")
	}
	if st.DiskTotalBytes > 0 && st.DiskFreeBytes*10 < st.DiskTotalBytes {
		p = append(p, "Less than a tenth of the disk is free.")
	}
	if st.JobsFailed > 0 {
		p = append(p, fmt.Sprintf("%d scheduled jobs failed.", st.JobsFailed))
	}
	if st.JobsOverdue > 0 {
		p = append(p, fmt.Sprintf("%d scheduled jobs are more than ten minutes late.", st.JobsOverdue))
	}
	return p
}

// VerifyNewest opens the newest backup with the backup key and runs SQLite's
// integrity check on it, then records the result. It changes no data.
func (s *Service) VerifyNewest(ctx context.Context) (ok bool, note string, err error) {
	files, err := backup.List(s.Layout.Backups)
	if err != nil {
		return false, "", err
	}
	if len(files) == 0 {
		return false, "there is no backup to check", nil
	}
	f, err := os.Open(files[len(files)-1])
	if err != nil {
		return false, "", err
	}
	defer f.Close()
	vErr := backup.Verify(ctx, f, s.Backup)
	val := "ok"
	if vErr != nil {
		val = vErr.Error()
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO instance_state (key, value, changed_at) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, changed_at = excluded.changed_at`, keyVerified, val, s.now().UTC().Format(time.RFC3339Nano)); err != nil {
		return false, "", err
	}
	if vErr != nil {
		return false, vErr.Error(), nil
	}
	return true, "", nil
}

// ReleaseOutbound ends the post-restore hold and notes who did it.
func (s *Service) ReleaseOutbound(ctx context.Context, accountID string) error {
	if s.Demo {
		return ErrDemo
	}
	if err := backup.ReleaseOutbound(ctx, s.DB); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO instance_state (key, value, changed_at) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, changed_at = excluded.changed_at`, keyReleased, accountID, s.now().UTC().Format(time.RFC3339Nano))
	return err
}

// AutoVerify is the monthly restore test: when the newest backup has not been
// opened and checked for VerifyEvery, it opens it with the backup key, reads
// all of it into a scratch folder and runs the integrity check, then records
// the result where the console shows it. Nothing but the scratch folder is
// written and no family record is read. It checks every six hours whether it
// is due, so a server that was off at the due time catches up.
func (s *Service) AutoVerify(ctx context.Context, report func(error)) {
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		if err := s.verifyIfDue(ctx); err != nil && ctx.Err() == nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) verifyIfDue(ctx context.Context) error {
	files, err := backup.List(s.Layout.Backups)
	if err != nil || len(files) == 0 {
		return err
	}
	_, at, ok, err := s.state(ctx, keyVerified)
	if err != nil {
		return err
	}
	if ok && s.now().Sub(at) < VerifyEvery {
		return nil
	}
	if _, note, err := s.VerifyNewest(ctx); err != nil {
		return err
	} else if note != "" {
		return fmt.Errorf("monthly backup check failed: %s", note)
	}
	return nil
}
