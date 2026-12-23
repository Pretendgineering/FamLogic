package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/agents"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestAgentKeysOnTasks(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	jules, _ := svc.CreateAccount(ctx, "Jules", pw)
	robin, _ := svc.CreateAccount(ctx, "Robin", pw)
	casey, _ := svc.CreateAccount(ctx, "Casey", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	ps := policy.NewService(db, cat, time.Now)
	mem := map[string]string{}
	for _, who := range []struct{ id, name, preset string }{{robin.ID, "Robin", "adult"}, {casey.ID, "Casey", "younger_child"}} {
		inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
		m, err := gs.Accept(ctx, who.id, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		mem[who.name] = m.MembershipID
		if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	as := &agents.Service{DB: db, Allow: agents.Allow(allow)}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Tasks: &tasks.Service{DB: db, Records: rs, Allow: allow}, Agents: as, AgentAuth: as, MCP: as})
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	base := "/v1/groups/" + cedar.GroupID + "/tasks"
	keys := "/v1/groups/" + cedar.GroupID + "/agent-credentials"
	expires := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	var tk Task
	if rec := do(h, "POST", base, rt.Token, map[string]any{"kind": "task", "title": "Water the ferns", "changeId": "t1"}); rec.Code != 201 {
		t.Fatalf("task: %d %s", rec.Code, rec.Body.String())
	}
	_ = tk
	mk := func(grants ...map[string]string) string {
		rec := do(h, "POST", keys, rt.Token, map[string]any{"name": "Helper", "grants": grants, "expiresAt": expires})
		var made AgentCredentialCreated
		_ = json.Unmarshal(rec.Body.Bytes(), &made)
		if rec.Code != 201 {
			t.Fatalf("make: %d %s", rec.Code, rec.Body.String())
		}
		return made.Secret
	}
	readKey := mk(map[string]string{"area": "tasks", "action": "view"})
	otherKey := mk(map[string]string{"area": "shopping", "action": "view"})

	// A key with the grant reads tasks, and the call shows as its last use.
	rec := do(h, "GET", base+"?tab=tasks", readKey, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Water the ferns") {
		t.Fatalf("a key reading: %d %s", rec.Code, rec.Body.String())
	}
	var list TaskList
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Tasks) != 1 {
		t.Fatalf("tasks: %+v", list)
	}
	if rec := do(h, "GET", base+"/"+list.Tasks[0].Id, readKey, nil); rec.Code != 200 {
		t.Fatalf("a key opening one: %d", rec.Code)
	}
	// A key without the grant, and a key anywhere else, gets nothing; so does a random secret.
	if rec := do(h, "GET", base+"?tab=tasks", otherKey, nil); rec.Code != 403 {
		t.Fatalf("a key without the grant: %d", rec.Code)
	}
	if rec := do(h, "GET", base+"?tab=tasks", agents.SecretPrefix+"nothing", nil); rec.Code != 401 {
		t.Fatalf("an unknown key: %d", rec.Code)
	}
	for _, p := range []string{keys, base + "/" + list.Tasks[0].Id + "/versions", "/v1/groups"} {
		if rec := do(h, "GET", p, readKey, nil); rec.Code != 401 {
			t.Fatalf("a key on a route that never opted in (%s): %d", p, rec.Code)
		}
	}
	// A key never writes: creating needs a person's own sign-in.
	if rec := do(h, "POST", base, readKey, map[string]any{"kind": "task", "title": "x", "changeId": "t2"}); rec.Code != 401 {
		t.Fatalf("a key creating: %d", rec.Code)
	}
	// Taking the key's maker out of the right closes it at once; revoking closes it for good.
	var cl AgentCredentialList
	_ = json.Unmarshal(do(h, "GET", keys, rt.Token, nil).Body.Bytes(), &cl)
	id := ""
	for _, c := range cl.Credentials {
		if len(c.Grants) == 1 && c.Grants[0].Area == "tasks" {
			id = c.Id
		}
	}
	if rec := do(h, "POST", keys+"/"+id+"/suspend", rt.Token, nil); rec.Code != 204 {
		t.Fatalf("suspend: %d", rec.Code)
	}
	if rec := do(h, "GET", base+"?tab=tasks", readKey, nil); rec.Code != 401 {
		t.Fatalf("a paused key: %d", rec.Code)
	}
	do(h, "POST", keys+"/"+id+"/resume", rt.Token, nil)
	if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, mem["Robin"], "friend"); err != nil {
		t.Fatal(err)
	}
	if rec := do(h, "GET", base+"?tab=tasks", readKey, nil); rec.Code != 403 {
		t.Fatalf("a key whose maker lost the right: %d", rec.Code)
	}
	if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, mem["Robin"], "adult"); err != nil {
		t.Fatal(err)
	}
	if rec := do(h, "GET", base+"?tab=tasks", readKey, nil); rec.Code != 200 {
		t.Fatalf("the right came back: %d", rec.Code)
	}
	do(h, "POST", keys+"/"+id+"/revoke", rt.Token, nil)
	if rec := do(h, "GET", base+"?tab=tasks", readKey, nil); rec.Code != 401 {
		t.Fatalf("a revoked key: %d", rec.Code)
	}

	// Ticking off: a key with the Tick off grant ticks an item and completes a task; the record says so.
	tickKey := mk(map[string]string{"area": "tasks", "action": "complete"})
	var gl Task
	rec = do(h, "POST", base, rt.Token, map[string]any{"title": "Groceries", "items": []string{"Milk", "Eggs"}, "audience": map[string]any{"kind": "everyone"}, "changeId": "g1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &gl)
	if rec.Code != 201 || len(gl.Items) != 2 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	item := base + "/" + gl.Id + "/items/" + gl.Items[0].Id
	if rec := do(h, "PUT", item, readKey, map[string]any{"baseRevision": gl.Revision, "done": true, "changeId": "i0"}); rec.Code != 401 && rec.Code != 403 {
		t.Fatalf("a Read key ticking: %d", rec.Code)
	}
	rec = do(h, "PUT", item, tickKey, map[string]any{"baseRevision": gl.Revision, "done": true, "changeId": "i1"})
	var ticked Task
	_ = json.Unmarshal(rec.Body.Bytes(), &ticked)
	if rec.Code != 200 || !ticked.Items[0].Done || ticked.Items[0].Via == nil || *ticked.Items[0].Via != "AI and API access: Helper" {
		t.Fatalf("a key ticking: %d %s", rec.Code, rec.Body.String())
	}
	// A person ticking leaves no label.
	rec = do(h, "PUT", base+"/"+gl.Id+"/items/"+gl.Items[1].Id, rt.Token, map[string]any{"baseRevision": ticked.Revision, "done": true, "changeId": "i2"})
	var both Task
	_ = json.Unmarshal(rec.Body.Bytes(), &both)
	if rec.Code != 200 || both.Items[1].Via != nil {
		t.Fatalf("a person ticking: %d %s", rec.Code, rec.Body.String())
	}
	// Finishing over a task's prerequisites is never an agent's call; plain completion is fine and shows.
	if rec := do(h, "POST", base+"/"+gl.Id+"/complete", tickKey, map[string]any{"baseRevision": both.Revision, "changeId": "c0", "overrideReason": "I say so"}); rec.Code != 403 {
		t.Fatalf("a key overriding: %d", rec.Code)
	}
	rec = do(h, "POST", base+"/"+gl.Id+"/complete", tickKey, map[string]any{"baseRevision": both.Revision, "changeId": "c1"})
	var done Task
	_ = json.Unmarshal(rec.Body.Bytes(), &done)
	last := done.History[len(done.History)-1]
	if rec.Code != 200 || last.Via == nil || *last.Via != "AI and API access: Helper" {
		t.Fatalf("a key completing: %d %s", rec.Code, rec.Body.String())
	}
	// Changing a task is still a person's: no other write accepts a key.
	if rec := do(h, "PATCH", base+"/"+gl.Id, tickKey, map[string]any{"baseRevision": done.Revision, "changeId": "e1", "title": "x"}); rec.Code != 401 {
		t.Fatalf("a key editing: %d", rec.Code)
	}
	if rec := do(h, "DELETE", base+"/"+gl.Id, tickKey, nil); rec.Code != 401 {
		t.Fatalf("a key deleting: %d", rec.Code)
	}

	// The same operations over MCP, never wider: a tool shows only for a grant the key holds, every call
	// runs the same checks, and what it writes carries the same label.
	mcpKey := mk(map[string]string{"area": "tasks", "action": "view"}, map[string]string{"area": "tasks", "action": "complete"})
	rpc := func(token string, id int, method string, params any) (int, map[string]any) {
		body := map[string]any{"jsonrpc": "2.0", "method": method}
		if id > 0 {
			body["id"] = id
		}
		if params != nil {
			body["params"] = params
		}
		rec := do(h, "POST", "/v1/mcp", token, body)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	if code, _ := rpc("", 1, "initialize", nil); code != 401 {
		t.Fatalf("MCP without a key: %d", code)
	}
	if code, _ := rpc(rt.Token, 1, "initialize", nil); code != 401 {
		t.Fatalf("MCP with a person's sign-in: %d", code)
	}
	if code, out := rpc(mcpKey, 1, "initialize", nil); code != 200 || out["result"] == nil {
		t.Fatalf("initialize: %d %v", code, out)
	}
	if code, _ := rpc(mcpKey, 0, "notifications/initialized", nil); code != 202 {
		t.Fatalf("a notification: %d", code)
	}
	names := func(token string) string {
		_, out := rpc(token, 2, "tools/list", nil)
		var ns []string
		if res, ok := out["result"].(map[string]any); ok {
			for _, t := range res["tools"].([]any) {
				ns = append(ns, t.(map[string]any)["name"].(string))
			}
		}
		return strings.Join(ns, ",")
	}
	if got := names(mcpKey); got != "list_tasks,get_task,tick_item,complete_task" {
		t.Fatalf("tools for a view and tick key: %s", got)
	}
	viewOnly := mk(map[string]string{"area": "tasks", "action": "view"})
	if got := names(viewOnly); got != "list_tasks,get_task" {
		t.Fatalf("tools for a read key: %s", got)
	}
	if got := names(otherKey); got != "" {
		t.Fatalf("tools for a key with no task grant: %q", got)
	}
	call := func(token, name string, args map[string]any) map[string]any {
		_, out := rpc(token, 3, "tools/call", map[string]any{"name": name, "arguments": args})
		res, _ := out["result"].(map[string]any)
		return res
	}
	var g2 Task
	rec = do(h, "POST", base, rt.Token, map[string]any{"title": "Pack", "items": []string{"Socks"}, "audience": map[string]any{"kind": "everyone"}, "changeId": "m1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &g2)
	res := call(mcpKey, "list_tasks", map[string]any{"tab": "checklists"})
	if res == nil || res["isError"] == true || !strings.Contains(res["content"].([]any)[0].(map[string]any)["text"].(string), "Pack") {
		t.Fatalf("list_tasks: %v", res)
	}
	if res := call(viewOnly, "tick_item", map[string]any{"id": g2.Id, "itemId": g2.Items[0].Id, "done": true, "baseRevision": g2.Revision, "changeId": "m2"}); res == nil || res["isError"] != true {
		t.Fatalf("a read key ticking over MCP: %v", res)
	}
	res = call(mcpKey, "tick_item", map[string]any{"id": g2.Id, "itemId": g2.Items[0].Id, "done": true, "baseRevision": g2.Revision, "changeId": "m3"})
	if res == nil || res["isError"] == true || !strings.Contains(res["content"].([]any)[0].(map[string]any)["text"].(string), "AI and API access: Helper") {
		t.Fatalf("tick_item over MCP: %v", res)
	}
	if res := call(mcpKey, "tick_item", map[string]any{"id": g2.Id, "itemId": g2.Items[0].Id, "done": false, "baseRevision": g2.Revision, "changeId": "m4"}); res["isError"] != true {
		t.Fatalf("a stale revision was accepted: %v", res)
	}
	if _, out := rpc(mcpKey, 4, "tools/call", map[string]any{"name": "delete_task", "arguments": map[string]any{}}); out["error"] == nil {
		t.Fatalf("an unknown tool was accepted: %v", out)
	}
	// A maker who loses the right loses the tool at once.
	if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, mem["Robin"], "friend"); err != nil {
		t.Fatal(err)
	}
	if got := names(mcpKey); got != "" {
		t.Fatalf("tools after the maker lost the right: %q", got)
	}
	if res := call(mcpKey, "list_tasks", nil); res == nil || res["isError"] != true {
		t.Fatalf("a call after the maker lost the right: %v", res)
	}
}
