package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Backups: once a day the server copies its data file into DATA_DIR/backups
// and keeps the newest few. The dashboard can also download a copy any time.

// Snapshot returns the whole data file as it is now.
func (s *Store) Snapshot() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return json.MarshalIndent(s.d, "", "  ")
}

// DailyBackup writes today's backup if there isn't one yet and deletes all but the
// newest `keep` (then runs the other daily backups, e.g. the chat database).
func (s *Store) DailyBackup(dir string, keep int) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	err := keepDaily(dir, "famlogic-", ".json", keep, func(path string) error {
		b, err := s.Snapshot()
		if err != nil {
			return err
		}
		return os.WriteFile(path, b, 0o600)
	})
	if err != nil {
		return err
	}
	for _, hook := range s.backupHooks {
		if err := hook(dir, keep); err != nil {
			return err
		}
	}
	return nil
}

// AddBackupHook adds another daily backup (e.g. the chat database).
func (s *Store) AddBackupHook(h func(dir string, keep int) error) {
	s.backupHooks = append(s.backupHooks, h)
}

// keepDaily makes prefix-<date><ext> in dir once a day with write, and keeps the newest `keep`.
func keepDaily(dir, prefix, ext string, keep int, write func(path string) error) error {
	name := filepath.Join(dir, prefix+time.Now().Format("2006-01-02")+ext)
	if _, err := os.Stat(name); err != nil {
		if err := write(name + ".tmp"); err != nil {
			return err
		}
		if err := os.Rename(name+".tmp", name); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var backups []string
	for _, e := range entries {
		if n := e.Name(); strings.HasPrefix(n, prefix) && strings.HasSuffix(n, ext) {
			backups = append(backups, n)
		}
	}
	sort.Strings(backups)
	for len(backups) > keep {
		_ = os.Remove(filepath.Join(dir, backups[0]))
		backups = backups[1:]
	}
	return nil
}

// backupJob makes the daily backup as the server starts, then looks every hour (nothing to do
// until the date changes).
func (s *Server) backupJob() Job {
	return Job{Name: "daily backup", Every: time.Hour, Start: true, Run: func(context.Context, time.Time) {
		if err := s.store.DailyBackup(filepath.Join(s.cfg.DataDir, "backups"), s.cfg.BackupDays); err != nil {
			log.Printf("backup: %v", err)
		}
	}}
}
