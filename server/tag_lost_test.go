package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A tag that no longer matches anyone (someone left, or a name changed by hand in the notes)
// must never turn an event or list for some people into one everyone sees. Made-up family only.
func TestLostTagsStayNarrow(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"calendar": true, "todos": true}, "setupDone": true})
	e.cookie = nil
	vault := e.app.vault.dir

	// retag rewrites the who line of the note with this file name to a name nobody has.
	retag := func(file, who string) {
		t.Helper()
		found := false
		filepath.Walk(vault, func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || filepath.Base(p) != file {
				return nil
			}
			b, _ := os.ReadFile(p)
			var out []string
			for _, l := range strings.Split(string(b), "\n") {
				if strings.HasPrefix(l, "who:") {
					l = "who: " + who
				}
				out = append(out, l)
			}
			os.WriteFile(p, []byte(strings.Join(out, "\n")), 0o644)
			found = true
			return nil
		})
		if !found {
			t.Fatalf("no note %s", file)
		}
	}
	from, to := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local).UnixMilli(), time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local).UnixMilli()
	events := func(tok string) string {
		_, b := e.status("GET", fmt.Sprintf("/api/events?from=%d&to=%d", from, to), tok, nil)
		var out []string
		for _, x := range b["events"].([]any) {
			out = append(out, x.(map[string]any)["title"].(string))
		}
		return strings.Join(out, ",")
	}

	// An event Mom made for Dad; then Dad's tag stops matching anyone.
	st, ev := e.status("POST", "/api/events", f.mom, map[string]any{"title": "Dad errand", "start": "2026-12-10T10:00", "who": []string{f.dadID}})
	if st != 200 {
		t.Fatalf("add: %d %v", st, ev)
	}
	id := ev["id"].(string)
	retag(ev["file"].(string), `["[[Someone Who Left]]"]`)
	if got := events(f.teen); strings.Contains(got, "Dad errand") {
		t.Fatalf("teen sees an event whose only tag no longer matches anyone: %s", got)
	}
	if got := events(f.mom); !strings.Contains(got, "Dad errand") {
		t.Fatalf("its maker lost it: %s", got)
	}
	if st, _ := e.status("GET", "/api/events/"+id, f.teen, nil); st != 404 {
		t.Fatalf("teen fetched it by id: %d", st)
	}
	// Clearing the people keeps it narrow; naming everyone makes it the family's.
	if st, b := e.status("PATCH", "/api/events/"+id, f.mom, map[string]any{"who": []string{}}); st != 200 {
		t.Fatalf("clear: %d %v", st, b)
	}
	if got := events(f.teen); strings.Contains(got, "Dad errand") {
		t.Fatalf("clearing the tags showed it to everyone: %s", got)
	}
	all := []string{f.momID, f.dadID, f.kidID, f.teenID}
	if st, b := e.status("PATCH", "/api/events/"+id, f.mom, map[string]any{"who": all}); st != 200 {
		t.Fatalf("everyone: %d %v", st, b)
	}
	if got := events(f.teen); !strings.Contains(got, "Dad errand") {
		t.Fatalf("Everyone didn't make it the family's: %s", got)
	}
	// Someone tagged who isn't in the family is refused, not dropped.
	if st, _ := e.status("POST", "/api/events", f.mom, map[string]any{"title": "Ghost", "start": "2026-12-11T10:00", "who": []string{"m-nobody"}}); st != 400 {
		t.Fatalf("unknown person tagged: %d, want 400", st)
	}
	// A family event (nobody tagged) is still everyone's.
	e.status("POST", "/api/events", f.mom, map[string]any{"title": "Picnic", "start": "2026-12-12T12:00"})
	if got := events(f.kid); !strings.Contains(got, "Picnic") {
		t.Fatalf("family event hidden: %s", got)
	}

	// A list Mom made for Dad, then Dad's tag stops matching anyone.
	st, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Dad hardware", "kind": "list", "who": []string{f.dadID}})
	if st != 200 {
		t.Fatalf("list: %d %v", st, l)
	}
	retag("Dad hardware.md", `["[[Someone Who Left]]"]`)
	lists := func(tok string) string {
		_, b := e.status("GET", "/api/lists", tok, nil)
		var out []string
		for _, x := range b["lists"].([]any) {
			out = append(out, x.(map[string]any)["title"].(string))
		}
		return strings.Join(out, ",")
	}
	if got := lists(f.teen); strings.Contains(got, "Dad hardware") {
		t.Fatalf("teen sees a list whose only tag no longer matches anyone: %s", got)
	}
	if got := lists(f.kid); strings.Contains(got, "Dad hardware") {
		t.Fatalf("kid sees it: %s", got)
	}
}

// Renaming someone keeps the events and lists tagged with their old name theirs (and narrow).
func TestRenameKeepsTags(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"calendar": true}, "setupDone": true})
	e.cookie = nil
	st, ev := e.status("POST", "/api/events", f.mom, map[string]any{"title": "Dad haircut", "start": "2026-12-10T10:00", "who": []string{f.dadID}})
	if st != 200 {
		t.Fatalf("add: %d %v", st, ev)
	}
	if _, err := e.app.store.UpdateMember(f.dadID, MemberPatch{Name: ptr("Papa")}); err != nil {
		t.Fatal(err)
	}
	if st, b := e.status("GET", "/api/events/"+ev["id"].(string), f.dad, nil); st != 200 || len(b["who"].([]any)) != 1 {
		t.Fatalf("renamed Dad lost his event: %d %v", st, b)
	}
	if st, _ := e.status("GET", "/api/events/"+ev["id"].(string), f.teen, nil); st != 404 {
		t.Fatalf("teen sees Dad's event after the rename: %d", st)
	}
	_, ms := e.status("GET", "/api/members", f.teen, nil)
	if strings.Contains(fmt.Sprint(ms), "formerNames") {
		t.Fatal("former names reach the apps")
	}
}
