package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Steward's note tools follow the app's rules: someone else's own To-Do list (a child's to
// another grown-up; a grown-up's to anyone, admins in Admin Mode included) and the budget (to
// children) can't be read, written or listed through them.
func TestStewardNotesKeepPrivateThingsPrivate(t *testing.T) {
	f := newDeleteFamily(t) // Gran is an admin; Mom and Dad aren't
	e := f.e
	e.cookie = nil
	for _, tok := range []string{f.mom, f.teen, f.gran} { // each gets their own list
		e.status("GET", "/api/lists", tok, nil)
	}
	vault := filepath.Join(filepath.Dir(e.dataFile()), "vault")
	os.MkdirAll(filepath.Join(vault, "Budget"), 0o755)
	os.WriteFile(filepath.Join(vault, "Budget", "Bills.md"), []byte("# Bills\n- Rent: $1200.00, day 1, monthly\n"), 0o644)
	who := func(id string) *Member { m, _ := e.app.store.MemberByID(id); return m }
	mom, dad, kid, teen, gran := who(f.momID), who(f.dadID), who(f.kidID), who(f.teenID), who(f.granID)
	granOn := *gran
	granOn.adminMode = true
	read, write, list := stewardTool("read_note"), stewardTool("write_note"), stewardTool("list_notes")
	canRead := func(m *Member, path string) bool {
		_, bad := read(e.app, m, map[string]any{"path": path}).(map[string]any)["error"]
		return !bad
	}
	cases := []struct {
		name string
		me   *Member
		path string
		want bool
	}{
		{"Mom, her own", mom, "To-dos/Mom.md", true},
		{"Dad, Mom's own", dad, "To-dos/Mom.md", false},
		{"Mom, the teen's own", mom, "To-dos/Teen.md", false},
		{"the teen, their own", teen, "To-dos/Teen.md", true},
		{"Gran, the teen's, mode off", gran, "To-dos/Teen.md", false},
		{"Gran in Admin Mode, the teen's", &granOn, "To-dos/Teen.md", true},
		{"Gran in Admin Mode, Mom's own", &granOn, "To-dos/Mom.md", false},
		{"Gran in Admin Mode, Mom's own (a roundabout path)", &granOn, "./Lists/../To-dos/Mom.md", false},
		{"the kid, the bills", kid, "Budget/Bills.md", false},
		{"the teen, the bills", teen, "Budget/Bills.md", false},
		{"Dad, the bills", dad, "Budget/Bills.md", true},
	}
	for _, c := range cases {
		if got := canRead(c.me, c.path); got != c.want {
			t.Errorf("%s: read = %v, want %v", c.name, got, c.want)
		}
	}
	// Writing: refused the same way, and nothing changes.
	before, _ := os.ReadFile(filepath.Join(vault, "To-dos", "Mom.md"))
	if res := write(e.app, &granOn, map[string]any{"path": "To-dos/Mom.md", "text": "---\ntype: todos\n---\n# Mom\n"}); !strings.Contains(asJSON(res), "someone else's") {
		t.Fatalf("Gran wrote Mom's own list: %s", asJSON(res))
	}
	if after, _ := os.ReadFile(filepath.Join(vault, "To-dos", "Mom.md")); string(after) != string(before) {
		t.Fatal("Mom's list changed")
	}
	// Listing the folder leaves out what they can't open.
	got := asJSON(list(e.app, dad, map[string]any{"folder": "To-dos"}))
	if strings.Contains(got, "Mom.md") || strings.Contains(got, "Teen.md") {
		t.Fatalf("Dad's listing: %s", got)
	}
	if got := asJSON(list(e.app, kid, map[string]any{"folder": "Budget"})); strings.Contains(got, "Bills.md") {
		t.Fatalf("the kid's listing: %s", got)
	}
}
