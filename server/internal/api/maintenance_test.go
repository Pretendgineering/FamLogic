package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/maintenance"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// QA-MAINT over HTTP: an adult logs a service with a cost; a child sees the
// service and never an amount, in the detail or anywhere else.
func TestMaintenanceAPI(t *testing.T) {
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
	ctx := context.Background()
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	jules, _ := svc.CreateAccount(ctx, "Jules", pw)
	robin, _ := svc.CreateAccount(ctx, "Robin", pw)
	casey, _ := svc.CreateAccount(ctx, "Casey", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	pol := policy.NewService(db, cat, time.Now)
	for _, who := range []struct{ id, name, preset string }{{robin.ID, "Robin", "adult"}, {casey.ID, "Casey", "younger_child"}} {
		inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
		m, err := gs.Accept(ctx, who.id, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := pol.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	master, _ := crypto.NewKey()
	kr, _ := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := pol.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	calSvc := &calendar.Service{DB: db, Records: rs}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Changes: rs, Calendar: calSvc, Maintenance: &maintenance.Service{Records: rs, Allow: allow, Events: testBinEvents{calSvc}}})
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	base := "/v1/groups/" + cedar.GroupID + "/maintenance/assets"

	if rec := do(h, "GET", base, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "POST", base, ct.Token, map[string]any{"kind": "vehicle", "name": "Wagon", "changeId": "a0"}); rec.Code != 403 {
		t.Fatalf("child create: %d", rec.Code)
	}
	var car MaintenanceAsset
	rec := do(h, "POST", base, rt.Token, map[string]any{"kind": "vehicle", "name": "Cedar wagon", "meters": []map[string]any{{"name": "Odometer", "unit": "km"}}, "changeId": "a1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &car)
	if rec.Code != 201 || len(car.Meters) != 1 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base, rt.Token, map[string]any{"kind": "boat-ish", "name": "x", "changeId": "a2"}); rec.Code != 400 {
		t.Fatalf("bad kind: %d", rec.Code)
	}
	rec = do(h, "POST", base+"/"+car.Id+"/services", rt.Token, map[string]any{"title": "New tyres", "meter": car.Meters[0].Id, "reading": 42000,
		"cost": map[string]any{"cents": 62000, "currency": "USD", "kind": "actual"}, "changeId": "s1"})
	if rec.Code != 201 || !strings.Contains(rec.Body.String(), "62000") {
		t.Fatalf("service: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base+"/"+car.Id+"/readings", rt.Token, map[string]any{"meter": car.Meters[0].Id, "value": 10, "changeId": "m1"}); rec.Code != 400 {
		t.Fatalf("lower reading: %d", rec.Code)
	}
	// The adult sees the amount; the child sees the service and no amount at all.
	rec = do(h, "GET", base+"/"+car.Id, rt.Token, nil)
	var d MaintenanceAssetDetail
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if rec.Code != 200 || len(d.History) != 1 || !d.Spend.Visible || d.Spend.ByCurrency["USD"] != 62000 {
		t.Fatalf("adult detail: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "GET", base+"/"+car.Id, ct.Token, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "New tyres") || strings.Contains(rec.Body.String(), "62000") || strings.Contains(rec.Body.String(), "USD") {
		t.Fatalf("child detail leaks a cost: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &d)
	if d.Spend.Visible {
		t.Fatalf("child sees spend: %+v", d.Spend)
	}
	// Home care: ticking a feature over HTTP plans its jobs once.
	var house MaintenanceAsset
	rec = do(h, "POST", base, rt.Token, map[string]any{"kind": "home", "name": "Cedar house", "changeId": "h1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &house)
	for i, id := range []string{"c1", "c2"} {
		_ = i
		rec = do(h, "PUT", base+"/"+house.Id+"/home-features/gutters", rt.Token, map[string]any{"ticked": true, "changeId": id})
		if rec.Code != 200 {
			t.Fatalf("tick: %d %s", rec.Code, rec.Body.String())
		}
	}
	var fl HomeFeatureList
	_ = json.Unmarshal(rec.Body.Bytes(), &fl)
	ticked := 0
	for _, f := range fl.Features {
		if f.Ticked {
			ticked++
		}
	}
	if ticked != 1 {
		t.Fatalf("ticked = %d", ticked)
	}
	_ = json.Unmarshal(do(h, "GET", base+"/"+house.Id, rt.Token, nil).Body.Bytes(), &d)
	if len(d.Rules) != 1 {
		t.Fatalf("rules = %d, want 1 series", len(d.Rules))
	}
	// What is due across assets, in one read.
	var due MaintenanceDueList
	if rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/maintenance/due", ct.Token, nil); rec.Code != 200 {
		t.Fatalf("due: %d %s", rec.Code, rec.Body.String())
	} else {
		_ = json.Unmarshal(rec.Body.Bytes(), &due)
	}
	if rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/maintenance/due", "", nil); rec.Code != 401 {
		t.Fatalf("due without sign-in: %d", rec.Code)
	}
	// A schedule change over HTTP: a child may not, an adult may, and it never rewrites the past.
	first := d.Rules[0]
	chg := base + "/" + house.Id + "/rules/" + first.Id + "/change"
	if rec := do(h, "POST", chg, ct.Token, map[string]any{"baseRevision": first.Revision, "everyDays": 90, "effectiveFrom": "2999-01-01", "changeId": "k0"}); rec.Code != 403 {
		t.Fatalf("child changes a schedule: %d", rec.Code)
	}
	if rec := do(h, "POST", chg, rt.Token, map[string]any{"baseRevision": first.Revision, "everyDays": 90, "effectiveFrom": "2001-01-01", "changeId": "k1"}); rec.Code != 400 {
		t.Fatalf("change in the past: %d", rec.Code)
	}
	var nr MaintenanceRule
	rec = do(h, "POST", chg, rt.Token, map[string]any{"baseRevision": first.Revision, "everyDays": 90, "effectiveFrom": "2999-01-01", "changeId": "k2"})
	_ = json.Unmarshal(rec.Body.Bytes(), &nr)
	if rec.Code != 201 || nr.Replaces != first.Id || nr.EffectiveFrom != "2999-01-01" {
		t.Fatalf("change: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", chg, rt.Token, map[string]any{"baseRevision": first.Revision + 1, "everyDays": 60, "effectiveFrom": "2999-06-01", "changeId": "k3"}); rec.Code != 409 {
		t.Fatalf("change of an ended schedule: %d", rec.Code)
	}
	// A seasonal range rides on a schedule change: both ends or neither, kept on a later change, cleared with both empty.
	chg2 := base + "/" + house.Id + "/rules/" + nr.Id + "/change"
	if rec := do(h, "POST", chg2, rt.Token, map[string]any{"baseRevision": nr.Revision, "everyDays": 90, "effectiveFrom": "2999-06-01", "seasonFrom": "10-01", "changeId": "k4"}); rec.Code != 400 {
		t.Fatalf("one end of a season: %d", rec.Code)
	}
	var sr MaintenanceRule
	rec = do(h, "POST", chg2, rt.Token, map[string]any{"baseRevision": nr.Revision, "everyDays": 90, "effectiveFrom": "2999-06-01", "seasonFrom": "10-01", "seasonTo": "11-30", "changeId": "k5"})
	_ = json.Unmarshal(rec.Body.Bytes(), &sr)
	if rec.Code != 201 || sr.SeasonFrom == nil || *sr.SeasonFrom != "10-01" || *sr.SeasonTo != "11-30" {
		t.Fatalf("season set: %d %s", rec.Code, rec.Body.String())
	}
	var kept MaintenanceRule
	rec = do(h, "POST", base+"/"+house.Id+"/rules/"+sr.Id+"/change", rt.Token, map[string]any{"baseRevision": sr.Revision, "everyDays": 60, "effectiveFrom": "2999-09-01", "changeId": "k6"})
	_ = json.Unmarshal(rec.Body.Bytes(), &kept)
	if rec.Code != 201 || kept.SeasonFrom == nil || *kept.SeasonFrom != "10-01" {
		t.Fatalf("season kept: %d %s", rec.Code, rec.Body.String())
	}
	var cleared MaintenanceRule
	rec = do(h, "POST", base+"/"+house.Id+"/rules/"+kept.Id+"/change", rt.Token, map[string]any{"baseRevision": kept.Revision, "everyDays": 60, "effectiveFrom": "2999-12-01", "seasonFrom": "", "seasonTo": "", "changeId": "k7"})
	_ = json.Unmarshal(rec.Body.Bytes(), &cleared)
	if rec.Code != 201 || cleared.SeasonFrom != nil {
		t.Fatalf("season cleared: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", base+"/"+house.Id+"/home-features/gutters", ct.Token, map[string]any{"ticked": false, "changeId": "c3"}); rec.Code != 403 {
		t.Fatalf("child unticks: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/"+car.Id+"/home-features/gutters", rt.Token, map[string]any{"ticked": true, "changeId": "c4"}); rec.Code != 400 {
		t.Fatalf("home care on a car: %d", rec.Code)
	}
	// Renewals over HTTP: add, list, renew with history.
	var rn MaintenanceRenewal
	rec = do(h, "POST", base+"/"+car.Id+"/renewals", rt.Token, map[string]any{"kind": "insurance", "title": "Car insurance", "expires": "2027-03-31", "changeId": "n1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &rn)
	if rec.Code != 201 || rn.LeadDays != 30 {
		t.Fatalf("renewal: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base+"/"+car.Id+"/renewals", ct.Token, map[string]any{"kind": "insurance", "title": "x", "expires": "2027-03-31", "changeId": "n2"}); rec.Code != 403 {
		t.Fatalf("child adds: %d", rec.Code)
	}
	rec = do(h, "PUT", base+"/"+car.Id+"/renewals/"+rn.Id+"/renew", rt.Token, map[string]any{"baseRevision": rn.Revision, "expires": "2028-03-31", "changeId": "n3"})
	_ = json.Unmarshal(rec.Body.Bytes(), &rn)
	if rec.Code != 200 || rn.Expires != "2028-03-31" || len(rn.History) != 1 {
		t.Fatalf("renew: %d %s", rec.Code, rec.Body.String())
	}
	// Documents over HTTP: a link, a receipt hidden from the child, search.
	var doc MaintenanceDocument
	rec = do(h, "POST", base+"/"+car.Id+"/documents", rt.Token, map[string]any{"title": "Owner manual", "category": "manual", "tags": []string{"Tyres"}, "url": "https://cars.example/manual", "alsoFor": []string{house.Id}, "changeId": "d1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &doc)
	if rec.Code != 201 || len(doc.Assets) != 2 || doc.Receipt {
		t.Fatalf("document: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base+"/"+car.Id+"/documents", rt.Token, map[string]any{"title": "Bad", "url": "javascript:alert(1)", "changeId": "d2"}); rec.Code != 400 {
		t.Fatalf("script link: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/"+car.Id+"/documents", ct.Token, map[string]any{"title": "x", "url": "https://x.example", "changeId": "d3"}); rec.Code != 403 {
		t.Fatalf("child adds a document: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/"+car.Id+"/documents", rt.Token, map[string]any{"title": "Tyre receipt", "category": "receipt", "url": "https://shop.example/r/9", "changeId": "d4"}); rec.Code != 201 {
		t.Fatalf("receipt: %d %s", rec.Code, rec.Body.String())
	}
	var dl MaintenanceDocumentList
	_ = json.Unmarshal(do(h, "GET", base+"/"+car.Id+"/documents", rt.Token, nil).Body.Bytes(), &dl)
	if len(dl.Documents) != 2 {
		t.Fatalf("adult sees %d documents", len(dl.Documents))
	}
	rec = do(h, "GET", base+"/"+car.Id+"/documents?q=tyres", ct.Token, nil)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "Tyre receipt") || !strings.Contains(rec.Body.String(), "Owner manual") {
		t.Fatalf("child documents: %d %s", rec.Code, rec.Body.String())
	}
	// The library lists every asset's documents once each, and a child never sees a receipt in it.
	lib := "/v1/groups/" + cedar.GroupID + "/maintenance/documents"
	var all MaintenanceDocumentList
	_ = json.Unmarshal(do(h, "GET", lib, rt.Token, nil).Body.Bytes(), &all)
	if len(all.Documents) != 2 {
		t.Fatalf("library for an adult: %d", len(all.Documents))
	}
	if rec := do(h, "GET", lib+"?q=tyres", ct.Token, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "Tyre receipt") || !strings.Contains(rec.Body.String(), "Owner manual") {
		t.Fatalf("library for a child: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "PUT", base+"/"+car.Id+"/documents/"+doc.Id+"/link", rt.Token, map[string]any{"baseRevision": doc.Revision, "changeId": "d5"})
	if rec.Code != 200 {
		t.Fatalf("link again: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", base+"/"+car.Id+"/documents/"+doc.Id, ct.Token, nil); rec.Code != 403 {
		t.Fatalf("child removes: %d", rec.Code)
	}
	if rec := do(h, "DELETE", base+"/"+car.Id+"/documents/"+doc.Id, rt.Token, nil); rec.Code != 204 {
		t.Fatalf("remove: %d", rec.Code)
	}
	_ = json.Unmarshal(do(h, "GET", base+"/"+car.Id+"/documents", rt.Token, nil).Body.Bytes(), &dl)
	if len(dl.Documents) != 1 {
		t.Fatalf("after removing: %d", len(dl.Documents))
	}
	// Vehicle card over HTTP: the adult keeps it, the child sees nothing.
	var vc VehicleCard
	rec = do(h, "PUT", base+"/"+car.Id+"/card", rt.Token, map[string]any{"baseRevision": 0, "changeId": "k1", "fields": []map[string]any{
		{"id": "", "label": "Plate", "value": "CDR 123", "sensitive": false, "onCard": true, "onSheet": true},
		{"id": "", "label": "VIN", "value": "1HGBH41JXMN109186", "sensitive": true, "onCard": false, "onSheet": false}}})
	_ = json.Unmarshal(rec.Body.Bytes(), &vc)
	if rec.Code != 200 || len(vc.Fields) != 2 || vc.Revision != 1 {
		t.Fatalf("save card: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", base+"/"+house.Id+"/card", rt.Token, map[string]any{"baseRevision": 0, "changeId": "k2", "fields": []map[string]any{}}); rec.Code != 400 {
		t.Fatalf("card for a house: %d", rec.Code)
	}
	rec = do(h, "GET", base+"/"+car.Id+"/card", ct.Token, nil)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "CDR 123") || strings.Contains(rec.Body.String(), "1HGBH") {
		t.Fatalf("child sees the card: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", base+"/"+car.Id+"/card", ct.Token, map[string]any{"baseRevision": 1, "changeId": "k3", "fields": []map[string]any{}}); rec.Code != 404 {
		t.Fatalf("child saves card (cannot even see it): %d", rec.Code)
	}
	// Fuel over HTTP: log fills, see economy, the child sees nothing.
	odo := car.Meters[0].Id
	fill := func(tok, date string, reading, qty float64, full bool, cid string) int {
		return do(h, "POST", base+"/"+car.Id+"/fuel", tok, map[string]any{"date": date, "meter": odo, "reading": reading, "quantity": qty, "unit": "l", "totalCents": 5000, "currency": "USD", "full": full, "changeId": cid}).Code
	}
	if c := fill(rt.Token, "2026-12-01", 50000, 40, true, "f1"); c != 201 {
		t.Fatalf("first fill: %d", c)
	}
	if c := fill(rt.Token, "2026-12-10", 50500, 40, true, "f2"); c != 201 {
		t.Fatalf("second fill: %d", c)
	}
	if c := fill(rt.Token, "2026-12-11", 40000, 10, true, "f3"); c != 400 {
		t.Fatalf("lower reading: %d", c)
	}
	if c := fill(ct.Token, "2026-12-12", 50600, 10, false, "f4"); c != 403 {
		t.Fatalf("child logs: %d", c)
	}
	var fuel FuelLog
	rec = do(h, "GET", base+"/"+car.Id+"/fuel", rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &fuel)
	if rec.Code != 200 || len(fuel.Fills) != 2 || len(fuel.Intervals) != 1 || fuel.Intervals[0].Rate < 7.99 || fuel.Intervals[0].Rate > 8.01 {
		t.Fatalf("fuel log: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", base+"/"+car.Id+"/fuel/"+fuel.Fills[1].Id, ct.Token, nil); rec.Code != 403 && rec.Code != 404 {
		t.Fatalf("child removes a fill: %d", rec.Code)
	}
	if rec := do(h, "DELETE", base+"/"+car.Id+"/fuel/"+fuel.Fills[1].Id, rt.Token, nil); rec.Code != 204 {
		t.Fatalf("remove fill: %d", rec.Code)
	}
	_ = json.Unmarshal(do(h, "GET", base+"/"+car.Id+"/fuel", rt.Token, nil).Body.Bytes(), &fuel)
	if len(fuel.Fills) != 1 || len(fuel.Intervals) != 0 {
		t.Fatalf("after removing a fill: %+v", fuel)
	}
	if rec := do(h, "GET", base+"/"+car.Id+"/fuel", ct.Token, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "5000") {
		t.Fatalf("child sees fuel: %d %s", rec.Code, rec.Body.String())
	}
	// Collection days over HTTP: a repeating entry on a real calendar, then taken off.
	rec = do(h, "POST", "/v1/groups/"+cedar.GroupID+"/calendars", rt.Token, map[string]any{"name": "Home", "changeId": "bc1"})
	var cal Calendar
	_ = json.Unmarshal(rec.Body.Bytes(), &cal)
	if rec.Code != 201 {
		t.Fatalf("calendar: %d %s", rec.Code, rec.Body.String())
	}
	var bd BinDay
	rec = do(h, "POST", base+"/"+house.Id+"/bin-days", rt.Token, map[string]any{"name": "Trash", "start": "2026-12-22", "everyWeeks": 2, "calendar": cal.Id, "zone": "Europe/London", "reminderMinutes": 720, "changeId": "bd1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &bd)
	if rec.Code != 201 || bd.Event == "" || bd.EveryWeeks != 2 {
		t.Fatalf("bin day: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/events/"+bd.Event, rt.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "INTERVAL=2") || !strings.Contains(rec.Body.String(), "Trash collection") {
		t.Fatalf("calendar entry: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base+"/"+house.Id+"/bin-days", ct.Token, map[string]any{"name": "x", "start": "2026-12-22", "calendar": cal.Id, "zone": "Europe/London", "changeId": "bd2"}); rec.Code != 403 {
		t.Fatalf("child adds a bin day: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/"+house.Id+"/bin-days", rt.Token, map[string]any{"name": "Trash", "start": "soon", "calendar": cal.Id, "zone": "Europe/London", "changeId": "bd3"}); rec.Code != 400 {
		t.Fatalf("bad date: %d", rec.Code)
	}
	var bl BinDayList
	_ = json.Unmarshal(do(h, "GET", base+"/"+house.Id+"/bin-days", ct.Token, nil).Body.Bytes(), &bl)
	if len(bl.BinDays) != 1 {
		t.Fatalf("child sees %d bin days", len(bl.BinDays))
	}
	if rec := do(h, "PUT", base+"/"+house.Id+"/bin-days/"+bd.Id+"/retire", rt.Token, map[string]any{"baseRevision": bd.Revision, "changeId": "bd4"}); rec.Code != 204 {
		t.Fatalf("retire: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/events/"+bd.Event, rt.Token, nil); rec.Code != 404 {
		t.Fatalf("calendar entry kept: %d", rec.Code)
	}
}

// testBinEvents is the same adapter the server uses, so this test goes through the real calendar.
type testBinEvents struct{ c *calendar.Service }

func (b testBinEvents) MakeEvent(ctx context.Context, a records.Actor, calendarID, title, notes, start, zone, rule string, reminders []int, changeID string) (string, error) {
	ev, err := b.c.CreateEvent(ctx, a, calendar.EventInput{CalendarID: calendarID, Title: title, Notes: notes, Start: start, Zone: zone, Rule: rule, Reminders: reminders, ChangeID: changeID})
	return ev.ID, err
}

func (b testBinEvents) RemoveEvent(ctx context.Context, a records.Actor, id string) error {
	return b.c.DeleteEvent(ctx, a, id)
}
