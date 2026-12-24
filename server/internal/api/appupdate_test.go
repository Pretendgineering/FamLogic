package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/appupdate"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestAppUpdateRoutes(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	const pw = "a long made-up password"
	boot, err := svc.Bootstrap(context.Background(), identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	if err != nil {
		t.Fatal(err)
	}
	svc.CreateAccount(context.Background(), "Casey", pw)
	cs, _ := svc.Login(context.Background(), "Casey", pw, "Phone", "phone")

	// A folder like the server image's: made-up APK bytes and an apps.json.
	apps := filepath.Join(dir, "apps")
	os.MkdirAll(apps, 0o755)
	body := []byte("0123456789 made-up apk bytes 0123456789")
	sum := sha256.Sum256(body)
	os.WriteFile(filepath.Join(apps, "famlogic-app-foss-1.0.0-alpha.30.apk"), body, 0o644)
	manifest := `{"format":1,"release":"1.0.0-alpha.30","notes":"Plain words about this release.","apps":[{"package":"org.famlogic.app.dev","product":"app","edition":"foss","versionName":"1.0.0-alpha.30","versionCode":30,"file":"famlogic-app-foss-1.0.0-alpha.30.apk","size":` +
		strconv.Itoa(len(body)) + `,"sha256":"` + hex.EncodeToString(sum[:]) + `","signerSha256":"` + strings.Repeat("ab", 32) + `"}]}`
	os.WriteFile(filepath.Join(apps, "apps.json"), []byte(manifest), 0o644)
	h := Handler(Deps{Version: "v", Identity: svc, AppUpdates: &appupdate.Service{DB: db, Dir: apps}})
	admin, member := boot.Session.Token, cs.Token

	// Signed-out devices get nothing, on every route.
	for _, p := range []string{"/v1/app-update?package=org.famlogic.app.dev&versionCode=1", "/v1/app-update/file/org.famlogic.app.dev", "/v1/server/app-updates"} {
		if rec := do(h, "GET", p, "", nil); rec.Code != 401 {
			t.Fatalf("%s signed out: %d", p, rec.Code)
		}
	}

	// A member's device is offered the newer build of its own package, with the file's hash and the notes.
	var a AppUpdateAnswer
	rec := do(h, "GET", "/v1/app-update?package=org.famlogic.app.dev&versionCode=12", member, nil)
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &a) != nil || a.State != AppUpdateNewer || a.Build == nil ||
		a.Build.Sha256 != hex.EncodeToString(sum[:]) || a.Build.VersionCode != 30 || a.DownloadPath == nil ||
		*a.DownloadPath != "/v1/app-update/file/org.famlogic.app.dev" || a.Notes == nil || !strings.Contains(*a.Notes, "Plain words") {
		t.Fatalf("newer: %d %s", rec.Code, rec.Body)
	}
	for _, c := range []struct{ q, state string }{
		{"package=org.famlogic.app.dev&versionCode=30", "current"},
		{"package=org.famlogic.app.dev&versionCode=31", "older"},
		{"package=org.famlogic.app.google.dev&versionCode=1", "none"}, // another edition is never offered
		{"package=org.famlogic.launcher.dev&versionCode=1", "none"},
	} {
		rec := do(h, "GET", "/v1/app-update?"+c.q, member, nil)
		var o AppUpdateAnswer
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &o) != nil || string(o.State) != c.state || (c.state != "current" && c.state != "older" && (o.Build != nil || o.DownloadPath != nil)) {
			t.Fatalf("%s: %d %s", c.q, rec.Code, rec.Body)
		}
	}
	for _, q := range []string{"package=..%2Fetc&versionCode=1", "package=org.famlogic.app.dev&versionCode=-1", "package=org.famlogic.app.dev&versionCode=x", "package=org.famlogic.app.dev"} {
		if rec := do(h, "GET", "/v1/app-update?"+q, member, nil); rec.Code != 400 {
			t.Fatalf("%s: %d", q, rec.Code)
		}
	}

	// The file comes whole and in ranges, as the Android package type, and only for a listed package.
	rec = do(h, "GET", "/v1/app-update/file/org.famlogic.app.dev", member, nil)
	if rec.Code != 200 || rec.Body.String() != string(body) || rec.Header().Get("Content-Type") != "application/vnd.android.package-archive" {
		t.Fatalf("file: %d %q %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	r := httptest.NewRequest("GET", "/v1/app-update/file/org.famlogic.app.dev", nil)
	r.Header.Set("Authorization", "Bearer "+member)
	r.Header.Set("Range", "bytes=11-14")
	part := httptest.NewRecorder()
	h.ServeHTTP(part, r)
	if part.Code != http.StatusPartialContent || part.Body.String() != string(body[11:15]) {
		t.Fatalf("range: %d %q", part.Code, part.Body)
	}
	if rec := do(h, "GET", "/v1/app-update/file/org.famlogic.app.google.dev", member, nil); rec.Code != 404 {
		t.Fatalf("unlisted package: %d", rec.Code)
	}

	// Only a Server Admin in Server Admin Mode sees the builds or switches serving.
	for _, tok := range []string{member, admin} {
		if rec := do(h, "GET", "/v1/server/app-updates", tok, nil); rec.Code != 403 {
			t.Fatalf("not elevated: %d", rec.Code)
		}
		if rec := do(h, "PUT", "/v1/server/app-updates", tok, map[string]bool{"serving": false}); rec.Code != 403 {
			t.Fatalf("not elevated put: %d", rec.Code)
		}
	}
	do(h, "POST", "/v1/session/elevate", admin, map[string]string{"password": pw, "groupId": boot.Group.ID})
	var st AppUpdatesAdmin
	if rec := do(h, "GET", "/v1/server/app-updates", admin, nil); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &st) != nil || !st.Serving || !st.HasFiles || len(st.Builds) != 1 || st.Release == nil || *st.Release != "1.0.0-alpha.30" {
		t.Fatalf("status: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PUT", "/v1/server/app-updates", admin, map[string]bool{"serving": false}); rec.Code != 200 || strings.Contains(rec.Body.String(), `"serving":true`) {
		t.Fatalf("off: %d %s", rec.Code, rec.Body)
	}
	rec = do(h, "GET", "/v1/app-update?package=org.famlogic.app.dev&versionCode=1", member, nil)
	var off AppUpdateAnswer
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &off) != nil || off.State != AppUpdateNone || off.Reason == nil || *off.Reason != AppUpdateSwitchedOff || off.Build != nil {
		t.Fatalf("serving off: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/v1/app-update/file/org.famlogic.app.dev", member, nil); rec.Code != 404 {
		t.Fatalf("serving off file: %d", rec.Code)
	}
}
