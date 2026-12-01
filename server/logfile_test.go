package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDayLog(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".logs")
	// Old notes beyond the newest 14 are cleared when a new day starts.
	os.MkdirAll(dir, 0o755)
	for i := 1; i <= 20; i++ {
		os.WriteFile(filepath.Join(dir, time.Now().AddDate(0, 0, -i).Format("2006-01-02")+".md"), []byte("x"), 0o644)
	}
	l := &dayLog{dir: dir}
	l.Write([]byte("steward: the model said no\n"))
	l.Write([]byte("second line\n"))
	b, err := os.ReadFile(filepath.Join(dir, time.Now().Format("2006-01-02")+".md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "# Log for") || !strings.Contains(string(b), "steward: the model said no") || strings.Count(string(b), "\n- ") != 2 {
		t.Fatalf("log note:\n%s", b)
	}
	names, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	if len(names) != logDaysKept {
		t.Fatalf("kept %d notes, want %d", len(names), logDaysKept)
	}
}
