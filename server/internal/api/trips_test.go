package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
	"github.com/pretendgineering/famlogic/server/internal/trips"
)

func TestTripsAPI(t *testing.T) {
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
	mem := map[string]string{"Jules": cedar.MembershipID}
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
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	master, _ := crypto.NewKey()
	kr, _ := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	ts := &trips.Service{Records: rs, Allow: allow}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Trips: ts})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt1, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/trips"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	if rec := do(h, "GET", g, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "POST", g, ct.Token, map[string]any{"name": "Park", "changeId": "t0"}); rec.Code != 403 {
		t.Fatalf("a young child planned a trip: %d", rec.Code)
	}
	var tr Trip
	rec := do(h, "POST", g, rt1.Token, map[string]any{"name": "Lake weekend", "start": "2027-02-12", "end": "2027-02-14", "guests": []string{"Aunt Wren"}, "changeId": "t1"})
	read(rec.Body.Bytes(), &tr)
	if rec.Code != 201 || tr.Id == "" || tr.Audience.Kind != "selected" {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/"+tr.Id+"/stops", rt1.Token, map[string]any{"kind": "lodging", "title": "Cabin", "day": "2027-02-12", "changeId": "s1"}); rec.Code != 201 {
		t.Fatalf("stop: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/"+tr.Id+"/stops", rt1.Token, map[string]any{"kind": "lodging", "title": "Far", "day": "2028-02-12", "changeId": "s2"}); rec.Code != 400 {
		t.Fatalf("a day outside the trip: %d", rec.Code)
	}
	// Jules is an admin adult but not on the trip, so cannot see it until it is widened.
	if rec := do(h, "GET", g+"/"+tr.Id, jt.Token, nil); rec.Code != 404 {
		t.Fatalf("a non-traveler read the trip: %d", rec.Code)
	}
	var list TripList
	rec = do(h, "GET", g, jt.Token, nil)
	read(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Trips) != 0 {
		t.Fatalf("a non-traveler lists the trip: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/"+tr.Id+"/audience", jt.Token, map[string]any{"audience": map[string]any{"kind": "everyone"}}); rec.Code != 404 {
		t.Fatalf("a non-traveler widened the trip: %d", rec.Code)
	}
	if rec := do(h, "PUT", g+"/"+tr.Id+"/audience", rt1.Token, map[string]any{"audience": map[string]any{"kind": "everyone"}}); rec.Code != 200 {
		t.Fatalf("widen: %d %s", rec.Code, rec.Body.String())
	}
	var stops TripStopList
	rec = do(h, "GET", g+"/"+tr.Id+"/stops", jt.Token, nil)
	read(rec.Body.Bytes(), &stops)
	if rec.Code != 200 || len(stops.Stops) != 1 || stops.Stops[0].Title != "Cabin" {
		t.Fatalf("itinerary after widening: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/"+tr.Id+"/stop-order", rt1.Token, map[string]any{"stops": []map[string]any{{"id": stops.Stops[0].Id, "day": "2027-02-13"}}}); rec.Code != 200 {
		t.Fatalf("reorder: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/"+tr.Id+"/stop-order", rt1.Token, map[string]any{"stops": []map[string]any{}}); rec.Code != 400 {
		t.Fatalf("an empty order: %d", rec.Code)
	}
	var pk TripPackingList
	rec = do(h, "GET", g+"/"+tr.Id+"/packing", rt1.Token, nil)
	read(rec.Body.Bytes(), &pk)
	if rec.Code != 200 || len(pk.Lists) != 0 {
		t.Fatalf("packing: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/"+tr.Id+"/calendar", rt1.Token, map[string]any{"calendarId": "c", "zone": "Europe/London"}); rec.Code != 404 {
		t.Fatalf("the calendar link is off in this build: %d", rec.Code)
	}
	var bk TripBooking
	rec = do(h, "POST", g+"/"+tr.Id+"/bookings", rt1.Token, map[string]any{"kind": "lodging", "title": "Cabin", "reference": "CONF-77", "expires": "2027-05-01", "changeId": "b1"})
	read(rec.Body.Bytes(), &bk)
	if rec.Code != 201 || bk.Reference != "CONF-77" || bk.Expires == nil || *bk.Expires != "2027-05-01" {
		t.Fatalf("booking: %d %s", rec.Code, rec.Body.String())
	}
	// The trip is shared with everyone by now, and Jules still reads no booking.
	var bl TripBookingList
	rec = do(h, "GET", g+"/"+tr.Id+"/bookings", jt.Token, nil)
	read(rec.Body.Bytes(), &bl)
	if rec.Code != 200 || len(bl.Bookings) != 0 || strings.Contains(rec.Body.String(), "CONF-77") {
		t.Fatalf("a booking leaked: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/"+tr.Id+"/booking-readers", jt.Token, map[string]any{"readers": []string{}}); rec.Code != 403 {
		t.Fatalf("a non-maker picked readers: %d", rec.Code)
	}
	// Reusing a trip: the stops move to the new dates, no booking comes across, and someone who sees no trips cannot copy one.
	var cp Trip
	rec = do(h, "POST", g+"/"+tr.Id+"/copy", jt.Token, map[string]any{"name": "Lake again", "start": "2028-02-11", "end": "2028-02-13", "changeId": "c1"})
	read(rec.Body.Bytes(), &cp)
	if rec.Code != 201 || cp.Id == "" || cp.Id == tr.Id || cp.Audience.Kind != "selected" {
		t.Fatalf("copy: %d %s", rec.Code, rec.Body.String())
	}
	var cs TripStopList
	rec = do(h, "GET", g+"/"+cp.Id+"/stops", jt.Token, nil)
	read(rec.Body.Bytes(), &cs)
	if rec.Code != 200 || len(cs.Stops) != 1 || cs.Stops[0].Title != "Cabin" || cs.Stops[0].Day != "2028-02-12" {
		t.Fatalf("copied itinerary: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/"+tr.Id+"/copy", ct.Token, map[string]any{"name": "No", "changeId": "c2"}); rec.Code != 404 {
		t.Fatalf("a young child, who sees no trips, copied one: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/nope/copy", jt.Token, map[string]any{"name": "No", "changeId": "c3"}); rec.Code != 404 {
		t.Fatalf("copy of a trip that is not there: %d", rec.Code)
	}
	if rec := do(h, "PATCH", g+"/"+tr.Id, rt1.Token, map[string]any{"baseRevision": tr.Revision, "changeId": "e1", "name": "Lake trip"}); rec.Code != 200 {
		t.Fatalf("edit: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", g+"/"+tr.Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("remove: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/"+tr.Id, rt1.Token, nil); rec.Code != 404 {
		t.Fatalf("a removed trip reads: %d", rec.Code)
	}
}
