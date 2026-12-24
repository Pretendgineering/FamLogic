package api

import (
	"bufio"
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/journal"
	"github.com/pretendgineering/famlogic/server/internal/live"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type evFx struct {
	srv    *httptest.Server
	db     *sql.DB
	svc    *identity.Service
	token  string
	device string
	acc    string
	group  string
	outbox *notify.Service
}

func newEvFx(t *testing.T) *evFx {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "e.db"))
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
	ctx := context.Background()
	acc, err := svc.CreateAccount(ctx, "Jules", pw)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := svc.Login(ctx, "Jules", pw, "phone", "web")
	if err != nil {
		t.Fatal(err)
	}
	gs := groups.NewService(db, time.Now)
	g, err := gs.Create(ctx, acc.ID, "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	ob := &notify.Service{DB: db}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Live: live.Source{DB: db}, Outbox: ob, StreamTick: 20 * time.Millisecond})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &evFx{srv: srv, db: db, svc: svc, token: sess.Token, device: sess.DeviceID, acc: acc.ID, group: g.GroupID, outbox: ob}
}

func (f *evFx) open(t *testing.T) (*bufio.Scanner, func()) {
	t.Helper()
	req, _ := http.NewRequest("GET", f.srv.URL+"/v1/events", nil)
	req.Header.Set("Authorization", "Bearer "+f.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("status %d type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	return bufio.NewScanner(resp.Body), func() { resp.Body.Close() }
}

// nextHint reads lines until a data line, or until the stream ends.
func nextHint(sc *bufio.Scanner) (string, bool) {
	for sc.Scan() {
		if line := sc.Text(); strings.HasPrefix(line, "data: ") {
			return strings.TrimPrefix(line, "data: "), true
		}
	}
	return "", false
}

func TestEventStreamHintsOnlyGroupAndSeq(t *testing.T) {
	f := newEvFx(t)
	sc, closeBody := f.open(t)
	defer closeBody()
	first, ok := nextHint(sc)
	if !ok || !strings.Contains(first, `"group":"`+f.group+`"`) || !strings.Contains(first, `"seq":`) {
		t.Fatalf("first hint: %q", first)
	}
	// A new journal entry produces a newer hint carrying no record contents.
	tx, _ := f.db.Begin()
	if _, err := journal.Append(context.Background(), tx, f.group, "record.created", "rec_secret_title", time.Now()); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	next, ok := nextHint(sc)
	if !ok || next == first || strings.Contains(next, "rec_") || strings.Contains(next, "record") {
		t.Fatalf("next hint: %q", next)
	}
}

func TestEventStreamEndsWhenTheDeviceIsRevoked(t *testing.T) {
	f := newEvFx(t)
	sc, closeBody := f.open(t)
	defer closeBody()
	if _, ok := nextHint(sc); !ok {
		t.Fatal("no first hint")
	}
	if err := f.svc.RevokeDevice(context.Background(), f.acc, f.device); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		for sc.Scan() {
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the stream stayed open for a revoked device")
	}
}

func TestEventStreamNeedsSignIn(t *testing.T) {
	f := newEvFx(t)
	resp, err := http.Get(f.srv.URL + "/v1/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("status %d", resp.StatusCode)
	}
}
