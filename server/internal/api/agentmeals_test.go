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
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// A key given meal plan Read sees the meal plan its maker sees, over HTTP and over MCP, and can do nothing else.
func TestAgentKeysOnTheMealPlan(t *testing.T) {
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
	as := &agents.Service{DB: db, Allow: agents.Allow(allow)}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Recipes: rc, Meals: ml, Tasks: &tasks.Service{DB: db, Records: rs, Allow: allow}, Agents: as, AgentAuth: as, MCP: as})
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID
	if rec := do(h, "POST", g+"/meals", rt.Token, map[string]any{"day": "2026-12-22", "slot": "Dinner", "title": "Soup", "servings": 2}); rec.Code != 201 {
		t.Fatalf("plan a meal: %d %s", rec.Code, rec.Body.String())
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
	mealKey, taskKey := mk("meals"), mk("tasks")

	if rec := do(h, "GET", g+"/meals?from=2026-12-21&days=7", mealKey, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Soup") {
		t.Fatalf("a key on the week: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/meals", taskKey, nil); rec.Code != 403 {
		t.Fatalf("a key without the meals grant: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/meals", mealKey, map[string]any{"day": "2026-12-23", "slot": "Dinner", "title": "x", "servings": 1}); rec.Code != 401 {
		t.Fatalf("a key planning a meal: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/meals/slots", mealKey, nil); rec.Code != 401 {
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
	if got := names(mealKey); got != "list_meals" {
		t.Fatalf("tools for a meals key: %q", got)
	}
	if got := names(taskKey); strings.Contains(got, "list_meals") {
		t.Fatalf("a task key was offered a meals tool: %q", got)
	}
	call := func(token string, args map[string]any) (string, bool) {
		res, _ := rpc(token, "tools/call", map[string]any{"name": "list_meals", "arguments": args})["result"].(map[string]any)
		if res == nil {
			return "", true
		}
		return res["content"].([]any)[0].(map[string]any)["text"].(string), res["isError"] == true
	}
	if body, bad := call(mealKey, map[string]any{"from": "2026-12-21", "days": 7}); bad || !strings.Contains(body, "Soup") {
		t.Fatalf("list_meals: %v %s", bad, body)
	}
	if _, bad := call(mealKey, map[string]any{"from": "tomorrow"}); !bad {
		t.Fatal("a bad day was accepted")
	}
	if _, bad := call(mealKey, map[string]any{"days": 400}); !bad {
		t.Fatal("a window of a year was accepted")
	}
	if _, bad := call(taskKey, map[string]any{}); !bad {
		t.Fatal("a task key reached a meals tool")
	}
}
