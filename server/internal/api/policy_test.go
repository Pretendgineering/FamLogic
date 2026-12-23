package api

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func policyFixture(t *testing.T) (http.Handler, map[string]string, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	db, _ := testdb.Open(filepath.Join(dir, "f.db"))
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	cat, err := policy.Load()
	if err != nil {
		t.Fatal(err)
	}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: groups.NewService(db, nil), Policy: policy.NewService(db, cat, nil)})
	tok := map[string]string{}
	for _, u := range []string{"Jules", "Robin"} {
		if _, err := svc.CreateAccount(context.Background(), u, pw); err != nil {
			t.Fatal(err)
		}
		s, _ := svc.Login(context.Background(), u, pw, "phone", "phone")
		tok[u] = s.Token
	}
	var m GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/groups", tok["Jules"], map[string]string{"name": "Cedar", "displayName": "Jules"}).Body.Bytes(), &m)
	var inv Invitation
	_ = json.Unmarshal(do(h, "POST", "/v1/groups/"+m.GroupId+"/invitations", tok["Jules"], nil).Body.Bytes(), &inv)
	var rm GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/invitations/accept", tok["Robin"], map[string]string{"token": inv.Token, "displayName": "Robin"}).Body.Bytes(), &rm)
	return h, tok, m.GroupId, rm.MembershipId, m.MembershipId
}

func TestPolicyAPI(t *testing.T) {
	h, tok, gid, rid, jid := policyFixture(t)
	m := GroupMembership{GroupId: gid, MembershipId: jid}
	rm := GroupMembership{MembershipId: rid}
	base := "/v1/groups/" + m.GroupId + "/members/" + rm.MembershipId

	if rec := do(h, "GET", "/v1/policy/catalog", "", nil); rec.Code != 401 {
		t.Fatalf("catalog signed out: %d", rec.Code)
	}
	var c PolicyCatalog
	if rec := do(h, "GET", "/v1/policy/catalog", tok["Robin"], nil); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &c) != nil || len(c.Presets) != 6 {
		t.Fatalf("catalog: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PUT", base+"/preset", tok["Robin"], map[string]string{"preset": "adult"}); rec.Code != 403 {
		t.Fatalf("member choosing own preset: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/preset", tok["Jules"], map[string]string{"preset": "wizard"}); rec.Code != 400 {
		t.Fatalf("unknown preset: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/preset", tok["Jules"], map[string]string{"preset": "younger_child"}); rec.Code != 204 {
		t.Fatalf("set preset: %d", rec.Code)
	}
	ov := map[string]string{"area": "board", "action": "create_shared", "state": "allow"}
	if rec := do(h, "PUT", base+"/overrides", tok["Jules"], ov); rec.Code != 204 {
		t.Fatalf("override: %d %s", rec.Code, rec.Body)
	}
	var ep EffectivePermissions
	rec := do(h, "GET", base+"/permissions", tok["Robin"], nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &ep)
	ok := false
	for _, e := range ep.Entries {
		if e.Area == "board" && e.Action == "create_shared" && e.Allowed && e.Source == SourceOverride {
			ok = true
		}
		if e.Area == "board" && e.Action == "edit_shared" && e.Allowed {
			t.Fatal("override widened too much")
		}
	}
	if rec.Code != 200 || !ok {
		t.Fatalf("preview: %d %+v", rec.Code, ep)
	}
	if rec := do(h, "GET", "/v1/groups/"+m.GroupId+"/members/"+m.MembershipId+"/permissions", tok["Robin"], nil); rec.Code != 404 {
		t.Fatalf("member previewing an admin: %d", rec.Code)
	}
}

func TestPresetRevisionAPI(t *testing.T) {
	h, tok, gid, rid, _ := policyFixture(t)
	base := "/v1/groups/" + gid
	do(h, "PUT", base+"/members/"+rid+"/preset", tok["Jules"], map[string]string{"preset": "older_child"})
	ch := map[string]any{"changes": []map[string]any{{"area": "chores", "action": "assign", "allowed": true}}}
	if rec := do(h, "POST", base+"/presets/older_child/preview", tok["Robin"], ch); rec.Code != 403 {
		t.Fatalf("member previewing: %d", rec.Code)
	}
	var imp PresetImpactList
	rec := do(h, "POST", base+"/presets/older_child/preview", tok["Jules"], ch)
	_ = json.Unmarshal(rec.Body.Bytes(), &imp)
	if rec.Code != 200 || len(imp.Impacts) != 1 || imp.Impacts[0].Effect != ImpactGains {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PUT", base+"/presets/older_child", tok["Jules"], ch); rec.Code != 204 {
		t.Fatalf("apply: %d", rec.Code)
	}
	var cp CreatedPreset
	rec = do(h, "POST", base+"/presets", tok["Jules"], map[string]any{"label": "Helper", "copyFrom": "younger_child"})
	_ = json.Unmarshal(rec.Body.Bytes(), &cp)
	if rec.Code != 201 || cp.Id == "" {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", base+"/presets", tok["Jules"], map[string]any{"label": "helper", "copyFrom": "younger_child"}); rec.Code != 409 {
		t.Fatalf("duplicate: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/members/"+rid+"/overrides/reset", tok["Jules"], map[string]any{"grants": []any{}}); rec.Code != 204 {
		t.Fatalf("reset: %d", rec.Code)
	}
	var ep EffectivePermissions
	_ = json.Unmarshal(do(h, "GET", base+"/members/"+rid+"/permissions", tok["Robin"], nil).Body.Bytes(), &ep)
	if len(ep.Summary) == 0 {
		t.Fatal("the preview should come with plain sentences")
	}
}
