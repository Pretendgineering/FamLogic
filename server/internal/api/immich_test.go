package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/immich"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// onlyJules lets one account make shared albums, as an adult preset would.
type onlyJules struct {
	AlbumService
	jules string
}

func (o onlyJules) Can(_ context.Context, a records.Actor) (bool, bool, error) {
	return a.AccountID == o.jules, false, nil
}

func TestImmichRoutes(t *testing.T) {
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
	cs2, _ := svc.Login(context.Background(), "Casey", pw, "Phone", "phone")
	if _, err := gs.Accept(context.Background(), cs2.AccountID, inv.Token, "Casey"); err != nil {
		t.Fatal(err)
	}
	im := &immich.Service{DB: db, Seal: kr}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Albums: onlyJules{jules: boot.Session.AccountID}, Immich: im})

	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"assets":[{"id":"aaaaaaaa-0001","type":"IMAGE","localDateTime":"2026-12-01T10:00:00Z"}]}`)
	}))
	defer fake.Close()
	host := strings.TrimPrefix(fake.URL, "http://")
	host = host[:strings.LastIndex(host, ":")]
	admin, member := boot.Session.Token, cs.Token
	g := "/v1/groups/" + boot.Group.ID + "/immich-sources"
	body := map[string]string{"name": "Wall", "link": fake.URL + "/share/ceDaRkEy_12345678"}

	// Only Server Admins in Server Admin Mode manage the list.
	for _, tok := range []string{"", member, admin} {
		want := map[string]int{"": 401, member: 403, admin: 403}[tok]
		if rec := do(h, "POST", "/v1/server/outbound-hosts", tok, map[string]string{"host": host}); rec.Code != want {
			t.Fatalf("allow with %q: %d", tok[:min(len(tok), 3)], rec.Code)
		}
	}
	// Off until an admin adds an address: a link on an unlisted address is refused.
	if rec := do(h, "POST", g, admin, body); rec.Code != 409 {
		t.Fatalf("unlisted: %d %s", rec.Code, rec.Body)
	}
	do(h, "POST", "/v1/session/elevate", admin, map[string]string{"password": pw, "groupId": boot.Group.ID})
	if rec := do(h, "POST", "/v1/server/outbound-hosts", admin, map[string]string{"host": "http://" + host + "/x"}); rec.Code != 400 {
		t.Fatalf("a link is not a host: %d", rec.Code)
	}
	var hl OutboundHostList
	if rec := do(h, "POST", "/v1/server/outbound-hosts", admin, map[string]string{"host": host}); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &hl) != nil || len(hl.Hosts) != 1 {
		t.Fatalf("allow: %d %s", rec.Code, rec.Body)
	}
	// A member without the right cannot add; one with it can, and the key never comes back.
	if rec := do(h, "POST", g, member, body); rec.Code != 403 {
		t.Fatalf("member: %d", rec.Code)
	}
	rec := do(h, "POST", g, admin, body)
	var src ImmichSource
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &src) != nil || !strings.HasPrefix(src.Id, "im_") || strings.Contains(rec.Body.String(), "ceDaRkEy") {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", g, admin, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "ceDaRkEy") || !strings.Contains(rec.Body.String(), src.Id) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", g, member, nil); rec.Code != 403 {
		t.Fatalf("member list: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+src.Id, member, nil); rec.Code != 403 {
		t.Fatalf("member delete: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+src.Id, admin, nil); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/"+src.Id, admin, nil); rec.Code != 404 {
		t.Fatalf("delete twice: %d", rec.Code)
	}
	if rec := do(h, "DELETE", "/v1/server/outbound-hosts/"+host, admin, nil); rec.Code != 200 {
		t.Fatalf("remove host: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g, admin, body); rec.Code != 409 {
		t.Fatalf("after removal: %d", rec.Code)
	}
}
