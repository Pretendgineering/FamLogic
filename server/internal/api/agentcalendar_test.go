package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/agents"
	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// A key given calendar Read sees what its maker sees on the calendar, over HTTP and over MCP, and nothing else:
// not another person's private calendar, not a write, not a route that never opted in.
func TestAgentKeysOnTheCalendar(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "t.db"))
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
	as := &agents.Service{DB: db, Allow: agents.Allow(allow)}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Tasks: &tasks.Service{DB: db, Records: rs, Allow: allow},
		Calendar: &calendar.Service{DB: db, Records: rs}, Agents: as, AgentAuth: as, MCP: as})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID
	keys := g + "/agent-credentials"
	expires := time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)

	makeCal := func(tok, name, change string) Calendar {
		var c Calendar
		rec := do(h, "POST", g+"/calendars", tok, map[string]any{"name": name, "changeId": change})
		if rec.Code != 201 {
			t.Fatalf("calendar %s: %d %s", name, rec.Code, rec.Body.String())
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &c)
		return c
	}
	addEvent := func(tok, cal, title, change string, everyone bool) {
		body := map[string]any{"calendarId": cal, "title": title, "start": "2026-12-26T10:00:00", "end": "2026-12-26T11:00:00", "zone": "UTC", "changeId": change}
		if everyone {
			body["audience"] = map[string]any{"kind": "everyone"}
		}
		if rec := do(h, "POST", g+"/events", tok, body); rec.Code != 201 {
			t.Fatalf("event %s: %d %s", title, rec.Code, rec.Body.String())
		}
	}
	jc := makeCal(jt.Token, "Jules", "c1")
	addEvent(jt.Token, jc.Id, "Doctor", "e1", false)
	rc := makeCal(rt.Token, "Robin", "c2")
	addEvent(rt.Token, rc.Id, "Picnic", "e2", true)

	mk := func(grants ...map[string]string) string {
		rec := do(h, "POST", keys, rt.Token, map[string]any{"name": "Helper", "grants": grants, "expiresAt": expires})
		var made AgentCredentialCreated
		_ = json.Unmarshal(rec.Body.Bytes(), &made)
		if rec.Code != 201 {
			t.Fatalf("make: %d %s", rec.Code, rec.Body.String())
		}
		return made.Secret
	}
	calKey := mk(map[string]string{"area": "calendar", "action": "view"})
	taskKey := mk(map[string]string{"area": "tasks", "action": "view"})
	window := "?from=2026-12-25T00:00:00Z&to=2026-12-28T00:00:00Z"

	// HTTP: the key sees the maker's calendar view and never Jules's private event.
	rec := do(h, "GET", g+"/calendar/occurrences"+window, calKey, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Picnic") || strings.Contains(rec.Body.String(), "Doctor") {
		t.Fatalf("a key on occurrences: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "GET", g+"/calendars", calKey, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Robin") || strings.Contains(rec.Body.String(), "\"Jules\"") {
		t.Fatalf("a key on the calendar list: %d %s", rec.Code, rec.Body.String())
	}
	// A key without the grant gets nothing; a key never writes or reaches a route that did not opt in.
	if rec := do(h, "GET", g+"/calendar/occurrences"+window, taskKey, nil); rec.Code != 403 {
		t.Fatalf("a key without the calendar grant: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/events", calKey, map[string]any{"calendarId": rc.Id, "title": "x", "start": "2026-12-26T10:00:00", "zone": "UTC", "changeId": "e9"}); rec.Code != 401 {
		t.Fatalf("a key creating an event: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/calendars/"+rc.Id+"/sharing", calKey, nil); rec.Code != 401 {
		t.Fatalf("a key on sharing: %d", rec.Code)
	}

	// MCP: the same two reads, listed only for a key that holds the grant.
	rpc := func(token, method string, params any) map[string]any {
		rec := do(h, "POST", "/v1/mcp", token, map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	names := func(token string) string {
		var ns []string
		if res, _ := rpc(token, "tools/list", nil)["result"].(map[string]any); res != nil {
			for _, x := range res["tools"].([]any) {
				ns = append(ns, x.(map[string]any)["name"].(string))
			}
		}
		return strings.Join(ns, ",")
	}
	if got := names(calKey); got != "list_calendars,list_events" {
		t.Fatalf("tools for a calendar key: %q", got)
	}
	if got := names(taskKey); got != "list_tasks,get_task" {
		t.Fatalf("a task key must not be offered calendar tools: %q", got)
	}
	text := func(out map[string]any) (string, bool) {
		res, _ := out["result"].(map[string]any)
		if res == nil {
			return "", true
		}
		c := res["content"].([]any)[0].(map[string]any)["text"].(string)
		return c, res["isError"] == true
	}
	body, bad := text(rpc(calKey, "tools/call", map[string]any{"name": "list_events", "arguments": map[string]any{"from": "2026-12-25T00:00:00Z", "to": "2026-12-28T00:00:00Z"}}))
	if bad || !strings.Contains(body, "Picnic") || strings.Contains(body, "Doctor") {
		t.Fatalf("list_events: %v %s", bad, body)
	}
	if body, bad := text(rpc(calKey, "tools/call", map[string]any{"name": "list_calendars", "arguments": map[string]any{}})); bad || strings.Contains(body, "Jules") {
		t.Fatalf("list_calendars: %v %s", bad, body)
	}
	if body, bad := text(rpc(calKey, "tools/call", map[string]any{"name": "list_events", "arguments": map[string]any{"from": "yesterday", "to": "tomorrow"}})); !bad || !strings.Contains(body, "from and to") {
		t.Fatalf("a bad window: %v %s", bad, body)
	}
	if _, bad := text(rpc(calKey, "tools/call", map[string]any{"name": "list_events", "arguments": map[string]any{"from": "2020-01-01T00:00:00Z", "to": "2026-12-28T00:00:00Z"}})); !bad {
		t.Fatalf("a window of years was accepted")
	}
	if _, bad := text(rpc(taskKey, "tools/call", map[string]any{"name": "list_events", "arguments": map[string]any{"from": "2026-12-25T00:00:00Z", "to": "2026-12-28T00:00:00Z"}})); !bad {
		t.Fatalf("a task key reached a calendar tool")
	}

}
