package calendar

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
)

type fakeNotifier struct {
	got  []notify.Notice
	fail bool
}

func (n *fakeNotifier) Notify(_ context.Context, x notify.Notice) (notify.Outcome, int, error) {
	if n.fail {
		return notify.Nothing, 0, errors.New("outbox down")
	}
	n.got = append(n.got, x)
	return notify.Alert, 1, nil
}

func (n *fakeNotifier) accounts() []string {
	var out []string
	for _, x := range n.got {
		out = append(out, x.AccountID)
	}
	sort.Strings(out)
	return out
}

func TestRemindersGoOutOnceToTheOrganiserAndInviteesWhoHaveNotDeclined(t *testing.T) {
	f, ctx := newFx(t)
	n := &fakeNotifier{}
	f.c.Notify = n
	cal := f.cal(t, f.robin, "Robin", nil, "c1")
	in := ev(cal.ID, "Party", "2026-12-28T15:00:00", "2026-12-28T17:00:00", "Europe/London", "", "e1")
	in.Reminders = []int{1440, 60}
	e, err := f.c.CreateEvent(ctx, f.robin, in)
	if err != nil || len(e.Reminders) != 2 {
		t.Fatalf("%+v %v", e, err)
	}
	if err := f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.julesMem}, {MemberID: f.caseyMem}}); err != nil {
		t.Fatal(err)
	}
	if err := f.c.Respond(ctx, f.casey, e.ID, "", NotAttending, 0); err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time { return d(s) }
	if k, err := f.c.SweepReminders(ctx, at("2026-12-27T14:00:00Z")); err != nil || k != 0 {
		t.Fatalf("too early: %d %v", k, err)
	}
	if k, err := f.c.SweepReminders(ctx, at("2026-12-27T15:03:00Z")); err != nil || k != 2 {
		t.Fatalf("a day before: %d %v", k, err)
	}
	if got := n.accounts(); len(got) != 2 || got[0] != "acc_jules" || got[1] != "acc_robin" {
		t.Fatalf("recipients: %v", got)
	}
	if n.got[0].RecordRef != e.ID || n.got[0].Category != "calendar" || n.got[0].GroupID != f.group {
		t.Fatalf("%+v", n.got[0])
	}
	if k, _ := f.c.SweepReminders(ctx, at("2026-12-27T15:08:00Z")); k != 0 {
		t.Fatalf("sent twice: %d", k)
	}
	// A restart in the middle of the night changes nothing; the hour-before one is next.
	if k, _ := f.c.SweepReminders(ctx, at("2026-12-28T03:00:00Z")); k != 0 {
		t.Fatalf("nothing new is due: %d", k)
	}
	if k, _ := f.c.SweepReminders(ctx, at("2026-12-28T14:02:00Z")); k != 2 {
		t.Fatalf("an hour before: %d", k)
	}
	if k, _ := f.c.SweepReminders(ctx, at("2026-12-28T15:30:00Z")); k != 0 {
		t.Fatalf("after it started: %d", k)
	}
}

func TestRemindersFollowSingleDateEditsAndAnswers(t *testing.T) {
	f, ctx := newFx(t)
	n := &fakeNotifier{}
	f.c.Notify = n
	cal := f.cal(t, f.robin, "Robin", nil, "c1")
	in := ev(cal.ID, "Choir", "2026-12-28T19:00:00", "", "Europe/London", "FREQ=WEEKLY", "e1")
	in.Reminders = []int{30}
	e, _ := f.c.CreateEvent(ctx, f.robin, in)
	_ = f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.julesMem}})
	_ = f.c.Respond(ctx, f.jules, e.ID, "2027-01-04T19:00:00", NotAttending, 0)
	// Cancel the 28th; move the 4th to 20:00.
	e, _ = f.c.CancelOccurrence(ctx, f.robin, e.ID, e.Revision, "2026-12-28T19:00:00", "x1")
	if _, err := f.c.EditOccurrence(ctx, f.robin, e.ID, e.Revision, "2027-01-04T19:00:00", Override{Start: "2027-01-04T20:00:00"}, "x2"); err != nil {
		t.Fatal(err)
	}
	if k, _ := f.c.SweepReminders(ctx, d("2026-12-28T18:35:00Z")); k != 0 {
		t.Fatalf("a cancelled date got a reminder: %d", k)
	}
	if k, _ := f.c.SweepReminders(ctx, d("2027-01-04T19:20:00Z")); k != 0 {
		t.Fatalf("the date was moved to 20:00, so 19:30 is not yet: %d", k)
	}
	n.got = nil
	if k, _ := f.c.SweepReminders(ctx, d("2027-01-04T19:40:00Z")); k != 1 || n.got[0].AccountID != "acc_robin" {
		t.Fatalf("jules said no to that date: %d %v", k, n.accounts())
	}
}

func TestReminderLimitsAndASweepWithNoOutboxOrAFailingOne(t *testing.T) {
	f, ctx := newFx(t)
	cal := f.cal(t, f.robin, "Robin", nil, "c1")
	for name, l := range map[string][]int{"negative": {-5}, "too far": {7*24*60 + 1}, "twice": {10, 10}, "too many": {1, 2, 3, 4, 5, 6}} {
		in := ev(cal.ID, "x", "2026-12-28T15:00:00", "", "UTC", "", "e-"+name)
		in.Reminders = l
		if _, err := f.c.CreateEvent(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Errorf("%s: %v", name, err)
		}
	}
	in := ev(cal.ID, "Soon", "2026-12-28T15:00:00", "", "UTC", "", "e1")
	in.Reminders = []int{0}
	if _, err := f.c.CreateEvent(ctx, f.robin, in); err != nil {
		t.Fatal(err)
	}
	at := d("2026-12-28T15:01:00Z")
	if k, err := f.c.SweepReminders(ctx, at); err != nil || k != 0 {
		t.Fatalf("without an outbox nothing is sent: %d %v", k, err)
	}
	n := &fakeNotifier{fail: true}
	f.c.Notify = n
	if _, err := f.c.SweepReminders(ctx, at); err == nil {
		t.Fatal("a failing outbox should be reported")
	}
	n.fail = false
	if k, err := f.c.SweepReminders(ctx, at); err != nil || k != 1 {
		t.Fatalf("the failed one is tried again: %d %v", k, err)
	}
	if k, _ := f.c.SweepReminders(ctx, d("2026-12-28T15:06:00Z")); k != 0 {
		t.Fatalf("an at-start reminder is not sent once a sweep has passed: %d", k)
	}
}

func TestEditingRemindersAndTheSweepOnTheJobEngine(t *testing.T) {
	f, ctx := newFx(t)
	cal := f.cal(t, f.robin, "Robin", nil, "c1")
	e, _ := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Walk", "2026-12-28T10:00:00", "", "UTC", "", "e1"))
	if len(e.Reminders) != 0 {
		t.Fatalf("no reminders unless asked: %+v", e)
	}
	r := []int{15, 0}
	e, err := f.c.EditSeries(ctx, f.robin, e.ID, e.Revision, Patch{Reminders: &r}, "x1")
	if err != nil || len(e.Reminders) != 2 || e.Reminders[0] != 15 {
		t.Fatalf("%+v %v", e, err)
	}
	bad := []int{1, 1}
	if _, err := f.c.EditSeries(ctx, f.robin, e.ID, e.Revision, Patch{Reminders: &bad}, "x2"); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
}

func TestTheSweepRunsOnTheJobEngine(t *testing.T) {
	f, ctx := newFx(t)
	n := &fakeNotifier{}
	f.c.Notify = n
	cal := f.cal(t, f.robin, "Robin", nil, "c1")
	in := ev(cal.ID, "Walk", "2026-12-20T12:30:00", "", "UTC", "", "e1")
	in.Reminders = []int{10}
	if _, err := f.c.CreateEvent(ctx, f.robin, in); err != nil {
		t.Fatal(err)
	}
	clock := d("2026-12-20T12:00:00Z")
	f.c.Now = func() time.Time { return clock }
	eng := &jobs.Engine{DB: f.c.DB, Now: func() time.Time { return clock }}
	f.c.Register(eng)
	if err := f.c.EnsureReminderSource(ctx, eng); err != nil {
		t.Fatal(err)
	}
	if err := f.c.EnsureReminderSource(ctx, eng); err != nil { // starting twice is harmless
		t.Fatal(err)
	}
	clock = d("2026-12-20T12:21:00Z")
	if _, err := eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(n.got) != 1 || n.got[0].AccountID != "acc_robin" {
		t.Fatalf("the engine should have run the sweep: %+v", n.got)
	}
	clock = d("2026-12-20T12:26:00Z")
	if _, err := eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(n.got) != 1 {
		t.Fatalf("a later sweep must not repeat it: %d", len(n.got))
	}
}

func TestAReminderIsHeldForADayThatDoesNotFitAndThePersonCanSeeIt(t *testing.T) {
	f, ctx := newFx(t)
	n := &fakeNotifier{}
	f.c.Notify = n
	f.c.Kind = func(_ context.Context, _, member, _ string) (string, string, error) {
		if member == f.julesMem {
			return "kind_school", "", nil
		}
		return "", "", nil // robin: not known, so reminded
	}
	cal := f.cal(t, f.robin, "Robin", nil, "c1")
	in := ev(cal.ID, "Party", "2026-12-28T15:00:00", "2026-12-28T17:00:00", "Europe/London", "", "e1")
	in.Reminders = []int{60}
	in.ExceptKinds = []string{"kind_school"}
	e, err := f.c.CreateEvent(ctx, f.robin, in)
	if err != nil || len(e.ExceptKinds) != 1 {
		t.Fatalf("%+v %v", e, err)
	}
	if err := f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.julesMem}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.SweepReminders(ctx, d("2026-12-28T14:10:00Z")); err != nil {
		t.Fatal(err)
	}
	if got := n.accounts(); len(got) != 1 || got[0] != "acc_robin" {
		t.Fatalf("only the person with no known kind of day is reminded: %v", got)
	}
	if _, err := f.c.SweepReminders(ctx, d("2026-12-28T14:20:00Z")); err != nil || len(n.got) != 1 {
		t.Fatalf("held ones are not tried again: %d %v", len(n.got), err)
	}
	days, err := f.c.HeldReminders(ctx, f.jules, e.ID)
	if err != nil || len(days) != 1 || days[0] != "2026-12-28" {
		t.Fatalf("jules sees the held day: %v %v", days, err)
	}
	if days, _ := f.c.HeldReminders(ctx, f.robin, e.ID); len(days) != 0 {
		t.Fatalf("robin had none held: %v", days)
	}
}
