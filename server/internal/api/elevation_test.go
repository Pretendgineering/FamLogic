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
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestElevationAPI(t *testing.T) {
	dir := t.TempDir()
	db, _ := testdb.Open(filepath.Join(dir, "f.db"))
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	h := Handler(Deps{Version: "v", Identity: svc, Groups: groups.NewService(db, nil)})
	ctx := context.Background()
	boot, err := svc.Bootstrap(ctx, identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	if err != nil {
		t.Fatal(err)
	}
	svc.CreateAccount(ctx, "Casey", pw)
	cs, _ := svc.Login(ctx, "Casey", pw, "Phone", "phone")
	adminTok, kidTok := boot.Session.Token, cs.Token
	body := map[string]string{"password": pw, "groupId": boot.Group.ID}

	if rec := do(h, "POST", "/v1/session/elevate", "", body); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/session/elevate", kidTok, body); rec.Code != 403 {
		t.Fatalf("non-admin: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/session/elevate", adminTok, map[string]string{"password": "nope nope nope", "groupId": boot.Group.ID}); rec.Code != 401 {
		t.Fatalf("wrong password: %d", rec.Code)
	}
	disp, _ := svc.StartSession(ctx, boot.Account.ID, "Hall display", "display")
	if rec := do(h, "POST", "/v1/session/elevate", disp.Token, body); rec.Code != 403 {
		t.Fatalf("display: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/session/elevate", adminTok, body); rec.Code != 200 {
		t.Fatalf("elevate: %d %s", rec.Code, rec.Body)
	}
	var st ElevationStatus
	_ = json.Unmarshal(do(h, "GET", "/v1/session/elevation", adminTok, nil).Body.Bytes(), &st)
	if !st.Elevated {
		t.Fatal("should be elevated")
	}
	// Switching to a group the admin is a member of but did not elevate for ends it.
	var lake GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/groups", adminTok, map[string]string{"name": "Lake", "displayName": "Jules"}).Body.Bytes(), &lake)
	if rec := do(h, "GET", "/v1/groups/"+lake.GroupId, adminTok, nil); rec.Code != 200 {
		t.Fatalf("switch: %d", rec.Code)
	}
	_ = json.Unmarshal(do(h, "GET", "/v1/session/elevation", adminTok, nil).Body.Bytes(), &st)
	if st.Elevated {
		t.Fatal("switching groups ends elevation")
	}
	do(h, "POST", "/v1/session/elevate", adminTok, body)
	if rec := do(h, "DELETE", "/v1/session/elevate", adminTok, nil); rec.Code != 204 {
		t.Fatalf("end: %d", rec.Code)
	}
	var log PrivateAccessList
	if rec := do(h, "GET", "/v1/me/private-access", kidTok, nil); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &log) != nil || len(log.Accesses) != 0 {
		t.Fatalf("log: %d %s", rec.Code, rec.Body)
	}
	var _ http.Handler = h
}

type apiSealer struct{}

func (apiSealer) Seal(_ context.Context, _, _ string, p, aad []byte) ([]byte, error) {
	return append(append([]byte{}, aad...), p...), nil
}
func (apiSealer) Open(_ context.Context, _, _ string, sealed, aad []byte) ([]byte, error) {
	return sealed[len(aad):], nil
}

func TestTotpAPIIsOptional(t *testing.T) {
	dir := t.TempDir()
	db, _ := testdb.Open(filepath.Join(dir, "f.db"))
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	svc.Sealer = apiSealer{}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: groups.NewService(db, nil)})
	boot, err := svc.Bootstrap(context.Background(), identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	if err != nil {
		t.Fatal(err)
	}
	tok := boot.Session.Token
	var st TotpStatus
	_ = json.Unmarshal(do(h, "GET", "/v1/me/totp", tok, nil).Body.Bytes(), &st)
	if st.Enabled || !st.Available {
		t.Fatalf("starts off and available: %+v", st)
	}
	if rec := do(h, "POST", "/v1/me/totp/begin", tok, map[string]string{"password": "nope nope nope"}); rec.Code != 401 {
		t.Fatalf("begin needs the password: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/me/totp/begin", tok, map[string]string{"password": pw}); rec.Code != 200 {
		t.Fatalf("begin: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/v1/me/totp/confirm", tok, map[string]string{"code": "000000"}); rec.Code != 400 {
		t.Fatalf("wrong code: %d", rec.Code)
	}
	// Elevation still works without a code while it is not confirmed.
	if rec := do(h, "POST", "/v1/session/elevate", tok, map[string]string{"password": pw, "groupId": boot.Group.ID}); rec.Code != 200 {
		t.Fatalf("elevate with an unconfirmed setup: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/me/totp/disable", tok, map[string]string{"password": pw}); rec.Code != 204 {
		t.Fatalf("disable: %d", rec.Code)
	}
}
