package main

// Undo, for what someone just did: ticked off, changed or removed something. The answer to such a
// request carries two headers, X-Undo (a token) and X-Undo-Said (what was done, for the bar the
// apps show), and POST /api/undo/<token> takes it back. Each module says how, beside its own code;
// this only remembers it, for a couple of minutes and only for whoever did it. (Steward's answers
// have an undo of their own: assistant_undo.go.)
//
// Nothing anyone else did since is lost: a note that has changed again isn't put back, and on a
// shared list only the lines in question are.

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	undoFor  = 2 * time.Minute // longer than the bar shows, for a slow connection or a screen reader
	maxUndos = 500
)

var errChangedSince = errors.New("changed since")

type undoStep struct {
	by, module string
	at         time.Time
	back       func() error
}

type undoBook struct {
	mu    sync.Mutex
	steps map[string]undoStep
}

// offerUndo tells the app that what me just did can be taken back, by back. Call it before the
// answer is written.
func (s *Server) offerUndo(w http.ResponseWriter, me *Member, module, what string, back func() error) {
	token := randomString(18)
	b := &s.undos
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.steps == nil {
		b.steps = map[string]undoStep{}
	}
	now := time.Now()
	for t, u := range b.steps {
		if now.Sub(u.at) > undoFor {
			delete(b.steps, t)
		}
	}
	if len(b.steps) >= maxUndos {
		return
	}
	b.steps[token] = undoStep{by: me.ID, module: module, at: now, back: back}
	w.Header().Set("X-Undo", token)
	w.Header().Set("X-Undo-Said", strings.ReplaceAll(url.QueryEscape(what), "+", "%20"))
}

// said: "Ticked off “Feed the fish”", cut short if it's long.
func said(did, name string) string {
	if r := []rune(name); len(r) > 60 {
		name = strings.TrimSpace(string(r[:59])) + "…"
	}
	if name == "" {
		return did
	}
	return did + " “" + name + "”"
}

// earned: the points a tick paid, to add to what's said.
func earned(points int) string {
	if points <= 0 {
		return ""
	}
	return "  +" + strconv.Itoa(points) + " ★"
}

// POST /api/undo/{token}: take back what you just did. Once.
func (s *Server) handleUndo(w http.ResponseWriter, r *http.Request, me *Member) {
	b, token := &s.undos, r.PathValue("token")
	b.mu.Lock()
	u, ok := b.steps[token]
	ok = ok && u.by == me.ID && time.Since(u.at) <= undoFor
	if ok {
		delete(b.steps, token)
	}
	b.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "it's too late to undo that")
		return
	}
	if !s.store.ModuleOn(u.module) {
		writeModuleOff(w, u.module)
		return
	}
	if !me.may(u.module + "/" + actionView) {
		writeError(w, http.StatusForbidden, "that isn't switched on for you any more")
		return
	}
	err := u.back()
	if errors.Is(err, errChangedSince) || errors.Is(err, errNoItem) || errors.Is(err, errNoChore) || errors.Is(err, errNoEvent) {
		writeError(w, http.StatusConflict, "it's been changed again since, so it's left as it is")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't undo that")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"module": u.module})
}

// ---- notes

// noteCopy is a note as it was: where, and every word.
type noteCopy struct{ path, text string }

func copyNote(mu *sync.Mutex, find func(string) (*note, error), id string) noteCopy {
	mu.Lock()
	defer mu.Unlock()
	return readCopy(find, id)
}

func readCopy(find func(string) (*note, error), id string) noteCopy {
	n, err := find(id)
	if err != nil {
		return noteCopy{}
	}
	b, err := os.ReadFile(n.path)
	if err != nil {
		return noteCopy{}
	}
	return noteCopy{n.path, string(b)}
}

// putNoteBack makes a note what it was before, if it's still as it was after.
func putNoteBack(mu *sync.Mutex, find func(string) (*note, error), id string, before, after noteCopy) error {
	mu.Lock()
	defer mu.Unlock()
	if before.path == "" || after.path == "" || readCopy(find, id) != after {
		return errChangedSince
	}
	path := after.path
	if before.path != after.path && !fileExists(before.path) && filepath.Dir(before.path) == filepath.Dir(after.path) { // it was renamed
		if err := os.Rename(after.path, before.path); err != nil {
			return err
		}
		path = before.path
	}
	return writeAtomic(path, []byte(before.text))
}

// linesBack undoes one change to a note's lines (one line changed, or some removed), keeping
// anything that's happened to the other lines since: before and after are how the change found and
// left them, now is how they are.
func linesBack(before, after, now []string) ([]string, error) {
	if slices.Equal(now, after) {
		return before, nil
	}
	if len(before) == len(after) {
		out := slices.Clone(now)
		for i := range before {
			if before[i] == after[i] {
				continue
			}
			at := slices.Index(out, after[i])
			if at < 0 {
				return nil, errChangedSince
			}
			out[at] = before[i]
		}
		return out, nil
	}
	// Some were removed: each goes back after the line that was above it.
	out, at, kept := slices.Clone(now), 0, 0
	for _, l := range before {
		if kept < len(after) && after[kept] == l {
			kept++
			if i := slices.Index(out[at:], l); i >= 0 {
				at += i + 1
			}
			continue
		}
		out = slices.Insert(out, at, l)
		at++
	}
	if kept != len(after) {
		return nil, errChangedSince
	}
	return out, nil
}
