package safety

import (
	"errors"
	"testing"
	"time"
)

func TestNudgesCarryNoPositionAndAreNotRepeatedWithinAMinute(t *testing.T) {
	f, ctx := newFx(t)
	n, err := f.c.SendNudge(ctx, f.robin, f.julesMem, NudgeHeart)
	if err != nil || n.Kind != NudgeHeart || len(f.sent) != 1 || f.sent[0].account != "acc_jules" {
		t.Fatalf("a heart: %v %+v %v", err, n, f.sent)
	}
	f.c.SendNudge(ctx, f.robin, f.julesMem, NudgeHeart)
	if len(f.sent) != 1 {
		t.Fatalf("a held-down button does not flood: %v", f.sent)
	}
	*f.now = f.now.Add(2 * time.Minute)
	f.c.SendNudge(ctx, f.robin, f.julesMem, NudgeHeart)
	if len(f.sent) != 2 {
		t.Fatalf("later it sends again: %v", f.sent)
	}
	got, _ := f.c.Nudges(ctx, f.jules)
	if len(got) != 2 || got[0].From != "Robin" || got[0].Seen {
		t.Fatalf("what was sent to jules: %+v", got)
	}
	if other, _ := f.c.Nudges(ctx, f.pat); len(other) != 0 {
		t.Fatal("nobody else sees them")
	}
	if err := f.c.SeeNudge(ctx, f.pat, got[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("only the recipient marks one seen: %v", err)
	}
	if err := f.c.SeeNudge(ctx, f.jules, got[0].ID); err != nil {
		t.Fatal(err)
	}
	if got, _ = f.c.Nudges(ctx, f.jules); !got[0].Seen {
		t.Fatal("seen")
	}
}

func TestWhereAreYouIsOnlyBetweenAdultsAndNudgesAreChecked(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.SendNudge(ctx, f.robin, f.julesMem, NudgeWhereAreYou); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot send it: %v", err)
	}
	if _, err := f.c.SendNudge(ctx, f.jules, f.robinMem, NudgeWhereAreYou); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("and it cannot be sent to a child: %v", err)
	}
	if _, err := f.c.SendNudge(ctx, f.jules, f.patMem, NudgeWhereAreYou); err != nil {
		t.Fatalf("between adults it works: %v", err)
	}
	if _, err := f.c.SendNudge(ctx, f.jules, f.robinMem, NudgeCallMe); err != nil {
		t.Fatalf("an adult can ask a child to call: %v", err)
	}
	for name, c := range map[string]struct{ to, kind string }{
		"self": {f.julesMem, NudgeHeart}, "stranger": {"mem_nobody", NudgeHeart}, "bad kind": {f.robinMem, "poke"}, "empty": {"", NudgeHeart},
	} {
		if _, err := f.c.SendNudge(ctx, f.jules, c.to, c.kind); !errors.Is(err, ErrBad) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestRideRequestAnswersAreOwnEstimatesAndExpireAfterNinetyMinutes(t *testing.T) {
	f, ctx := newFx(t)
	r, err := f.c.RequestRide(ctx, f.robin, "At the library door", []string{f.julesMem, f.patMem})
	if err != nil || r.Status != RideOpen || len(r.Answers) != 2 || len(f.sent) != 2 {
		t.Fatalf("request: %v %+v %v", err, r, f.sent)
	}
	if _, err := f.c.AnswerRide(ctx, f.jules, r.ID, AnswerOnMyWay, 0); !errors.Is(err, ErrBad) {
		t.Fatalf("on my way needs an estimate: %v", err)
	}
	f.sent = nil
	jr, err := f.c.AnswerRide(ctx, f.jules, r.ID, AnswerOnMyWay, 12)
	if err != nil || len(jr.Answers) != 1 || jr.Answers[0].EtaMin != 12 || jr.Answers[0].EtaState != EtaOK {
		t.Fatalf("answer: %v %+v", err, jr)
	}
	if len(f.sent) != 1 || f.sent[0].account != "acc_robin" {
		t.Fatalf("the asker is told: %v", f.sent)
	}
	if _, err := f.c.AnswerRide(ctx, f.pat, r.ID, AnswerCannot, 0); err != nil {
		t.Fatal(err)
	}
	ask, _ := f.c.Rides(ctx, f.robin)
	if len(ask) != 1 || len(ask[0].Answers) != 2 {
		t.Fatalf("the asker sees every answer: %+v", ask)
	}
	jl, _ := f.c.Rides(ctx, f.jules)
	if len(jl) != 1 || len(jl[0].Answers) != 1 || jl[0].Answers[0].MembershipID != f.julesMem {
		t.Fatalf("a recipient sees only their own answer: %+v", jl)
	}
	*f.now = f.now.Add(25 * time.Minute)
	ask, _ = f.c.Rides(ctx, f.robin)
	var stale string
	for _, a := range ask[0].Answers {
		if a.Answer == AnswerOnMyWay {
			stale = a.EtaState
		}
	}
	if stale != EtaStale {
		t.Fatalf("an estimate not refreshed for 20 minutes is stale: %q", stale)
	}
	*f.now = f.now.Add(65 * time.Minute) // 90 minutes after the request
	if ask, _ = f.c.Rides(ctx, f.robin); ask[0].Status != RideExpired {
		t.Fatalf("it ends by itself: %+v", ask[0])
	}
	if _, err := f.c.AnswerRide(ctx, f.jules, r.ID, AnswerOnMyWay, 5); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no answering an ended request: %v", err)
	}
}

func TestOnlyTheAskerEndsARideAndRecipientsAreChecked(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.RequestRide(ctx, f.robin, "", nil); !errors.Is(err, ErrBad) {
		t.Fatalf("someone must be asked: %v", err)
	}
	if _, err := f.c.RequestRide(ctx, f.robin, "", []string{f.robinMem}); !errors.Is(err, ErrBad) {
		t.Fatalf("not myself: %v", err)
	}
	r, _ := f.c.RequestRide(ctx, f.robin, "Pick me up", []string{f.julesMem})
	if _, err := f.c.EndRide(ctx, f.jules, r.ID, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a recipient cannot end it: %v", err)
	}
	if _, err := f.c.AnswerRide(ctx, f.pat, r.ID, AnswerOnMyWay, 5); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone who was not asked cannot answer: %v", err)
	}
	done, err := f.c.EndRide(ctx, f.robin, r.ID, true)
	if err != nil || done.Status != RideDone {
		t.Fatalf("picked up: %v %+v", err, done)
	}
	if _, err := f.c.EndRide(ctx, f.robin, r.ID, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("already ended: %v", err)
	}
}
