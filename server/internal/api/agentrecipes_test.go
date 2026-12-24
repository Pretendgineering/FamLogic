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
	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/pantry"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// A key given Recipes or Pantry Read sees what its maker sees there, over HTTP and over MCP, and can do nothing else:
// not another person's private recipe, not a write.
func TestAgentKeysOnRecipesAndThePantry(t *testing.T) {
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
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	ps := policy.NewService(db, cat, time.Now)
	inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
	m, err := gs.Accept(ctx, robin.ID, inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, "adult"); err != nil {
		t.Fatal(err)
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	clock := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }
	rc := &recipes.Service{DB: db, Allow: allow, Clock: now}
	ml := &meals.Service{DB: db, Allow: allow, Clock: now, Recipes: rc}
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	pn := &pantry.Service{DB: db, Allow: allow, Clock: now}
	as := &agents.Service{DB: db, Allow: agents.Allow(allow)}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Recipes: rc, Meals: ml, Pantry: pn, Tasks: &tasks.Service{DB: db, Records: rs, Allow: allow}, Agents: as, AgentAuth: as, MCP: as})
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	recipe := func(tok, title string, shared bool) {
		body := map[string]any{"title": title, "servings": 2, "shared": shared, "steps": []string{"Mix."}, "ingredients": []map[string]any{{"name": "Flour", "quantity": 200, "unit": "g"}}}
		if rec := do(h, "POST", g+"/recipes", tok, body); rec.Code != 201 {
			t.Fatalf("recipe %s: %d %s", title, rec.Code, rec.Body.String())
		}
	}
	recipe(rt.Token, "Bread", true)
	recipe(jt.Token, "Secret stew", false)
	if rec := do(h, "POST", g+"/pantry", rt.Token, map[string]any{"name": "Rice", "unit": "g"}); rec.Code != 201 {
		t.Fatalf("pantry item: %d %s", rec.Code, rec.Body.String())
	}
	expires := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)
	mk := func(area string) string {
		rec := do(h, "POST", g+"/agent-credentials", rt.Token, map[string]any{"name": "Helper", "grants": []map[string]string{{"area": area, "action": "view"}}, "expiresAt": expires})
		var made AgentCredentialCreated
		_ = json.Unmarshal(rec.Body.Bytes(), &made)
		if rec.Code != 201 {
			t.Fatalf("make a %s key: %d %s", area, rec.Code, rec.Body.String())
		}
		return made.Secret
	}
	recKey, panKey, taskKey := mk("recipes"), mk("pantry"), mk("tasks")

	if rec := do(h, "GET", g+"/recipes", recKey, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Bread") || strings.Contains(rec.Body.String(), "Secret stew") {
		t.Fatalf("a key on recipes: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/pantry", panKey, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Rice") {
		t.Fatalf("a key on the pantry: %d %s", rec.Code, rec.Body.String())
	}
	for _, c := range []struct{ path, key string }{{"/recipes", taskKey}, {"/pantry", taskKey}, {"/recipes", panKey}, {"/pantry", recKey}} {
		if rec := do(h, "GET", g+c.path, c.key, nil); rec.Code != 403 {
			t.Fatalf("%s with the wrong grant: %d", c.path, rec.Code)
		}
	}
	if rec := do(h, "POST", g+"/pantry", panKey, map[string]any{"name": "x", "unit": "g"}); rec.Code != 401 {
		t.Fatalf("a key adding to the pantry: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/recipes", recKey, map[string]any{"title": "x", "servings": 1}); rec.Code != 401 {
		t.Fatalf("a key saving a recipe: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/pantry/lots", panKey, nil); rec.Code != 401 {
		t.Fatalf("a key on a route that did not opt in: %d", rec.Code)
	}

	rpc := func(token, method string, params any) map[string]any {
		rec := do(h, "POST", "/v1/mcp", token, map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	names := func(token string) string {
		var ns []string
		if res, _ := rpc(token, "tools/list", nil)["result"].(map[string]any); res != nil {
			for _, x := range res["tools"].([]any) {
				ns = append(ns, x.(map[string]any)["name"].(string))
			}
		}
		return strings.Join(ns, ",")
	}
	if got := names(recKey); got != "list_recipes" {
		t.Fatalf("tools for a recipes key: %q", got)
	}
	if got := names(panKey); got != "list_pantry" {
		t.Fatalf("tools for a pantry key: %q", got)
	}
	call := func(token, tool string) (string, bool) {
		res, _ := rpc(token, "tools/call", map[string]any{"name": tool, "arguments": map[string]any{}})["result"].(map[string]any)
		if res == nil {
			return "", true
		}
		return res["content"].([]any)[0].(map[string]any)["text"].(string), res["isError"] == true
	}
	if body, bad := call(recKey, "list_recipes"); bad || !strings.Contains(body, "Bread") || strings.Contains(body, "Secret stew") {
		t.Fatalf("list_recipes: %v %s", bad, body)
	}
	if body, bad := call(panKey, "list_pantry"); bad || !strings.Contains(body, "Rice") {
		t.Fatalf("list_pantry: %v %s", bad, body)
	}
	if _, bad := call(taskKey, "list_pantry"); !bad {
		t.Fatal("a task key reached a pantry tool")
	}
	if _, bad := call(panKey, "list_recipes"); !bad {
		t.Fatal("a pantry key reached a recipes tool")
	}
}
