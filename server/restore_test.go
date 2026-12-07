package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupAndRestore(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	if r, _ := e.do("POST", "/api/lists", "", map[string]any{"title": "Groceries"}); r.StatusCode >= 300 {
		t.Fatalf("list: %d", r.StatusCode)
	}
	if r, _ := e.do("POST", "/api/chat/conversations/family/messages", f.mom, map[string]any{"text": "hello from the backup"}); r.StatusCode >= 300 {
		t.Logf("chat message: %d (carrying on)", r.StatusCode)
	}

	// Download.
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/admin/backup", nil)
	req.AddCookie(f.owner)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	zb, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("backup type %q", resp.Header.Get("Content-Type"))
	}
	z, err := zip.NewReader(bytes.NewReader(zb), int64(len(zb)))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range z.File {
		names[f.Name] = true
	}
	for _, want := range []string{"backup.json", "famlogic.json", "chat.db", "vault/Lists/Groceries.md"} {
		if !names[want] {
			t.Errorf("backup has no %s (has %v)", want, names)
		}
	}

	// A zip that isn't a backup, or tries to escape, is refused.
	bad := func(files map[string]string) []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		for n, c := range files {
			fw, _ := w.Create(n)
			fw.Write([]byte(c))
		}
		w.Close()
		return b.Bytes()
	}
	upload := func(body []byte) int {
		req, _ := http.NewRequest("POST", e.srv.URL+"/api/admin/restore", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/zip")
		req.AddCookie(f.owner)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := upload([]byte("not a zip")); c != 400 {
		t.Fatalf("junk restore: %d", c)
	}
	if c := upload(bad(map[string]string{"notes.txt": "x"})); c != 400 {
		t.Fatalf("no famlogic.json: %d", c)
	}
	if c := upload(bad(map[string]string{"famlogic.json": "{}", "vault/../../etc/x": "x"})); c != 400 {
		t.Fatalf("escaping path: %d", c)
	}

	// A real one is accepted and waits for the restart.
	dataDir := filepath.Dir(e.path)
	if c := upload(zb); c != 200 {
		t.Fatalf("restore: %d", c)
	}
	if _, err := os.Stat(filepath.Join(dataDir, restoreName)); err != nil {
		t.Fatal("restore.zip not saved")
	}

	// Change things, then restore at "start": today's data moves aside and the backup comes back.
	vault := filepath.Join(dataDir, "vault")
	os.WriteFile(filepath.Join(vault, "Lists", "Groceries.md"), []byte("changed"), 0o600)
	os.WriteFile(filepath.Join(vault, "stray.md"), []byte("new since"), 0o600)
	if err := applyPendingRestore(dataDir, vault); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(vault, "Lists", "Groceries.md"))
	if strings.Contains(string(b), "changed") || len(b) == 0 {
		t.Fatalf("list not restored: %q", b)
	}
	if _, err := os.Stat(filepath.Join(vault, "stray.md")); err == nil {
		t.Fatal("a note made after the backup is still in the vault")
	}
	aside, _ := filepath.Glob(filepath.Join(dataDir, "backups", "before-restore-*", "vault", "stray.md"))
	if len(aside) != 1 {
		t.Fatal("the old vault wasn't kept aside")
	}
	if _, err := os.Stat(filepath.Join(dataDir, restoreName)); err == nil {
		t.Fatal("restore.zip still waiting")
	}
	if _, err := OpenStore(filepath.Join(dataDir, "famlogic.json")); err != nil {
		t.Fatalf("restored data file: %v", err)
	}
}

func TestAssistantRecipe(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		json.NewDecoder(r.Body).Decode(&req)
		msgs := req["messages"].([]any)
		if msgs[len(msgs)-1].(map[string]any)["role"] == "tool" {
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"Saved Banana bread: 3 ingredients, 2 steps."}}]}`)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":"1","type":"function","function":{"name":"add_recipe","arguments":"{\"title\":\"Banana bread\",\"ingredients\":[\"3 bananas\",\"2 cups flour\",\"1 egg\"],\"method\":\"1. Mash and mix.\\n2. Bake 50 min at 175C.\",\"serves\":\"1 loaf\"}"}}]}}]}`)
	}))
	defer llm.Close()
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chat": true, "meals": true, "agents": true, "api": true}, "setupDone": true})
	e.status("PUT", "/api/admin/steward", "", map[string]any{"enabled": true, "url": llm.URL, "model": "test", "key": "secret"})
	if st, res := e.status("POST", "/api/steward", f.mom, map[string]any{"text": "Save my banana bread: three bananas, two cups of flour, an egg..."}); st != 200 || !strings.Contains(res["reply"].(string), "Saved") {
		t.Fatalf("say: %d %v", st, res)
	}
	_, meals := e.status("GET", "/api/meals", f.mom, nil)
	rs := meals["recipes"].([]any)
	if len(rs) != 1 || rs[0].(map[string]any)["title"] != "Banana bread" || len(rs[0].(map[string]any)["ingredients"].([]any)) != 3 {
		t.Fatalf("recipes: %v", rs)
	}
}

func TestAssistantNoteTools(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	step := 0
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		json.NewDecoder(r.Body).Decode(&req)
		msgs := req["messages"].([]any)
		if sys := msgs[0].(map[string]any)["content"].(string); !strings.Contains(sys, "Meals") {
			t.Errorf("page context missing from: %.300s", sys)
		}
		step++
		switch step {
		case 1:
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":"1","type":"function","function":{"name":"write_note","arguments":"{\"path\":\"Pets/Biscuit.md\",\"text\":\"---\\ntype: pet\\nspecies: dog\\n---\\n# Biscuit\\n\"}"}},{"id":"2","type":"function","function":{"name":"write_note","arguments":"{\"path\":\"../escape.md\",\"text\":\"x\"}"}},{"id":"3","type":"function","function":{"name":"write_note","arguments":"{\"path\":\"_FamLogic/Home.md\",\"text\":\"x\"}"}}]}}]}`)
		default:
			last := msgs[len(msgs)-1].(map[string]any)["content"].(string)
			if !strings.Contains(last, "FamLogic keeps that file") {
				t.Errorf("wiki write not refused: %s", last)
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"Saved Biscuit."}}]}`)
		}
	}))
	defer llm.Close()
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "meals": true, "pets": true, "agents": true}, "setupDone": true})
	e.status("PUT", "/api/admin/steward", "", map[string]any{"enabled": true, "url": llm.URL, "model": "test", "key": "k"})
	if st, res := e.status("POST", "/api/steward", f.mom, map[string]any{"text": "Add our dog Biscuit", "page": "meals"}); st != 200 || res["reply"] != "Saved Biscuit." {
		t.Fatalf("say: %d %v", st, res)
	}
	vault := filepath.Join(filepath.Dir(e.path), "vault")
	if b, err := os.ReadFile(filepath.Join(vault, "Pets", "Biscuit.md")); err != nil || !strings.Contains(string(b), "type: pet") {
		t.Fatalf("pet note: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(vault), "escape.md")); err == nil {
		t.Fatal("wrote outside the vault")
	}
	// The console admin can talk to Assistant too.
	if st, _ := e.status("GET", "/api/steward", "", nil); st != 200 {
		t.Fatalf("admin steward: %d", st)
	}
}

func TestAssistantUndo(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	vault := filepath.Join(filepath.Dir(e.path), "vault")
	os.MkdirAll(filepath.Join(vault, "Pets"), 0o755)
	os.WriteFile(filepath.Join(vault, "Pets", "Rex.md"), []byte("---\ntype: pet\n---\n# Rex\n"), 0o644)
	rexVersion := noteVersion([]byte("---\ntype: pet\n---\n# Rex\n")) // as read_note gives it
	turn := 0
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		json.NewDecoder(r.Body).Decode(&req)
		msgs := req["messages"].([]any)
		if msgs[len(msgs)-1].(map[string]any)["role"] == "tool" {
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"Done."}}]}`)
			return
		}
		turn++
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[`+
			`{"id":"1","type":"function","function":{"name":"write_note","arguments":"{\"path\":\"Pets/Rex.md\",\"version\":\"`+rexVersion+`\",\"text\":\"---\\ntype: pet\\nshots: 2026-11-25\\n---\\n# Rex\\n\"}"}},`+
			`{"id":"2","type":"function","function":{"name":"write_note","arguments":"{\"path\":\"Pets/Biscuit.md\",\"text\":\"# Biscuit\\n\"}"}}]}}]}`)
	}))
	defer llm.Close()
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "pets": true, "agents": true}, "setupDone": true})
	e.status("PUT", "/api/admin/steward", "", map[string]any{"enabled": true, "url": llm.URL, "model": "test", "key": "k"})
	st, res := e.status("POST", "/api/steward", f.mom, map[string]any{"text": "Rex had his shots, and add Biscuit"})
	if st != 200 || res["canUndo"] != true || len(res["changed"].([]any)) != 2 {
		t.Fatalf("say: %d %v", st, res)
	}
	if st, _ := e.status("POST", "/api/steward/undo", f.dad, nil); st != 409 {
		t.Fatalf("someone else's undo: %d", st)
	}
	st, res = e.status("POST", "/api/steward/undo", f.mom, nil)
	if st != 200 || len(res["undone"].([]any)) != 2 {
		t.Fatalf("undo: %d %v", st, res)
	}
	if b, _ := os.ReadFile(filepath.Join(vault, "Pets", "Rex.md")); strings.Contains(string(b), "shots") {
		t.Fatalf("Rex not put back: %s", b)
	}
	if _, err := os.Stat(filepath.Join(vault, "Pets", "Biscuit.md")); err == nil {
		t.Fatal("Biscuit should be gone again")
	}
	if st, _ := e.status("POST", "/api/steward/undo", f.mom, nil); st != 409 {
		t.Fatalf("only once: %d", st)
	}
	// Changed again after the answer: left alone.
	e.status("POST", "/api/steward", f.mom, map[string]any{"text": "again"})
	os.WriteFile(filepath.Join(vault, "Pets", "Rex.md"), []byte("# Rex, edited in Obsidian\n"), 0o644)
	_, res = e.status("POST", "/api/steward/undo", f.mom, nil)
	if len(res["kept"].([]any)) != 1 {
		t.Fatalf("kept: %v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(vault, "Pets", "Rex.md")); !strings.Contains(string(b), "Obsidian") {
		t.Fatal("an edit made since was undone")
	}
}
