package calendar

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/safefetch"
)

func vev(uid, title, start string) string {
	return "BEGIN:VEVENT\r\nUID:" + uid + "\r\nSUMMARY:" + title + "\r\nDTSTART;TZID=Europe/London:" + start + "\r\nEND:VEVENT\r\n"
}

func feedBody(events ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" + strings.Join(events, "") + "END:VCALENDAR\r\n"
}

type outside struct {
	body atomic.Value
	hits atomic.Int32
	fail atomic.Bool
}

func newOutside(t *testing.T, events ...string) (*outside, *httptest.Server) {
	o := &outside{}
	o.body.Store(feedBody(events...))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o.hits.Add(1)
		if o.fail.Load() {
			http.Error(w, "down", 500)
			return
		}
		w.Write([]byte(o.body.Load().(string)))
	}))
	t.Cleanup(srv.Close)
	return o, srv
}

func storedTitles(t *testing.T, f *fx, ctx context.Context, calID string) []string {
	t.Helper()
	all, err := f.rs.ListUnfiltered(ctx, f.group, Family)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range all {
		if !r.Deleted && str(r.Payload, "kind") == kindEvent && str(r.Payload, "calendar") == calID {
			out = append(out, str(r.Payload, "title"))
		}
	}
	return out
}

func TestSubscribeSyncChangeAndRemove(t *testing.T) {
	f, ctx := newFx(t)
	f.c.Fetch = &safefetch.Fetcher{AllowPrivate: true}
	o, srv := newOutside(t, vev("a@x", "Match", "20261230T150000"), vev("b@x", "Training", "20261231T180000"))

	cal, info, err := f.c.Subscribe(ctx, f.jules, SubscribeInput{Name: "Town FC", URL: srv.URL + "/fc.ics", ChangeID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if !cal.ReadOnly || cal.Source != SourceName || !cal.Private || info.Events != 2 || info.URL == "" {
		t.Fatalf("%+v %+v", cal, info)
	}
	if got := storedTitles(t, f, ctx, cal.ID); len(got) != 2 {
		t.Fatalf("%v", got)
	}
	// Nothing can be added by hand.
	if _, err := f.c.CreateEvent(ctx, f.jules, EventInput{CalendarID: cal.ID, Title: "Mine", Start: "2026-12-30T10:00:00", Zone: "Europe/London", ChangeID: "m1"}); err == nil {
		t.Fatal("added by hand")
	}
	// A change upstream: one edited, one gone, one new.
	o.body.Store(feedBody(vev("a@x", "Match (moved)", "20261230T160000"), vev("c@x", "Awards", "20270105T190000")))
	*f.now = f.now.Add(SourceEvery + time.Minute)
	if n, err := f.c.SyncDue(ctx, *f.now); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	got := storedTitles(t, f, ctx, cal.ID)
	if len(got) != 2 || !(got[0] == "Match (moved)" || got[1] == "Match (moved)") || !(got[0] == "Awards" || got[1] == "Awards") {
		t.Fatalf("%v", got)
	}
	// Not due again straight away.
	hits := o.hits.Load()
	if n, _ := f.c.SyncDue(ctx, *f.now); n != 0 || o.hits.Load() != hits {
		t.Fatal("checked too soon")
	}
}

func TestFailureKeepsLastGoodCopy(t *testing.T) {
	f, ctx := newFx(t)
	f.c.Fetch = &safefetch.Fetcher{AllowPrivate: true}
	o, srv := newOutside(t, vev("a@x", "Match", "20261230T150000"))
	cal, _, err := f.c.Subscribe(ctx, f.jules, SubscribeInput{Name: "Town FC", URL: srv.URL, ChangeID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	o.fail.Store(true)
	*f.now = f.now.Add(SourceEvery + time.Minute)
	if _, err := f.c.SyncDue(ctx, *f.now); err != nil {
		t.Fatal(err)
	}
	if got := storedTitles(t, f, ctx, cal.ID); len(got) != 1 {
		t.Fatalf("%v", got)
	}
	info, _ := f.c.SourceOf(ctx, f.jules, cal.ID)
	if info.LastError == "" || info.LastOKAt == nil {
		t.Fatalf("%+v", info)
	}
	// An empty or wrong answer does not wipe the calendar either.
	o.fail.Store(false)
	o.body.Store("<html>moved</html>")
	*f.now = f.now.Add(SourceEvery + time.Minute)
	f.c.SyncDue(ctx, *f.now)
	if got := storedTitles(t, f, ctx, cal.ID); len(got) != 1 {
		t.Fatalf("%v", got)
	}
	info, _ = f.c.SourceOf(ctx, f.jules, cal.ID)
	if info.LastError == "" {
		t.Fatal("no error recorded")
	}
}

func TestSubscribeRefusals(t *testing.T) {
	f, ctx := newFx(t)
	// Real fetcher: nothing local is reachable.
	f.c.Fetch = &safefetch.Fetcher{}
	for _, u := range []string{"http://127.0.0.1/a.ics", "https://localhost/a.ics", "file:///etc/passwd", "http://169.254.169.254/x"} {
		if _, _, err := f.c.Subscribe(ctx, f.jules, SubscribeInput{Name: "X", URL: u, ChangeID: "r-" + u}); !errors.Is(err, ErrBad) {
			t.Fatalf("%s: %v", u, err)
		}
	}
	f.c.Fetch = nil
	if _, _, err := f.c.Subscribe(ctx, f.jules, SubscribeInput{Name: "X", URL: "https://x.example/a.ics", ChangeID: "off"}); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
}

func TestOnlyManagersSeeTheAddressAndRemovedFollowerStops(t *testing.T) {
	f, ctx := newFx(t)
	f.c.Fetch = &safefetch.Fetcher{AllowPrivate: true}
	o, srv := newOutside(t, vev("a@x", "Match", "20261230T150000"))
	cal, _, err := f.c.Subscribe(ctx, f.jules, SubscribeInput{Name: "Town FC", URL: srv.URL + "/secret-token.ics", ChangeID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	// Another person cannot even see the calendar until it is shared.
	if _, err := f.c.SourceOf(ctx, f.robin, cal.ID); err == nil {
		t.Fatal("stranger saw it")
	}
	if _, err := f.c.RefreshSource(ctx, f.robin, cal.ID); err == nil {
		t.Fatal("stranger refreshed it")
	}
	info, err := f.c.RefreshSource(ctx, f.jules, cal.ID)
	if err != nil || !strings.Contains(info.URL, "secret-token") || info.Host == "" {
		t.Fatalf("%+v %v", info, err)
	}
	// The follower leaves the group: checking stops and the row is dropped.
	if _, err := f.c.DB.ExecContext(ctx, `UPDATE memberships SET removed_at = ? WHERE id = ?`, f.now.Format(time.RFC3339Nano), f.julesMem); err != nil {
		t.Fatal(err)
	}
	hits := o.hits.Load()
	*f.now = f.now.Add(SourceEvery + time.Minute)
	f.c.SyncDue(ctx, *f.now)
	if o.hits.Load() != hits {
		t.Fatal("kept fetching for a removed member")
	}
	var n int
	f.c.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM calendar_sources`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d sources left", n)
	}
}

func TestOutsideCalendarCanBeSharedToViewOnly(t *testing.T) {
	f, ctx := newFx(t)
	f.c.Fetch = &safefetch.Fetcher{AllowPrivate: true}
	_, srv := newOutside(t, vev("a@x", "Match", "20261230T150000"))
	cal, _, err := f.c.Subscribe(ctx, f.jules, SubscribeInput{Name: "Town FC", URL: srv.URL, ChangeID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.SetSharing(ctx, f.jules, cal.ID, []ShareRule{{MemberID: f.robinMem, Level: "edit"}}, "sh1"); !errors.Is(err, ErrBad) {
		t.Fatalf("edit allowed: %v", err)
	}
	if err := f.c.SetSharing(ctx, f.jules, cal.ID, []ShareRule{{MemberID: f.robinMem, Level: "view"}}, "sh2"); err != nil {
		t.Fatal(err)
	}
	// Robin sees the events and the host, but not the address.
	evs, err := f.c.ListCalendars(ctx, f.robin)
	if err != nil || len(evs) == 0 {
		t.Fatalf("%v %v", evs, err)
	}
	info, err := f.c.SourceOf(ctx, f.robin, cal.ID)
	if err != nil || info.URL != "" || info.Host == "" {
		t.Fatalf("%+v %v", info, err)
	}
}

func TestChangedDatesAndTheChosenZoneCarryOver(t *testing.T) {
	f, ctx := newFx(t)
	f.c.Fetch = &safefetch.Fetcher{AllowPrivate: true}
	body := "BEGIN:VEVENT\r\nUID:p@x\r\nSUMMARY:Practice\r\nDTSTART:20270105T180000\r\nRRULE:FREQ=WEEKLY;COUNT=4\r\nEND:VEVENT\r\n" +
		"BEGIN:VEVENT\r\nUID:p@x\r\nRECURRENCE-ID:20270112T180000\r\nSTATUS:CANCELLED\r\nDTSTART:20270112T180000\r\nEND:VEVENT\r\n"
	o, srv := newOutside(t, body)
	if _, _, err := f.c.Subscribe(ctx, f.jules, SubscribeInput{Name: "Bad zone", URL: srv.URL, Zone: "Nowhere/Land", ChangeID: "z0"}); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	cal, _, err := f.c.Subscribe(ctx, f.jules, SubscribeInput{Name: "Club", URL: srv.URL, Zone: "Europe/London", ChangeID: "z1"})
	if err != nil {
		t.Fatal(err)
	}
	all, _ := f.rs.ListUnfiltered(ctx, f.group, Family)
	var got Event
	for _, r := range all {
		if !r.Deleted && str(r.Payload, "kind") == kindEvent && str(r.Payload, "calendar") == cal.ID {
			got = eventOf(r)
		}
	}
	if got.Zone != "Europe/London" || !got.Overrides["2027-01-12T18:00:00"].Cancelled {
		t.Fatalf("%+v", got)
	}
	// Dropping the cancellation upstream puts the date back on the next check.
	o.body.Store(feedBody("BEGIN:VEVENT\r\nUID:p@x\r\nSUMMARY:Practice\r\nDTSTART:20270105T180000\r\nRRULE:FREQ=WEEKLY;COUNT=4\r\nEND:VEVENT\r\n"))
	*f.now = f.now.Add(SourceEvery + time.Minute)
	if _, err := f.c.SyncDue(ctx, *f.now); err != nil {
		t.Fatal(err)
	}
	all, _ = f.rs.ListUnfiltered(ctx, f.group, Family)
	for _, r := range all {
		if !r.Deleted && str(r.Payload, "calendar") == cal.ID && str(r.Payload, "kind") == kindEvent {
			if len(eventOf(r).Overrides) != 0 {
				t.Fatalf("%+v", eventOf(r).Overrides)
			}
		}
	}
}
