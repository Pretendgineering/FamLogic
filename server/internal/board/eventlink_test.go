package board

import (
	"context"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

type fakeEvents struct {
	start, end time.Time
	gone       bool
	seen       map[string]bool
}

func (e *fakeEvents) EventWindow(ctx context.Context, group, id string, since time.Time) (time.Time, time.Time, bool, error) {
	return e.start, e.end, e.gone, nil
}
func (e *fakeEvents) EventVisible(ctx context.Context, a records.Actor, id string) (bool, error) {
	return e.seen[a.AccountID+id], nil
}

// A notice linked to an event expires with it, follows a reschedule, and is hidden (not deleted)
// when the event is removed.
func TestNoticeLinkedToAnEventExpiresWithIt(t *testing.T) {
	f, ctx := newFx(t)
	ev := &fakeEvents{start: f.now.Add(48 * time.Hour), end: f.now.Add(50 * time.Hour), seen: map[string]bool{"acc_robinev1": true}}
	f.c.Events = ev
	fam, _ := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Family", Audience: everyone(), ChangeID: "b1"})
	mk := func(in NoticeInput) (Notice, error) {
		in.BoardID, in.Title, in.Text = fam.ID, "Bring a towel", "Pool party"
		return f.c.CreateNotice(ctx, f.robin, in)
	}
	for _, bad := range []NoticeInput{
		{Event: "ev1", EventAt: "middle", ChangeID: "a"},
		{Event: "ev1", EventAt: "start", Expires: f.now.Add(time.Hour).Format(time.RFC3339), ChangeID: "b"},
		{Event: "ev1", EventAt: "start", EventOffset: 99999, ChangeID: "c"},
		{EventAt: "start", ChangeID: "d"},
		{Event: "ev9", EventAt: "start", ChangeID: "e"}, // not visible to the author
	} {
		if _, err := mk(bad); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
	n, err := mk(NoticeInput{Event: "ev1", EventAt: "end", EventOffset: 60, ChangeID: "n1"})
	if err != nil || n.Event != "ev1" || n.EventAt != "end" {
		t.Fatalf("create: %+v %v", n, err)
	}
	shown := func() []Notice { l, _ := f.c.Notices(ctx, f.robin, fam.ID); return l }
	if l := shown(); len(l) != 1 || l[0].Expires != ev.end.Add(time.Hour).UTC().Format(time.RFC3339) {
		t.Fatalf("expiry from the event: %+v", l)
	}
	// Rescheduling moves the expiry.
	ev.start, ev.end = ev.start.Add(24*time.Hour), ev.end.Add(24*time.Hour)
	if l := shown(); len(l) != 1 || l[0].Expires != ev.end.Add(time.Hour).UTC().Format(time.RFC3339) {
		t.Fatalf("expiry after a reschedule: %+v", l)
	}
	// After the event and its offset the notice stops showing.
	*f.now = ev.end.Add(2 * time.Hour)
	if l := shown(); len(l) != 0 {
		t.Fatalf("still showing after the event: %+v", l)
	}
	// Removing the event hides the notice; the notice itself stays stored.
	*f.now = ev.start.Add(-24 * time.Hour)
	if l := shown(); len(l) != 1 {
		t.Fatalf("not showing before the event: %+v", l)
	}
	ev.gone = true
	if l := shown(); len(l) != 0 {
		t.Fatalf("showing for a removed event: %+v", l)
	}
	if _, err := f.rs.Get(ctx, f.robin, n.ID); err != nil {
		t.Fatalf("the notice was deleted: %v", err)
	}
}
