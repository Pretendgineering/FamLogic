package main

// Live updates for Tasks. Every change to a to-do, list, chore or routine (from any client,
// Assistant, an agent, or Obsidian through the server) moves one counter on; a client waiting
// on GET /api/tasks/changes hears about it at once and fetches what it shows again. Nothing
// about the change itself is sent, so nobody learns of a list they can't see: they only fetch
// again, and get what they're allowed to.

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type tasksBell struct {
	mu   sync.Mutex
	v    int64
	wake chan struct{} // closed (and replaced) on every change
}

var taskChanges = &tasksBell{v: time.Now().UnixMilli(), wake: make(chan struct{})}

// ring: something in Tasks changed.
func (b *tasksBell) ring() {
	b.mu.Lock()
	b.v++
	close(b.wake)
	b.wake = make(chan struct{})
	b.mu.Unlock()
}

func (b *tasksBell) now() (int64, chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.v, b.wake
}

// The vault folders Tasks keeps its notes in.
var taskFolders = map[string]bool{"Lists": true, "To-dos": true, "Routines": true, "Chores": true, "Schedules": true}

// noteTaskWrite rings the bell when a note in one of Tasks' folders is written.
func noteTaskWrite(path string) {
	if taskFolders[filepath.Base(filepath.Dir(path))] {
		taskChanges.ring()
	}
}

// GET /api/tasks/changes?since=<v>: answers at once if anything changed since v, otherwise
// waits up to 25 seconds for a change. {v}: pass it back as since next time.
func (s *Server) handleTaskChanges(w http.ResponseWriter, r *http.Request, me *Member) {
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	v, wake := taskChanges.now()
	if since != 0 && since == v {
		wait := 25 * time.Second
		if strings.HasPrefix(r.URL.Query().Get("wait"), "0") {
			wait = 0
		}
		t := time.NewTimer(wait)
		select {
		case <-wake:
		case <-t.C:
		case <-r.Context().Done():
		}
		t.Stop()
		v, _ = taskChanges.now()
	}
	writeJSON(w, http.StatusOK, map[string]any{"v": v})
}
