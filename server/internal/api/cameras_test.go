package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/cameras"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/safefetch"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestCameraRoutes(t *testing.T) {
	dir := t.TempDir()
	l, _ := datadir.Prepare(filepath.Join(dir, "data"))
	db, _ := testdb.Open(filepath.Join(l.DB, "f.db"))
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(context.Background(), db, master, nil, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	gs := groups.NewService(db, nil)
	const pw = "a long made-up password"
	boot, _ := svc.Bootstrap(context.Background(), identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	if err := kr.EnsureGroup(context.Background(), boot.Group.ID); err != nil {
		t.Fatal(err)
	}
	svc.CreateAccount(context.Background(), "Casey", pw)
	cs, _ := svc.Login(context.Background(), "Casey", pw, "Phone", "phone")
	inv, _ := gs.Invite(context.Background(), boot.Session.AccountID, boot.Group.ID)
	caseyMem, err := gs.Accept(context.Background(), cs.AccountID, inv.Token, "Casey")
	if err != nil {
		t.Fatal(err)
	}
	cat, _ := policy.Load()
	pol := policy.NewService(db, cat, time.Now)
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := pol.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	cam := &cameras.Service{DB: db, Seal: kr, Allow: allow, Fetch: &safefetch.Fetcher{AllowPrivate: true}}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Cameras: cam})

	jpeg := append([]byte{0xff, 0xd8, 0xff, 0xe0}, make([]byte, 300)...)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(jpeg) }))
	defer fake.Close()
	db.Exec(`INSERT INTO outbound_allow (host, added_by, added_at) VALUES ('127.0.0.1', 'x', 'x')`)
	admin, member := boot.Session.Token, cs.Token
	g := "/v1/groups/" + boot.Group.ID + "/cameras"
	body := map[string]string{"name": "Front door", "snapshotUrl": fake.URL + "/snap?token=tok-9876", "username": "u", "password": "pw-1234"}

	if rec := do(h, "GET", g, "", nil); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
	if rec := do(h, "POST", g, member, body); rec.Code != 403 {
		t.Fatalf("a member cannot add a camera: %d", rec.Code)
	}
	rec := do(h, "POST", g, admin, body)
	var c Camera
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &c) != nil || !strings.HasPrefix(c.Id, "cam_") {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	for _, secret := range []string{"tok-9876", "pw-1234", "/snap"} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Fatalf("the reply carried %q", secret)
		}
	}
	// A member is shown nothing until given a grant, and an admin cannot view without one.
	if rec := do(h, "GET", g, member, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), c.Id) {
		t.Fatalf("member list: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", g, admin, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), c.Id) || !strings.Contains(rec.Body.String(), `"canView":false`) {
		t.Fatalf("admin list: %d %s", rec.Code, rec.Body)
	}
	for _, tok := range []string{member, admin} {
		if rec := do(h, "GET", g+"/"+c.Id+"/snapshot", tok, nil); rec.Code != 404 {
			t.Fatalf("no grant, no picture: %d", rec.Code)
		}
	}
	viewer := g + "/" + c.Id + "/viewers/" + caseyMem.MembershipID
	if rec := do(h, "PUT", viewer, member, nil); rec.Code != 403 {
		t.Fatalf("a member cannot grant: %d", rec.Code)
	}
	if rec := do(h, "PUT", viewer, admin, nil); rec.Code != 204 {
		t.Fatalf("grant: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", g+"/"+c.Id+"/viewers", admin, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), caseyMem.MembershipID) {
		t.Fatalf("viewers: %d %s", rec.Code, rec.Body)
	}
	rec = do(h, "GET", g+"/"+c.Id+"/snapshot", member, nil)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" || rec.Header().Get("Cache-Control") != "no-store" || rec.Body.Len() != len(jpeg) {
		t.Fatalf("snapshot: %d %v", rec.Code, rec.Header())
	}
	if rec := do(h, "GET", g+"/"+c.Id+"/snapshot", member, nil); rec.Code != 429 {
		t.Fatalf("asking again at once: %d", rec.Code)
	}
	if rec := do(h, "GET", g, member, nil); !strings.Contains(rec.Body.String(), c.Id) || strings.Contains(rec.Body.String(), `"host"`) {
		t.Fatalf("a viewer is listed the camera without its host: %s", rec.Body)
	}
	if rec := do(h, "DELETE", viewer, admin, nil); rec.Code != 204 {
		t.Fatalf("revoke: %d", rec.Code)
	}
	time.Sleep(1100 * time.Millisecond)
	if rec := do(h, "GET", g+"/"+c.Id+"/snapshot", member, nil); rec.Code != 404 {
		t.Fatalf("revoked: %d", rec.Code)
	}
	// A shared screen is granted one camera at a time, by an admin only.
	db.Exec(`INSERT INTO displays (id, group_id, name, viewer, created_by, created_at) VALUES ('kitchen', ?, 'Kitchen', '{}', 'x', 'x')`, boot.Group.ID)
	screen := g + "/" + c.Id + "/displays/kitchen"
	if rec := do(h, "PUT", screen, member, nil); rec.Code != 403 {
		t.Fatalf("a member cannot grant a screen: %d", rec.Code)
	}
	if rec := do(h, "PUT", g+"/"+c.Id+"/displays/nowhere", admin, nil); rec.Code != 404 {
		t.Fatalf("an unknown screen: %d", rec.Code)
	}
	if rec := do(h, "PUT", screen, admin, nil); rec.Code != 204 {
		t.Fatalf("grant a screen: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", g+"/"+c.Id+"/displays", admin, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "kitchen") {
		t.Fatalf("list screens: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", g+"/"+c.Id+"/displays", member, nil); rec.Code != 403 {
		t.Fatalf("a member lists screens: %d", rec.Code)
	}
	if rec := do(h, "DELETE", screen, admin, nil); rec.Code != 204 {
		t.Fatalf("revoke a screen: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+c.Id, member, nil); rec.Code != 403 {
		t.Fatalf("member delete: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+c.Id, admin, nil); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
}

func TestCameraAlertRoutes(t *testing.T) {
	dir := t.TempDir()
	l, _ := datadir.Prepare(filepath.Join(dir, "data"))
	db, _ := testdb.Open(filepath.Join(l.DB, "f.db"))
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(context.Background(), db, master, nil, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	gs := groups.NewService(db, nil)
	const pw = "a long made-up password"
	boot, _ := svc.Bootstrap(context.Background(), identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	if err := kr.EnsureGroup(context.Background(), boot.Group.ID); err != nil {
		t.Fatal(err)
	}
	svc.CreateAccount(context.Background(), "Casey", pw)
	cs, _ := svc.Login(context.Background(), "Casey", pw, "Phone", "phone")
	inv, _ := gs.Invite(context.Background(), boot.Session.AccountID, boot.Group.ID)
	if _, err := gs.Accept(context.Background(), cs.AccountID, inv.Token, "Casey"); err != nil {
		t.Fatal(err)
	}
	cat, _ := policy.Load()
	pol := policy.NewService(db, cat, time.Now)
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := pol.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	cam := &cameras.Service{DB: db, Seal: kr, Allow: allow, Fetch: &safefetch.Fetcher{AllowPrivate: true}}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Cameras: cam})

	jpeg := append([]byte{0xff, 0xd8, 0xff, 0xe0}, make([]byte, 300)...)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/events" {
			w.Write([]byte("[]"))
			return
		}
		w.Write(jpeg)
	}))
	defer fake.Close()
	db.Exec(`INSERT INTO outbound_allow (host, added_by, added_at) VALUES ('127.0.0.1', 'x', 'x')`)
	admin, member := boot.Session.Token, cs.Token
	g := "/v1/groups/" + boot.Group.ID + "/cameras"

	rec := do(h, "POST", g, admin, map[string]string{"name": "Front door", "snapshotUrl": fake.URL + "/snap.jpg"})
	var c Camera
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &c) != nil {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	in := map[string]string{"address": fake.URL + "/secret/path?key=abc-12345"}
	if rec := do(h, "PUT", g+"/frigate", member, in); rec.Code != 403 {
		t.Fatalf("a member cannot connect Frigate: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/frigate", member, nil); rec.Code != 403 {
		t.Fatalf("a member cannot see how Frigate stands: %d", rec.Code)
	}
	if rec := do(h, "PUT", g+"/"+c.Id+"/frigate", admin, map[string]string{"name": "front"}); rec.Code != 409 {
		t.Fatalf("a match needs Frigate connected first: %d %s", rec.Code, rec.Body)
	}
	rec = do(h, "PUT", g+"/frigate", admin, in)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"connected":true`) || !strings.Contains(rec.Body.String(), `"host":"127.0.0.1"`) {
		t.Fatalf("connect: %d %s", rec.Code, rec.Body)
	}
	for _, secret := range []string{"abc-12345", "/secret", "http://"} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Fatalf("the reply carried %q", secret)
		}
	}
	if rec := do(h, "PUT", g+"/"+c.Id+"/frigate", admin, map[string]string{"name": "front"}); rec.Code != 204 {
		t.Fatalf("match: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", g+"/frigate", admin, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"frigateName":"front"`) {
		t.Fatalf("show: %d %s", rec.Code, rec.Body)
	}
	// Everyone chooses their own alerts.
	if rec := do(h, "GET", g+"/alerts", member, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"labels":["person"]`) {
		t.Fatalf("default choice: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PUT", g+"/alerts", member, map[string]any{"enabled": false, "labels": []string{"car"}}); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("choose: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PUT", g+"/alerts", member, map[string]any{"enabled": true, "labels": []string{"Bad Label"}}); rec.Code != 400 {
		t.Fatalf("a bad kind: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/alerts", admin, nil); !strings.Contains(rec.Body.String(), `"enabled":true`) {
		t.Fatalf("the admin's own choice is not Casey's: %s", rec.Body)
	}
	if rec := do(h, "DELETE", g+"/frigate", member, nil); rec.Code != 403 {
		t.Fatalf("a member cannot disconnect: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/frigate", admin, nil); rec.Code != 204 {
		t.Fatalf("disconnect: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/frigate", admin, nil); !strings.Contains(rec.Body.String(), `"connected":false`) {
		t.Fatalf("%s", rec.Body)
	}
}
