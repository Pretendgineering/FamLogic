package thereabouts

import (
	"errors"
	"github.com/pretendgineering/famlogic/server/internal/ids"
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
	if len(sealed) == 0 || bytesContain(sealed, "51.500") {
		t.Fatalf("the stored position is sealed")
	}
}

func bytesContain(b []byte, s string) bool {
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

func TestHistoryIsOffUntilTurnedOnAndNeedsItsOwnGrant(t *testing.T) {
	f, ctx := newFx(t)
	set := on(f, f.robinMem, f.julesMem)
	f.c.SetSettings(ctx, f.casey, set)
	f.c.Report(ctx, f.casey, spot)
	day := f.now.Format("2006-01-02")
	if _, err := f.c.History(ctx, f.casey, f.caseyMem, day); err != nil {
		t.Fatal(err)
	} else if pts, _ := f.c.History(ctx, f.casey, f.caseyMem, day); len(pts) != 0 {
		t.Fatalf("history is off: nothing is kept: %d", len(pts))
	}
	set.History, set.HistoryViewers = true, []string{f.robinMem}
	if _, err := f.c.SetSettings(ctx, f.casey, set); err != nil {
		t.Fatal(err)
	}
	f.c.Report(ctx, f.casey, spot)
	*f.now = f.now.Add(time.Minute)
	f.c.Report(ctx, f.casey, Position{Lat: 51.51, Lng: -0.13, AccuracyM: 8})
	mine, _ := f.c.History(ctx, f.casey, f.caseyMem, day)
	if len(mine) != 2 || mine[0].Precision != Exact || mine[0].Lat != spot.Lat {
		t.Fatalf("the owner replays their own exactly: %+v", mine)
	}
	got, err := f.c.History(ctx, f.robin, f.caseyMem, day)
	if err != nil || len(got) != 2 || got[0].Precision != Approximate || got[0].Lat == spot.Lat {
		t.Fatalf("a granted viewer replays at the owner's precision: %+v %v", got, err)
	}
	// Jules sees Casey now but has no history grant: the same answer as no history at all.
	if _, err := f.c.History(ctx, f.jules, f.caseyMem, day); !errors.Is(err, ErrNotFound) {
		t.Fatalf("live-only access cannot replay: %v", err)
	}
	if _, err := f.c.History(ctx, f.jules, "mem_nobody", day); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown person is the same answer: %v", err)
	}
	// A grant does not outlive the audience: if Robin is no longer someone Casey shares with, nothing replays.
	set.Viewers = []string{f.julesMem}
	f.c.SetSettings(ctx, f.casey, set)
	if _, err := f.c.History(ctx, f.robin, f.caseyMem, day); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a viewer who no longer sees Casey replays nothing: %v", err)
	}
	if _, err := f.c.History(ctx, f.robin, f.caseyMem, "yesterday"); !errors.Is(err, ErrBad) {
		t.Fatalf("the day is checked: %v", err)
	}
}

func TestHistoryIsThinnedPurgedAndDeletedOnRequest(t *testing.T) {
	f, ctx := newFx(t)
	set := on(f, f.robinMem)
	set.History = true
	f.c.SetSettings(ctx, f.casey, set)
	day := f.now.Format("2006-01-02")
	f.c.Report(ctx, f.casey, spot)
	*f.now = f.now.Add(5 * time.Second)
	f.c.Report(ctx, f.casey, spot) // within 20 seconds: not kept again
	if pts, _ := f.c.History(ctx, f.casey, f.caseyMem, day); len(pts) != 1 {
		t.Fatalf("a reading within 20 seconds adds nothing: %d", len(pts))
	}
	*f.now = f.now.AddDate(0, 0, HistoryDays+1)
	f.c.Report(ctx, f.casey, spot)
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM location_history`).Scan(&n)
	if n != 1 {
		t.Fatalf("points older than 30 days are dropped when a new one is kept: %d", n)
	}
	if err := f.c.DeleteHistory(ctx, f.casey, ""); err != nil {
		t.Fatal(err)
	}
	f.db.QueryRow(`SELECT COUNT(*) FROM location_history`).Scan(&n)
	if n != 0 {
		t.Fatalf("deleting removes it all: %d", n)
	}
	f.c.Report(ctx, f.casey, spot)
	set.History = false
	f.c.SetSettings(ctx, f.casey, set)
	f.db.QueryRow(`SELECT COUNT(*) FROM location_history`).Scan(&n)
	if n != 0 {
		t.Fatalf("turning history off deletes it: %d", n)
	}
}

func TestBatteryIsOffUntilChosenAndFollowsTheLocationAudience(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.SetSettings(ctx, f.casey, on(f, f.robinMem)); err != nil {
		t.Fatal(err)
	}
	pct, charging := 42, true
	reading := Position{Lat: 10.5, Lng: 20.5, AccuracyM: 10, BatteryPercent: &pct, Charging: &charging}
	if _, err := f.c.Report(ctx, f.casey, reading); err != nil {
		t.Fatal(err)
	}
	people, _ := f.c.People(ctx, f.robin)
	if len(people) != 1 || people[0].Battery != nil {
		t.Fatalf("battery is off until the person chooses: %+v", people)
	}
	set := on(f, f.robinMem)
	set.Battery = true
	if got, err := f.c.SetSettings(ctx, f.casey, set); err != nil || !got.Battery {
		t.Fatalf("choosing battery: %v %+v", err, got)
	}
	f.c.Report(ctx, f.casey, reading)
	people, _ = f.c.People(ctx, f.robin)
	if len(people) != 1 || people[0].Battery == nil || people[0].Battery.Percent != 42 || !people[0].Battery.Charging {
		t.Fatalf("the chosen viewer sees it: %+v", people)
	}
	if other, _ := f.c.People(ctx, f.jules); len(other) != 0 {
		t.Fatalf("someone outside the audience sees neither location nor battery: %+v", other)
	}
	bad := 101
	if _, err := f.c.Report(ctx, f.casey, Position{Lat: 10.5, Lng: 20.5, BatteryPercent: &bad}); !errors.Is(err, ErrBad) {
		t.Fatalf("a battery level over 100 is not valid: %v", err)
	}
	set.Battery = false
	f.c.SetSettings(ctx, f.casey, set)
	people, _ = f.c.People(ctx, f.robin)
	if len(people) != 1 || people[0].Battery != nil {
		t.Fatalf("switching it off takes it away at once: %+v", people)
	}
}

func addPoint(f *fx, member string, at time.Time) {
	f.c.DB.Exec(`INSERT INTO location_history (id, membership_id, group_id, sealed, at) VALUES (?, ?, ?, x'00', ?)`, ids.New("lh", at), member, f.group, stamp(at))
}

func countPoints(f *fx, member string) int {
	var n int
	f.c.DB.QueryRow(`SELECT COUNT(*) FROM location_history WHERE membership_id = ?`, member).Scan(&n)
	return n
}

func TestPurgeDeletesOnlyWhatIsPastRetentionAndKeepsTheBoundary(t *testing.T) {
	f, ctx := newFx(t)
	now := f.now.UTC()
	limit := now.AddDate(0, 0, -HistoryDays)
	addPoint(f, f.caseyMem, limit.Add(-time.Minute)) // a minute too old
	addPoint(f, f.caseyMem, limit)                   // exactly at the limit: kept
	addPoint(f, f.caseyMem, limit.Add(time.Minute))  // a minute inside
	addPoint(f, f.caseyMem, now)
	if err := f.c.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	if n := countPoints(f, f.caseyMem); n != 3 {
		t.Fatalf("only the point past 30 days goes, got %d left", n)
	}
	if err := f.c.Purge(ctx); err != nil || countPoints(f, f.caseyMem) != 3 {
		t.Fatal("running it again deletes nothing more")
	}
}

func TestPurgeHonoursEachPersonsChoiceAndIndefinite(t *testing.T) {
	f, ctx := newFx(t)
	now := f.now.UTC()
	set := on(f, f.robinMem)
	set.HistoryDays = 7
	if got, err := f.c.SetSettings(ctx, f.casey, set); err != nil || got.HistoryDays != 7 {
		t.Fatalf("a shorter retention: %v %+v", err, got)
	}
	set.HistoryDays = KeepForever
	if got, err := f.c.SetSettings(ctx, f.robin, set); err != nil || got.HistoryDays != KeepForever {
		t.Fatalf("indefinite is an explicit choice: %v %+v", err, got)
	}
	for _, m := range []string{f.caseyMem, f.robinMem, f.julesMem} {
		addPoint(f, m, now.AddDate(0, 0, -8))
		addPoint(f, m, now.AddDate(0, 0, -29))
		addPoint(f, m, now.AddDate(0, 0, -31))
		addPoint(f, m, now.AddDate(0, 0, -400))
	}
	if err := f.c.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	if n := countPoints(f, f.caseyMem); n != 0 {
		t.Fatalf("7 days: everything older than a week goes, got %d", n)
	}
	if n := countPoints(f, f.robinMem); n != 4 {
		t.Fatalf("indefinite keeps everything, got %d", n)
	}
	if n := countPoints(f, f.julesMem); n != 2 {
		t.Fatalf("no choice made means 30 days, got %d", n)
	}
	for _, bad := range []int{-2, 366} {
		set.HistoryDays = bad
		if _, err := f.c.SetSettings(ctx, f.casey, set); !errors.Is(err, ErrBad) {
			t.Fatalf("%d is not a valid retention: %v", bad, err)
		}
	}
}
