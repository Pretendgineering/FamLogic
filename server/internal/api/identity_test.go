package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

const pw = "correct horse battery"

func setup(t *testing.T) (http.Handler, *identity.Service) {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	svc, err := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"Jules", "Robin"} {
		if _, err := svc.CreateAccount(context.Background(), u, pw); err != nil {
			t.Fatal(err)
		}
	}
	return Handler(Deps{Version: "v", Identity: svc}), svc
}

func do(h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	var r *http.Request
	if body != nil {
		b, _ := json.Marshal(body)
		r = httptest.NewRequest(method, path, bytes.NewReader(b))
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func login(t *testing.T, h http.Handler, user string) LoginResponse {
	t.Helper()
	rec := do(h, "POST", "/v1/session", "", map[string]string{"username": user, "password": pw, "deviceName": "Test device", "deviceKind": "tablet"})
	var out LoginResponse
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Token == "" {
		t.Fatalf("login %s: %d %s", user, rec.Code, rec.Body)
	}
	return out
}

func TestLoginMeLogout(t *testing.T) {
	h, _ := setup(t)
	s := login(t, h, "Jules")
	rec := do(h, "GET", "/v1/me", s.Token, nil)
	var me Me
	json.Unmarshal(rec.Body.Bytes(), &me)
	if rec.Code != 200 || me.Username != "Jules" || me.AccountId != s.AccountId {
		t.Fatalf("me: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "DELETE", "/v1/session", s.Token, nil); rec.Code != 204 {
		t.Fatalf("logout: %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/me", s.Token, nil); rec.Code != 401 {
		t.Fatalf("a signed-out token still works: %d", rec.Code)
	}
}

func TestProtectedRoutesNeedAValidToken(t *testing.T) {
	h, _ := setup(t)
	for _, tc := range []struct{ method, path string }{{"GET", "/v1/me"}, {"DELETE", "/v1/session"}, {"DELETE", "/v1/session/others"}} {
		for _, tok := range []string{"", "fls_nonsense", "garbage"} {
			if rec := do(h, tc.method, tc.path, tok, nil); rec.Code != 401 {
				t.Errorf("%s %s token %q: %d", tc.method, tc.path, tok, rec.Code)
			}
		}
	}
}

func TestBadLoginsLookTheSame(t *testing.T) {
	h, _ := setup(t)
	a := do(h, "POST", "/v1/session", "", map[string]string{"username": "Jules", "password": "wrong wrong wrong"})
	b := do(h, "POST", "/v1/session", "", map[string]string{"username": "Nobody", "password": pw})
	if a.Code != 401 || b.Code != 401 || a.Body.String() != b.Body.String() {
		t.Fatalf("different answers: %d %s / %d %s", a.Code, a.Body, b.Code, b.Body)
	}
	if rec := do(h, "POST", "/v1/session", "", map[string]string{"username": "Jules"}); rec.Code != 400 {
		t.Fatalf("missing password: %d", rec.Code)
	}
	r := httptest.NewRequest("POST", "/v1/session", strings.NewReader("not json"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != 400 {
		t.Fatalf("bad json: %d", rec.Code)
	}
}

func TestSigningOutOthersOnlyTouchesThisAccount(t *testing.T) {
	h, _ := setup(t)
	old := login(t, h, "Jules")
	here := login(t, h, "Jules")
	robin := login(t, h, "Robin")
	rec := do(h, "DELETE", "/v1/session/others", here.Token, nil)
	var out LogoutOthersResponse
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 200 || out.Revoked != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if do(h, "GET", "/v1/me", old.Token, nil).Code != 401 {
		t.Fatal("the old device still works")
	}
	for name, tok := range map[string]string{"this device": here.Token, "Robin": robin.Token} {
		if do(h, "GET", "/v1/me", tok, nil).Code != 200 {
			t.Fatalf("%s was signed out", name)
		}
	}
}

func TestSetupOverHTTP(t *testing.T) {
	dir := t.TempDir()
	db, _ := testdb.Open(filepath.Join(dir, "f.db"))
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	migrate.Up(db, ms, dir, time.Now)
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	const setupPW = "cedar-lake-setup-2026"
	h := Handler(Deps{Identity: svc, SetupPassword: setupPW})

	var st SetupStatus
	json.Unmarshal(do(h, "GET", "/v1/setup", "", nil).Body.Bytes(), &st)
	if !st.NeedsSetup || !st.SetupEnabled {
		t.Fatal("a new server with a setup password should need setup and allow it")
	}
	if rec := do(h, "POST", "/v1/setup", "", map[string]string{"username": "Jules", "password": "short", "groupName": "Cedar", "setupPassword": setupPW}); rec.Code != 400 {
		t.Fatalf("weak password: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/v1/setup", "", map[string]string{"username": "Jules", "password": pw, "setupPassword": setupPW}); rec.Code != 400 {
		t.Fatalf("no group name: %d", rec.Code)
	}
	rec := do(h, "POST", "/v1/setup", "", map[string]string{"username": "Jules", "password": pw, "groupName": "Cedar", "setupPassword": setupPW})
	var out SetupResponse
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Token == "" || out.GroupId == "" || out.MembershipId == "" {
		t.Fatalf("setup: %d %s", rec.Code, rec.Body)
	}
	if do(h, "GET", "/v1/me", out.Token, nil).Code != 200 {
		t.Fatal("the setup session does not work")
	}
	if rec := do(h, "POST", "/v1/setup", "", map[string]string{"username": "Robin", "password": pw, "groupName": "Lake", "setupPassword": setupPW}); rec.Code != 409 {
		t.Fatalf("second setup: %d", rec.Code)
	}
	json.Unmarshal(do(h, "GET", "/v1/setup", "", nil).Body.Bytes(), &st)
	if st.NeedsSetup {
		t.Fatal("setup should be closed")
	}
}

func TestPairingOverHTTP(t *testing.T) {
	h, _ := setup(t)
	s := login(t, h, "Jules")
	rec := do(h, "POST", "/v1/pairing-codes", s.Token, nil)
	var pc PairingCode
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &pc) != nil || pc.Code == "" {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	if do(h, "POST", "/v1/pairing-codes", "", nil).Code != 401 {
		t.Fatal("creating a code needs sign-in")
	}
	if rec := do(h, "POST", "/v1/pairing-codes", s.Token, map[string]string{"accountId": "acc_someone_else"}); rec.Code != 403 {
		t.Fatalf("pairing for someone else: %d", rec.Code)
	}
	rec = do(h, "POST", "/v1/pairing", "", map[string]string{"code": pc.Code, "deviceName": "New phone", "deviceKind": "phone"})
	var out LoginResponse
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.AccountId != s.AccountId {
		t.Fatalf("redeem: %d %s", rec.Code, rec.Body)
	}
	if do(h, "GET", "/v1/me", out.Token, nil).Code != 200 {
		t.Fatal("the paired device is not signed in")
	}
	if do(h, "POST", "/v1/pairing", "", map[string]string{"code": pc.Code}).Code != 401 {
		t.Fatal("a used code worked again")
	}
	if do(h, "POST", "/v1/pairing", "", map[string]string{}).Code != 400 {
		t.Fatal("a missing code should be a bad request")
	}
	if rec := do(h, "DELETE", "/v1/pairing-codes/pair_nope", s.Token, nil); rec.Code != 404 {
		t.Fatalf("revoking an unknown code: %d", rec.Code)
	}
}

func TestWrongCodesGetThrottledOverHTTP(t *testing.T) {
	h, _ := setup(t)
	codes := map[int]int{}
	for i := 0; i < 12; i++ {
		codes[do(h, "POST", "/v1/pairing", "", map[string]string{"code": "00000000"}).Code]++
	}
	if codes[401] != 10 || codes[429] != 2 {
		t.Fatalf("responses %v", codes)
	}
}

func TestSetupNeedsTheSetupPassword(t *testing.T) {
	dir := t.TempDir()
	db, _ := testdb.Open(filepath.Join(dir, "f.db"))
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	migrate.Up(db, ms, dir, time.Now)
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	const setupPW = "cedar-lake-setup-2026"
	body := func(sp string) map[string]string {
		return map[string]string{"username": "Jules", "password": pw, "groupName": "Cedar", "setupPassword": sp}
	}

	// No password configured: setup is off, and the status says so.
	off := Handler(Deps{Identity: svc})
	var st SetupStatus
	json.Unmarshal(do(off, "GET", "/v1/setup", "", nil).Body.Bytes(), &st)
	if st.SetupEnabled {
		t.Fatal("setup reported enabled without a password")
	}
	for _, sp := range []string{"", setupPW} {
		if rec := do(off, "POST", "/v1/setup", "", body(sp)); rec.Code != 403 {
			t.Fatalf("setup with no configured password: %d", rec.Code)
		}
	}

	h := Handler(Deps{Identity: svc, SetupPassword: setupPW})
	for _, sp := range []string{"", "wrong", setupPW + " ", "CEDAR-LAKE-SETUP-2026"} {
		rec := do(h, "POST", "/v1/setup", "", body(sp))
		if rec.Code != 403 {
			t.Fatalf("setup password %q: %d", sp, rec.Code)
		}
		if strings.Contains(rec.Body.String(), setupPW) {
			t.Fatal("the response shows the setup password")
		}
	}
	if need, _ := svc.SetupNeeded(context.Background()); !need {
		t.Fatal("a refused setup changed the server")
	}
	// Five wrong tries in a minute lock guessing out, even for the right one.
	for i := 0; i < 5; i++ {
		do(h, "POST", "/v1/setup", "", body("nope"))
	}
	if rec := do(h, "POST", "/v1/setup", "", body(setupPW)); rec.Code != 429 {
		t.Fatalf("after many wrong tries: %d", rec.Code)
	}

	fresh := Handler(Deps{Identity: svc, SetupPassword: setupPW})
	if rec := do(fresh, "POST", "/v1/setup", "", body(setupPW)); rec.Code != 201 {
		t.Fatalf("right password: %d %s", rec.Code, rec.Body)
	}
	// Once set up, a wrong password gets the same answer as a right one.
	if rec := do(fresh, "POST", "/v1/setup", "", body("wrong")); rec.Code != 409 {
		t.Fatalf("finished server: %d", rec.Code)
	}
}
