package main

import (
	"os"
	"path/filepath"
	"testing"
)

// Everyone has a To-Do list of their own: made once, theirs, and an existing one counts.
func TestOwnToDoList(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "todos": true}, "setupDone": true})
	e.cookie = nil
	// Dad already has one (from before), with a different name.
	dir := filepath.Join(filepath.Dir(e.dataFile()), "vault", "To-dos")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "Dads jobs.md"), []byte("---\ntype: todos\nfamlogic_id: ldad\nwho: [\"[[Dad]]\"]\n---\n# Dad's jobs\n"), 0o644)

	own := func(tok, id string) []map[string]any {
		_, out := e.status("GET", "/api/lists", tok, nil)
		var got []map[string]any
		for _, l := range out["lists"].([]any) {
			l := l.(map[string]any)
			if l["personal"] == true && len(l["who"].([]any)) == 1 && l["who"].([]any)[0] == id {
				got = append(got, l)
			}
		}
		return got
	}
	for i := 0; i < 2; i++ { // asking again doesn't make another
		if got := own(f.mom, f.momID); len(got) != 1 || got[0]["title"] != "Mom" || got[0]["canDelete"] != true {
			t.Fatalf("Mom's: %v", got)
		}
	}
	if got := own(f.dad, f.dadID); len(got) != 1 || got[0]["id"] != "ldad" {
		t.Fatalf("Dad's: %v", got)
	}
	if got := own(f.kid, f.kidID); len(got) != 1 {
		t.Fatalf("Kid's: %v", got)
	}
	// The kid's own list is theirs: not another grown-up's to see or change (Mom isn't an admin).
	if got := own(f.mom, f.kidID); len(got) != 0 {
		t.Fatalf("Mom sees Kid's: %v", got)
	}
	// Dad's, Mom's and Kid's: the teen hasn't opened To-Do yet.
	if entries, _ := os.ReadDir(dir); len(entries) != 3 {
		t.Fatalf("notes: %d", len(entries))
	}
}
