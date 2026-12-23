package safety

import (
	"errors"
	"testing"
	"time"
)

// the test's private zone is the whole area with a latitude below 5
func inHome(lat, _ float64) bool { return lat < 5 }

func TestSOSSharesTheNewestPositionFromOutsideTheZonesAndNeverOneInsideThem(t *testing.T) {
	f, ctx := newFx(t)
	f.inZone = inHome
	contactsOf(f, t, ContactInput{f.julesMem, RolePrimary})
	x, _ := f.c.StartSOS(ctx, f.robin, "", false)
	if x.Position != nil {
		t.Fatal("no position is attached until the phone sends one")
	}
	out := &Fix{Lat: 10.5, Lng: 20.5, AccuracyM: 12}
	got, err := f.c.ShareSOSPosition(ctx, f.robin, x.ID, out, nil)
	if err != nil || got.Position == nil || got.Position.Lat != 10.5 || !got.Position.Live {
		t.Fatalf("an outside reading is shared live: %v %+v", err, got.Position)
	}
	jx, _ := f.c.SOSList(ctx, f.jules)
	if len(jx) != 1 || jx[0].Position == nil || jx[0].Position.Lat != 10.5 {
		t.Fatalf("the contact who was sent it sees it: %+v", jx)
	}
	pat, _ := f.c.SOSList(ctx, f.pat)
	if len(pat) != 0 {
		t.Fatalf("someone who was not sent it sees nothing: %+v", pat)
	}

	f.tick(10 * time.Minute)
	inside := &Fix{Lat: 1.5, Lng: 2.5, AccuracyM: 5}
	got, _ = f.c.ShareSOSPosition(ctx, f.robin, x.ID, inside, nil)
	if got.Position == nil || got.Position.Lat != 10.5 || got.Position.Live {
		t.Fatalf("a reading inside a zone is dropped; the older outside one stays, labelled last known: %+v", got.Position)
	}
	older := &Fix{Lat: 30.5, Lng: 30.5, AccuracyM: 5, At: f.now.Add(-20 * time.Minute)}
	got, _ = f.c.ShareSOSPosition(ctx, f.robin, x.ID, nil, older)
	if got.Position.Lat != 10.5 {
		t.Fatalf("an older reading does not replace a newer one: %+v", got.Position)
	}
	newer := &Fix{Lat: 40.5, Lng: 40.5, AccuracyM: 5, At: f.now.Add(-time.Minute)}
	got, _ = f.c.ShareSOSPosition(ctx, f.robin, x.ID, inside, newer)
	if got.Position.Lat != 40.5 || got.Position.Live != true {
		t.Fatalf("inside now, so the phone's last reading from outside is used: %+v", got.Position)
	}
	if _, err := f.c.ShareSOSPosition(ctx, f.robin, x.ID, &Fix{Lat: 99, Lng: 0}, nil); !errors.Is(err, ErrBad) {
		t.Fatalf("an impossible reading: %v", err)
	}
	if _, err := f.c.ShareSOSPosition(ctx, f.jules, x.ID, out, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("only the person adds a position: %v", err)
	}
	done, _ := f.c.ResolveSOS(ctx, f.robin, x.ID)
	if done.Position != nil {
		t.Fatalf("it ends with the SOS: %+v", done.Position)
	}
	var left int
	f.db.QueryRow(`SELECT COUNT(*) FROM safety_sos WHERE pos_sealed IS NOT NULL OR pos_at <> ''`).Scan(&left)
	if left != 0 {
		t.Fatal("the stored position is cleared when the SOS ends")
	}
}

func TestSOSFromInsideAZoneWithNothingOutsideSharesNoPositionAndSaysNothingAboutWhy(t *testing.T) {
	f, ctx := newFx(t)
	f.inZone = inHome
	contactsOf(f, t, ContactInput{f.julesMem, RolePrimary})
	x, _ := f.c.StartSOS(ctx, f.robin, "", false)
	got, err := f.c.ShareSOSPosition(ctx, f.robin, x.ID, &Fix{Lat: 1, Lng: 1}, &Fix{Lat: 2, Lng: 2, At: f.now.Add(-time.Minute)})
	if err != nil || got.Position != nil {
		t.Fatalf("both readings are inside, so nothing is shared and there is no error to tell: %v %+v", err, got.Position)
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM safety_sos WHERE pos_sealed IS NOT NULL`).Scan(&n)
	if n != 0 {
		t.Fatal("an in-zone reading is never stored")
	}
	p, _ := f.c.StartSOS(ctx, f.robin, "", true)
	pp, _ := f.c.ShareSOSPosition(ctx, f.robin, p.ID, &Fix{Lat: 10, Lng: 10}, nil)
	if pp.Position != nil {
		t.Fatal("a practice SOS never carries a position")
	}
}

func TestJourneyShowsPositionOnlyWhenChosenOnlyToAcknowledgedWatchersAndOnlyWhileActive(t *testing.T) {
	f, ctx := newFx(t)
	f.inZone = inHome
	off, _ := f.c.StartJourney(ctx, f.robin, JourneyInput{DurationMin: 30, Watchers: []string{f.julesMem}})
	if _, err := f.c.ShareJourneyPosition(ctx, f.robin, off.ID, &Fix{Lat: 10, Lng: 10}, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a journey that did not choose to share cannot: %v", err)
	}
	f.c.EndJourney(ctx, f.robin, off.ID)

	j, _ := f.c.StartJourney(ctx, f.robin, JourneyInput{DurationMin: 30, ShareLocation: true, Watchers: []string{f.julesMem, f.patMem}})
	if !j.ShareLocation {
		t.Fatal("chosen at the start")
	}
	if _, err := f.c.ShareJourneyPosition(ctx, f.robin, j.ID, &Fix{Lat: 10.5, Lng: 10.5, AccuracyM: 9}, nil); err != nil {
		t.Fatal(err)
	}
	f.c.WatchJourney(ctx, f.jules, j.ID)
	jules, _ := f.c.Journeys(ctx, f.jules)
	pat, _ := f.c.Journeys(ctx, f.pat)
	me, _ := f.c.Journeys(ctx, f.robin)
	if jules[0].Position == nil || me[0].Position == nil {
		t.Fatalf("the owner and an acknowledged watcher see it: %+v %+v", jules[0].Position, me[0].Position)
	}
	if pat[0].Position != nil {
		t.Fatalf("someone who was asked but has not acknowledged sees nothing: %+v", pat[0].Position)
	}
	f.tick(5 * time.Minute)
	f.c.ShareJourneyPosition(ctx, f.robin, j.ID, &Fix{Lat: 1, Lng: 1}, nil)
	jules, _ = f.c.Journeys(ctx, f.jules)
	if jules[0].Position == nil || jules[0].Position.Live || jules[0].Position.Lat != 10.5 {
		t.Fatalf("inside a zone it stays the last outside position, labelled last known: %+v", jules[0].Position)
	}
	f.c.ArriveJourney(ctx, f.robin, j.ID)
	jules, _ = f.c.Journeys(ctx, f.jules)
	if jules[0].Position != nil {
		t.Fatal("sharing ends with the journey")
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM safety_journeys WHERE pos_sealed IS NOT NULL`).Scan(&n)
	if n != 0 {
		t.Fatal("and the stored position is cleared")
	}

	m, _ := f.c.StartJourney(ctx, f.robin, JourneyInput{DurationMin: 10, ShareLocation: true, Watchers: []string{f.julesMem}})
	f.c.ShareJourneyPosition(ctx, f.robin, m.ID, &Fix{Lat: 10, Lng: 10}, nil)
	f.c.WatchJourney(ctx, f.jules, m.ID)
	f.tick(time.Hour)
	f.c.Sweep(ctx)
	jules, _ = f.c.Journeys(ctx, f.jules)
	if len(jules) == 0 || jules[0].State != JourneyMissed || jules[0].Position != nil {
		t.Fatalf("sharing ends at expiry as well: %+v", jules)
	}
}
