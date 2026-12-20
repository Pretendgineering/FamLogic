package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/store"
)

func TestPolicyAPI(t *testing.T) {
	dir := t.TempDir()
	db, _ := store.Open(filepath.Join(dir, "f.db"))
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
