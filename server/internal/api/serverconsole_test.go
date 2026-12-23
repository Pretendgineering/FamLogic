package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/serverstatus"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestServerConsoleNeedsServerAdminMode(t *testing.T) {
	dir := t.TempDir()
	l, _ := datadir.Prepare(filepath.Join(dir, "data"))
	db, _ := testdb.Open(filepath.Join(l.DB, "f.db"))
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	key, _ := crypto.NewKey()
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	h := Handler(Deps{Version: "v", Identity: svc, Groups: groups.NewService(db, nil), Console: &serverstatus.Service{DB: db, Layout: l, Backup: key, Keep: 14, Version: "v", Started: time.Now()}})
	const pw = "a long made-up password"
	boot, _ := svc.Bootstrap(context.Background(), identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	svc.CreateAccount(context.Background(), "Casey", pw)
	cs, _ := svc.Login(context.Background(), "Casey", pw, "Phone", "phone")
	admin, member := boot.Session.Token, cs.Token
	for _, route := range [][2]string{{"GET", "/v1/server/status"}, {"POST", "/v1/server/backups/check"}, {"POST", "/v1/server/outbound/release"}} {
		if rec := do(h, route[0], route[1], "", nil); rec.Code != 401 {
			t.Fatalf("%v signed out: %d", route, rec.Code)
		}
		if rec := do(h, route[0], route[1], member, nil); rec.Code != 403 {
			t.Fatalf("%v member: %d", route, rec.Code)
		}
		if rec := do(h, route[0], route[1], admin, nil); rec.Code != 403 {
			t.Fatalf("%v admin without Server Admin Mode: %d", route, rec.Code)
		}
	}
	do(h, "POST", "/v1/session/elevate", admin, map[string]string{"password": pw, "groupId": boot.Group.ID})
	var st ServerStatus
	if rec := do(h, "GET", "/v1/server/status", admin, nil); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &st) != nil || st.SchemaVersion == 0 || len(st.Problems) == 0 {
		t.Fatalf("status: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/v1/server/backups/check", admin, nil); rec.Code != 200 {
		t.Fatalf("check with no backup is still an answer: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/server/outbound/release", admin, nil); rec.Code != 200 {
		t.Fatalf("release: %d", rec.Code)
	}
}

func TestServerHealthIsForServerAdminsOnly(t *testing.T) {
	dir := t.TempDir()
	l, _ := datadir.Prepare(filepath.Join(dir, "data"))
	db, _ := testdb.Open(filepath.Join(l.DB, "f.db"))
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	key, _ := crypto.NewKey()
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	h := Handler(Deps{Version: "v", Identity: svc, Groups: groups.NewService(db, nil), Console: &serverstatus.Service{DB: db, Layout: l, Backup: key, Keep: 14, Version: "v", Started: time.Now()}})
	const pw = "a long made-up password"
	boot, _ := svc.Bootstrap(context.Background(), identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	svc.CreateAccount(context.Background(), "Casey", pw)
	cs, _ := svc.Login(context.Background(), "Casey", pw, "Phone", "phone")
	if rec := do(h, "GET", "/v1/server/health", "", nil); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/server/health", cs.Token, nil); rec.Code != 403 {
		t.Fatalf("member: %d", rec.Code)
	}
	// A Server Admin gets the one line without turning Server Admin Mode on, and no sentences.
	var hl ServerHealth
	rec := do(h, "GET", "/v1/server/health", boot.Session.Token, nil)
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &hl) != nil || hl.State != "attention" || hl.ProblemCount == 0 {
		t.Fatalf("admin: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "backup yet") {
		t.Fatalf("the sentences leaked: %s", rec.Body)
	}
}
