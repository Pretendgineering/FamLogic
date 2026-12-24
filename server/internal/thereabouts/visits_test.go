package thereabouts

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

type fakePlaces struct{ list []places.Place }

func (p fakePlaces) List(context.Context, records.Actor) ([]places.Place, error) { return p.list, nil }

type fakeZone struct{ mode string }

func (z fakeZone) Restrict(context.Context, string, string, float64, float64) (Restriction, error) {
	return Restriction{Mode: z.mode}, nil
}

var inland = places.Point{Lat: 10.5, Lng: 20.25}

func visitFx(t *testing.T) (*fx, context.Context, string) {
	t.Helper()
	f, ctx := newFx(t)
	if _, err := f.db.Exec(`INSERT INTO places (id, group_id, owner_id, audience, name, shape, lat, lng, radius_m, created_at, updated_at) VALUES ('pl_home', ?, ?, 'group', 'Home', 'circle', 10.5, 20.25, 100, '2026-12-20T00:00:00Z', '2026-12-20T00:00:00Z')`, f.group, f.julesMem); err != nil {
		t.Fatal(err)
	}
	f.c.Places = fakePlaces{[]places.Place{{ID: "pl_home", Name: "Home", Icon: "house"}}}
	return f, ctx, f.now.Format("2006-01-02")
}

func TestStaysAreKeptOnlyWithHistoryOnAndShownToTheRightPeople(t *testing.T) {
	f, ctx, day := visitFx(t)
	set := on(f, f.robinMem)
	set.Precision = Exact
	f.c.SetSettings(ctx, f.casey, set)
	// History is off: nothing is kept.
	f.c.RecordVisit(ctx, f.casey, f.caseyMem, "pl_home", "arrive", inland)
	if v, _ := f.c.Visits(ctx, f.casey, f.caseyMem, day); len(v) != 0 {
		t.Fatalf("history off keeps no stays: %+v", v)
	}
	set.History, set.HistoryViewers = true, []string{f.robinMem}
	f.c.SetSettings(ctx, f.casey, set)
	f.c.RecordVisit(ctx, f.casey, f.caseyMem, "pl_home", "arrive", inland)
	*f.now = f.now.Add(40 * time.Minute)
	f.c.RecordVisit(ctx, f.casey, f.caseyMem, "pl_home", "leave", inland)
	mine, err := f.c.Visits(ctx, f.casey, f.caseyMem, day)
	if err != nil || len(mine) != 1 || mine[0].PlaceName != "Home" || mine[0].Minutes != 40 || mine[0].LeftAt == "" {
		t.Fatalf("the owner sees the stay: %+v %v", mine, err)
	}
	if got, err := f.c.Visits(ctx, f.robin, f.caseyMem, day); err != nil || len(got) != 1 {
		t.Fatalf("a granted viewer of an exact sharer sees it: %+v %v", got, err)
	}
	// Jules has no history grant.
	if _, err := f.c.Visits(ctx, f.jules, f.caseyMem, day); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no grant, no stays: %v", err)
	}
	// An approximate sharer never lets anyone else read named places.
	set.Precision = Approximate
	f.c.SetSettings(ctx, f.casey, set)
	if _, err := f.c.Visits(ctx, f.robin, f.caseyMem, day); !errors.Is(err, ErrNotFound) {
		t.Fatalf("approximate sharing never names places: %v", err)
	}
	if again, _ := f.c.Visits(ctx, f.casey, f.caseyMem, day); len(again) != 1 {
		t.Fatalf("the owner still sees their own: %+v", again)
	}
	// A place the reader cannot see is left out.
	set.Precision = Exact
	f.c.SetSettings(ctx, f.casey, set)
	f.c.Places = fakePlaces{}
	if got, _ := f.c.Visits(ctx, f.robin, f.caseyMem, day); len(got) != 0 {
		t.Fatalf("a place the reader cannot see is not named: %+v", got)
	}
}

func TestNothingIsKeptFromInsideAPrivateZoneAndStaysAreDeletedWithHistory(t *testing.T) {
	f, ctx, day := visitFx(t)
	set := on(f, f.robinMem)
	set.History = true
	f.c.SetSettings(ctx, f.casey, set)
	f.c.Zones = fakeZone{ZoneHidden}
	f.c.RecordVisit(ctx, f.casey, f.caseyMem, "pl_home", "arrive", inland)
	if v, _ := f.c.Visits(ctx, f.casey, f.caseyMem, day); len(v) != 0 {
		t.Fatalf("an arrival inside a hidden zone is not kept: %+v", v)
	}
	// A stay that began outside any zone and ends into one is dropped, so no trace of leaving for it remains.
	f.c.Zones = fakeZone{}
	f.c.RecordVisit(ctx, f.casey, f.caseyMem, "pl_home", "arrive", inland)
	f.c.Zones = fakeZone{ZoneHidden}
	f.c.RecordVisit(ctx, f.casey, f.caseyMem, "pl_home", "leave", inland)
	if v, _ := f.c.Visits(ctx, f.casey, f.caseyMem, day); len(v) != 0 {
		t.Fatalf("leaving into a hidden zone drops the stay: %+v", v)
	}
	f.c.Zones = fakeZone{}
	f.c.RecordVisit(ctx, f.casey, f.caseyMem, "pl_home", "arrive", inland)
	if v, _ := f.c.Visits(ctx, f.casey, f.caseyMem, day); len(v) != 1 || v[0].LeftAt != "" {
		t.Fatalf("an ongoing stay shows without a leaving time: %+v", v)
	}
	if err := f.c.DeleteHistory(ctx, f.casey, ""); err != nil {
		t.Fatal(err)
	}
	if v, _ := f.c.Visits(ctx, f.casey, f.caseyMem, day); len(v) != 0 {
		t.Fatalf("deleting my history deletes my stays: %+v", v)
	}
}

func TestStaysAreKeptNinetyDaysAndNoLonger(t *testing.T) {
	f, ctx, _ := visitFx(t)
	set := on(f)
	set.History = true
	f.c.SetSettings(ctx, f.casey, set)
	f.c.RecordVisit(ctx, f.casey, f.caseyMem, "pl_home", "arrive", inland)
	old := f.now.AddDate(0, 0, -VisitDays).Format("2006-01-02")
	*f.now = f.now.AddDate(0, 0, VisitDays)
	if err := f.c.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	if v, _ := f.c.Visits(ctx, f.casey, f.caseyMem, f.now.AddDate(0, 0, -VisitDays).Format("2006-01-02")); len(v) != 1 {
		t.Fatalf("exactly 90 days old is kept (%s): %+v", old, v)
	}
	*f.now = f.now.Add(25 * time.Hour)
	if err := f.c.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM place_visits`).Scan(&n)
	if n != 0 {
		t.Fatalf("older than 90 days is gone: %d", n)
	}
}
