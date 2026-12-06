package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Steward's note tools can't be used to get round a module's rules, and don't lose what's in a
// note: long notes come whole (in pages), a rewrite needs the version it was read at, a big
// note isn't cut down by mistake, and the fields FamLogic finds a note by stay put.
func TestStewardNotesSafety(t *testing.T) {
	f := newDeleteFamily(t) // Gran is an admin; Mom and Dad aren't
	e := f.e
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "calendar": true, "todos": true,
		"agents": true, "profiles": true, "ledger": true, "meals": true}, "setupDone": true})
	vault := filepath.Join(filepath.Dir(e.dataFile()), "vault")
	who := func(id string) *Member { m, _ := e.app.store.MemberByID(id); return m }
	mom, dad, kid, teen, gran := who(f.momID), who(f.dadID), who(f.kidID), who(f.teenID), who(f.granID)
	granOn := *gran
	granOn.adminMode = true
	read, write, edit := stewardTool("read_note"), stewardTool("write_note"), stewardTool("edit_note")
	errOf := func(v any) string { s, _ := v.(map[string]any)["error"].(string); return s }
	put := func(rel, text string) {
		p := filepath.Join(vault, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(vault, filepath.FromSlash(rel)))
		return string(b)
	}

	t.Run("a long note reads whole, in pages", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("---\ntype: pet\n---\n# Rex\n\n")
		for i := 0; b.Len() < 70_000; i++ {
			b.WriteString("- 2026-01-01: walked, ate, slept — ünïcödé line " + strings.Repeat("x", i%40) + "\n")
		}
		put("Pets/Rex.md", b.String())
		var all strings.Builder
		var version string
		from := 0.0
		for pages := 0; ; pages++ {
			if pages > 10 {
				t.Fatal("too many pages")
			}
			res := read(e.app, mom, map[string]any{"path": "Pets/Rex.md", "from": from}).(map[string]any)
			all.WriteString(res["text"].(string))
			version = res["version"].(string)
			if res["more"] != true {
				break
			}
			from = float64(res["next"].(int))
		}
		if all.String() != b.String() {
			t.Fatalf("pages don't add up to the note: %d vs %d bytes", all.Len(), b.Len())
		}
		// Rewriting it to a stub is refused; with all of it and the version, it saves.
		if why := errOf(write(e.app, mom, map[string]any{"path": "Pets/Rex.md", "text": "# Rex\n", "version": version})); !strings.Contains(why, "less than half") {
			t.Fatalf("stub rewrite: %q", why)
		}
		if why := errOf(write(e.app, mom, map[string]any{"path": "Pets/Rex.md", "text": all.String() + "- 2026-02-01: vet\n", "version": version})); why != "" {
			t.Fatal(why)
		}
		if !strings.HasPrefix(got("Pets/Rex.md"), b.String()) || !strings.HasSuffix(got("Pets/Rex.md"), "vet\n") {
			t.Fatal("rewrite lost text")
		}
		// Asked to cut it down, it does.
		res := read(e.app, mom, map[string]any{"path": "Pets/Rex.md"}).(map[string]any)
		if why := errOf(write(e.app, mom, map[string]any{"path": "Pets/Rex.md", "text": "# Rex\n", "version": res["version"], "shrink": true})); why != "" {
			t.Fatal(why)
		}
	})

	t.Run("a rewrite needs the version it read", func(t *testing.T) {
		put("Pets/Biscuit.md", "---\ntype: pet\n---\n# Biscuit\n")
		if why := errOf(write(e.app, mom, map[string]any{"path": "Pets/Biscuit.md", "text": "# Biscuit\nnew\n"})); !strings.Contains(why, "version") {
			t.Fatalf("no version: %q", why)
		}
		v := read(e.app, mom, map[string]any{"path": "Pets/Biscuit.md"}).(map[string]any)["version"]
		put("Pets/Biscuit.md", "---\ntype: pet\n---\n# Biscuit\nDad added this\n") // someone else, meanwhile
		if why := errOf(write(e.app, mom, map[string]any{"path": "Pets/Biscuit.md", "text": "---\ntype: pet\n---\n# Biscuit\nmine\n", "version": v})); !strings.Contains(why, "changed since") {
			t.Fatalf("stale version: %q", why)
		}
		if !strings.Contains(got("Pets/Biscuit.md"), "Dad added this") {
			t.Fatal("Dad's change was lost")
		}
	})

	t.Run("two at once: one wins, the other is told", func(t *testing.T) {
		put("Pets/Fern.md", "---\ntype: pet\n---\n# Fern\n")
		v := read(e.app, mom, map[string]any{"path": "Pets/Fern.md"}).(map[string]any)["version"]
		var wg sync.WaitGroup
		errs := make([]string, 8)
		for i := range errs {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				errs[i] = errOf(write(e.app, mom, map[string]any{"path": "Pets/Fern.md", "text": "---\ntype: pet\n---\n# Fern\nwriter " + string(rune('a'+i)) + "\n", "version": v}))
			}(i)
		}
		wg.Wait()
		ok := 0
		for _, why := range errs {
			if why == "" {
				ok++
			} else if !strings.Contains(why, "changed since") {
				t.Errorf("loser told: %q", why)
			}
		}
		if ok != 1 {
			t.Fatalf("%d writes won, want 1", ok)
		}
	})

	t.Run("edit_note changes one piece and keeps the rest", func(t *testing.T) {
		put("Home/Garage.md", "---\ntype: place\n---\n# Garage\n\nFilter: 16x25\nPaint: white\n")
		if why := errOf(edit(e.app, mom, map[string]any{"path": "Home/Garage.md", "find": "16x25", "replace": "20x25"})); why != "" {
			t.Fatal(why)
		}
		if why := errOf(edit(e.app, mom, map[string]any{"path": "Home/Garage.md", "find": "", "replace": "- 2026-12-01: swept\n"})); why != "" {
			t.Fatal(why)
		}
		if g := got("Home/Garage.md"); g != "---\ntype: place\n---\n# Garage\n\nFilter: 20x25\nPaint: white\n- 2026-12-01: swept\n" {
			t.Fatalf("garage: %q", g)
		}
		if why := errOf(edit(e.app, mom, map[string]any{"path": "Home/Garage.md", "find": "a", "replace": "b"})); !strings.Contains(why, "more than once") {
			t.Fatalf("ambiguous: %q", why)
		}
		if why := errOf(edit(e.app, kid, map[string]any{"path": "Home/Garage.md", "find": "white", "replace": "red"})); !strings.Contains(why, "grown-ups") {
			t.Fatalf("a child edited: %q", why)
		}
	})

	t.Run("profiles go by who may change whose", func(t *testing.T) {
		e.status("GET", "/api/profiles", f.mom, nil) // People notes are made
		dadNote, _ := e.app.personNote(dad.ID)
		rel := "People/" + filepath.Base(dadNote)
		before := got(rel)
		res := read(e.app, mom, map[string]any{"path": rel}).(map[string]any) // profiles are for everyone to read
		if errOf(res) != "" {
			t.Fatal(errOf(res))
		}
		if why := errOf(write(e.app, mom, map[string]any{"path": rel, "text": before + "\n## Notes\nhates mornings\n", "version": res["version"]})); !strings.Contains(why, "can't change") {
			t.Fatalf("Mom rewrote Dad's profile: %q", why)
		}
		if got(rel) != before {
			t.Fatal("Dad's note changed")
		}
		// Dad can, but not by changing which person the note is.
		swapped := strings.Replace(before, "famlogic_id: "+dad.ID, "famlogic_id: "+mom.ID, 1)
		if why := errOf(write(e.app, dad, map[string]any{"path": rel, "text": swapped, "version": res["version"]})); !strings.Contains(why, "famlogic_id") {
			t.Fatalf("id swap: %q", why)
		}
		if why := errOf(write(e.app, dad, map[string]any{"path": rel, "text": before + "\n## Notes\nhates mornings\n", "version": res["version"]})); why != "" {
			t.Fatal(why)
		}
		// A parent changes a child's.
		kidNote, _ := e.app.personNote(kid.ID)
		krel := "People/" + filepath.Base(kidNote)
		kv := read(e.app, mom, map[string]any{"path": krel}).(map[string]any)["version"]
		if why := errOf(write(e.app, mom, map[string]any{"path": krel, "text": got(krel) + "\n## Allergies\npeanuts\n", "version": kv})); why != "" {
			t.Fatal(why)
		}
	})

	t.Run("someone's own bills are theirs", func(t *testing.T) {
		put("Budget/People/Dad.md", "---\ntype: bills\nwho_id: "+dad.ID+"\n---\n# Dad's bills\n- Gym: $40.00, day 3, monthly\n")
		put("Budget/People/Teen.md", "---\ntype: bills\nwho_id: "+teen.ID+"\n---\n# Teen's bills\n- Phone: $15.00, day 9, monthly\n")
		canRead := func(m *Member, rel string) bool { return errOf(read(e.app, m, map[string]any{"path": rel})) == "" }
		for _, c := range []struct {
			name string
			me   *Member
			rel  string
			want bool
		}{
			{"Dad, his own", dad, "Budget/People/Dad.md", true},
			{"Mom, Dad's", mom, "Budget/People/Dad.md", false},
			{"Gran in Admin Mode, Dad's", &granOn, "Budget/People/Dad.md", false},
			{"Gran, the teen's, mode off", gran, "Budget/People/Teen.md", false},
			{"Gran in Admin Mode, the teen's", &granOn, "Budget/People/Teen.md", true},
			{"the teen, their own", teen, "Budget/People/Teen.md", true},
			{"the teen, Dad's", teen, "Budget/People/Dad.md", false},
		} {
			if g := canRead(c.me, c.rel); g != c.want {
				t.Errorf("%s: read = %v, want %v", c.name, g, c.want)
			}
		}
		listing := asJSON(stewardTool("list_notes")(e.app, mom, map[string]any{"folder": "Budget/People"}))
		if strings.Contains(listing, "Dad.md") || strings.Contains(listing, "Teen.md") {
			t.Fatalf("Mom's listing: %s", listing)
		}
		if why := errOf(write(e.app, mom, map[string]any{"path": "Budget/People/Dad.md", "text": "# x\n", "version": "x"})); !strings.Contains(why, "someone else's") {
			t.Fatalf("Mom wrote Dad's bills: %q", why)
		}
	})

	t.Run("a module switched off for a child is off here too", func(t *testing.T) {
		put("Meals/Week.md", "---\ntype: meals\n---\n# Week\n")
		if errOf(read(e.app, kid, map[string]any{"path": "Meals/Week.md"})) != "" {
			t.Fatal("the kid should read meals while they're on for them")
		}
		if _, err := e.app.store.SetKidSettings(kid.ID, "", map[string]string{"meals": LevelOff}, nil, nil); err != nil {
			t.Fatal(err)
		}
		kid = who(f.kidID)
		if why := errOf(read(e.app, kid, map[string]any{"path": "Meals/Week.md"})); !strings.Contains(why, "isn't switched on") {
			t.Fatalf("meals off: %q", why)
		}
		if why := errOf(stewardTool("list_notes")(e.app, kid, map[string]any{"folder": "Meals"})); !strings.Contains(why, "isn't switched on") {
			t.Fatalf("meals listing: %q", why)
		}
	})

	t.Run("her own list rewrites, with its version", func(t *testing.T) {
		for _, tok := range []string{f.mom, f.dad} {
			e.status("GET", "/api/lists", tok, nil)
		}
		res := read(e.app, mom, map[string]any{"path": "To-dos/Mom.md"}).(map[string]any)
		if errOf(res) != "" {
			t.Fatal(errOf(res))
		}
		text := res["text"].(string)
		if why := errOf(write(e.app, mom, map[string]any{"path": "To-dos/Mom.md", "text": text + "- [ ] call the plumber\n", "version": res["version"]})); why != "" {
			t.Fatal(why)
		}
		if !strings.Contains(got("To-dos/Mom.md"), "call the plumber") {
			t.Fatal("not saved")
		}
		// Dad's own is out of reach for her, read or write.
		if why := errOf(write(e.app, mom, map[string]any{"path": "To-dos/Dad.md", "text": "# Dad\n", "version": "x"})); !strings.Contains(why, "someone else's") {
			t.Fatalf("Mom wrote Dad's own: %q", why)
		}
	})
}
