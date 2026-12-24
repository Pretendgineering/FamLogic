package chat

import (
	"context"
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/polls"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// withPolls puts the shared polls service behind Chat, with Chat registered as the host of its own polls.
func withPolls(t *testing.T, f *fx) *polls.Service {
	t.Helper()
	rs := &records.Service{DB: f.db, Seal: f.c.Seal, Now: f.c.now, Allow: f.c.Allow}
	ps := &polls.Service{Records: rs, DB: f.db, Now: f.c.now, Hosts: map[string]polls.HostResolver{HostKind: f.c}}
	f.c.Polls = ps
	return ps
}

func pollInput(q string) polls.Input {
	return polls.Input{Question: q, Options: []string{"Pizza", "Tacos"}, ChangeID: "chg-" + q}
}

func TestAPollInAConversationIsSeenAndVotedOnByThePeopleInItNotByNewcomers(t *testing.T) {
	f, ctx := newFx(t)
	ps := withPolls(t, f)
	g, err := f.c.Start(ctx, f.jules, StartInput{With: []string{f.patM, f.samM}, Title: "Dinner"})
	if err != nil {
		t.Fatal(err)
	}
	m, p, err := f.c.CreatePoll(ctx, f.jules, g.ID, pollInput("What for dinner?"))
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != MsgPoll || m.Text != "What for dinner?" {
		t.Fatalf("the poll should be a message of its own kind: %+v", m)
	}
	// Pat is in the conversation: sees it and votes.
	if got, err := ps.OnHost(ctx, f.pat, HostKind, m.ID); err != nil || len(got) != 1 {
		t.Fatalf("Pat should see the poll: %v %v", got, err)
	}
	if _, err := ps.Vote(ctx, f.pat, p.ID, []string{p.Options[0].ID}); err != nil {
		t.Fatalf("Pat could not vote: %v", err)
	}
	// Robin is not in it.
	if got, _ := ps.OnHost(ctx, f.robin, HostKind, m.ID); len(got) != 0 {
		t.Fatal("someone outside the conversation sees its poll")
	}
	// A newcomer added afterwards does not see a poll from before they came.
	if err := f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true); err != nil {
		t.Fatal(err)
	}
	if err := f.c.ApproveContact(ctx, f.jules, f.robinM, f.samM, true); err != nil {
		t.Fatal(err)
	}
	if err := f.c.ApproveContact(ctx, f.jules, f.robinM, f.julesM, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.AddPeople(ctx, f.jules, g.ID, []string{f.robinM}); err != nil {
		t.Fatal(err)
	}
	if got, _ := ps.OnHost(ctx, f.robin, HostKind, m.ID); len(got) != 0 {
		t.Fatal("a newcomer sees a poll from before they joined")
	}
	// Someone who leaves stops seeing it.
	if err := f.c.Leave(ctx, f.sam, g.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := ps.OnHost(ctx, f.sam, HostKind, m.ID); len(got) != 0 {
		t.Fatal("someone who left still sees the poll")
	}
	if got, _ := ps.OnHost(ctx, f.pat, HostKind, m.ID); len(got) != 1 {
		t.Fatal("leaving took the poll from someone who stayed")
	}
}

func TestOnlyTheSenderOfAPollMessageCanHangAPollOnIt(t *testing.T) {
	f, ctx := newFx(t)
	ps := withPolls(t, f)
	g, _ := f.c.Start(ctx, f.jules, StartInput{With: []string{f.patM, f.samM}, Title: "Dinner"})
	plain, _ := f.c.Send(ctx, f.jules, g.ID, "just talk")
	if _, err := ps.Create(ctx, f.jules, polls.Input{HostKind: HostKind, HostID: plain.ID, Question: "x?", Options: []string{"a", "b"}, ChangeID: "c1"}); err == nil {
		t.Fatal("a poll hung off an ordinary message")
	}
	m, _, err := f.c.CreatePoll(ctx, f.jules, g.ID, pollInput("Again?"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ps.Create(ctx, f.pat, polls.Input{HostKind: HostKind, HostID: m.ID, Question: "x?", Options: []string{"a", "b"}, ChangeID: "c2"}); err == nil {
		t.Fatal("someone else hung a second poll on a poll message")
	}
	if _, err := ps.Create(ctx, f.jules, polls.Input{HostKind: HostKind, HostID: m.ID, Question: "x?", Options: []string{"a", "b"}, ChangeID: "c3"}); err == nil {
		t.Fatal("a poll message took a second poll")
	}
}

func TestAGuardianReadsOnlyThePollsMadeWhileSupervisionWasOnAndNeverWhoVotedInAnAnonymousOne(t *testing.T) {
	f, ctx := newFx(t)
	ps := withPolls(t, f)
	if err := f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true); err != nil {
		t.Fatal(err)
	}
	dm, err := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	if err != nil {
		t.Fatal(err)
	}
	before, _, err := f.c.CreatePoll(ctx, f.pat, dm.ID, pollInput("Before?"))
	if err != nil {
		t.Fatal(err)
	}
	f.tick(1)
	if _, err := f.c.SetSupervision(ctx, f.jules, f.robinM, true); err != nil {
		t.Fatal(err)
	}
	f.tick(1)
	in := pollInput("During?")
	in.Anonymous, in.Results = true, polls.ResultsAlways
	during, p, err := f.c.CreatePoll(ctx, f.pat, dm.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ps.Vote(ctx, f.robin, p.ID, []string{p.Options[1].ID}); err != nil {
		t.Fatalf("Robin could not vote: %v", err)
	}
	got, err := f.c.SupervisedPolls(ctx, f.jules, dm.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].MessageID != during.ID {
		t.Fatalf("the guardian should read only the poll made during supervision (not %s): %+v", before.ID, got)
	}
	if got[0].Poll.CanVote || got[0].Poll.CanClose {
		t.Fatal("a guardian can vote or close")
	}
	for _, o := range got[0].Poll.Options {
		if len(o.Voters) != 0 {
			t.Fatal("the guardian learned who voted in an anonymous poll")
		}
	}
	// The people in the conversation are not guardians: the call is only for supervision.
	if _, err := f.c.SupervisedPolls(ctx, f.pat, dm.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a participant used the supervised route: %v", err)
	}
	// Someone outside the conversation who does not supervise anyone in it reads nothing.
	if _, err := f.c.SupervisedPolls(ctx, f.sam, dm.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone who does not supervise read it: %v", err)
	}
	_ = context.Background
}

func TestDeletingAPollMessageForEveryoneRemovesThePoll(t *testing.T) {
	f, ctx := newFx(t)
	ps := withPolls(t, f)
	g, _ := f.c.Start(ctx, f.jules, StartInput{With: []string{f.patM, f.samM}, Title: "Dinner"})
	m, p, err := f.c.CreatePoll(ctx, f.pat, g.ID, pollInput("Gone?"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.Delete(ctx, f.pat, m.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := ps.Get(ctx, f.jules, p.ID); err == nil {
		t.Fatal("the poll outlived its message")
	}
}
