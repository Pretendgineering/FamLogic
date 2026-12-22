package thereabouts

import (
	"errors"
	"testing"
	"time"
)

var spot = Position{Lat: 51.50074, Lng: -0.12461, AccuracyM: 12}

func on(f *fx, viewers ...string) Settings {
	return Settings{Enabled: true, Audience: Selected, Viewers: viewers, Precision: Approximate, Mode: Indefinite}
}

func TestSharingIsOffUntilTurnedOnAndNothingIsKeptWhileOff(t *testing.T) {
	f, ctx := newFx(t)
	set, err := f.c.Settings(ctx, f.casey)
	if err != nil || set.Enabled || set.Sharing {
		t.Fatalf("joining a group never turns sharing on: %+v %v", set, err)
	}
	kept, err := f.c.Report(ctx, f.casey, spot)
	if err != nil || kept {
		t.Fatalf("a reading while sharing is off is dropped: %v %v", kept, err)
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM location_positions`).Scan(&n)
	if n != 0 {
		t.Fatalf("nothing is stored: %d", n)
	}
	people, _ := f.c.People(ctx, f.robin)
	if len(people) != 0 {
		t.Fatalf("nobody is shown: %+v", people)
	}
}

func TestOnlyTheChosenViewersSeeAndOnlyAtTheChosenPrecision(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.SetSettings(ctx, f.casey, on(f, f.robinMem)); err != nil {
		t.Fatal(err)
	}
	if kept, err := f.c.Report(ctx, f.casey, spot); err != nil || !kept {
		t.Fatalf("a reading while sharing is kept: %v %v", kept, err)
	}
	seen, err := f.c.People(ctx, f.robin)
	if err != nil || len(seen) != 1 || seen[0].MembershipID != f.caseyMem || seen[0].State != Live || seen[0].Position == nil {
		t.Fatalf("the chosen viewer sees Casey live: %+v %v", seen, err)
	}
	p := seen[0].Position
	if p.Precision != Approximate || p.Lat == spot.Lat || p.AccuracyM != 1000 || p.Lat < 51.495 || p.Lat > 51.505 {
		t.Fatalf("approximate is a snapped grid centre, not the exact point: %+v", p)
	}
	if other, _ := f.c.People(ctx, f.jules); len(other) != 0 {
		t.Fatalf("someone not chosen sees nothing, not even a pin without a place: %+v", other)
	}
	v, _ := f.c.Viewers(ctx, f.casey)
	if len(v) != 1 || v[0].MembershipID != f.robinMem || v[0].Precision != Approximate {
		t.Fatalf("Casey can see exactly who sees them: %+v", v)
	}
	var sealed []byte
	f.db.QueryRow(`SELECT sealed FROM location_positions`).Scan(&sealed)
	if len(sealed) == 0 || contains(sealed, "51.500") {
		t.Fatalf("the stored position is sealed")
	}
}

func contains(b []byte, s string) bool {
	for i := 0; i+len(s) <= len(b); i++ {
		if string(b[i:i+len(s)]) == s {
			return true
		}
	}
	return false
}

func TestPrecisionLevelsAndEveryoneAudience(t *testing.T) {
	exact := Blur(spot, Exact)
	if exact.Lat != spot.Lat || exact.AccuracyM != 12 {
		t.Fatalf("exact is exact: %+v", exact)
	}
	city := Blur(spot, City)
	if city.AccuracyM != 10000 || city.Lat != 51.55 || city.Lng != -0.15 {
		t.Fatalf("city-only is an 11 km cell: %+v", city)
	}
	f, ctx := newFx(t)
	s := on(f)
	s.Audience, s.Precision = Everyone, City
	f.c.SetSettings(ctx, f.robin, s)
	f.c.Report(ctx, f.robin, spot)
	for _, who := range []string{"jules", "casey"} {
		a := f.jules
		if who == "casey" {
			a = f.casey
		}
		got, _ := f.c.People(ctx, a)
		if len(got) != 1 || got[0].Position.Precision != City {
			t.Fatalf("%s sees Robin at city level: %+v", who, got)
		}
	}
}

func TestPauseHidesThePositionAndResumeNeedsANewReading(t *testing.T) {
	f, ctx := newFx(t)
	f.c.SetSettings(ctx, f.casey, on(f, f.robinMem))
	f.c.Report(ctx, f.casey, spot)
	if _, err := f.c.Pause(ctx, f.casey, 30); err != nil {
		t.Fatal(err)
	}
	got, _ := f.c.People(ctx, f.robin)
	if len(got) != 1 || got[0].State != Paused || got[0].Position != nil {
		t.Fatalf("paused shows no position: %+v", got)
	}
	if kept, _ := f.c.Report(ctx, f.casey, spot); kept {
		t.Fatal("a reading while paused is dropped")
	}
	*f.now = f.now.Add(31 * time.Minute)
	got, _ = f.c.People(ctx, f.robin)
	if len(got) != 1 || got[0].State != Unavailable || got[0].Position != nil {
		t.Fatalf("after the pause there is no old position to mistake for now: %+v", got)
	}
	if _, err := f.c.Pause(ctx, f.casey, 99999); !errors.Is(err, ErrBad) {
		t.Fatalf("a pause has a limit: %v", err)
	}
}

func TestFreshnessAndATemporaryShareEnding(t *testing.T) {
	f, ctx := newFx(t)
	s := on(f, f.robinMem)
	s.Mode, s.Until = Until, f.now.Add(2*time.Hour).Format(time.RFC3339)
	f.c.SetSettings(ctx, f.casey, s)
	f.c.Report(ctx, f.casey, spot)
	states := []struct {
		after time.Duration
		want  string
	}{{4 * time.Minute, Live}, {30 * time.Minute, Recent}, {90 * time.Minute, Stale}}
	start := *f.now
	for _, st := range states {
		*f.now = start.Add(st.after)
		got, _ := f.c.People(ctx, f.robin)
		if len(got) != 1 || got[0].State != st.want {
			t.Fatalf("after %v want %s: %+v", st.after, st.want, got)
		}
	}
	*f.now = start.Add(3 * time.Hour)
	if got, _ := f.c.People(ctx, f.robin); len(got) != 0 {
		t.Fatalf("a temporary share that ended shows nothing: %+v", got)
	}
	if kept, _ := f.c.Report(ctx, f.casey, spot); kept {
		t.Fatal("and keeps nothing new")
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM location_positions`).Scan(&n)
	if n != 0 {
		t.Fatalf("the old position was deleted when the next reading was refused: %d", n)
	}
}

func TestSettingsAreChecked(t *testing.T) {
	f, ctx := newFx(t)
	bad := []Settings{
		{Enabled: true, Audience: "all", Precision: Exact, Mode: Indefinite},
		{Enabled: true, Audience: Selected, Precision: "street", Mode: Indefinite},
		{Enabled: true, Audience: Selected, Precision: Exact, Mode: Until, Until: "2020-01-01T00:00:00Z"},
		{Enabled: true, Audience: Selected, Precision: Exact, Mode: Indefinite, Viewers: []string{"mem_nobody"}},
	}
	for i, in := range bad {
		if _, err := f.c.SetSettings(ctx, f.casey, in); !errors.Is(err, ErrBad) {
			t.Fatalf("case %d was accepted: %v", i, err)
		}
	}
	if _, err := f.c.Report(ctx, f.casey, Position{Lat: 95}); !errors.Is(err, ErrBad) {
		t.Fatalf("a position is checked: %v", err)
	}
	f.c.SetSettings(ctx, f.casey, on(f, f.robinMem))
	f.c.Report(ctx, f.casey, spot)
	off := on(f, f.robinMem)
	off.Enabled = false
	f.c.SetSettings(ctx, f.casey, off)
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM location_positions`).Scan(&n)
	if n != 0 {
		t.Fatalf("turning sharing off deletes the position: %d", n)
	}
}
