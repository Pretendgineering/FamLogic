package vault

import (
	"context"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Runner keeps the vault in step: it watches the folder for edits (with a
// periodic pass as the fallback, because watching can miss events on some
// mounts) and also passes over every group on a timer so changes made in the
// app reach the notes.
type Runner struct {
	Engine   *Engine
	Interval time.Duration // between full passes; default 20 seconds
	Settle   time.Duration // quiet time after an edit before it is read; default 700 ms
	Logf     func(format string, args ...any)
	// Hold, when it returns true, pauses all passes (after a restore, until a
	// Server Admin has reviewed the data).
	Hold func(ctx context.Context) (bool, error)

	mu   sync.Mutex
	last map[string]Report
}

func (r *Runner) logf(f string, a ...any) {
	if r.Logf != nil {
		r.Logf(f, a...)
		return
	}
	log.Printf(f, a...)
}

func (r *Runner) groups(ctx context.Context) ([]string, error) {
	rows, err := r.Engine.DB.QueryContext(ctx, `SELECT id FROM groups WHERE archived_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Pass syncs every group once.
func (r *Runner) Pass(ctx context.Context) {
	if r.Hold != nil {
		if held, err := r.Hold(ctx); err != nil || held {
			return
		}
	}
	ids, err := r.groups(ctx)
	if err != nil {
		r.logf("vault: list groups: %v", err)
		return
	}
	for _, g := range ids {
		rep, err := r.Engine.Sync(ctx, g)
		if err != nil {
			r.logf("vault: sync %s: %v", g, err)
			continue
		}
		if rep != (Report{}) {
			r.logf("vault: %s: wrote %d, moved %d, removed %d, applied %d edits, flagged %d", g, rep.Written, rep.Moved, rep.Removed, rep.Applied, rep.Flagged)
		}
	}
}

// Run blocks until ctx ends.
func (r *Runner) Run(ctx context.Context) {
	if r.Interval <= 0 {
		r.Interval = 20 * time.Second
	}
	if r.Settle <= 0 {
		r.Settle = 700 * time.Millisecond
	}
	if err := os.MkdirAll(r.Engine.Root, 0o755); err != nil {
		r.logf("vault: create folder: %v", err)
		return
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		r.logf("vault: watching is not available (%v); using timed passes only", err)
	} else {
		defer w.Close()
	}
	addDirs := func() {
		if w == nil {
			return
		}
		_ = filepath.WalkDir(r.Engine.Root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				_ = w.Add(p)
			}
			return nil
		})
	}
	addDirs()
	r.Pass(ctx)
	tick := time.NewTicker(r.Interval)
	defer tick.Stop()
	var settle *time.Timer
	var fire <-chan time.Time
	var events <-chan fsnotify.Event
	var errs <-chan error
	if w != nil {
		events, errs = w.Events, w.Errors
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			addDirs()
			r.Pass(ctx)
		case ev, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			// Our own temporary files and the review folder are not edits.
			base := filepath.Base(ev.Name)
			if strings.HasPrefix(base, ".famlogic-") || strings.Contains(filepath.ToSlash(ev.Name), "/_Review/") {
				continue
			}
			if ev.Has(fsnotify.Create) {
				if fi, err := os.Stat(ev.Name); err == nil && fi.IsDir() {
					addDirs()
				}
			}
			if settle == nil {
				settle = time.NewTimer(r.Settle)
			} else {
				if !settle.Stop() {
					select {
					case <-settle.C:
					default:
					}
				}
				settle.Reset(r.Settle)
			}
			fire = settle.C
		case err, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			r.logf("vault: watch: %v", err)
		case <-fire:
			fire = nil
			r.Pass(ctx)
		}
	}
}
