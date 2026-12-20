package version

import (
	"strings"
	"testing"
)

func TestString(t *testing.T) {
	got := String()
	if !strings.HasPrefix(got, "famlogic ") || !strings.Contains(got, Version) {
		t.Fatalf("unexpected version line %q", got)
	}
}
