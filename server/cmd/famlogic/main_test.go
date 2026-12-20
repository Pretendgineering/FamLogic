package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestVersionFlag(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(&out, &errOut, []string{"--version"}, env(nil)); code != 0 {
		t.Fatalf("exit code %d, want 0", code)
	}
	if !strings.HasPrefix(out.String(), "famlogic ") {
		t.Fatalf("output %q", out.String())
	}
}

func TestCleanStartAndRestart(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	for i := 0; i < 2; i++ {
		var out, errOut bytes.Buffer
		if code := run(&out, &errOut, nil, env(map[string]string{"FAMLOGIC_DATA_DIR": root})); code != 0 {
			t.Fatalf("run %d: exit %d: %s", i, code, errOut.String())
		}
		if !strings.Contains(out.String(), root) {
			t.Fatalf("banner does not name the data directory: %q", out.String())
		}
	}
}

func TestMissingConfigExitsWithAPlainMessage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(&out, &errOut, nil, env(nil)); code != 2 {
		t.Fatalf("exit code %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "FAMLOGIC_DATA_DIR") {
		t.Fatalf("message %q", errOut.String())
	}
}
