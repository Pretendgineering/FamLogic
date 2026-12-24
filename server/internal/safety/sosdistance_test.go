package safety

import (
	"context"
	"testing"
	"time"
)

// lat and lng below are made up and unrealistic on purpose. One degree of latitude is about 111 km, so
// 0.0045 degrees is about 500 metres and 0.0009 is about 100 metres.
func (f *fx) nearAt(lat, lng float64, ok bool) {
	f.c.Nearby = func(_ context.Context, _, reader, member string) (float64, float64, bool) {
		if reader != f.robinMem || member != f.julesMem {
			return 0, 0, false
		}
		return lat, lng, ok
	}
}

func sosWithPosition(t *testing.T, f *fx, ctx context.Context) SOS {
	t.Helper()
	contactsOf(f, t, ContactInput{f.julesMem, RolePrimary})
	x, _ := f.c.StartSOS(ctx, f.robin, "", false)
	if _, err := f.c.ShareSOSPosition(ctx, f.robin, x.ID, &Fix{Lat: 10.5, Lng: 20.5, AccuracyM: 10}, nil); err != nil {
		t.Fatal(err)
	}
	return x
}

func distanceOf(t *testing.T, f *fx, ctx context.Context) SOSRecipient {
	t.Helper()
	list, err := f.c.SOSList(ctx, f.robin)
	if err != nil || len(list) != 1 || len(list[0].Recipients) != 1 {
		t.Fatalf("list: %v %+v", err, list)
	}
	return list[0].Recipients[0]
}

func TestSOSDistanceIsOffUnlessTheContactTicksItAndRoundedWhenOn(t *testing.T) {
	f, ctx := newFx(t)
	x := sosWithPosition(t, f, ctx)
	f.nearAt(10.5+0.0049, 20.5, true)
	f.c.RespondSOSWith(ctx, f.jules, x.ID, ResponseOnMyWay, 10, false)
	if r := distanceOf(t, f, ctx); r.DistanceM != 0 || r.Close || r.SharingDistance {
		t.Fatalf("not ticked, nothing is shown: %+v", r)
	}
	f.c.RespondSOSWith(ctx, f.jules, x.ID, ResponseOnMyWay, 10, true)
	r := distanceOf(t, f, ctx)
	if !r.SharingDistance || r.DistanceM != 500 || r.Close {
		t.Fatalf("about 545 metres rounds to the nearest hundred: %+v", r)
	}
	// seen is not on the way, so nothing is shown even if the box was ticked
	f.c.RespondSOSWith(ctx, f.jules, x.ID, ResponseSeen, 0, true)
	if r := distanceOf(t, f, ctx); r.DistanceM != 0 || r.SharingDistance {
		t.Fatalf("seen clears it: %+v", r)
	}
}

func TestSOSDistanceStopsAfterNinetyMinutesAndNearTheSender(t *testing.T) {
	f, ctx := newFx(t)
	x := sosWithPosition(t, f, ctx)
	f.nearAt(10.5+0.0049, 20.5, true)
	f.c.RespondSOSWith(ctx, f.jules, x.ID, ResponseOnMyWay, 10, true)
	f.tick(89 * time.Minute)
	if r := distanceOf(t, f, ctx); r.DistanceM != 500 {
		t.Fatalf("still shown just inside the window: %+v", r)
	}
	f.tick(2 * time.Minute)
	if r := distanceOf(t, f, ctx); r.DistanceM != 0 || r.Close {
		t.Fatalf("gone after 90 minutes: %+v", r)
	}
	f2, ctx2 := newFx(t)
	x2 := sosWithPosition(t, f2, ctx2)
	f2.nearAt(10.5+0.0009, 20.5, true)
	f2.c.RespondSOSWith(ctx2, f2.jules, x2.ID, ResponseOnMyWay, 5, true)
	if r := distanceOf(t, f2, ctx2); !r.Close || r.DistanceM != 0 {
		t.Fatalf("within 150 metres it just says close: %+v", r)
	}
}

func TestSOSDistanceNeedsWhatTheSenderMayAlreadySeeAndGoesToNobodyElse(t *testing.T) {
	f, ctx := newFx(t)
	x := sosWithPosition(t, f, ctx)
	f.nearAt(0, 0, false) // the contact is not sharing with the sender, or is in a private zone
	f.c.RespondSOSWith(ctx, f.jules, x.ID, ResponseOnMyWay, 10, true)
	if r := distanceOf(t, f, ctx); r.DistanceM != 0 || r.Close {
		t.Fatalf("nothing the sender cannot already see: %+v", r)
	}
	f.nearAt(10.5+0.0049, 20.5, true)
	jx, _ := f.c.SOSList(ctx, f.jules)
	if len(jx) != 1 || jx[0].Recipients[0].DistanceM != 0 || jx[0].Recipients[0].Close {
		t.Fatalf("a contact never sees a distance, not even their own: %+v", jx)
	}
	if !jx[0].Recipients[0].SharingDistance {
		t.Fatalf("but they see that they are sharing it, so they can switch it off: %+v", jx[0].Recipients[0])
	}
	f.c.Nearby = nil
	if r := distanceOf(t, f, ctx); r.DistanceM != 0 {
		t.Fatalf("no lookup wired, no distance: %+v", r)
	}
}
