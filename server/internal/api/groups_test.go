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
	"github.com/pretendgineering/famlogic/server/internal/store"
)

func groupsSetup(t *testing.T) (http.Handler, *groups.Service, map[string]string, map[string]string) {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	gs := groups.NewService(db, nil)
	ids, tokens := map[string]string{}, map[string]string{}
	for _, u := range []string{"Jules", "Robin"} {
		a, err := svc.CreateAccount(context.Background(), u, pw)
		if err != nil {
			t.Fatal(err)
		}
		s, err := svc.Login(context.Background(), u, pw, "phone", "phone")
		if err != nil {
			t.Fatal(err)
		}
		ids[u], tokens[u] = a.ID, s.Token
	}
	return Handler(Deps{Version: "v", Identity: svc, Groups: gs}), gs, ids, tokens
}

func TestGroupsCreateListSwitch(t *testing.T) {
	h, _, _, tok := groupsSetup(t)
	rec := do(h, "POST", "/v1/groups", tok["Jules"], map[string]string{"name": "Cedar", "displayName": "Jules"})
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var m GroupMembership
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	if !m.IsGroupAdmin || m.GroupName != "Cedar" {
		t.Fatalf("creator should be a Group Admin: %+v", m)
	}
	if rec := do(h, "GET", "/v1/groups", tok["Jules"], nil); rec.Code != 200 || !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("list: %d", rec.Code)
	}
	var l GroupList
	_ = json.Unmarshal(do(h, "GET", "/v1/groups", tok["Jules"], nil).Body.Bytes(), &l)
	if len(l.Groups) != 1 {
		t.Fatalf("Jules should see 1 group, got %d", len(l.Groups))
	}
	_ = json.Unmarshal(do(h, "GET", "/v1/groups", tok["Robin"], nil).Body.Bytes(), &l)
	if len(l.Groups) != 0 {
		t.Fatal("Robin must not see Cedar")
	}
	if rec := do(h, "GET", "/v1/groups/"+m.GroupId, tok["Jules"], nil); rec.Code != 200 {
		t.Fatalf("switch: %d", rec.Code)
	}
	// A non-member gets the same answer as a group that doesn't exist.
	if rec := do(h, "GET", "/v1/groups/"+m.GroupId, tok["Robin"], nil); rec.Code != 404 {
		t.Fatalf("non-member switch: %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/groups/grp_nope", tok["Robin"], nil); rec.Code != 404 {
		t.Fatalf("missing switch: %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/groups", "", nil); rec.Code != 401 {
		t.Fatalf("unauthenticated: %d", rec.Code)
	}
}

func TestCreateGroupsPermission(t *testing.T) {
	h, gs, ids, tok := groupsSetup(t)
	if err := gs.SetCanCreateGroups(context.Background(), ids["Robin"], false); err != nil {
		t.Fatal(err)
	}
	rec := do(h, "POST", "/v1/groups", tok["Robin"], map[string]string{"name": "Lake", "displayName": "Robin"})
	if rec.Code != 403 {
		t.Fatalf("Robin without permission: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/groups", tok["Jules"], map[string]string{"name": " ", "displayName": "Jules"}); rec.Code != 400 {
		t.Fatalf("blank name: %d", rec.Code)
	}
}
