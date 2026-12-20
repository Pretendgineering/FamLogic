package guard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func vocab() Vocabulary {
	return Vocabulary{
		Groups: []string{"Cedar", "Lake"}, Names: []string{"Jules", "Robin"},
		PhonePrefixes: []string{"+1 555 01", "555-01"},
		EmailDomains:  []string{"example.test"},
		Coordinates:   [][2]float64{{0, 0}},
	}
}

// The planted values are built at run time so this file holds nothing that
// looks like real data. They are made-up examples.
func planted() map[string]string {
	return map[string]string{
		"phone number":   "call " + strings.Join([]string{"212", "867", "5309"}, "-"),
		"coordinates":    "home at " + "40.7128" + ", " + "-74.0060",
		"email address":  "mail pat" + "@" + "gmail.com",
		"street address": "lives at " + "42 Maple " + "Street",
	}
}

func TestPlantedValuesAreCaught(t *testing.T) {
	for kind, text := range planted() {
		got := ScanText("x.md", text, vocab())
		if len(got) == 0 || got[0].Kind != kind {
			t.Errorf("%s not caught in %q: %v", kind, text, got)
		}
	}
}

func TestSyntheticValuesPass(t *testing.T) {
	ok := "call 555-0142 or +1 555 0143, mail jules@example.test, at 0.0000, 0.0000, version 1.0.0-alpha.0, id 1797743807630"
	if got := ScanText("x.md", ok, vocab()); len(got) != 0 {
		t.Fatalf("synthetic text flagged: %v", got)
	}
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanFlagsUnknownNamesAndPrototypeData(t *testing.T) {
	root := t.TempDir()
	write(t, root, "contracts/fixtures/ok.json", `{"people":[{"displayName":"Jules"}]}`)
	write(t, root, "contracts/fixtures/bad.json", `{"people":[{"displayName":"Zed"}]}`)
	write(t, root, "data/family.txt", "x")
	write(t, root, "notes/proto.db", "x")
	got, err := Scan(root, filepath.Join(root, "vocab.json"), vocab())
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, f := range got {
		kinds[f.Kind+"|"+f.Path] = true
	}
	for _, want := range []string{
		"name outside the synthetic vocabulary|contracts/fixtures/bad.json",
		"prototype data directory|data",
		"prototype data file|notes/proto.db",
	} {
		if !kinds[want] {
			t.Errorf("missing finding %q in %v", want, got)
		}
	}
	if len(got) != 3 {
		t.Errorf("want 3 findings, got %v", got)
	}
}
