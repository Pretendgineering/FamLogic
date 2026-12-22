package backup

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
)

// Interval is how often the daily backup runs.
const Interval = 24 * time.Hour

const (
	filePrefix = "famlogic-"
	fileSuffix = ".flbk"
)

// List returns the archives in dir, oldest first. A missing folder is empty.
func List(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() && strings.HasPrefix(n, filePrefix) && strings.HasSuffix(n, fileSuffix) {
			out = append(out, filepath.Join(dir, n))
		}
	}
	sort.Strings(out) // names carry a UTC timestamp, so name order is time order
	return out, nil
}

// Prune deletes all but the newest keep archives in dir and returns how many
// it removed. It only ever touches files named like this package's archives.
func Prune(dir string, keep int) (int, error) {
	files, err := List(dir)
	if err != nil || len(files) <= keep {
		return 0, err
	}
	removed := 0
	for _, f := range files[:len(files)-keep] {
		if err := os.Remove(f); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

// RunOnce takes a backup if the newest one in dir is older than Interval (or
// there is none), then prunes to keep. It reports whether it took one.
func RunOnce(ctx context.Context, db *sql.DB, key crypto.Key, dir string, keep int, now time.Time, src Sources) (bool, error) {
	files, err := List(dir)
	if err != nil {
		return false, err
	}
	if n := len(files); n > 0 {
		if st, err := os.Stat(files[n-1]); err == nil && now.Sub(st.ModTime()) < Interval {
			return false, nil
		}
	}
	if _, err := CreateInDir(ctx, db, key, dir, now, src); err != nil {
		return false, err
	}
	_, err = Prune(dir, keep)
	return true, err
}

// Loop runs RunOnce at start and then every hour (so a server that was off
// overnight catches up), until ctx ends. Errors go to report.
func Loop(ctx context.Context, db *sql.DB, key crypto.Key, dir string, keep int, src Sources, report func(error)) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if _, err := RunOnce(ctx, db, key, dir, keep, time.Now(), src); err != nil && ctx.Err() == nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
