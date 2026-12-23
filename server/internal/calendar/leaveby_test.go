package calendar

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestLeaveByRemindsTheOrganiserThenTheDriversOnceEach(t *testing.T) {
	f, ctx := newFx(t)
	n := &fakeNotifier{}
	f.c.Notify = n
	cal := f.cal(t, f.robin, "Family", nil, "c1")
	e, err := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Dentist", "2026-12-28T15:00:00", "2026-12-28T16:00:00", "UTC", "", "e1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.julesMem}}); err != nil {
		t.Fatal(err)
	}
	// Travel 30, buffer 5, getting ready 10: leave at 14:25, start getting ready at 14:15.
	if _, err := f.c.SetLeaveBy(ctx, f.robin, e.ID, &LeaveBy{TravelMinutes: 30, PrepMinutes: 10, BufferMinutes: 5}, ""); err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time { return d(s) }
	if k, _ := f.c.SweepReminders(ctx, at("2026-12-28T14:10:00Z")); k != 0 {
		t.Fatalf("too early: %d", k)
	}
	if k, err := f.c.SweepReminders(ctx, at("2026-12-28T14:20:00Z")); err != nil || k != 1 {
		t.Fatalf("%d %v", k, err)
	}
	if len(n.got) != 1 || n.got[0].AccountID != "acc_robin" || !strings.Contains(n.got[0].Preview, "Leave by 2:25 PM for Dentist") {
		t.Fatalf("%+v", n.got)
	}
	if k, _ := f.c.SweepReminders(ctx, at("2026-12-28T14:30:00Z")); k != 0 {
		t.Fatalf("sent twice: %d", k)
	}
	// Nothing after the event has started; the pickup leg has no driver, so no reminder.
	if k, _ := f.c.SweepReminders(ctx, at("2026-12-28T15:20:00Z")); k != 0 {
		t.Fatalf("a pickup with no driver was reminded: %d", k)
	}
}

func TestLeaveByGoesToTheAssignedDrivers(t *testing.T) {
	f, ctx := newFx(t)
	n := &fakeNotifier{}
	f.c.Notify = n
	cal := f.cal(t, f.robin, "Family", nil, "c2")
	e, _ := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Recital", "2026-12-28T15:00:00", "2026-12-28T16:00:00", "UTC", "", "e2"))
	if err := f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.julesMem}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.RideAct(ctx, f.jules, e.ID, "", Dropoff, RideOffer, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.RideAct(ctx, f.robin, e.ID, "", Pickup, RideOffer, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.SetLeaveBy(ctx, f.robin, e.ID, &LeaveBy{TravelMinutes: 20, PrepMinutes: 0, BufferMinutes: 0}, ""); err != nil {
		t.Fatal(err)
	}
	if k, _ := f.c.SweepReminders(ctx, d("2026-12-28T14:45:00Z")); k != 1 || n.got[0].AccountID != "acc_jules" {
		t.Fatalf("drop-off driver: %d %+v", k, n.got)
	}
	if k, _ := f.c.SweepReminders(ctx, d("2026-12-28T15:45:00Z")); k != 1 || n.got[1].AccountID != "acc_robin" || !strings.Contains(n.got[1].Preview, "collect") {
		t.Fatalf("pickup driver: %d %+v", k, n.got)
	}
}

func TestLeaveBySettingRules(t *testing.T) {
	f, ctx := newFx(t)
	cal := f.cal(t, f.robin, "Family", nil, "c3")
	e, _ := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Match", "2026-12-28T15:00:00", "", "UTC", "", "e3"))
	if err := f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.julesMem}}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []LeaveBy{{TravelMinutes: 0}, {TravelMinutes: MaxTravelMinutes + 1}, {TravelMinutes: 10, PrepMinutes: -1}, {TravelMinutes: 10, BufferMinutes: MaxBufferMinutes + 1}} {
		if _, err := f.c.SetLeaveBy(ctx, f.robin, e.ID, &bad, ""); !errors.Is(err, ErrBad) {
			t.Fatalf("%+v: %v", bad, err)
		}
	}
	if _, err := f.c.SetLeaveBy(ctx, f.jules, e.ID, &LeaveBy{TravelMinutes: 10}, ""); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an invitee set it: %v", err)
	}
	if _, err := f.c.SetLeaveBy(ctx, f.robin, e.ID, &LeaveBy{TravelMinutes: 10}, "trip1"); !errors.Is(err, ErrBad) {
		t.Fatalf("saved trips are off: %v", err)
	}
	f.c.Trips = func(_ context.Context, a Actor, id string) (int, error) {
		if id != "trip1" || a.AccountID != "acc_robin" {
			return 0, ErrNotFound
		}
		return 25, nil
	}
	l, err := f.c.SetLeaveBy(ctx, f.robin, e.ID, &LeaveBy{PrepMinutes: 5, BufferMinutes: 5}, "trip1")
	if err != nil || l.TravelMinutes != 25 {
		t.Fatalf("%+v %v", l, err)
	}
	if got, ok, _ := f.c.LeaveBy(ctx, f.jules, e.ID); !ok || got.TravelMinutes != 25 {
		t.Fatalf("an invitee should read it: %+v %v", got, ok)
	}
	if _, err := f.c.SetLeaveBy(ctx, f.robin, e.ID, &LeaveBy{TravelMinutes: 10}, "someone-elses"); !errors.Is(err, ErrBad) {
		t.Fatalf("another person's trip: %v", err)
	}
	if _, err := f.c.SetLeaveBy(ctx, f.robin, e.ID, nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := f.c.LeaveBy(ctx, f.robin, e.ID); ok {
		t.Fatal("not cleared")
	}
}
