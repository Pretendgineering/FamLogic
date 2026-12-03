package main

// The server's log, kept as readable Markdown in the vault, but out of the way: a
// folder whose name starts with a dot (.logs), one note a day, the newest 14 kept.
// It is what an admin (or an agent asked to look into a problem) reads. Errors from
// Assistant and the rest land here too, as well as on the console the container shows.

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const logDaysKept = 14

type dayLog struct {
	mu   sync.Mutex
	dir  string
	day  string
	file *os.File
}

func (d *dayLog) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	day := now.Format("2006-01-02")
	if d.file == nil || d.day != day {
		if d.file != nil {
			d.file.Close()
			d.file = nil
		}
		if err := os.MkdirAll(d.dir, 0o755); err != nil {
			return len(p), nil // the log is a nicety: never stop the server for it
		}
		path := filepath.Join(d.dir, day+".md")
		_, statErr := os.Stat(path)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return len(p), nil
		}
		d.file, d.day = f, day
		if statErr != nil { // a new day's note
			fmt.Fprintf(f, "# Log for %s\n\nWhat the server reported, newest last. Safe to read and to delete.\n\n", day)
			d.prune()
		}
	}
	line := strings.TrimRight(string(p), "\n")
	fmt.Fprintf(d.file, "- %s %s\n", now.Format("15:04:05"), line)
	return len(p), nil
}

// prune keeps the newest logDaysKept notes.
func (d *dayLog) prune() {
	names, _ := filepath.Glob(filepath.Join(d.dir, "????-??-??.md"))
	sort.Strings(names)
	for len(names) > logDaysKept {
		os.Remove(names[0])
		names = names[1:]
	}
}

// keepLog sends the standard logger to the console as before, and to today's note.
func keepLog(vaultDir string) {
	log.SetFlags(0) // the note has its own times
	log.SetOutput(io.MultiWriter(&timedStderr{}, &dayLog{dir: filepath.Join(vaultDir, ".logs")}))
}

// timedStderr keeps the console lines as they were, with their date and time.
type timedStderr struct{}

func (timedStderr) Write(p []byte) (int, error) {
	// Report len(p), not what was written with the time added: io.MultiWriter stops at a
	// writer that reports a different count, and the day's note never got a line.
	_, err := os.Stderr.WriteString(time.Now().Format("2006/01/02 15:04:05 ") + string(p))
	return len(p), err
}
