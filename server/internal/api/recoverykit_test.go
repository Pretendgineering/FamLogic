package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/recoverykit"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestRecoveryKitAPI(t *testing.T) {
	dir := t.TempDir()
	db, _ := testdb.Open(filepath.Join(dir, "f.db"))
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	master, _ := crypto.NewKey()
	backupKey, _ := crypto.NewKey()
	other, _ := crypto.NewKey()
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	h := Handler(Deps{Version: "v", Identity: svc, Groups: groups.NewService(db, nil), RecoveryKit: &recoverykit.Service{DB: db, Master: master, Backup: backupKey}})
	const pw = "a long made-up password"
	boot, err := svc.Bootstrap(context.Background(), identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	if err != nil {
		t.Fatal(err)
	}
	svc.CreateAccount(context.Background(), "Casey", pw)
	cs, _ := svc.Login(context.Background(), "Casey", pw, "Phone", "phone")
	tok, kid := boot.Session.Token, cs.Token
	const phrase = "a long kit passphrase"

	if rec := do(h, "GET", "/v1/recovery-kit", "", nil); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
	var st RecoveryKitStatus
	if rec := do(h, "GET", "/v1/recovery-kit", kid, nil); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &st) != nil || st.Saved {
		t.Fatalf("status: %d %s", rec.Code, rec.Body)
	}
	// Making the kit needs Server Admin Mode, for the admin too.
	if rec := do(h, "POST", "/v1/recovery-kit", tok, map[string]string{"passphrase": phrase}); rec.Code != 403 {
		t.Fatalf("not elevated: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/recovery-kit", kid, map[string]string{"passphrase": phrase}); rec.Code != 403 {
		t.Fatalf("member: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/session/elevate", tok, map[string]string{"password": pw, "groupId": boot.Group.ID}); rec.Code != 200 {
		t.Fatalf("elevate: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/recovery-kit", tok, map[string]string{"passphrase": "short"}); rec.Code != 400 {
		t.Fatalf("short passphrase: %d", rec.Code)
	}
	rec := do(h, "POST", "/v1/recovery-kit", tok, map[string]string{"passphrase": phrase})
	var kit RecoveryKitFile
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &kit) != nil || kit.File == "" {
		t.Fatalf("export: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), phrase) || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("the response leaks the passphrase or can be cached")
	}
	// Not saved until the person gives the file back and it checks out.
	if rec := do(h, "POST", "/v1/recovery-kit/confirm", tok, map[string]string{"file": kit.File, "passphrase": "the wrong passphrase"}); rec.Code != 400 {
		t.Fatalf("wrong passphrase: %d", rec.Code)
	}
	foreign, _ := crypto.ExportKit(other, backupKey, phrase, time.Now())
	if rec := do(h, "POST", "/v1/recovery-kit/confirm", tok, map[string]string{"file": string(foreign), "passphrase": phrase}); rec.Code != 400 {
		t.Fatalf("another server's kit: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/recovery-kit/confirm", tok, map[string]string{"file": "not a kit", "passphrase": phrase}); rec.Code != 400 {
		t.Fatalf("not a kit: %d", rec.Code)
	}
	do(h, "GET", "/v1/recovery-kit", tok, nil)
	if rec := do(h, "GET", "/v1/recovery-kit", tok, nil); json.Unmarshal(rec.Body.Bytes(), &st) != nil || st.Saved {
		t.Fatal("recorded as saved too early")
	}
	if rec := do(h, "POST", "/v1/recovery-kit/confirm", tok, map[string]string{"file": kit.File, "passphrase": phrase}); rec.Code != 200 {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/v1/recovery-kit", kid, nil); json.Unmarshal(rec.Body.Bytes(), &st) != nil || !st.Saved || st.SavedAt == nil {
		t.Fatalf("saved: %s", rec.Body)
	}
}
