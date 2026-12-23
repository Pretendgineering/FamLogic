package calendar

import (
	"context"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
	"github.com/pretendgineering/famlogic/server/internal/search/searchtest"
)

func TestSearchAdapterConformance(t *testing.T) {
	f, _ := newFx(t)
	cal := f.cal(t, f.robin, "Robin private", f.members(f.robinMem), "c1")
	e, err := f.c.CreateEvent(ctx0, f.robin, ev(cal.ID, "Zebrafish licence appointment", "2026-12-28T09:00:00", "2026-12-28T10:00:00", "UTC", "", "e1"))
	if err != nil {
		t.Fatal(err)
	}
	searchtest.Run(t, searchtest.Case{
		Adapter: SearchAdapter{f.c},
		Reader:  f.robin, Outsider: f.jules, Term: "zebrafish",
		Open: func(ctx context.Context, a records.Actor, h search.Hit) error {
			_, err := f.c.GetEvent(ctx, a, h.ID)
			return err
		},
		Revoke: func(ctx context.Context) error { return f.c.DeleteEvent(ctx, f.robin, e.ID) },
	})
}

func TestSearchAdapterFindsNotesPlaceAndSharedEventsOncePerSeries(t *testing.T) {
	f, _ := newFx(t)
	cal := f.cal(t, f.robin, "Family", &policy.Audience{Kind: policy.AudienceEveryone}, "c2")
	in := ev(cal.ID, "Choir", "2026-12-28T17:00:00", "2026-12-28T18:00:00", "UTC", "FREQ=WEEKLY", "e2")
	in.Location = "Maple hall"
	if _, err := f.c.CreateEvent(ctx0, f.robin, in); err != nil {
		t.Fatal(err)
	}
	for _, who := range []records.Actor{f.robin, f.jules} {
		hits, _ := SearchAdapter{f.c}.Search(ctx0, who, search.Query{Text: "maple"})
		if len(hits) != 1 || hits[0].Title != "Choir" || hits[0].When.IsZero() {
			t.Fatalf("%s: %+v", who.AccountID, hits)
		}
	}
}
