package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestUnreadCountsAndOpen(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "u.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	ctx := context.Background()
	jules, _ := svc.CreateAccount(ctx, "Jules", pw)
	svc.CreateAccount(ctx, "Robin", pw)
	gs := groups.NewService(db, time.Now)
	cedar, err := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Unread: &notify.Service{DB: db}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	db.Exec(`INSERT INTO unread_counts (group_id, account_id, count) VALUES (?, ?, 3)`, cedar.GroupID, jules.ID)

	rec := do(h, "GET", "/v1/unread", jt.Token, nil)
	var got UnreadCounts
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != 200 || got.Counts[cedar.GroupID] != 3 {
		t.Fatalf("unread: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", "/v1/unread", "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	// Someone who is not a member cannot touch the group's counter.
	if rec := do(h, "POST", "/v1/groups/"+cedar.GroupID+"/open", rt.Token, nil); rec.Code != 404 {
		t.Fatalf("non-member: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/groups/"+cedar.GroupID+"/open", jt.Token, nil); rec.Code != 204 {
		t.Fatalf("open: %d", rec.Code)
	}
	rec = do(h, "GET", "/v1/unread", jt.Token, nil)
	got = UnreadCounts{}
	json.Unmarshal(rec.Body.Bytes(), &got)
	if len(got.Counts) != 0 {
		t.Fatalf("cleared: %s", rec.Body.String())
	}
}
