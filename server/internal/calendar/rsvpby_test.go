package calendar

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

func TestRSVPDeadlineNudgesOnlyThoseWhoHaveNotAnsweredAndOnlyOnce(t *testing.T) {
	f, ctx := newFx(t)
	n := &fakeNotifier{}
	f.c.Notify = n
	cal := f.cal(t, f.robin, "Family", &policy.Audience{Kind: policy.AudienceEveryone}, "c1")
	e, _ := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Party", "2026-12-28T15:00:00", "2026-12-28T17:00:00", "UTC", "", "e1"))
	f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.julesMem}, {MemberID: f.caseyMem}})
	f.c.Respond(ctx, f.casey, e.ID, "", Attending, 0)
	now := f.c.now()
	due := now.Add(30 * time.Hour)
	// Only someone who may edit sets it; it has to be ahead and before the event.
	if err := f.c.SetRSVPBy(ctx, f.jules, e.ID, due); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("invitee set it: %v", err)
	}
	if err := f.c.SetRSVPBy(ctx, f.robin, e.ID, now.Add(-time.Hour)); !errors.Is(err, ErrBad) {
		t.Fatalf("past: %v", err)
	}
	if err := f.c.SetRSVPBy(ctx, f.robin, e.ID, time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)); !errors.Is(err, ErrBad) {
		t.Fatalf("after the event: %v", err)
	}
	if err := f.c.SetRSVPBy(ctx, f.robin, e.ID, due); err != nil {
		t.Fatal(err)
	}
	got, ok, err := f.c.RSVPBy(ctx, f.jules, e.ID)
	if err != nil || !ok || !got.Equal(due.UTC().Truncate(time.Second)) {
		t.Fatalf("%v %v %v", got, ok, err)
	}
	// More than a day ahead: nothing yet.
	if sent, _ := f.c.sweepRSVP(ctx, now); sent != 0 {
		t.Fatalf("too early: %d", sent)
	}
	// Within a day: Jules (awaiting) is told, Casey (answered) is not, and a second sweep adds nothing.
	later := due.Add(-20 * time.Hour)
	sent, err := f.c.sweepRSVP(ctx, later)
	if err != nil || sent != 1 || len(n.got) != 1 || n.got[0].RecordRef != e.ID {
		t.Fatalf("%d %v %+v", sent, err, n.got)
	}
	if sent, _ := f.c.sweepRSVP(ctx, later.Add(time.Hour)); sent != 0 {
		t.Fatalf("repeat: %d", sent)
	}
	// After the deadline nobody is nudged, and an answer is still taken.
	if sent, _ := f.c.sweepRSVP(ctx, due.Add(time.Minute)); sent != 0 {
		t.Fatalf("after: %d", sent)
	}
	if err := f.c.Respond(ctx, f.jules, e.ID, "", Attending, 0); err != nil {
		t.Fatalf("late answer: %v", err)
	}
	// Clearing it removes it.
	if err := f.c.SetRSVPBy(ctx, f.robin, e.ID, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := f.c.RSVPBy(ctx, f.robin, e.ID); ok {
		t.Fatal("still set")
	}
	_ = context.Background
}
