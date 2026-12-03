package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Log lines reach the day's note in the vault (and the console).
func TestDayLogWritten(t *testing.T) {
	d := t.TempDir()
	keepLog(d)
	defer log.SetOutput(os.Stderr)
	log.Printf("hello from the test")
	names, _ := filepath.Glob(filepath.Join(d, ".logs", "*.md"))
	if len(names) != 1 {
		t.Fatalf("notes: %v", names)
	}
	b, _ := os.ReadFile(names[0])
	if !strings.Contains(string(b), "hello from the test") {
		t.Fatalf("note: %s", b)
	}
}
