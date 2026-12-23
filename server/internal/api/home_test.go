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
	"github.com/pretendgineering/famlogic/server/internal/testdb"
	"github.com/pretendgineering/famlogic/server/internal/tiles"
)

func TestHomeLayouts(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "h.db"))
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
		{"id": "c1", "tile": "clock", "w": 2, "h": 2, "col": 0, "row": 0, "settings": map[string]any{"hour24": true}},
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
	if rec.Code != 200 || got.Version != 1 || got.Items[0].Id != "c1" || got.Items[0].Settings == nil || (*got.Items[0].Settings)["hour24"] != true || got.Items[1].Settings != nil {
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
	db, _ := testdb.Open(filepath.Join(dir, "h.db"))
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
		"unknown setting":     {Columns: 4, PageRows: 4, Items: []homelayout.Item{{ID: "a", Tile: "clock", W: 1, H: 1, Settings: map[string]any{"nope": 1}}}},
		"source off a tile":   {Columns: 4, PageRows: 4, Items: []homelayout.Item{{ID: "a", Tile: "clock", W: 1, H: 1, Settings: map[string]any{"source": map[string]any{"mode": "all"}}}}},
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
	withSettings := homelayout.Layout{Columns: 4, PageRows: 4, Items: []homelayout.Item{
		{ID: "a", Tile: "clock", W: 1, H: 1, Settings: map[string]any{"hour24": true}},
		{ID: "b", Tile: "board", W: 2, H: 2, Col: 2, Settings: map[string]any{"source": map[string]any{"mode": "groups", "groups": []any{"g1"}}}},
	}}
	if err := s.Validate(withSettings); err != nil {
		t.Errorf("settings were refused: %v", err)
	}
}

func TestHomeStartersAndManagedHome(t *testing.T) {
	catalogTiles, err := tiles.Load()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "m.db"))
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
	inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
	rm, err := gs.Accept(ctx, robin.ID, inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	cat, _ := tiles.Load()
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Home: &homelayout.Service{DB: db, Tiles: cat}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")

	// Starters: the suggestion follows the role preset, templates keep only tiles that exist,
	// and anyone may see every template (they are starting points, not restrictions).
	var st HomeStarters
	rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/home/starters", jt.Token, nil)
	json.Unmarshal(rec.Body.Bytes(), &st)
	if rec.Code != 200 || st.Suggested != "family-overview" || len(st.Templates) != 10 {
		t.Fatalf("adult starters: %d %s", rec.Code, rec.Body.String())
	}
	// A new family's starter includes the Family Feed and the Bulletin Board, so nobody has to find Add tile.
	have := map[string]bool{}
	for _, tpl := range st.Templates {
		if tpl.Id == "family-overview" {
			for _, tl := range tpl.Tiles {
				have[tl.Tile] = true
			}
		}
	}
	if !have["feed"] || !have["board"] || !have["calendar"] {
		t.Fatalf("family overview should start with the calendar, the feed and the board: %v", have)
	}
	rec = do(h, "GET", "/v1/groups/"+cedar.GroupID+"/home/starters", rt.Token, nil)
	st = HomeStarters{}
	json.Unmarshal(rec.Body.Bytes(), &st)
	if st.Suggested != "minimal" {
		t.Fatalf("friend should be suggested Minimal, got %q", st.Suggested)
	}
	for _, tpl := range st.Templates {
		for _, x := range tpl.Tiles {
			if _, built := catalogTiles.Get(x.Tile); !built {
				t.Fatalf("template %s kept %s, which is not built", tpl.Id, x.Tile)
			}
		}
		if tpl.Id == "blank" && len(tpl.Tiles) != 0 {
			t.Fatal("Blank must have no tiles")
		}
	}
	if rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/home/starters", "", nil); rec.Code != 401 {
		t.Fatalf("starters without sign-in: %d", rec.Code)
	}

	// Managing someone else's Home.
	url := func(g, m, surface string) string {
		return "/v1/groups/" + g + "/members/" + m + "/home?surface=" + surface + "&mode=standard"
	}
	body := func(base int, locked bool) map[string]any {
		return map[string]any{"baseVersion": base, "locked": locked, "columns": 4, "pageRows": 4, "items": []map[string]any{
			{"id": "c1", "tile": "clock", "w": 2, "h": 1, "col": 0, "row": 0},
		}}
	}
	if rec := do(h, "PUT", url(cedar.GroupID, jules.ID, "phone"), rt.Token, body(0, true)); rec.Code != 403 {
		t.Fatalf("a non-admin managing someone: %d", rec.Code)
	}
	if rec := do(h, "PUT", url(cedar.GroupID, rm.MembershipID, "phone"), jt.Token, body(0, true)); rec.Code != 200 {
		t.Fatalf("admin save: %d %s", rec.Code, rec.Body.String())
	}
	// A membership from another group is not a member here.
	if rec := do(h, "PUT", url(lake.GroupID, rm.MembershipID, "phone"), jt.Token, body(0, true)); rec.Code != 404 {
		t.Fatalf("member of another group: %d", rec.Code)
	}
	// Robin sees it as managed and cannot change it.
	rec = do(h, "GET", "/v1/groups/"+cedar.GroupID+"/home?surface=phone&mode=standard", rt.Token, nil)
	var got HomeLayout
	json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != 200 || !got.Managed || len(got.Items) != 1 {
		t.Fatalf("managed read: %d %s", rec.Code, rec.Body.String())
	}
	own := map[string]any{"baseVersion": got.Version, "columns": 4, "pageRows": 4, "items": []map[string]any{}}
	if rec := do(h, "PUT", "/v1/groups/"+cedar.GroupID+"/home?surface=phone&mode=standard", rt.Token, own); rec.Code != 403 {
		t.Fatalf("locked member save: %d", rec.Code)
	}
	// Locks are per surface: the tablet Home is still Robin's own.
	if rec := do(h, "PUT", "/v1/groups/"+cedar.GroupID+"/home?surface=tablet&mode=standard", rt.Token, map[string]any{"baseVersion": 0, "columns": 6, "pageRows": 5, "items": []map[string]any{}}); rec.Code != 200 {
		t.Fatalf("unlocked surface: %d %s", rec.Code, rec.Body.String())
	}
	// The admin can read it back, then unlock it.
	if rec := do(h, "GET", url(cedar.GroupID, rm.MembershipID, "phone"), jt.Token, nil); rec.Code != 200 {
		t.Fatalf("admin read: %d", rec.Code)
	}
	if rec := do(h, "GET", url(cedar.GroupID, rm.MembershipID, "phone"), rt.Token, nil); rec.Code != 403 {
		t.Fatalf("member reading as admin: %d", rec.Code)
	}
	if rec := do(h, "PUT", url(cedar.GroupID, rm.MembershipID, "phone"), jt.Token, body(int(got.Version), false)); rec.Code != 200 {
		t.Fatalf("unlock: %d %s", rec.Code, rec.Body.String())
	}
	own["baseVersion"] = got.Version + 1
	if rec := do(h, "PUT", "/v1/groups/"+cedar.GroupID+"/home?surface=phone&mode=standard", rt.Token, own); rec.Code != 200 {
		t.Fatalf("after unlock: %d %s", rec.Code, rec.Body.String())
	}
	// Every save left a history row naming who made it.
	var n int
	db.QueryRow(`SELECT COUNT(*) FROM home_layout_history WHERE membership_id = ? AND saved_by = ?`, rm.MembershipID, cedar.MembershipID).Scan(&n)
	if n != 2 {
		t.Fatalf("expected two admin saves in the history, found %d", n)
	}
}

// Page names: set on save, kept when a later save leaves them out (so an older
// app cannot wipe them), cleared by an empty list, and bounded.
func TestHomePageNames(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "h.db"))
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
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := tiles.Load()
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Home: &homelayout.Service{DB: db, Tiles: cat}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	u := "/v1/groups/" + cedar.GroupID + "/home?surface=phone&mode=standard"
	items := []map[string]any{{"id": "c1", "tile": "clock", "w": 2, "h": 2, "col": 0, "row": 0}}
	save := func(v int, extra map[string]any) int {
		body := map[string]any{"baseVersion": v, "columns": 4, "pageRows": 4, "items": items}
		for k, x := range extra {
			body[k] = x
		}
		return do(h, "PUT", u, jt.Token, body).Code
	}
	names := func() []string {
		var l HomeLayout
		_ = json.Unmarshal(do(h, "GET", u, jt.Token, nil).Body.Bytes(), &l)
		if l.PageNames == nil {
			return nil
		}
		return *l.PageNames
	}
	if c := save(0, map[string]any{"pageNames": []string{" Today ", "", "Kitchen", " "}}); c != 200 {
		t.Fatalf("save with names: %d", c)
	}
	if got := names(); len(got) != 3 || got[0] != "Today" || got[1] != "" || got[2] != "Kitchen" {
		t.Fatalf("names (trimmed, trailing blanks dropped): %q", got)
	}
	if c := save(1, nil); c != 200 {
		t.Fatalf("save without names: %d", c)
	}
	if got := names(); len(got) != 3 || got[2] != "Kitchen" {
		t.Fatalf("an older app's save wiped the names: %q", got)
	}
	if c := save(2, map[string]any{"pageNames": []string{}}); c != 200 {
		t.Fatalf("clear: %d", c)
	}
	if got := names(); got != nil {
		t.Fatalf("an empty list should clear the names: %q", got)
	}
	long := make([]string, 21)
	if c := save(3, map[string]any{"pageNames": long}); c != 400 {
		t.Fatalf("21 names: %d", c)
	}
	if c := save(3, map[string]any{"pageNames": []string{strings.Repeat("x", 41)}}); c != 400 {
		t.Fatalf("a 41-character name: %d", c)
	}
}

// A starter leaves out a tile whose tool the group has switched off, and puts
// it back once the tool is on.
func TestHomeStartersLeaveOutToolsThatAreOff(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "h.db"))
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
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := tiles.Load()
	wakeOn := false
	home := &homelayout.Service{DB: db, Tiles: cat, ToolOn: func(_ context.Context, group, tool string) (bool, error) {
		return tool == "wake" && wakeOn && group == cedar.GroupID, nil
	}}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Home: home})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	has := func() bool {
		var st HomeStarters
		rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/home/starters", jt.Token, nil)
		_ = json.Unmarshal(rec.Body.Bytes(), &st)
		for _, tpl := range st.Templates {
			for _, x := range tpl.Tiles {
				if x.Tile == "wake_up_clock" {
					return true
				}
			}
		}
		return false
	}
	if has() {
		t.Fatal("a starter placed the Wake Up Clock while the tool is off")
	}
	wakeOn = true
	if !has() {
		t.Fatal("a starter left the Wake Up Clock out while the tool is on")
	}
}

func TestHomeStartersLeaveOutTilesThePersonCannotView(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "h.db"))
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
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := tiles.Load()
	var asked []string
	home := &homelayout.Service{DB: db, Tiles: cat, CanView: func(_ context.Context, _, _, area string) (bool, error) {
		asked = append(asked, area)
		return area != "meals" && area != "tasks", nil
	}}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Home: home})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	var st HomeStarters
	rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/home/starters", jt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	kept := map[string]bool{}
	for _, tpl := range st.Templates {
		for _, x := range tpl.Tiles {
			kept[x.Tile] = true
		}
	}
	for _, gone := range []string{"meals", "routines", "checklists", "shopping", "tasks.mine"} {
		if kept[gone] {
			t.Errorf("a starter placed %s although the person cannot view its area", gone)
		}
	}
	for _, stay := range []string{"clock", "group.summary", "calendar"} {
		if !kept[stay] {
			t.Errorf("a starter left out %s although nothing stops it", stay)
		}
	}
	seen := map[string]int{}
	for _, a := range asked {
		seen[a]++
	}
	for a, n := range seen {
		if a == "groups" || a == "server" || n > 1 {
			t.Errorf("area %q asked %d times", a, n)
		}
	}
}

func TestHomeBadgesFollowMute(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "h.db"))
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
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := tiles.Load()
	muted := false
	home := &homelayout.Service{DB: db, Tiles: cat, Silenced: func(_ context.Context, group, _ string) (bool, error) {
		return muted && group == cedar.GroupID, nil
	}}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Home: home})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	get := func() (int, bool) {
		var b HomeBadges
		rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/home/badges", jt.Token, nil)
		_ = json.Unmarshal(rec.Body.Bytes(), &b)
		return rec.Code, b.Action
	}
	if code, on := get(); code != 200 || !on {
		t.Fatalf("not muted: %d %v", code, on)
	}
	muted = true
	if code, on := get(); code != 200 || on {
		t.Fatalf("muted group still allows action badges: %d %v", code, on)
	}
	if rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/home/badges", "", nil); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
}

func TestHomePageRules(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	ctx := context.Background()
	jules, _ := svc.CreateAccount(ctx, "Jules", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := tiles.Load()
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Home: &homelayout.Service{DB: db, Tiles: cat}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	u := "/v1/groups/" + cedar.GroupID + "/home?surface=phone&mode=standard"
	items := []map[string]any{{"id": "c1", "tile": "clock", "w": 2, "h": 2, "col": 0, "row": 0}}
	save := func(v int, extra map[string]any) int {
		body := map[string]any{"baseVersion": v, "columns": 4, "pageRows": 4, "items": items}
		for k, x := range extra {
			body[k] = x
		}
		return do(h, "PUT", u, jt.Token, body).Code
	}
	rules := func() *HomePageRules {
		var l HomeLayout
		_ = json.Unmarshal(do(h, "GET", u, jt.Token, nil).Body.Bytes(), &l)
		return l.PageRules
	}
	if rules() != nil {
		t.Fatal("a layout starts with no rules, so none run")
	}
	if c := save(0, nil); c != 200 || rules() != nil {
		t.Fatalf("a save with no rules: %d", c)
	}
	school := map[string]any{"mode": "suggest", "rules": []map[string]any{
		{"page": 1, "days": []string{"mon", "tue", "mon"}, "from": "06:30", "to": "08:30"},
		{"page": 2, "kind": "kind_school"},
	}}
	if c := save(1, map[string]any{"pageRules": school}); c != 200 {
		t.Fatalf("save rules: %d", c)
	}
	got := rules()
	if got == nil || got.Mode != "suggest" || len(got.Rules) != 2 || len(*got.Rules[0].Days) != 2 || *got.Rules[0].From != "06:30" || *got.Rules[1].Kind != "kind_school" {
		t.Fatalf("rules read back (days de-duplicated): %+v", got)
	}
	// An older app's save leaves the rules out and cannot wipe them.
	if c := save(2, nil); c != 200 || rules() == nil || len(rules().Rules) != 2 {
		t.Fatalf("an older app's save wiped the rules")
	}
	// Mode automatic is allowed; the rules are checked.
	bad := []map[string]any{
		{"mode": "sometimes", "rules": []any{}},
		{"mode": "suggest", "rules": []map[string]any{{"page": 20, "days": []string{"mon"}}}},
		{"mode": "suggest", "rules": []map[string]any{{"page": 1}}},
		{"mode": "suggest", "rules": []map[string]any{{"page": 1, "days": []string{"funday"}}}},
		{"mode": "suggest", "rules": []map[string]any{{"page": 1, "from": "08:00"}}},
		{"mode": "suggest", "rules": []map[string]any{{"page": 1, "from": "25:00", "to": "26:00"}}},
		{"mode": "suggest", "rules": []map[string]any{{"page": 1, "kind": "has space"}}},
	}
	for i, b := range bad {
		if c := save(3, map[string]any{"pageRules": b}); c != 400 {
			t.Fatalf("bad rules %d: %d", i, c)
		}
	}
	tooMany := make([]map[string]any, 21)
	for i := range tooMany {
		tooMany[i] = map[string]any{"page": 0, "days": []string{"sat"}}
	}
	if c := save(3, map[string]any{"pageRules": map[string]any{"mode": "automatic", "rules": tooMany}}); c != 400 {
		t.Fatalf("21 rules: %d", c)
	}
	// Off with no rules clears them.
	if c := save(3, map[string]any{"pageRules": map[string]any{"mode": "off", "rules": []any{}}}); c != 200 || rules() != nil {
		t.Fatalf("off and empty should clear: %d %+v", c, rules())
	}
	// Off with rules keeps the rules but runs nothing.
	if c := save(4, map[string]any{"pageRules": map[string]any{"mode": "off", "rules": []map[string]any{{"page": 0, "days": []string{"sun"}}}}}); c != 200 || rules() == nil || rules().Mode != "off" || len(rules().Rules) != 1 {
		t.Fatalf("off with rules: %d", c)
	}
}

// Personal templates and layout offers: structure only, private to their owner or recipient, and an offer changes
// nothing for its recipient until they answer.
func TestHomeShareAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	ctx := context.Background()
	jules, _ := svc.CreateAccount(ctx, "Jules", pw)
	robin, _ := svc.CreateAccount(ctx, "Robin", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
	rm, err := gs.Accept(ctx, robin.ID, inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	cat, _ := tiles.Load()
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Home: &homelayout.Service{DB: db, Tiles: cat}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/home"
	pkg := map[string]any{"format": "famlogic-home-layout", "version": 1, "columns": 4, "pageRows": 6, "pages": []any{map[string]any{"name": "Morning", "items": []any{
		map[string]any{"tile": "clock", "w": 2, "h": 1, "col": 0, "row": 0},
		map[string]any{"tile": "note", "w": 2, "h": 1, "col": 0, "row": 1, "settings": map[string]any{"text": "Pin is 1234"}},
	}}}}
	if rec := do(h, "GET", g+"/templates", "", nil); rec.Code != 401 {
		t.Fatalf("%d", rec.Code)
	}
	rec := do(h, "POST", g+"/templates", jt.Token, map[string]any{"name": "Weekday", "package": pkg})
	var sum HomeShareSummary
	_ = json.Unmarshal(rec.Body.Bytes(), &sum)
	if rec.Code != 201 || sum.Pages != 1 || sum.Tiles != 2 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = do(h, "GET", g+"/templates/"+sum.Id, jt.Token, nil)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "1234") {
		t.Fatalf("a private note's words were kept: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", g+"/templates/"+sum.Id, rt.Token, nil); rec.Code != 404 {
		t.Fatalf("someone else read my template: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/templates", jt.Token, map[string]any{"name": "Bad", "package": map[string]any{"format": "nope", "version": 1, "columns": 4, "pageRows": 6, "pages": []any{}}}); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}

	// An offer to Robin changes nothing until Robin answers.
	rec = do(h, "POST", g+"/offers", jt.Token, map[string]any{"to": rm.MembershipID, "name": "School week", "package": pkg})
	var offer HomeShareSummary
	_ = json.Unmarshal(rec.Body.Bytes(), &offer)
	if rec.Code != 201 || offer.State == nil || *offer.State != "pending" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/offers", jt.Token, map[string]any{"to": cedar.MembershipID, "name": "Self", "package": pkg}); rec.Code != 403 {
		t.Fatalf("to myself: %d", rec.Code)
	}
	var in HomeShareList
	rec = do(h, "GET", g+"/offers", rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &in)
	if rec.Code != 200 || len(in.Items) != 1 || in.Items[0].FromName == nil || *in.Items[0].FromName != "Jules" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", g+"/offers?box=sideways", rt.Token, nil); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "GET", g+"?surface=phone&mode=standard", rt.Token, nil); rec.Code != 404 {
		t.Fatalf("Robin's own Home changed: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/offers/"+offer.Id, rt.Token, nil); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "POST", g+"/offers/"+offer.Id+"/answer", jt.Token, map[string]any{"action": "accept"}); rec.Code != 403 {
		t.Fatalf("the sender accepted: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/offers/"+offer.Id+"/answer", rt.Token, map[string]any{"action": "maybe"}); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "POST", g+"/offers/"+offer.Id+"/answer", rt.Token, map[string]any{"action": "decline"}); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "POST", g+"/offers/"+offer.Id+"/answer", rt.Token, map[string]any{"action": "accept"}); rec.Code != 409 {
		t.Fatalf("answered twice: %d", rec.Code)
	}
	var out HomeShareList
	rec = do(h, "GET", g+"/offers?box=out", jt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Items) != 1 || out.Items[0].State == nil || *out.Items[0].State != "declined" {
		t.Fatalf("%s", rec.Body)
	}
	if rec := do(h, "DELETE", g+"/templates/"+sum.Id, jt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
}
