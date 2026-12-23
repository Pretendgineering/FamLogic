package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/export"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/store"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// Export My Data through the real task service: a person's export holds their own private task and the
// shared ones they can read, and never another person's private task.
func TestExportHoldsOnlyWhatThePersonCanRead(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	jules, _ := svc.CreateAccount(ctx, "Jules", pw)
	robin, _ := svc.CreateAccount(ctx, "Robin", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	ps := policy.NewService(db, cat, time.Now)
	inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
	m, err := gs.Accept(ctx, robin.ID, inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, "adult"); err != nil {
		t.Fatal(err)
	}
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	ts := &tasks.Service{DB: db, Records: rs, Allow: allow}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Tasks: ts, Export: &export.Service{Tasks: ts, Member: rs.MembershipOf}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID
	if rec := do(h, "POST", g+"/tasks", jt.Token, map[string]any{"title": "Jules private errand", "changeId": "x1"}); rec.Code != 201 {
		t.Fatalf("private task: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/tasks", jt.Token, map[string]any{"title": "Whole family picnic", "audience": map[string]any{"kind": "everyone"}, "changeId": "x2"}); rec.Code != 201 {
		t.Fatalf("shared task: %d %s", rec.Code, rec.Body.String())
	}
	body := map[string]any{"modules": []string{"tasks"}}

	if rec := do(h, "POST", g+"/exports", "", body); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/exports", rt.Token, map[string]any{"modules": []string{}}); rec.Code != 400 {
		t.Fatalf("nothing chosen: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/exports", rt.Token, map[string]any{"modules": []string{"tasks"}, "from": "soon"}); rec.Code != 400 {
		t.Fatalf("bad date: %d", rec.Code)
	}

	var pv ExportPreview
	rec := do(h, "POST", g+"/exports/preview", rt.Token, body)
	_ = json.Unmarshal(rec.Body.Bytes(), &pv)
	if rec.Code != 200 || len(pv.Included) != 1 || pv.Included[0].Count != 1 || len(pv.Excluded) == 0 {
		t.Fatalf("Robin's preview should count only the shared task: %d %s", rec.Code, rec.Body.String())
	}

	zipOf := func(token string) string {
		rec := do(h, "POST", g+"/exports", token, body)
		if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/zip" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("export: %d %v", rec.Code, rec.Header())
		}
		zr, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range zr.File {
			if f.Name == "tasks/tasks.json" {
				rc, _ := f.Open()
				b, _ := io.ReadAll(rc)
				return string(b)
			}
		}
		t.Fatal("no tasks/tasks.json in the zip")
		return ""
	}
	robins := zipOf(rt.Token)
	if strings.Contains(robins, "Jules private errand") || !strings.Contains(robins, "Whole family picnic") || !strings.Contains(robins, "shared with you") {
		t.Fatalf("Robin's export: %s", robins)
	}
	jules1 := zipOf(jt.Token)
	if !strings.Contains(jules1, "Jules private errand") || !strings.Contains(jules1, `"visibility": "yours"`) {
		t.Fatalf("Jules's export: %s", jules1)
	}
}
