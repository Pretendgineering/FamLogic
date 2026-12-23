package journeys

import (
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/places"
)

// Test points use small offsets from an unrealistic origin so no real place appears here.
const baseLat, baseLng = 10.0, 20.0

func TestNearlyThereTellsOnlyEtaRecipientsOnceAndNeverCarriesAPosition(t *testing.T) {
	f, ctx := newFx(t)
	pl, err := f.pl.Create(ctx, f.jules, places.Input{Name: "School", Shape: places.Circle, Centre: places.Point{Lat: baseLat, Lng: baseLng}, RadiusM: 100, Shared: true})
	if err != nil {
		t.Fatal(err)
	}
	j, err := f.c.Start(ctx, f.jules, Input{PlaceID: pl.ID, Minutes: 20, ProximityM: 500, Recipients: []RecipientInput{
		{Member: f.robinMem, Departure: true, ETA: true},
		{Member: f.patMem, Departure: true},
	}})
	if err != nil || j.ProximityM != 500 || j.NearAt != "" {
		t.Fatalf("start: %v %+v", err, j)
	}
	f.sent = nil
	far := places.Point{Lat: baseLat + 0.01, Lng: baseLng} // about 1.1 km from the centre
	if err := f.c.Near(ctx, f.jules, f.julesMem, far); err != nil || len(f.sent) != 0 {
		t.Fatalf("too far to say anything: %v %v", err, f.sent)
	}
	edge := places.Point{Lat: baseLat + 0.0055, Lng: baseLng} // about 610 m from the centre, 510 m from the edge
	f.c.Near(ctx, f.jules, f.julesMem, edge)
	if len(f.sent) != 0 {
		t.Fatalf("just outside the distance from the edge: %v", f.sent)
	}
	inside := places.Point{Lat: baseLat + 0.005, Lng: baseLng} // about 555 m from the centre, 455 m from the edge
	if err := f.c.Near(ctx, f.jules, f.julesMem, inside); err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 1 || f.sent[0].account != "acc_robin" {
		t.Fatalf("only the person with the ETA grant is told: %v", f.sent)
	}
	f.c.Near(ctx, f.jules, f.julesMem, inside)
	f.c.Near(ctx, f.jules, f.julesMem, places.Point{Lat: baseLat, Lng: baseLng})
	if len(f.sent) != 1 {
		t.Fatalf("told once only: %v", f.sent)
	}
	robin, _ := f.c.Incoming(ctx, f.robin)
	if len(robin) != 1 || robin[0].NearAt == "" {
		t.Fatalf("robin sees that they are close: %+v", robin)
	}
	pat, _ := f.c.Incoming(ctx, f.pat)
	if len(pat) != 1 || pat[0].NearAt != "" {
		t.Fatalf("pat has no ETA grant so learns nothing: %+v", pat)
	}
}

func TestNearlyThereNeedsASavedPlaceAndAValidDistanceAndAnActiveJourney(t *testing.T) {
	f, ctx := newFx(t)
	for name, in := range map[string]Input{
		"no place":  {Destination: "Soccer", ProximityM: 500},
		"too small": {PlaceID: "x", ProximityM: 10},
	} {
		in.Recipients = []RecipientInput{{Member: f.robinMem, ETA: true}}
		if _, err := f.c.Start(ctx, f.jules, in); err == nil {
			t.Fatalf("%s: should be refused", name)
		}
	}
	pl, _ := f.pl.Create(ctx, f.jules, places.Input{Name: "School", Shape: places.Circle, Centre: places.Point{Lat: baseLat, Lng: baseLng}, RadiusM: 100, Shared: true})
	if _, err := f.c.Start(ctx, f.jules, Input{PlaceID: pl.ID, ProximityM: 6000, Recipients: []RecipientInput{{Member: f.robinMem, ETA: true}}}); !errors.Is(err, ErrBad) {
		t.Fatalf("too large: %v", err)
	}
	j, _ := f.c.Start(ctx, f.jules, Input{PlaceID: pl.ID, ProximityM: 300, Recipients: []RecipientInput{{Member: f.robinMem, ETA: true}}})
	f.c.Arrive(ctx, f.jules, j.ID)
	f.sent = nil
	f.c.Near(ctx, f.jules, f.julesMem, places.Point{Lat: baseLat, Lng: baseLng})
	if len(f.sent) != 0 {
		t.Fatalf("an ended journey says nothing: %v", f.sent)
	}
}
