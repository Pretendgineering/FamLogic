package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/backup"
	"github.com/pretendgineering/famlogic/server/internal/backupdest"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestBackupDestinationsAPI(t *testing.T) {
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
	bd := &backupdest.Service{DB: db, Layout: l, KeyDir: filepath.Join(dir, "keys"), Key: key}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: groups.NewService(db, nil), BackupDestinations: bd})
	const pw = "a long made-up password"
	boot, _ := svc.Bootstrap(context.Background(), identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	svc.CreateAccount(context.Background(), "Casey", pw)
	cs, _ := svc.Login(context.Background(), "Casey", pw, "Phone", "phone")
	admin, member := boot.Session.Token, cs.Token
	target := t.TempDir()
	body := map[string]any{"name": "USB disk", "path": target, "enabled": true}
	for _, route := range [][3]string{{"GET", "/v1/server/backup-destinations", ""}, {"POST", "/v1/server/backup-destinations", "b"}, {"PATCH", "/v1/server/backup-destinations/x", "b"}, {"DELETE", "/v1/server/backup-destinations/x", ""}, {"POST", "/v1/server/backup-destinations/x/run", ""}} {
		var b any
		if route[2] != "" {
			b = body
		}
		for tok, want := range map[string]int{"": 401, member: 403, admin: 403} {
			if rec := do(h, route[0], route[1], tok, b); rec.Code != want {
				t.Fatalf("%v with %q: %d want %d", route, tok, rec.Code, want)
			}
		}
	}
	do(h, "POST", "/v1/session/elevate", admin, map[string]string{"password": pw, "groupId": boot.Group.ID})
	if rec := do(h, "POST", "/v1/server/backup-destinations", admin, map[string]any{"name": "x", "path": l.Backups}); rec.Code != 400 {
		t.Fatalf("a folder inside the data: %d", rec.Code)
	}
	rec := do(h, "POST", "/v1/server/backup-destinations", admin, body)
	var d BackupDestination
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &d) != nil || d.Id == "" || d.Keep != 14 || d.EveryHours != 24 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if _, err := backup.CreateInDir(context.Background(), db, key, l.Backups, time.Now(), backup.Sources{}); err != nil {
		t.Fatal(err)
	}
	rec = do(h, "POST", "/v1/server/backup-destinations/"+d.Id+"/run", admin, nil)
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &d) != nil || d.LastState != BackupStateOk || d.LastGoodAt == nil {
		t.Fatalf("run: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PATCH", "/v1/server/backup-destinations/"+d.Id, admin, map[string]any{"name": "USB disk", "path": target, "keep": 3, "enabled": false}); rec.Code != 200 {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "DELETE", "/v1/server/backup-destinations/"+d.Id, admin, nil); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := do(h, "DELETE", "/v1/server/backup-destinations/"+d.Id, admin, nil); rec.Code != 404 {
		t.Fatalf("delete again: %d", rec.Code)
	}
}
