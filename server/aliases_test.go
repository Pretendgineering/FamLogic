package main

import (
	"strings"
	"testing"
)

func TestAliasScrubAndRestore(t *testing.T) {
	a := buildAliasSet([]aliasRow{{"Person 1", "Alex"}, {"Person 2", "Alexandra"}, {"Street 1", "12 Elm Street"}})
	out := string(a.scrub([]byte(`{"text":"Alexandra and alex's dog went to 12 Elm Street; Alexander stayed"}`)))
	if strings.Contains(out, "Alexandra") || strings.Contains(strings.ToLower(out), "alex's") || strings.Contains(out, "Elm") {
		t.Fatalf("a real word got through: %s", out)
	}
	if !strings.Contains(out, "Alexander") { // a different word, not a name
		t.Fatalf("scrubbed too much: %s", out)
	}
	back := string(a.restore([]byte(`Person 1 told Person 2 about Street 1, and Person 12 is nobody`)))
	if back != "Alex told Alexandra about 12 Elm Street, and Person 12 is nobody" {
		t.Fatalf("restore: %s", back)
	}
}

func TestCloudNeverSeesNames(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.app.cfg.VaultDir = t.TempDir()
	rows := e.app.aliases()
	if len(rows.rows) < 3 {
		t.Fatalf("a row for each person: %v", rows.rows)
	}
	sent := string(rows.scrub([]byte(`{"messages":[{"content":"Mom and Dad and Kid"}]}`)))
	if strings.Contains(sent, "Mom") || strings.Contains(sent, "Dad") || !strings.Contains(sent, "Person") {
		t.Fatalf("names went out: %s", sent)
	}
}
