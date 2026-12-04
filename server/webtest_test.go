package main

import (
	"os/exec"
	"path/filepath"
	"testing"
)

// The console's own JavaScript tests (webtest/), run here so CI runs them with the Go tests.
func TestWebScripts(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node isn't installed")
	}
	files, _ := filepath.Glob("webtest/*.test.js")
	if len(files) == 0 {
		t.Fatal("no tests in webtest/")
	}
	out, err := exec.Command(node, append([]string{"--test"}, files...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("node --test: %v\n%s", err, out)
	}
}
