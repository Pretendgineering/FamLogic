package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/agents"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/safefetch"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
	"github.com/pretendgineering/famlogic/server/internal/webhooks"
)

type openGate struct{ a *agents.Service }

func (g openGate) Active(ctx context.Context, c, area, action string) (bool, error) {
	d, err := g.a.AuthorizeByID(ctx, c, area, action)
	return d.Allowed, err
}
func (openGate) Visible(context.Context, string, string, string) (bool, error) { return true, nil }

func TestWebhookRoutes(t *testing.T) {
	dir := t.TempDir()
	db, _ := testdb.Open(filepath.Join(dir, "w.db"))
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	gs := groups.NewService(db, nil)
	boot, _ := svc.Bootstrap(ctx, identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	if err := kr.EnsureGroup(ctx, boot.Group.ID); err != nil {
		t.Fatal(err)
	}
	svc.CreateAccount(ctx, "Casey", pw)
	inv, _ := gs.Invite(ctx, boot.Session.AccountID, boot.Group.ID)
	cs, _ := svc.Login(ctx, "Casey", pw, "Phone", "phone")
	if _, err := gs.Accept(ctx, cs.AccountID, inv.Token, "Casey"); err != nil {
		t.Fatal(err)
	}
	allowAll := func(context.Context, string, string, string, string) (bool, error) { return true, nil }
	as := &agents.Service{DB: db, Allow: agents.Allow(allowAll)}
	got := make(chan string, 4)
	recv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- r.Header.Get("X-FamLogic-Event") + " " + string(b)
		w.WriteHeader(204)
	}))
	defer recv.Close()
	ws := &webhooks.Service{DB: db, Seal: kr, Gate: openGate{as},
		Fetch: func(bool) *safefetch.Fetcher { return &safefetch.Fetcher{AllowPrivate: true, NoRedirects: true} }}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Agents: as, Webhooks: ws})
	jules, casey := boot.Session.Token, cs.Token
	host := strings.TrimPrefix(recv.URL, "http://")
	host = host[:strings.LastIndex(host, ":")]
	keys := "/v1/groups/" + boot.Group.ID + "/agent-credentials"
	var made AgentCredentialCreated
	rec := do(h, "POST", keys, jules, map[string]any{"name": "Helper", "grants": []map[string]string{{"area": "tasks", "action": "view"}}, "expiresAt": time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)})
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &made) != nil {
		t.Fatalf("credential: %d %s", rec.Code, rec.Body)
	}
	hooks := keys + "/" + made.Credential.Id + "/webhooks"
	body := map[string]any{"url": recv.URL + "/in", "kinds": []string{"task.completed"}}

	// Off until a server admin lists the host; only an elevated Server Admin can.
	if rec := do(h, "POST", hooks, jules, body); rec.Code != 409 {
		t.Fatalf("unlisted: %d %s", rec.Code, rec.Body)
	}
	for _, tok := range []string{"", casey, jules} {
		want := map[string]int{"": 401, casey: 403, jules: 403}[tok]
		if rec := do(h, "POST", "/v1/server/webhook-hosts", tok, map[string]string{"host": host}); rec.Code != want {
			t.Fatalf("allow host as %q: %d", tok[:min(len(tok), 3)], rec.Code)
		}
	}
	do(h, "POST", "/v1/session/elevate", jules, map[string]string{"password": pw, "groupId": boot.Group.ID})
	if rec := do(h, "POST", "/v1/server/webhook-hosts", jules, map[string]string{"host": host}); rec.Code != 200 {
		t.Fatalf("allow: %d %s", rec.Code, rec.Body)
	}

	// The maker makes one and sees its secret once; nobody else sees or changes it.
	var created WebhookCreated
	if rec := do(h, "POST", hooks, jules, body); rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &created) != nil || !strings.HasPrefix(created.Secret, "whs_") {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var list WebhookList
	if rec := do(h, "GET", hooks, jules, nil); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list.Webhooks) != 1 || strings.Contains(rec.Body.String(), created.Secret) || len(list.Kinds) == 0 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", hooks, casey, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), created.Webhook.Id) {
		t.Fatalf("another member saw it: %d %s", rec.Code, rec.Body)
	}
	one := hooks + "/" + created.Webhook.Id
	for _, c := range []struct{ m, path string }{{"POST", one + "/test"}, {"POST", one + "/resume"}, {"DELETE", one}} {
		if rec := do(h, c.m, c.path, casey, nil); rec.Code != 404 {
			t.Fatalf("%s %s as another member: %d", c.m, c.path, rec.Code)
		}
	}
	var res WebhookTestResult
	if rec := do(h, "POST", one+"/test", jules, nil); rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil || res.Result != "delivered" {
		t.Fatalf("test: %d %s", rec.Code, rec.Body)
	}
	if m := <-got; !strings.HasPrefix(m, "webhook.test ") || strings.Contains(m, "title") {
		t.Fatalf("test message %q", m)
	}
	if rec := do(h, "DELETE", one, jules, nil); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := do(h, "POST", hooks, jules, map[string]any{"url": "https://" + host + "/x", "kinds": []string{"nope"}}); rec.Code != 400 {
		t.Fatalf("bad kind: %d", rec.Code)
	}
	if rec := do(h, "DELETE", "/v1/server/webhook-hosts/"+host, jules, nil); rec.Code != 200 {
		t.Fatalf("remove host: %d", rec.Code)
	}
}
