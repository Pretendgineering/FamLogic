package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/audit"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/serverstatus"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestElevatedUseIsRecordedAndFailsWhenItCannotBe(t *testing.T) {
	dir := t.TempDir()
	l, _ := datadir.Prepare(filepath.Join(dir, "data"))
	db, _ := testdb.Open(filepath.Join(l.DB, "f.db"))
	t.Cleanup(func() { db.Close() })
	key, _ := crypto.NewKey()
	au := &audit.Service{DB: db}
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	svc.Audit = au
	h := Handler(Deps{Version: "v", Identity: svc, Groups: groups.NewService(db, nil), Audit: au,
		Console: &serverstatus.Service{DB: db, Layout: l, Backup: key, Keep: 14, Version: "v", Started: time.Now()}})
	const pw = "a long made-up password"
	boot, _ := svc.Bootstrap(context.Background(), identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	svc.CreateAccount(context.Background(), "Casey", pw)
	cs, _ := svc.Login(context.Background(), "Casey", pw, "Phone", "phone")
	admin, member := boot.Session.Token, cs.Token
	if rec := do(h, "GET", "/v1/server/audit", member, nil); rec.Code != 403 {
		t.Fatalf("a member cannot read the log: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/session/elevate", admin, map[string]string{"password": pw, "groupId": boot.Group.ID}); rec.Code != 200 {
		t.Fatalf("elevate: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/v1/server/status", admin, nil); rec.Code != 200 {
		t.Fatalf("status: %d", rec.Code)
	}
	var log AuditLog
	if rec := do(h, "GET", "/v1/server/audit", admin, nil); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &log) != nil {
		t.Fatalf("log: %d %s", rec.Code, rec.Body)
	}
	if !log.Chain.Intact || len(log.Entries) != 3 {
		t.Fatalf("started, the status read and the log read are all there: %+v", log)
	}
	if log.Entries[0].Action != "server.read" || log.Entries[2].Action != "elevation.started" || *log.Entries[2].Actor != "Jules" {
		t.Fatalf("%+v", log.Entries)
	}
	// If the log cannot take the entry, the elevated action does not happen.
	db.Exec(`CREATE TRIGGER audit_closed BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT, 'closed'); END`)
	if rec := do(h, "GET", "/v1/server/status", admin, nil); rec.Code != 500 {
		t.Fatalf("an unrecorded elevated read is refused: %d", rec.Code)
	}
	// And Server Admin Mode does not start if its start cannot be recorded.
	do(h, "DELETE", "/v1/session/elevate", admin, nil)
	if rec := do(h, "POST", "/v1/session/elevate", admin, map[string]string{"password": pw, "groupId": boot.Group.ID}); rec.Code == 200 {
		t.Fatalf("elevation starts only on the record: %d", rec.Code)
	}
	if _, ok, _ := svc.Elevated(context.Background(), mustPrincipal(t, svc, admin)); ok {
		t.Fatal("no elevation was left behind")
	}
}

func mustPrincipal(t *testing.T, svc *identity.Service, token string) identity.Principal {
	t.Helper()
	p, err := svc.Authenticate(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestChangesAreRecordedOnlyWhenTheySucceedAndNeverWithTheirContents(t *testing.T) {
	dir := t.TempDir()
	l, _ := datadir.Prepare(filepath.Join(dir, "data"))
	db, _ := testdb.Open(filepath.Join(l.DB, "f.db"))
	t.Cleanup(func() { db.Close() })
	key, _ := crypto.NewKey()
	au := &audit.Service{DB: db}
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	svc.Audit = au
	h := Handler(Deps{Version: "v", Identity: svc, Groups: groups.NewService(db, nil), Audit: au,
		Console: &serverstatus.Service{DB: db, Layout: l, Backup: key, Keep: 14, Version: "v", Started: time.Now()}})
	const pw = "a long made-up password"
	boot, _ := svc.Bootstrap(context.Background(), identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	admin := boot.Session.Token
	if rec := do(h, "POST", "/v1/app-passwords", admin, map[string]string{"name": ""}); rec.Code == 201 {
		t.Fatalf("an empty name is refused: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/app-passwords", admin, map[string]string{"name": "Kitchen tablet secret name"}); rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	do(h, "POST", "/v1/session/elevate", admin, map[string]string{"password": pw, "groupId": boot.Group.ID})
	var log AuditLog
	if rec := do(h, "GET", "/v1/server/audit?action=key.app-password.created", admin, nil); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &log) != nil {
		t.Fatalf("log: %d %s", rec.Code, rec.Body)
	}
	if len(log.Entries) != 1 || *log.Entries[0].Actor != "Jules" || log.Entries[0].Late {
		t.Fatalf("one entry for the one that worked: %+v", log.Entries)
	}
	raw := do(h, "GET", "/v1/server/audit", admin, nil).Body.String()
	if strings.Contains(raw, "Kitchen tablet") {
		t.Fatalf("the contents never reach the log: %s", raw)
	}
}

type authOnly struct{ Identity }

func (authOnly) Authenticate(context.Context, string) (identity.Principal, error) {
	return identity.Principal{AccountID: "acc_jules", DeviceID: "dev_1"}, nil
}

type sink struct{ got []audit.Entry }

func (s *sink) RecordLater(_ context.Context, e audit.Entry) { s.got = append(s.got, e) }

func TestARouteCanNameTheExactActionAndOnlyASuccessIsRecorded(t *testing.T) {
	mux := http.NewServeMux()
	fail := false
	mux.HandleFunc("PUT /v1/groups/{groupId}/chat/supervision/{membershipId}", func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		setAuditAction(w, "chat.supervision.on")
		w.WriteHeader(http.StatusOK)
	})
	s := &sink{}
	h := auditing(mux, authOnly{}, s)
	call := func() {
		req := httptest.NewRequest("PUT", "/v1/groups/grp_1/chat/supervision/mem_robin", nil)
		req.Header.Set("Authorization", "Bearer x")
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
	call()
	fail = true
	call()
	if len(s.got) != 1 || s.got[0].Action != "chat.supervision.on" || s.got[0].Group != "grp_1" || s.got[0].Target != "mem_robin" || s.got[0].Actor != "acc_jules" {
		t.Fatalf("only the one that worked, with its exact action: %+v", s.got)
	}
}

// Every audited route must be a real route in the contract, so a mistyped pattern cannot quietly record nothing.
func TestAuditedRoutesAreRealRoutes(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	spec := string(raw)
	for pattern := range auditedRoutes {
		method, path, _ := strings.Cut(pattern, " ")
		i := strings.Index(spec, "\n  "+path+":\n")
		if i < 0 {
			t.Errorf("%s: path is not in the contract", pattern)
			continue
		}
		rest := spec[i+1:]
		if j := strings.Index(rest[1:], "\n  /"); j >= 0 {
			rest = rest[:j+1]
		}
		if !strings.Contains(rest, "\n    "+strings.ToLower(method)+":\n") {
			t.Errorf("%s: method is not in the contract", pattern)
		}
	}
}
