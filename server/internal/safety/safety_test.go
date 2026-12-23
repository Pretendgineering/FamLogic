package safety

import (
	"errors"
	"testing"
	"time"
)

func contactsOf(f *fx, t *testing.T, who ...ContactInput) {
	t.Helper()
	if _, err := f.c.SetContacts(t.Context(), f.robin, who); err != nil {
		t.Fatal(err)
	}
}

func TestCheckInTellsPrimaryContactsOnlyAndSaysWhenNobodyIsTold(t *testing.T) {
	f, ctx := newFx(t)
	c, err := f.c.CheckIn(ctx, f.robin, CheckInInput{Kind: KindSafe, Note: "At the library"})
	if err != nil || c.AlertID != "" || len(f.sent) != 0 {
		t.Fatalf("with no contacts nobody is told and the answer says so: %v %+v %v", err, c, f.sent)
	}
	contactsOf(f, t, ContactInput{f.julesMem, RolePrimary}, ContactInput{f.patMem, RoleEscalation})
	f.sent = nil
	c, err = f.c.CheckIn(ctx, f.robin, CheckInInput{Kind: KindArrived})
	if err != nil || c.AlertID == "" || len(f.sent) != 1 || f.sent[0].account != "acc_jules" {
		t.Fatalf("only the primary contact is told: %v %+v %v", err, c, f.sent)
	}
	al, _ := f.c.Alerts(ctx, f.robin)
	if len(al) != 1 || len(al[0].Recipients) != 1 || al[0].Recipients[0].State != Sent || al[0].Recipients[0].AcknowledgedAt != "" {
		t.Fatalf("sent is not acknowledged: %+v", al)
	}
	ja, _ := f.c.Alerts(ctx, f.jules)
	if len(ja) != 1 || len(ja[0].Recipients) != 1 {
		t.Fatalf("a recipient sees only their own row: %+v", ja)
	}
	if err := f.c.Acknowledge(ctx, f.jules, c.AlertID); err != nil {
		t.Fatal(err)
	}
	al, _ = f.c.Alerts(ctx, f.robin)
	if al[0].Recipients[0].AcknowledgedAt == "" {
		t.Fatal("the person who checked in sees the acknowledgement")
	}
	if err := f.c.Acknowledge(ctx, f.pat, c.AlertID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone who was not told cannot acknowledge: %v", err)
	}
}

func TestPracticeCheckInRecordsWhoWouldBeToldAndSendsNothing(t *testing.T) {
	f, ctx := newFx(t)
	contactsOf(f, t, ContactInput{f.julesMem, RolePrimary})
	c, err := f.c.CheckIn(ctx, f.robin, CheckInInput{Kind: KindSafe, Practice: true})
	if err != nil || len(f.sent) != 0 {
		t.Fatalf("practice never reaches the outbox: %v %v", err, f.sent)
	}
	al, _ := f.c.Alerts(ctx, f.robin)
	if len(al) != 1 || !al[0].Practice || al[0].Recipients[0].State != Simulated || c.AlertID == "" {
		t.Fatalf("practice is shown as simulated: %+v", al)
	}
}

func TestContactsAreCheckedAndChildrenCannotSetWindowsForOthers(t *testing.T) {
	f, ctx := newFx(t)
	for name, in := range map[string][]ContactInput{
		"self":      {{f.robinMem, RolePrimary}},
		"duplicate": {{f.julesMem, RolePrimary}, {f.julesMem, RoleEscalation}},
		"bad role":  {{f.julesMem, "boss"}},
		"stranger":  {{"mem_nobody", RolePrimary}},
	} {
		if _, err := f.c.SetContacts(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	in := PlanInput{Subject: f.julesMem, Label: "Home from school", Days: []int{1}, StartMin: 900, EndMin: 960, Zone: "UTC"}
	if _, err := f.c.CreatePlan(ctx, f.robin, in); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot set a window for someone else: %v", err)
	}
	in.Subject = ""
	if _, err := f.c.CreatePlan(ctx, f.robin, in); err != nil {
		t.Fatalf("but can set one for themselves: %v", err)
	}
	bad := PlanInput{Label: "x", Days: []int{1}, StartMin: 900, EndMin: 900, Zone: "UTC"}
	if _, err := f.c.CreatePlan(ctx, f.robin, bad); !errors.Is(err, ErrBad) {
		t.Fatalf("an empty window is refused: %v", err)
	}
	bad = PlanInput{Label: "x", Days: []int{1}, StartMin: 900, EndMin: 960, Zone: "Nowhere/Land"}
	if _, err := f.c.CreatePlan(ctx, f.robin, bad); !errors.Is(err, ErrBad) {
		t.Fatalf("an unknown zone is refused: %v", err)
	}
}

// 2026-12-21 is a Monday.
func at(f *fx, hh, mm int) { *f.now = time.Date(2026, 12, 21, hh, mm, 0, 0, time.UTC) }

func newWindow(f *fx, t *testing.T, practice bool) Plan {
	t.Helper()
	contactsOf(f, t, ContactInput{f.julesMem, RolePrimary}, ContactInput{f.patMem, RoleEscalation})
	p, err := f.c.CreatePlan(t.Context(), f.jules, PlanInput{Subject: f.robinMem, Label: "Home from school", Days: []int{1}, StartMin: 15 * 60, EndMin: 16 * 60,
		Zone: "UTC", GraceMin: 15, EscalateMin: 30, Practice: practice})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestArrivalWindowNudgesThenAlertsAfterGraceThenEscalates(t *testing.T) {
	f, ctx := newFx(t)
	newWindow(f, t, false)
	at(f, 14, 59)
	f.c.Sweep(ctx)
	if len(f.sent) != 0 {
		t.Fatalf("nothing before the window: %v", f.sent)
	}
	at(f, 15, 0)
	f.c.Sweep(ctx)
	f.c.Sweep(ctx)
	if len(f.sent) != 1 || f.sent[0].account != "acc_robin" {
		t.Fatalf("the subject is nudged once at the start: %v", f.sent)
	}
	at(f, 16, 14) // the window ends at 16:00 and the grace period at 16:15
	f.c.Sweep(ctx)
	if len(f.sent) != 1 {
		t.Fatalf("still inside the grace period: %v", f.sent)
	}
	at(f, 16, 15)
	f.c.Sweep(ctx)
	f.c.Sweep(ctx)
	if len(f.sent) != 2 || f.sent[1].account != "acc_jules" || f.sent[1].priority != "important" {
		t.Fatalf("the contact is told once, with importance: %v", f.sent)
	}
	at(f, 16, 44)
	f.c.Sweep(ctx)
	if len(f.sent) != 2 {
		t.Fatalf("escalation waits its 30 minutes: %v", f.sent)
	}
	at(f, 16, 45)
	f.c.Sweep(ctx)
	f.c.Sweep(ctx)
	if len(f.sent) != 3 || f.sent[2].account != "acc_pat" || f.sent[2].priority != "urgent" {
		t.Fatalf("the escalation contact is told once, urgently: %v", f.sent)
	}
	ps, _ := f.c.Plans(ctx, f.robin)
	if len(ps) != 1 || ps[0].Today != DayEscalated {
		t.Fatalf("today shows escalated: %+v", ps)
	}
}

func TestCheckingInEndsTheWindowAndALateCheckInStopsEscalation(t *testing.T) {
	f, ctx := newFx(t)
	newWindow(f, t, false)
	at(f, 15, 5)
	f.c.Sweep(ctx)
	f.sent = nil
	at(f, 15, 30)
	if _, err := f.c.CheckIn(ctx, f.robin, CheckInInput{Kind: KindArrived}); err != nil {
		t.Fatal(err)
	}
	f.sent = nil
	at(f, 16, 30)
	f.c.Sweep(ctx)
	if len(f.sent) != 0 {
		t.Fatalf("arrived in time: no alert: %v", f.sent)
	}
	// A second day-run: miss, then check in late before escalation.
	f2, ctx2 := newFx(t)
	newWindow(f2, t, false)
	at(f2, 16, 20)
	f2.c.Sweep(ctx2)
	f2.sent = nil
	f2.c.CheckIn(ctx2, f2.robin, CheckInInput{Kind: KindSafe})
	f2.sent = nil
	at(f2, 17, 0)
	f2.c.Sweep(ctx2)
	if len(f2.sent) != 0 {
		t.Fatalf("a late check-in stops the escalation: %v", f2.sent)
	}
}

func TestAnAcknowledgedAlertIsNotEscalated(t *testing.T) {
	f, ctx := newFx(t)
	newWindow(f, t, false)
	at(f, 16, 20)
	f.c.Sweep(ctx)
	al, _ := f.c.Alerts(ctx, f.jules)
	if len(al) != 1 || al[0].Kind != AlertMissedArrival {
		t.Fatalf("a missed arrival alert: %+v", al)
	}
	f.c.Acknowledge(ctx, f.jules, al[0].ID)
	f.sent = nil
	at(f, 17, 0)
	f.c.Sweep(ctx)
	if len(f.sent) != 0 {
		t.Fatalf("someone answered, so no escalation: %v", f.sent)
	}
}

func TestPracticeWindowSendsNothingButShowsWhatWouldHappen(t *testing.T) {
	f, ctx := newFx(t)
	newWindow(f, t, true)
	for _, hm := range [][2]int{{15, 0}, {16, 15}, {16, 45}} {
		at(f, hm[0], hm[1])
		f.c.Sweep(ctx)
	}
	if len(f.sent) != 0 {
		t.Fatalf("a practice window never reaches the outbox: %v", f.sent)
	}
	al, _ := f.c.Alerts(ctx, f.robin)
	if len(al) != 1 || !al[0].Practice || len(al[0].Recipients) != 2 {
		t.Fatalf("the simulated alert and its escalation are shown: %+v", al)
	}
	for _, r := range al[0].Recipients {
		if r.State != Simulated || r.AcknowledgedAt != "" {
			t.Fatalf("simulated delivery is not an acknowledgement: %+v", r)
		}
	}
	// A real check-in does not end a practice window, and a practice one does not end a real window.
	f2, ctx2 := newFx(t)
	newWindow(f2, t, false)
	at(f2, 15, 10)
	f2.c.CheckIn(ctx2, f2.robin, CheckInInput{Kind: KindSafe, Practice: true})
	at(f2, 16, 20)
	f2.c.Sweep(ctx2)
	real := 0
	al, _ = f2.c.Alerts(ctx2, f2.jules)
	for _, x := range al {
		if x.Kind == AlertMissedArrival && !x.Practice {
			real++
		}
	}
	if real != 1 {
		t.Fatalf("a practice check-in must not hide a real missed arrival: %+v", al)
	}
}

func TestPlansAreSeenByTheSubjectAndTheirSetterOnly(t *testing.T) {
	f, ctx := newFx(t)
	p := newWindow(f, t, false)
	if ps, _ := f.c.Plans(ctx, f.pat); len(ps) != 0 {
		t.Fatalf("others do not see it: %+v", ps)
	}
	if err := f.c.RemovePlan(ctx, f.robin, p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the subject cannot remove a window an adult set: %v", err)
	}
	if err := f.c.RemovePlan(ctx, f.jules, p.ID); err != nil {
		t.Fatal(err)
	}
	if ps, _ := f.c.Plans(ctx, f.jules); len(ps) != 0 {
		t.Fatal("removed")
	}
}
