package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/agents"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/safefetch"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type plainSealer struct{}

func (plainSealer) Seal(_ context.Context, g, c string, p, aad []byte) ([]byte, error) {
	return append([]byte(g+c+string(aad)+"|"), p...), nil
}
func (plainSealer) Open(_ context.Context, g, c string, s, aad []byte) ([]byte, error) {
	return []byte(strings.TrimPrefix(string(s), g+c+string(aad)+"|")), nil
}

type gate struct {
	ag      *agents.Service
	hidden  map[string]bool
	lastSee string
}

func (g *gate) Active(ctx context.Context, cred, area, action string) (bool, error) {
	d, err := g.ag.AuthorizeByID(ctx, cred, area, action)
	return d.Allowed, err
}
func (g *gate) Visible(_ context.Context, _, _, rec string) (bool, error) {
	g.lastSee = rec
	return !g.hidden[rec], nil
}

type fx struct {
	s      *Service
	ag     *agents.Service
	g      *gate
	robin  string
	admin  string
	group  string
	cred   string
	now    *time.Time
	secret string
}

func setup(t *testing.T) *fx {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ids, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	jules, _ := ids.CreateAccount(ctx, "Jules", "correct horse battery")
	robin, _ := ids.CreateAccount(ctx, "Robin", "correct horse battery")
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	pol := policy.NewService(db, cat, time.Now)
	inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
	m, err := gs.Accept(ctx, robin.ID, inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	if err := pol.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, "adult"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	f := &fx{robin: robin.ID, admin: jules.ID, group: cedar.GroupID, now: &now}
	f.ag = &agents.Service{DB: db, Now: func() time.Time { return *f.now }, Allow: func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := pol.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}}
	c, secret, err := f.ag.Create(ctx, robin.ID, agents.CreateInput{GroupID: cedar.GroupID, Name: "Shopping helper", Grants: []agents.Grant{{Area: "tasks", Action: "view"}}, ExpiresAt: now.Add(30 * 24 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	f.cred, f.secret = c.ID, secret
	f.g = &gate{ag: f.ag, hidden: map[string]bool{}}
	f.s = &Service{DB: db, Seal: plainSealer{}, Gate: f.g, Now: func() time.Time { return *f.now }}
	return f
}

type hit struct {
	header http.Header
	body   []byte
}

// receiver is a destination on this machine; tests reach it through a fetcher that allows it.
func receiver(t *testing.T, status int) (*httptest.Server, *[]hit, *sync.Mutex) {
	var mu sync.Mutex
	var hits []hit
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		hits = append(hits, hit{r.Header.Clone(), b})
		mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits, &mu
}

func (f *fx) open(t *testing.T, srv *httptest.Server) (Subscription, string) {
	t.Helper()
	f.s.Fetch = func(bool) *safefetch.Fetcher { return &safefetch.Fetcher{AllowPrivate: true, NoRedirects: true} }
	host := strings.TrimPrefix(srv.URL, "http://")
	host = host[:strings.LastIndex(host, ":")]
	if _, err := f.s.AllowHost(context.Background(), f.admin, host); err != nil {
		t.Fatal(err)
	}
	sub, secret, err := f.s.Create(context.Background(), f.robin, f.cred, srv.URL+"/hook", []string{"task.completed"})
	if err != nil {
		t.Fatal(err)
	}
	return sub, secret
}

// Nothing is sent anywhere until an admin lists the host; the message holds ids and a kind
// only, signed so the receiver can check it; and the secret is shown once.
func TestOffUntilListedAndSigned(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	srv, hits, mu := receiver(t, 204)
	if _, _, err := f.s.Create(ctx, f.robin, f.cred, srv.URL, []string{"task.completed"}); !errors.Is(err, ErrHostNotListed) {
		t.Fatalf("an unlisted host was accepted: %v", err)
	}
	sub, secret := f.open(t, srv)
	if !strings.HasPrefix(secret, "whs_") {
		t.Fatalf("secret %q", secret)
	}
	if list, _ := f.s.List(ctx, f.robin, f.cred); len(list) != 1 || list[0].ID != sub.ID {
		t.Fatalf("list %+v", list)
	}
	f.s.Emit(ctx, f.group, "task.completed", "rec_1")
	f.s.Emit(ctx, f.group, "task.created", "rec_2") // not asked for
	if n, _ := f.s.Deliver(ctx, 10); n != 1 {
		t.Fatalf("delivered %d", n)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*hits) != 1 {
		t.Fatalf("hits %d", len(*hits))
	}
	h := (*hits)[0]
	var p Payload
	if err := json.Unmarshal(h.body, &p); err != nil || p.Event != "task.completed" || p.Record != "rec_1" || p.GroupID != f.group {
		t.Fatalf("payload %s %v", h.body, err)
	}
	var raw map[string]any
	_ = json.Unmarshal(h.body, &raw)
	if len(raw) != 5 {
		t.Fatalf("the message holds more than ids and a kind: %s", h.body)
	}
	ts := h.header.Get("X-FamLogic-Timestamp")
	if h.header.Get("X-FamLogic-Signature") != Sign(secret, ts, h.body) || h.header.Get("X-FamLogic-Event-Id") != p.EventID {
		t.Fatalf("signature or id header wrong: %v", h.header)
	}
	if Sign("whs_other", ts, h.body) == h.header.Get("X-FamLogic-Signature") {
		t.Fatal("another secret signs the same")
	}
}

// Each delivery asks again: a task its maker cannot see, or a credential that has been
// stopped, is dropped and never sent.
func TestRecheckedAtDelivery(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	srv, hits, mu := receiver(t, 200)
	f.open(t, srv)
	f.g.hidden["rec_private"] = true
	f.s.Emit(ctx, f.group, "task.completed", "rec_private")
	f.s.Deliver(ctx, 10)
	f.s.Emit(ctx, f.group, "task.completed", "rec_open")
	f.s.Deliver(ctx, 10)
	mu.Lock()
	n := len(*hits)
	mu.Unlock()
	if n != 1 {
		t.Fatalf("a hidden record was announced: %d messages", n)
	}
	if err := f.ag.Revoke(ctx, f.robin, f.cred); err != nil {
		t.Fatal(err)
	}
	f.s.Emit(ctx, f.group, "task.completed", "rec_after")
	f.s.Deliver(ctx, 10)
	mu.Lock()
	n = len(*hits)
	mu.Unlock()
	if n != 1 {
		t.Fatalf("a revoked credential's webhook still sent: %d", n)
	}
}

// A failure waits and tries again at growing gaps; the fifth failed retry pauses the webhook
// with a reason, and a paused webhook sends nothing until its owner resumes it.
func TestRetriesThenPauses(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	srv, hits, mu := receiver(t, 500)
	sub, _ := f.open(t, srv)
	f.s.Emit(ctx, f.group, "task.completed", "rec_1")
	for i := 0; i <= len(retryAfter); i++ {
		if n, _ := f.s.Deliver(ctx, 10); n != 1 {
			t.Fatalf("try %d handled %d", i, n)
		}
		if n, _ := f.s.Deliver(ctx, 10); n != 0 {
			t.Fatalf("it tried again before its time (%d)", i)
		}
		*f.now = f.now.Add(17 * time.Hour)
	}
	mu.Lock()
	n := len(*hits)
	mu.Unlock()
	if n != len(retryAfter)+1 {
		t.Fatalf("sent %d times", n)
	}
	list, _ := f.s.List(ctx, f.robin, f.cred)
	if !list[0].Paused || list[0].PausedWhy == "" || !strings.Contains(list[0].LastResult, "500") {
		t.Fatalf("not paused with a reason: %+v", list[0])
	}
	f.s.Emit(ctx, f.group, "task.completed", "rec_2")
	if n, _ := f.s.Deliver(ctx, 10); n != 0 {
		t.Fatal("a paused webhook queued something")
	}
	if err := f.s.Resume(ctx, f.robin, sub.ID); err != nil {
		t.Fatal(err)
	}
}

// Only the credential's owner sees or changes its webhooks, and the test button reports what
// the destination answered.
func TestOwnerOnlyAndTest(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	srv, hits, mu := receiver(t, 202)
	sub, _ := f.open(t, srv)
	if list, _ := f.s.List(ctx, f.admin, f.cred); len(list) != 0 {
		t.Fatal("another person saw the webhooks")
	}
	if err := f.s.Delete(ctx, f.admin, sub.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another person deleted it: %v", err)
	}
	if _, _, err := f.s.Create(ctx, f.admin, f.cred, srv.URL, []string{"task.completed"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another person made one: %v", err)
	}
	res, err := f.s.Test(ctx, f.robin, sub.ID)
	if err != nil || res != "delivered" {
		t.Fatalf("test %q %v", res, err)
	}
	mu.Lock()
	if len(*hits) != 1 || (*hits)[0].header.Get("X-FamLogic-Event") != "webhook.test" {
		t.Fatalf("hits %+v", *hits)
	}
	mu.Unlock()
	if _, _, err := f.s.Create(ctx, f.robin, f.cred, srv.URL, []string{"chat.posted"}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unknown kind: %v", err)
	}
	if err := f.s.Delete(ctx, f.robin, sub.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.s.List(ctx, f.robin, f.cred); len(list) != 0 {
		t.Fatal("not deleted")
	}
}

// With the real address rules: the server's own loopback is refused even when listed, plain
// http to a public address is refused, a redirect is never followed, and taking a host off the
// list pauses what pointed at it.
func TestAddressRules(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	host = host[:strings.LastIndex(host, ":")]
	if _, err := f.s.AllowHost(ctx, f.admin, host); err != nil {
		t.Fatal(err)
	}
	sub, _, err := f.s.Create(ctx, f.robin, f.cred, srv.URL+"/hook", []string{"task.completed"})
	if err != nil {
		t.Fatal(err)
	}
	if res, _ := f.s.Test(ctx, f.robin, sub.ID); res != "the address is not allowed" || hit {
		t.Fatalf("loopback was reached (%q, hit=%v)", res, hit)
	}
	// Plain http to a public address, even when listed, never connects.
	if _, err := f.s.AllowHost(ctx, f.admin, "example.com"); err != nil {
		t.Fatal(err)
	}
	pub, _, err := f.s.Create(ctx, f.robin, f.cred, "http://example.com/hook", []string{"task.completed"})
	if err != nil {
		t.Fatal(err)
	}
	if res, _ := f.s.Test(ctx, f.robin, pub.ID); res == "delivered" {
		t.Fatalf("plain http reached a public address: %q", res)
	}
	for _, bad := range []string{"https://user:pw@example.com/x", "ftp://example.com/x", "https://elsewhere.test/x"} {
		if _, _, err := f.s.Create(ctx, f.robin, f.cred, bad, []string{"task.completed"}); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
	if err := f.s.RemoveHost(ctx, "example.com"); err != nil {
		t.Fatal(err)
	}
	list, _ := f.s.List(ctx, f.robin, f.cred)
	paused := 0
	for _, x := range list {
		if x.Paused {
			paused++
		}
	}
	if paused != 1 {
		t.Fatalf("paused %d of %+v", paused, list)
	}
	if _, err := CleanHost("example.com:8080/x"); err == nil {
		t.Fatal("a host with a port and path was accepted")
	}
}
