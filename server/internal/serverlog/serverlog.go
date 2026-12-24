// Package serverlog keeps the server's own log: every line goes to the usual place and to a file for the day
// under the data folder, with passwords and keys taken out first. Files older than Keep days are removed.
package serverlog

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Keep is how many days of log files are kept (spec: Server administration, backup and recovery).
const Keep = 14

const redacted = "[removed]"

var (
	// A bearer token, an AI or API access key, or a value that follows a word that names a secret.
	bearer  = regexp.MustCompile(`(?i)(bearer\s+)\S+`)
	apiKey  = regexp.MustCompile(`\bfa_[A-Za-z0-9_\-]{8,}`)
	labeled = regexp.MustCompile(`(?i)\b(password|passphrase|secret|token|api[_-]?key|authorization|cookie)(["']?\s*[:=]\s*["']?)[^\s"',;&]+`)
	// A long run of hexadecimal or base64 characters is a key or a hash, not something a person reads.
	longKey = regexp.MustCompile(`\b[A-Fa-f0-9]{40,}\b|\b[A-Za-z0-9+/_\-]{48,}={0,2}`)
)

// Redact takes passwords, tokens and keys out of a line.
func Redact(s string) string {
	s = bearer.ReplaceAllString(s, "${1}"+redacted)
	s = apiKey.ReplaceAllString(s, redacted)
	s = labeled.ReplaceAllString(s, "${1}${2}"+redacted)
	return longKey.ReplaceAllString(s, redacted)
}

// Writer sends each write to Out and to the log file for the day, redacted. A file that cannot be written never
// stops the server: the line still goes to Out.
type Writer struct {
	Out io.Writer
	Dir string
	Now func() time.Time

	mu      sync.Mutex
	day     string
	file    *os.File
	tail    string
	cleaned string
}

// Write redacts whole lines. A line that is cut off at the end of a write waits for the rest.
func (w *Writer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	text := w.tail + string(p)
	cut := strings.LastIndexByte(text, '\n')
	if cut < 0 {
		w.tail = text
		return len(p), nil
	}
	w.tail = text[cut+1:]
	clean := Redact(text[:cut+1])
	if w.Out != nil {
		_, _ = io.WriteString(w.Out, clean)
	}
	w.toFile(clean)
	return len(p), nil
}

func (w *Writer) toFile(s string) {
	if w.Dir == "" {
		return
	}
	now := w.Now()
	day := now.UTC().Format("2006-01-02")
	if w.file == nil || w.day != day {
		if w.file != nil {
			_ = w.file.Close()
			w.file = nil
		}
		if err := os.MkdirAll(w.Dir, 0o700); err != nil {
			return
		}
		f, err := os.OpenFile(filepath.Join(w.Dir, "famlogic-"+day+".log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return
		}
		w.file, w.day = f, day
	}
	if w.cleaned != day {
		w.cleaned = day
		w.prune(now)
	}
	_, _ = w.file.WriteString(s)
}

func (w *Writer) prune(now time.Time) {
	entries, err := os.ReadDir(w.Dir)
	if err != nil {
		return
	}
	oldest := now.UTC().AddDate(0, 0, -Keep).Format("2006-01-02")
	for _, e := range entries {
		name := e.Name()
		d, ok := strings.CutPrefix(name, "famlogic-")
		d, ok2 := strings.CutSuffix(d, ".log")
		if ok && ok2 && len(d) == len("2006-01-02") && d < oldest {
			_ = os.Remove(filepath.Join(w.Dir, name))
		}
	}
}

// Close flushes a last half line and closes the file.
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.tail != "" {
		clean := Redact(w.tail) + "\n"
		w.tail = ""
		if w.Out != nil {
			_, _ = io.WriteString(w.Out, clean)
		}
		w.toFile(clean)
	}
	if w.file != nil {
		err := w.file.Close()
		w.file = nil
		return err
	}
	return nil
}
