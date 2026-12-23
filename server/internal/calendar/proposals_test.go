package calendar

import (
	"errors"
	"strings"
	"testing"
)

func TestProposedTimeShowsOnlyAClashAndMovesTheEventWhenApplied(t *testing.T) {
	f, ctx := newFx(t)
	n := &fakeNotifier{}
	f.c.Notify = n
	fam := f.cal(t, f.robin, "Family", nil, "p1")
	own := f.cal(t, f.jules, "Jules", nil, "p2") // private to Jules
	e, err := f.c.CreateEvent(ctx, f.robin, ev(fam.ID, "Party", "2026-12-28T15:00:00", "2026-12-28T16:00:00", "UTC", "", "pe1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.julesMem}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.CreateEvent(ctx, f.jules, ev(own.ID, "Private appointment", "2026-12-28T17:00:00", "2026-12-28T18:00:00", "UTC", "", "pe2")); err != nil {
		t.Fatal(err)
	}
	// An invitee cannot propose; someone who may edit can.
	if _, err := f.c.Propose(ctx, f.jules, e.ID, "", "2026-12-28T17:00:00", "2026-12-28T18:00:00", false); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("%v", err)
	}
	p, err := f.c.Propose(ctx, f.robin, e.ID, "", "2026-12-28T17:00:00", "2026-12-28T18:00:00", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.got) != 1 || n.got[0].AccountID != "acc_jules" || !strings.Contains(n.got[0].Preview, "New time proposed for Party: Mon 28 Dec, 5:00 PM") {
		t.Fatalf("invitees were not told: %+v", n.got)
	}
	// Jules is told, before answering, that it would clash, and nothing more.
	list, err := f.c.Proposals(ctx, f.jules, e.ID)
	if err != nil || len(list) != 1 || !list[0].MyClash || list[0].Votes != nil {
		t.Fatalf("%v %+v", err, list)
	}
	if err := f.c.VoteProposal(ctx, f.jules, p.ID, "yes"); err != nil {
		t.Fatal(err)
	}
	if err := f.c.VoteProposal(ctx, f.robin, p.ID, "yes"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("the organiser is not an invitee: %v", err)
	}
	list, _ = f.c.Proposals(ctx, f.robin, e.ID)
	if len(list) != 1 || list[0].Yes != 1 || len(list[0].Votes) != 1 || !list[0].Votes[0].Clash {
		t.Fatalf("%+v", list)
	}
	// Applying moves the event and closes the proposal.
	cur, _ := f.c.GetEvent(ctx, f.robin, e.ID)
	moved, err := f.c.ApplyProposal(ctx, f.robin, p.ID, cur.Revision, "pe-apply")
	if err != nil || moved.Start != "2026-12-28T17:00:00" || moved.End != "2026-12-28T18:00:00" {
		t.Fatalf("%v %+v", err, moved)
	}
	if list, _ = f.c.Proposals(ctx, f.robin, e.ID); len(list) != 0 {
		t.Fatalf("%+v", list)
	}
}

func TestProposalsOnARepeatingEventNameTheDateAndAreLimited(t *testing.T) {
	f, ctx := newFx(t)
	fam := f.cal(t, f.robin, "Family", nil, "p3")
	in := ev(fam.ID, "Club", "2026-12-28T15:00:00", "2026-12-28T16:00:00", "UTC", "FREQ=WEEKLY", "pe3")
	e, err := f.c.CreateEvent(ctx, f.robin, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Propose(ctx, f.robin, e.ID, "", "2026-12-28T17:00:00", "", false); !errors.Is(err, ErrBad) {
		t.Fatalf("a repeating event needs a date: %v", err)
	}
	if _, err := f.c.Propose(ctx, f.robin, e.ID, "2026-12-29T15:00:00", "2026-12-29T17:00:00", "", false); !errors.Is(err, ErrBad) {
		t.Fatalf("not one of its dates: %v", err)
	}
	var first Proposal
	for i := 0; i < MaxOpenProposals; i++ {
		p, err := f.c.Propose(ctx, f.robin, e.ID, "2027-01-04T15:00:00", "2027-01-04T17:00:00", "", false)
		if i == 0 {
			first = p
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.c.Propose(ctx, f.robin, e.ID, "2027-01-04T15:00:00", "2027-01-04T18:00:00", "", false); !errors.Is(err, ErrBad) {
		t.Fatalf("too many open: %v", err)
	}
	if err := f.c.WithdrawProposal(ctx, f.robin, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Propose(ctx, f.robin, e.ID, "2026-12-28T15:00:00", "2026-12-28T18:00:00", "", false); err != nil {
		t.Fatal(err)
	}
}

func TestProposalForEveryDateChangesTheTimeOfDayOfTheWholeSeries(t *testing.T) {
	f, ctx := newFx(t)
	fam := f.cal(t, f.robin, "Family", nil, "p4")
	e, err := f.c.CreateEvent(ctx, f.robin, ev(fam.ID, "Club", "2026-12-28T15:00:00", "2026-12-28T16:00:00", "UTC", "FREQ=WEEKLY", "pe4"))
	if err != nil {
		t.Fatal(err)
	}
	// Only a time of day can change for every date: another day is refused, and so is a single event.
	if _, err := f.c.Propose(ctx, f.robin, e.ID, "2027-01-04T15:00:00", "2027-01-05T17:00:00", "", true); !errors.Is(err, ErrBad) {
		t.Fatalf("another day for every date: %v", err)
	}
	single, _ := f.c.CreateEvent(ctx, f.robin, ev(fam.ID, "Once", "2026-12-29T15:00:00", "2026-12-29T16:00:00", "UTC", "", "pe5"))
	if _, err := f.c.Propose(ctx, f.robin, single.ID, "2026-12-29T15:00:00", "2026-12-29T17:00:00", "", true); !errors.Is(err, ErrBad) {
		t.Fatalf("a single event has no other dates: %v", err)
	}
	p, err := f.c.Propose(ctx, f.robin, e.ID, "2027-01-04T15:00:00", "2027-01-04T17:00:00", "2027-01-04T18:30:00", true)
	if err != nil || !p.AllDates {
		t.Fatalf("%v %+v", err, p)
	}
	cur, _ := f.c.GetEvent(ctx, f.robin, e.ID)
	moved, err := f.c.ApplyProposal(ctx, f.robin, p.ID, cur.Revision, "pe-series")
	if err != nil || moved.Start != "2026-12-28T17:00:00" || moved.End != "2026-12-28T18:30:00" || moved.Rule != "FREQ=WEEKLY" {
		t.Fatalf("%v %+v", err, moved)
	}
	if list, _ := f.c.Proposals(ctx, f.robin, e.ID); len(list) != 0 {
		t.Fatalf("%+v", list)
	}
}
