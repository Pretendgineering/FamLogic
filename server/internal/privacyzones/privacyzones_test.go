package privacyzones

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/thereabouts"
)

// Test points are built from small offsets so no real place appears in the repository.
const baseLat, baseLng = 10.0, 20.0

func at(dLat float64) thereabouts.Position {
	return thereabouts.Position{Lat: baseLat + dLat, Lng: baseLng, AccuracyM: 10}
}

func share(f *fx, t *testing.T, precision string) {
	t.Helper()
	ctx := t.Context()
	if _, err := f.loc.SetSettings(ctx, f.casey, thereabouts.Settings{Enabled: true, Audience: thereabouts.Selected, Viewers: []string{f.robinMem}, Precision: precision, Mode: thereabouts.Indefinite, History: true, HistoryViewers: []string{f.robinMem}}); err != nil {
		t.Fatal(err)
	}
}

func TestHiddenZoneShowsNothingAndKeepsNothingAndNamesNoZone(t *testing.T) {
	f, ctx := newFx(t)
	share(f, t, thereabouts.Exact)
	if _, err := f.c.Create(ctx, f.casey, Input{Name: "Gran's house", Lat: baseLat, Lng: baseLng, RadiusM: 200, Mode: thereabouts.ZoneHidden}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.loc.Report(ctx, f.casey, at(0.0005)); err != nil { // about 55 m from the centre
		t.Fatal(err)
	}
	people, _ := f.loc.People(ctx, f.robin)
	if len(people) != 1 || people[0].Position != nil || people[0].At != "" || people[0].Status != "" || people[0].State != thereabouts.Unavailable {
		t.Fatalf("inside a hidden zone the reader sees an ordinary no-reading: %+v", people)
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM location_positions`).Scan(&n)
	var h int
	f.db.QueryRow(`SELECT COUNT(*) FROM location_history`).Scan(&h)
	if n != 0 || h != 0 {
		t.Fatalf("nothing is kept inside it: position %d history %d", n, h)
	}
	*f.now = f.now.Add(time.Minute)
	if _, err := f.loc.Report(ctx, f.casey, at(0.01)); err != nil { // about 1.1 km away
		t.Fatal(err)
	}
	people, _ = f.loc.People(ctx, f.robin)
	if len(people) != 1 || people[0].Position == nil || people[0].State != thereabouts.Live {
		t.Fatalf("outside it, ordinary sharing resumes: %+v", people)
	}
	if h2, _ := f.loc.History(ctx, f.robin, f.caseyMem, f.now.Format("2006-01-02")); len(h2) != 1 {
		t.Fatalf("history holds only the point outside the zone: %+v", h2)
	}
}

func TestStatusZoneShowsOnlyTheWordsAndTheStrictestOverlapWins(t *testing.T) {
	f, ctx := newFx(t)
	share(f, t, thereabouts.Exact)
	f.c.Create(ctx, f.casey, Input{Name: "School", Lat: baseLat, Lng: baseLng, RadiusM: 300, Mode: thereabouts.ZoneStatus, Status: "At school"})
	f.loc.Report(ctx, f.casey, at(0))
	people, _ := f.loc.People(ctx, f.robin)
	if len(people) != 1 || people[0].Status != "At school" || people[0].Position != nil || people[0].State != thereabouts.Live {
		t.Fatalf("only the words: %+v", people)
	}
	f.c.Create(ctx, f.casey, Input{Name: "Inner", Lat: baseLat, Lng: baseLng, RadiusM: 50, Mode: thereabouts.ZoneHidden})
	people, _ = f.loc.People(ctx, f.robin)
	if len(people) != 1 || people[0].Status != "" || people[0].Position != nil || people[0].State != thereabouts.Unavailable {
		t.Fatalf("overlapping zones take the most restrictive: %+v", people)
	}
}

func TestCoarserZoneNeverMakesSharingMoreExact(t *testing.T) {
	f, ctx := newFx(t)
	share(f, t, thereabouts.Approximate)
	f.c.Create(ctx, f.casey, Input{Name: "Park", Lat: baseLat, Lng: baseLng, RadiusM: 300, Mode: thereabouts.ZoneCity})
	f.loc.Report(ctx, f.casey, at(0))
	people, _ := f.loc.People(ctx, f.robin)
	if len(people) != 1 || people[0].Position == nil || people[0].Position.Precision != thereabouts.City {
		t.Fatalf("city inside the zone: %+v", people)
	}
	f2, ctx2 := newFx(t)
	share(f2, t, thereabouts.City)
	f2.c.Create(ctx2, f2.casey, Input{Name: "Park", Lat: baseLat, Lng: baseLng, RadiusM: 300, Mode: thereabouts.ZoneApproximate})
	f2.loc.Report(ctx2, f2.casey, at(0))
	people, _ = f2.loc.People(ctx2, f2.robin)
	if len(people) != 1 || people[0].Position.Precision != thereabouts.City {
		t.Fatalf("a zone only narrows, a city sharer stays city: %+v", people)
	}
}

func TestZonesArePrivateTemporaryAndChecked(t *testing.T) {
	f, ctx := newFx(t)
	z, err := f.c.Create(ctx, f.casey, Input{Name: "Surprise shop", Lat: baseLat, Lng: baseLng, RadiusM: 100, Mode: thereabouts.ZoneHidden, Until: f.now.Add(time.Hour).Format(time.RFC3339)})
	if err != nil {
		t.Fatal(err)
	}
	if l, _ := f.c.List(ctx, f.robin); len(l) != 0 {
		t.Fatal("nobody sees another person's zones")
	}
	if err := f.c.Remove(ctx, f.robin, z.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("only the owner removes it: %v", err)
	}
	if r, _ := f.c.Restrict(ctx, f.group, f.caseyMem, baseLat, baseLng); r.Mode != thereabouts.ZoneHidden {
		t.Fatal("active for the hour")
	}
	*f.now = f.now.Add(2 * time.Hour)
	if r, _ := f.c.Restrict(ctx, f.group, f.caseyMem, baseLat, baseLng); r.Mode != "" {
		t.Fatal("a temporary zone ends by itself")
	}
	var sealed []byte
	f.db.QueryRow(`SELECT sealed FROM privacy_zones WHERE id = ?`, z.ID).Scan(&sealed)
	if len(sealed) == 0 || string(sealed) == "" || contains(sealed, "Surprise") {
		t.Fatal("the name is sealed at rest")
	}
	for name, in := range map[string]Input{
		"no name":      {Lat: baseLat, Lng: baseLng, RadiusM: 100, Mode: thereabouts.ZoneHidden},
		"tiny":         {Name: "x", Lat: baseLat, Lng: baseLng, RadiusM: 5, Mode: thereabouts.ZoneHidden},
		"status empty": {Name: "x", Lat: baseLat, Lng: baseLng, RadiusM: 100, Mode: thereabouts.ZoneStatus},
		"bad mode":     {Name: "x", Lat: baseLat, Lng: baseLng, RadiusM: 100, Mode: "exact"},
		"past":         {Name: "x", Lat: baseLat, Lng: baseLng, RadiusM: 100, Mode: thereabouts.ZoneHidden, Until: f.now.Add(-time.Hour).Format(time.RFC3339)},
	} {
		if _, err := f.c.Create(ctx, f.casey, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func contains(b []byte, s string) bool {
	return len(s) > 0 && len(b) >= len(s) && string(b) != "" && indexOf(string(b), s) >= 0
}

func indexOf(h, n string) int {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return i
		}
	}
	return -1
}

func TestPreviewSaysWhatPeopleWouldSee(t *testing.T) {
	f, ctx := newFx(t)
	f.c.Create(ctx, f.casey, Input{Name: "Gym", Lat: baseLat, Lng: baseLng, RadiusM: 100, Mode: thereabouts.ZoneStatus, Status: "At the gym"})
	got, _ := f.c.Preview(ctx, f.casey, baseLat, baseLng, thereabouts.Exact)
	if got != "Only the words: At the gym" {
		t.Fatal(got)
	}
	got, _ = f.c.Preview(ctx, f.casey, baseLat+1, baseLng, thereabouts.Approximate)
	if got != "A rough area (about 1 km)." {
		t.Fatal(got)
	}
}

type nearRecorder struct{ calls int }

func (n *nearRecorder) Near(_ context.Context, _ records.Actor, _ string, _ places.Point) error {
	n.calls++
	return nil
}

func TestNearlyThereFollowsTheSameZoneRulesAsSharing(t *testing.T) {
	f, ctx := newFx(t)
	rec := &nearRecorder{}
	f.loc.Near = rec
	f.c.Create(ctx, f.casey, Input{Name: "Gran's house", Lat: baseLat, Lng: baseLng, RadiusM: 200, Mode: thereabouts.ZoneHidden})
	f.loc.Report(ctx, f.casey, at(0.0005)) // inside a hidden zone, not sharing at all
	if rec.calls != 0 {
		t.Fatal("inside a hidden zone nothing about being close is worked out")
	}
	f.c.Create(ctx, f.casey, Input{Name: "Gym", Lat: baseLat + 0.1, Lng: baseLng, RadiusM: 200, Mode: thereabouts.ZoneCity})
	f.loc.Report(ctx, f.casey, at(0.1))
	if rec.calls != 0 {
		t.Fatal("any restricting zone, even city only, holds it back")
	}
	f.loc.Report(ctx, f.casey, at(0.05))
	if rec.calls != 1 {
		t.Fatalf("outside every zone it is worked out, with sharing off: %d", rec.calls)
	}
}
