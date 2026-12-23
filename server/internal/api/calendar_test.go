package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestCalendarAPI(t *testing.T) {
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
	casey, _ := svc.CreateAccount(ctx, "Casey", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	ps := policy.NewService(db, cat, time.Now)
	mem := map[string]string{}
	for _, who := range []struct{ id, name, preset string }{{robin.ID, "Robin", "adult"}, {casey.ID, "Casey", "younger_child"}} {
		inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
		m, err := gs.Accept(ctx, who.id, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		mem[who.name] = m.MembershipID
		if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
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
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Calendar: &calendar.Service{DB: db, Records: rs}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }

	if rec := do(h, "GET", g+"/calendars", "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	var mine Calendar
	rec := do(h, "POST", g+"/calendars", rt.Token, map[string]any{"name": "Robin", "changeId": "c1"})
	read(rec.Body.Bytes(), &mine)
	if rec.Code != 201 || !mine.Private || string(mine.Color) != "blue" {
		t.Fatalf("create calendar: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/calendars", rt.Token, map[string]any{"name": "x", "color": "#ff0000", "changeId": "c2"}); rec.Code != 400 {
		t.Fatalf("a colour value must be refused: %d", rec.Code)
	}
	var cals CalendarList
	rec = do(h, "GET", g+"/calendars", jt.Token, nil)
	read(rec.Body.Bytes(), &cals)
	if rec.Code != 200 || len(cals.Calendars) != 0 {
		t.Fatalf("a private calendar leaked: %s", rec.Body.String())
	}
	if rec := do(h, "GET", g+"/calendars/"+mine.Id, jt.Token, nil); rec.Code != 404 {
		t.Fatalf("private calendar by id: %d", rec.Code)
	}
	// Events: one private, one shared with Jules from the private calendar, one repeating.
	mk := func(tok string, body map[string]any) (CalendarEvent, int) {
		var e CalendarEvent
		rec := do(h, "POST", g+"/events", tok, body)
		read(rec.Body.Bytes(), &e)
		return e, rec.Code
	}
	priv, code := mk(rt.Token, map[string]any{"calendarId": mine.Id, "title": "Therapy", "start": "2026-12-22T10:00:00", "end": "2026-12-22T11:00:00", "zone": "Europe/London", "changeId": "e1"})
	if code != 201 || !priv.Private {
		t.Fatalf("private event: %d", code)
	}
	one, code := mk(rt.Token, map[string]any{"calendarId": mine.Id, "title": "Dentist", "start": "2026-12-23T09:00:00", "zone": "Europe/London", "changeId": "e2",
		"audience": map[string]any{"kind": "selected", "ids": []string{mem["Robin"], jt.AccountID}}})
	_ = one
	if code != 400 {
		t.Fatalf("an audience that names a stranger must be refused: %d", code)
	}
	one, code = mk(rt.Token, map[string]any{"calendarId": mine.Id, "title": "Dentist", "start": "2026-12-23T09:00:00", "zone": "Europe/London", "changeId": "e3",
		"audience": map[string]any{"kind": "everyone"}})
	if code != 201 || one.Private {
		t.Fatalf("shared event: %d", code)
	}
	if _, code := mk(rt.Token, map[string]any{"title": "No place", "start": "2026-12-23T09:00:00", "zone": "UTC", "changeId": "e4"}); code != 400 {
		t.Fatalf("an event without a calendar: %d", code)
	}
	rep, code := mk(rt.Token, map[string]any{"calendarId": mine.Id, "title": "Choir", "start": "2026-12-21T19:00:00", "end": "2026-12-21T20:00:00", "zone": "UTC", "rule": "FREQ=WEEKLY;COUNT=4", "changeId": "e5",
		"audience": map[string]any{"kind": "everyone"}})
	if code != 201 {
		t.Fatalf("repeating: %d", code)
	}
	occ := func(tok string) CalendarOccurrences {
		var o CalendarOccurrences
		rec := do(h, "GET", g+"/calendar/occurrences?from=2026-12-20T00:00:00Z&to=2027-02-01T00:00:00Z", tok, nil)
		read(rec.Body.Bytes(), &o)
		if rec.Code != 200 {
			t.Fatalf("occurrences: %d %s", rec.Code, rec.Body.String())
		}
		return o
	}
	if o := occ(jt.Token); len(o.Occurrences) != 5 { // Dentist + 4 choirs, not Therapy
		t.Fatalf("jules sees %d", len(o.Occurrences))
	}
	if o := occ(rt.Token); len(o.Occurrences) != 6 {
		t.Fatalf("robin sees %d", len(o.Occurrences))
	}
	if rec := do(h, "GET", g+"/calendar/occurrences?from=2026-12-20T00:00:00Z&to=2028-12-20T00:00:00Z", rt.Token, nil); rec.Code != 400 {
		t.Fatalf("huge window: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/calendar/occurrences?from=yesterday&to=today", rt.Token, nil); rec.Code != 400 {
		t.Fatalf("bad window: %d", rec.Code)
	}
	// Edit scopes.
	var edit CalendarEventEdit
	rec = do(h, "PATCH", g+"/events/"+rep.Id, rt.Token, map[string]any{"scope": "occurrence", "occurrenceKey": "2026-12-28T19:00:00", "cancel": true, "baseRevision": rep.Revision, "changeId": "x1"})
	read(rec.Body.Bytes(), &edit)
	if rec.Code != 200 || !edit.Event.Overrides["2026-12-28T19:00:00"].Cancelled {
		t.Fatalf("cancel one: %d %s", rec.Code, rec.Body.String())
	}
	if o := occ(jt.Token); len(o.Occurrences) != 4 {
		t.Fatalf("after cancel: %d", len(o.Occurrences))
	}
	rec = do(h, "PATCH", g+"/events/"+rep.Id, rt.Token, map[string]any{"scope": "following", "occurrenceKey": "2027-01-04T19:00:00", "title": "Choir (new room)", "baseRevision": edit.Event.Revision, "changeId": "x2"})
	var split CalendarEventEdit
	read(rec.Body.Bytes(), &split)
	if rec.Code != 200 || split.NewEvent == nil || split.NewEvent.Uid == split.Event.Uid || split.NewEvent.SplitFrom != rep.Id {
		t.Fatalf("split: %d %s", rec.Code, rec.Body.String())
	}
	var im CalendarImpact
	rec = do(h, "POST", g+"/events/"+split.Event.Id+"/impact", rt.Token, map[string]any{"scope": "series", "baseRevision": 1, "changeId": "p1", "rule": "FREQ=WEEKLY;BYDAY=TU", "start": "2026-12-22T19:00:00", "end": "2026-12-22T20:00:00"})
	read(rec.Body.Bytes(), &im)
	if rec.Code != 200 || len(im.Dropped) != 1 {
		t.Fatalf("impact: %d %s", rec.Code, rec.Body.String())
	}
	for name, body := range map[string]map[string]any{
		"bad scope":         {"scope": "everything", "baseRevision": 1, "changeId": "z1"},
		"occurrence no key": {"scope": "occurrence", "baseRevision": 1, "changeId": "z2"},
		"cancel and reset":  {"scope": "occurrence", "occurrenceKey": "2027-01-04T19:00:00", "cancel": true, "reset": true, "baseRevision": 1, "changeId": "z3"},
		"not a series date": {"scope": "occurrence", "occurrenceKey": "2027-01-05T19:00:00", "cancel": true, "baseRevision": 1, "changeId": "z4"},
	} {
		if rec := do(h, "PATCH", g+"/events/"+split.NewEvent.Id, rt.Token, body); rec.Code != 400 {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	if rec := do(h, "PATCH", g+"/events/"+split.NewEvent.Id, ct.Token, map[string]any{"scope": "series", "title": "mine", "baseRevision": 1, "changeId": "z5"}); rec.Code != 403 && rec.Code != 404 {
		t.Fatalf("a child edited an event: %d", rec.Code)
	}
	// Layers follow the member.
	var lay CalendarLayers
	rec = do(h, "PUT", g+"/calendar/layers", rt.Token, map[string]any{"hidden": []string{mine.Id}})
	read(rec.Body.Bytes(), &lay)
	if rec.Code != 200 || len(lay.Hidden) != 1 {
		t.Fatalf("hide: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "GET", g+"/calendar/layers", jt.Token, nil)
	read(rec.Body.Bytes(), &lay)
	if len(lay.Hidden) != 0 {
		t.Fatalf("jules inherited robin's choice: %s", rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/calendar/layers", jt.Token, map[string]any{"hidden": []string{mine.Id}}); rec.Code != 400 {
		t.Fatalf("hiding a private calendar of someone else: %d", rec.Code)
	}
	// Delete and restore.
	if rec := do(h, "DELETE", g+"/events/"+one.Id, rt.Token, nil); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/events/"+one.Id, rt.Token, nil); rec.Code != 404 {
		t.Fatalf("deleted event readable: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/events/"+one.Id+"/restore", rt.Token, nil); rec.Code != 204 {
		t.Fatalf("restore: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/events/"+one.Id, jt.Token, nil); rec.Code != 200 {
		t.Fatalf("shared event: %d", rec.Code)
	}
}
