package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/homelayout"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/store"
	"github.com/pretendgineering/famlogic/server/internal/tiles"
)

func TestHomeLayouts(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "h.db"))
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
	robin, _ := svc.CreateAccount(ctx, "Robin", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	lake, _ := gs.Create(ctx, jules.ID, "Lake", "Jules")
	cat, err := tiles.Load()
	if err != nil {
		t.Fatal(err)
	}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Home: &homelayout.Service{DB: db, Tiles: cat}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	_ = robin

	url := func(g, surface, mode string) string {
		return "/v1/groups/" + g + "/home?surface=" + surface + "&mode=" + mode
	}
	good := map[string]any{"baseVersion": 0, "columns": 4, "pageRows": 4, "items": []map[string]any{
		{"id": "c1", "tile": "clock", "w": 2, "h": 2, "col": 0, "row": 0},
		{"id": "n1", "tile": "note", "w": 2, "h": 1, "col": 2, "row": 0},
	}}

	// Nothing saved yet is a 404, and a stranger sees "no such group".
	if rec := do(h, "GET", url(cedar.GroupID, "phone", "standard"), jt.Token, nil); rec.Code != 404 {
		t.Fatalf("before first save: %d", rec.Code)
	}
	if rec := do(h, "GET", url(cedar.GroupID, "phone", "standard"), rt.Token, nil); rec.Code != 404 {
		t.Fatalf("non-member: %d", rec.Code)
	}
	if rec := do(h, "PUT", url(cedar.GroupID, "phone", "standard"), rt.Token, good); rec.Code != 404 {
		t.Fatalf("non-member save: %d", rec.Code)
	}
	if rec := do(h, "GET", url(cedar.GroupID, "phone", "standard"), "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "GET", url(cedar.GroupID, "watch", "standard"), jt.Token, nil); rec.Code != 400 {
		t.Fatalf("bad surface: %d", rec.Code)
	}

	// Save and read back.
	rec := do(h, "PUT", url(cedar.GroupID, "phone", "standard"), jt.Token, good)
	var saved HomeLayout
	json.Unmarshal(rec.Body.Bytes(), &saved)
	if rec.Code != 200 || saved.Version != 1 || len(saved.Items) != 2 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "GET", url(cedar.GroupID, "phone", "standard"), jt.Token, nil)
	var got HomeLayout
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != 200 || got.Version != 1 || got.Items[0].Id != "c1" {
		t.Fatalf("read: %d %s", rec.Code, rec.Body.String())
	}

	// Layouts are per group, surface and mode.
	for _, u := range []string{url(lake.GroupID, "phone", "standard"), url(cedar.GroupID, "tablet", "standard"), url(cedar.GroupID, "phone", "easy")} {
		if rec := do(h, "GET", u, jt.Token, nil); rec.Code != 404 {
			t.Fatalf("%s leaked: %d", u, rec.Code)
		}
	}

	// A stale baseVersion is a conflict; the right one moves on.
	if rec := do(h, "PUT", url(cedar.GroupID, "phone", "standard"), jt.Token, good); rec.Code != 409 {
		t.Fatalf("stale save: %d", rec.Code)
	}
	good["baseVersion"] = 1
	good["items"] = []map[string]any{}
	rec = do(h, "PUT", url(cedar.GroupID, "phone", "standard"), jt.Token, good)
	if rec.Code != 200 {
		t.Fatalf("second save: %d %s", rec.Code, rec.Body.String())
	}
	// An intentionally empty Home is kept, not treated as missing.
	rec = do(h, "GET", url(cedar.GroupID, "phone", "standard"), jt.Token, nil)
	got = HomeLayout{}
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != 200 || got.Version != 2 || len(got.Items) != 0 || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("empty layout: %d %s", rec.Code, rec.Body.String())
	}
}

func TestHomeRefusesInvalidLayouts(t *testing.T) {
	dir := t.TempDir()
	db, _ := store.Open(filepath.Join(dir, "h.db"))
	defer db.Close()
	ms, _ := migrate.Embedded()
	migrate.Up(db, ms, dir, time.Now)
	cat, _ := tiles.Load()
	s := &homelayout.Service{DB: db, Tiles: cat}
	item := func(id, tile string, w, h, col, row int) homelayout.Item {
		return homelayout.Item{ID: id, Tile: tile, W: w, H: h, Col: col, Row: row}
	}
	bad := map[string]homelayout.Layout{
		"unknown tile":        {Columns: 4, PageRows: 4, Items: []homelayout.Item{item("a", "nope", 1, 1, 0, 0)}},
		"size not offered":    {Columns: 4, PageRows: 4, Items: []homelayout.Item{item("a", "clock", 3, 3, 0, 0)}},
		"leaves the grid":     {Columns: 4, PageRows: 4, Items: []homelayout.Item{item("a", "clock", 2, 2, 3, 0)}},
		"crosses a page":      {Columns: 4, PageRows: 4, Items: []homelayout.Item{item("a", "clock", 2, 2, 0, 3)}},
		"overlap":             {Columns: 4, PageRows: 4, Items: []homelayout.Item{item("a", "clock", 2, 2, 0, 0), item("b", "clock", 2, 2, 1, 1)}},
		"duplicate id":        {Columns: 4, PageRows: 4, Items: []homelayout.Item{item("a", "clock", 1, 1, 0, 0), item("a", "clock", 1, 1, 1, 0)}},
		"too few columns":     {Columns: 1, PageRows: 4},
		"too many columns":    {Columns: 9, PageRows: 4},
		"page too short":      {Columns: 4, PageRows: 1},
		"missing instance id": {Columns: 4, PageRows: 4, Items: []homelayout.Item{item("", "clock", 1, 1, 0, 0)}},
	}
	for name, l := range bad {
		if err := s.Validate(l); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	ok := homelayout.Layout{Columns: 5, PageRows: 4, Items: []homelayout.Item{
		item("a", "clock", 1, 1, 4, 0),
		item("b", "clock", 1, 1, 4, 1),
		item("c", "clock", 1, 1, 0, 0),
	}}
	if err := s.Validate(ok); err != nil {
		t.Errorf("a layout using the last column was refused: %v", err)
	}
}
