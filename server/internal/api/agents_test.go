package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/agents"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// An adult makes a read-only credential and sees it; a child cannot; nothing sensitive or
// destructive can be given; the secret shows once; only the owner can stop it.
func TestAgentCredentialsAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "g.db"))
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
	pol := policy.NewService(db, cat, time.Now)
	for _, w := range []struct{ id, name, preset string }{{robin.ID, "Robin", "adult"}, {casey.ID, "Casey", "younger_child"}} {
		inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
		m, err := gs.Accept(ctx, w.id, inv.Token, w.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := pol.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, w.preset); err != nil {
			t.Fatal(err)
		}
	}
	as := &agents.Service{DB: db, Allow: func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := pol.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Agents: as})
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	base := "/v1/groups/" + cedar.GroupID + "/agent-credentials"
	expires := time.Now().Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339)

	if rec := do(h, "GET", base, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "GET", base, ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child reading: %d", rec.Code)
	}
	body := func(name string, grants ...map[string]string) map[string]any {
		return map[string]any{"name": name, "grants": grants, "expiresAt": expires}
	}
	if rec := do(h, "POST", base, ct.Token, body("Mine", map[string]string{"area": "tasks", "action": "view"})); rec.Code != 403 {
		t.Fatalf("a child making one: %d", rec.Code)
	}
	for _, g := range []map[string]string{{"area": "budget", "action": "view"}, {"area": "tasks", "action": "delete_shared"}, {"area": "profiles", "action": "view"}} {
		if rec := do(h, "POST", base, rt.Token, body("Bad", g)); rec.Code != 400 {
			t.Fatalf("%v: %d %s", g, rec.Code, rec.Body.String())
		}
	}
	rec := do(h, "POST", base, rt.Token, body("Shopping helper", map[string]string{"area": "shopping", "action": "view"}))
	var made AgentCredentialCreated
	_ = json.Unmarshal(rec.Body.Bytes(), &made)
	if rec.Code != 201 || !strings.HasPrefix(made.Secret, agents.SecretPrefix) || made.Credential.Status != "active" || len(made.Credential.Grants) != 1 || made.Credential.Grants[0].Label != "Shopping lists: Read" {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("the secret response could be cached")
	}
	rec = do(h, "GET", base, rt.Token, nil)
	var list AgentCredentialList
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Credentials) != 1 || len(list.Scopes) == 0 || strings.Contains(rec.Body.String(), made.Secret) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	for _, sc := range list.Scopes {
		if sc.Area == "budget" || sc.Area == "health" {
			t.Fatalf("offered %s", sc.Area)
		}
	}

	// Another adult sees none of it and cannot stop it.
	if rec := do(h, "GET", base, jt.Token, nil); !strings.Contains(rec.Body.String(), `"credentials":[]`) {
		t.Fatalf("another person's list: %s", rec.Body.String())
	}
	id := made.Credential.Id
	if rec := do(h, "POST", base+"/"+id+"/revoke", jt.Token, nil); rec.Code != 404 {
		t.Fatalf("another person revoking: %d", rec.Code)
	}
	rec = do(h, "POST", base+"/"+id+"/rotate", rt.Token, nil)
	var sec AgentSecret
	_ = json.Unmarshal(rec.Body.Bytes(), &sec)
	if rec.Code != 200 || sec.Secret == "" || sec.Secret == made.Secret {
		t.Fatalf("rotate: %d", rec.Code)
	}
	for _, a := range []string{"suspend", "resume", "revoke"} {
		if rec := do(h, "POST", base+"/"+id+"/"+a, rt.Token, nil); rec.Code != 204 {
			t.Fatalf("%s: %d", a, rec.Code)
		}
	}
	if rec := do(h, "POST", base+"/"+id+"/resume", rt.Token, nil); rec.Code != 409 {
		t.Fatalf("resuming a revoked one: %d", rec.Code)
	}
}
