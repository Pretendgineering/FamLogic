package serverlog

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSecretsAreTakenOutAndPlainLinesAreNot(t *testing.T) {
	for _, c := range []struct{ in, gone string }{
		{"auth: Authorization: Bearer abc123def456", "abc123def456"},
		{"key fa_9f8e7d6c5b4a3210 used", "fa_9f8e7d6c5b4a3210"},
		{"login failed password=hunter2 for Jules", "hunter2"},
		{`{"passphrase":"correct horse battery"}`, "correct"},
		{"hash " + strings.Repeat("ab12", 16), strings.Repeat("ab12", 16)},
	} {
		got := Redact(c.in)
		if strings.Contains(got, c.gone) || !strings.Contains(got, "[removed]") {
			t.Errorf("%q became %q", c.in, got)
		}
	}
	plain := "chores: next run 2026-12-24T08:00:00Z for group grp_1 took 12ms"
	if got := Redact(plain); got != plain {
		t.Fatalf("a plain line changed: %q", got)
	}
}

func TestLogLinesGoToTheDayFileRedactedAndOldFilesGo(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	os.MkdirAll(dir, 0o700)
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	for _, age := range []int{3, 14, 15, 40} {
		d := now.AddDate(0, 0, -age).Format("2006-01-02")
		os.WriteFile(filepath.Join(dir, "famlogic-"+d+".log"), []byte("old\n"), 0o600)
	}
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("mine"), 0o600)
	var out bytes.Buffer
	w := &Writer{Out: &out, Dir: dir, Now: func() time.Time { return now }}
	w.Write([]byte("jobs: started\nlogin token=abc"))
	w.Write([]byte("def123 failed\n"))
	w.Write([]byte("no newline yet"))
	w.Close()
	if strings.Contains(out.String(), "abcdef123") || !strings.Contains(out.String(), "jobs: started") || !strings.Contains(out.String(), "no newline yet") {
		t.Fatalf("out: %q", out.String())
	}
	raw, err := os.ReadFile(filepath.Join(dir, "famlogic-2026-12-24.log"))
	if err != nil || strings.Contains(string(raw), "abcdef123") || !strings.Contains(string(raw), "token=[removed]") {
		t.Fatalf("file: %v %q", err, raw)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	got := map[string]bool{}
	for _, f := range left {
		got[filepath.Base(f)] = true
	}
	for _, keep := range []string{"famlogic-2026-12-21.log", "famlogic-2026-12-10.log", "notes.txt"} {
		if !got[keep] {
			t.Errorf("%s was removed", keep)
		}
	}
	for _, gone := range []string{"famlogic-2026-12-09.log", "famlogic-2026-11-14.log"} {
		if got[gone] {
			t.Errorf("%s was kept", gone)
		}
	}
}

func TestAFolderThatCannotBeWrittenNeverStopsTheLine(t *testing.T) {
	var out bytes.Buffer
	f := filepath.Join(t.TempDir(), "afile")
	os.WriteFile(f, nil, 0o600)
	w := &Writer{Out: &out, Dir: filepath.Join(f, "logs"), Now: time.Now}
	w.Write([]byte("still shown\n"))
	if out.String() != "still shown\n" {
		t.Fatalf("out: %q", out.String())
	}
}
