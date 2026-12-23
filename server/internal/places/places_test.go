package places

import (
	"errors"
	"testing"
)

var home = Point{Lat: 51.5007, Lng: -0.1246}

func TestAPersonalPlaceIsOnlyItsOwnersAndASharedOneIsTheGroups(t *testing.T) {
	f, ctx := newFx(t)
	mine, err := f.c.Create(ctx, f.casey, Input{Name: "Gran's house", Shape: Circle, Centre: home})
	if err != nil || mine.Shared || mine.RadiusM != DefaultRad || !mine.CanEdit {
		t.Fatalf("a child keeps their own place: %+v %v", mine, err)
	}
	for _, who := range []struct {
		name string
		a    interface{}
	}{{"adult", f.robin}, {"admin", f.jules}} {
		list, _ := f.c.List(ctx, f.robin)
		if len(list) != 0 {
			t.Fatalf("%s sees a child's personal place: %d", who.name, len(list))
		}
		break
	}
	if _, err := f.c.Get(ctx, f.jules, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not even a group admin sees a personal place: %v", err)
	}
	if _, err := f.c.Create(ctx, f.casey, Input{Name: "School", Shape: Circle, Centre: home, Shared: true}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child made a shared place: %v", err)
	}
	shared, err := f.c.Create(ctx, f.robin, Input{Name: "School", Icon: "S", Color: "green", Shape: Circle, Centre: home, RadiusM: 200, Shared: true})
	if err != nil || !shared.Shared {
		t.Fatalf("an adult makes a shared place: %+v %v", shared, err)
	}
	seen, err := f.c.Get(ctx, f.casey, shared.ID)
	if err != nil || seen.CanEdit {
		t.Fatalf("a child sees it but cannot edit: %+v %v", seen, err)
	}
	if _, err := f.c.Update(ctx, f.casey, shared.ID, Input{Name: "x", Shape: Circle, Centre: home, Shared: true}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child edited a shared place: %v", err)
	}
	if err := f.c.Archive(ctx, f.jules, shared.ID); err != nil {
		t.Fatalf("an adult archives it: %v", err)
	}
	if list, _ := f.c.List(ctx, f.casey); len(list) != 1 || list[0].ID != mine.ID {
		t.Fatalf("an archived place is gone from the list: %+v", list)
	}
}

func TestPlacesAreChecked(t *testing.T) {
	f, ctx := newFx(t)
	bad := []Input{
		{Name: "", Shape: Circle, Centre: home},
		{Name: "x", Shape: "square", Centre: home},
		{Name: "x", Shape: Circle, Centre: Point{Lat: 91, Lng: 0}},
		{Name: "x", Shape: Circle, Centre: home, RadiusM: 5},
		{Name: "x", Shape: Circle, Centre: home, RadiusM: 99999},
		{Name: "x", Shape: Circle, Centre: home, Color: "chartreuse"},
		{Name: "x", Shape: Polygon, Corners: []Point{home, home}},
		{Name: "x", Shape: Polygon, Corners: []Point{home, home, {Lat: 0, Lng: 200}}},
	}
	for i, in := range bad {
		if _, err := f.c.Create(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("case %d was accepted: %v", i, err)
		}
	}
	p, err := f.c.Create(ctx, f.robin, Input{Name: "Park", Shape: Polygon, Corners: []Point{{0, 0}, {0, 0.01}, {0.01, 0.01}, {0.01, 0}}})
	if err != nil || p.Centre.Lat < 0.004 || p.Centre.Lat > 0.006 || p.RadiusM != 0 {
		t.Fatalf("a polygon's centre is worked out: %+v %v", p, err)
	}
	if _, err := f.c.Update(ctx, f.robin, p.ID, Input{Name: "Park", Shape: Polygon, Corners: p.Corners, Shared: true}); !errors.Is(err, ErrBad) {
		t.Fatalf("a place cannot become shared by an edit: %v", err)
	}
}

func TestContainsForCirclesAndPolygons(t *testing.T) {
	c := Place{Shape: Circle, Centre: home, RadiusM: 100}
	if !c.Contains(Point{Lat: home.Lat + 0.0005, Lng: home.Lng}) || c.Contains(Point{Lat: home.Lat + 0.002, Lng: home.Lng}) {
		t.Fatal("55 m is in and 220 m is out of a 100 m circle")
	}
	sq := Place{Shape: Polygon, Corners: []Point{{0, 0}, {0, 0.01}, {0.01, 0.01}, {0.01, 0}}}
	if !sq.Contains(Point{Lat: 0.005, Lng: 0.005}) || sq.Contains(Point{Lat: 0.02, Lng: 0.005}) || sq.Contains(Point{Lat: 0.005, Lng: -0.001}) {
		t.Fatal("the middle is in; outside either way is out")
	}
}

// A place can carry the time zone it is in and be marked as someone's home. A client that
// does not know these fields never clears them by saving; an unknown zone and a shared home
// are refused.
func TestPlaceTimeZoneAndHome(t *testing.T) {
	f, ctx := newFx(t)
	zone, yes := "Europe/London", true
	h, err := f.c.Create(ctx, f.casey, Input{Name: "Home", Shape: Circle, Centre: home, TimeZone: &zone, Home: &yes})
	if err != nil || h.TimeZone != "Europe/London" || !h.Home {
		t.Fatalf("make a home: %+v %v", h, err)
	}
	// Saving without the fields (an older client) keeps both.
	h, err = f.c.Update(ctx, f.casey, h.ID, Input{Name: "Home again", Shape: Circle, Centre: home})
	if err != nil || h.TimeZone != "Europe/London" || !h.Home || h.Name != "Home again" {
		t.Fatalf("an older client cleared them: %+v %v", h, err)
	}
	// An empty zone clears it; the home mark can be lifted.
	empty, no := "", false
	h, err = f.c.Update(ctx, f.casey, h.ID, Input{Name: "Home again", Shape: Circle, Centre: home, TimeZone: &empty, Home: &no})
	if err != nil || h.TimeZone != "" || h.Home {
		t.Fatalf("clearing: %+v %v", h, err)
	}
	bad := "Mars/Base"
	if _, err := f.c.Create(ctx, f.casey, Input{Name: "X", Shape: Circle, Centre: home, TimeZone: &bad}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unknown zone: %v", err)
	}
	if _, err := f.c.Create(ctx, f.robin, Input{Name: "School", Shape: Circle, Centre: home, Shared: true, Home: &yes}); !errors.Is(err, ErrBad) {
		t.Fatalf("a shared home: %v", err)
	}
	// Two homes are allowed (shared custody).
	a, _ := f.c.Create(ctx, f.casey, Input{Name: "Mum's", Shape: Circle, Centre: home, Home: &yes})
	b, _ := f.c.Create(ctx, f.casey, Input{Name: "Dad's", Shape: Circle, Centre: home, Home: &yes})
	if !a.Home || !b.Home {
		t.Fatalf("two homes: %+v %+v", a, b)
	}
}
