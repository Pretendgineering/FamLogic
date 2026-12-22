package polls

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// host makes a record for polls to hang off, shared with the given audience.
func (f *fx) host(t *testing.T, ctx context.Context, a records.Actor, aud policy.Audience, id string) records.Record {
	t.Helper()
	res, err := f.rs.Create(ctx, a, records.CreateInput{Family: "board", Schema: 1, Class: records.ClassShared, Audience: aud, ChangeID: id,
		Payload: map[string]any{"kind": "board", "name": "Fridge"}})
	if err != nil {
		t.Fatal(err)
	}
	return res.Record
}

func everyone() policy.Audience { return policy.Audience{Kind: policy.AudienceEveryone} }

func (f *fx) poll(t *testing.T, ctx context.Context, host string, mod func(*Input)) Poll {
	t.Helper()
	in := Input{HostID: host, Question: "Pizza or tacos?", Options: []string{"Pizza", "Tacos"}, ChangeID: "p-" + time.Now().Format("150405.000000000")}
	if mod != nil {
		mod(&in)
	}
	p, err := f.c.Create(ctx, f.jules, in)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestEveryoneCanVoteIncludingAChildButOnlyAdultsMake(t *testing.T) {
	f, ctx := newFx(t)
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	p := f.poll(t, ctx, h.ID, nil)
	if _, err := f.c.Create(ctx, f.casey, Input{HostID: h.ID, Question: "q", Options: []string{"a", "b"}, ChangeID: "c1"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a young child made a poll: %v", err)
	}
	got, err := f.c.Vote(ctx, f.casey, p.ID, []string{p.Options[1].ID})
	if err != nil || !got.Voted || got.MyChoices[0] != p.Options[1].ID {
		t.Fatalf("child vote: %v %+v", err, got)
	}
	if _, err := f.c.Vote(ctx, f.robin, p.ID, []string{p.Options[0].ID}); err != nil {
		t.Fatal(err)
	}
}

func TestPollFollowsTheHostAudience(t *testing.T) {
	f, ctx := newFx(t)
	h := f.host(t, ctx, f.jules, policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.robinMem}}, "h1")
	p := f.poll(t, ctx, h.ID, nil)
	if _, err := f.c.Get(ctx, f.robin, p.ID); err != nil {
		t.Fatalf("someone on the host's audience cannot see the poll: %v", err)
	}
	if _, err := f.c.Get(ctx, f.casey, p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone off the audience saw the poll: %v", err)
	}
	if _, err := f.c.Vote(ctx, f.casey, p.ID, []string{p.Options[0].ID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone off the audience voted: %v", err)
	}
	if list, _ := f.c.OnHost(ctx, f.casey, h.ID); len(list) != 0 {
		t.Fatal("the poll was listed for someone who cannot see it")
	}
	// Nobody can hang a poll off a host they cannot read.
	if _, err := f.c.Create(ctx, f.robin, Input{HostID: f.host(t, ctx, f.jules, policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.julesMem}}, "h2").ID,
		Question: "q", Options: []string{"a", "b"}, ChangeID: "c2"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a poll on an unreadable host: %v", err)
	}
}

func TestVotesChangeUntilItClosesAndSingleChoiceTakesOne(t *testing.T) {
	f, ctx := newFx(t)
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	p := f.poll(t, ctx, h.ID, nil)
	a, b := p.Options[0].ID, p.Options[1].ID
	if _, err := f.c.Vote(ctx, f.robin, p.ID, []string{a, b}); !errors.Is(err, ErrBad) {
		t.Fatalf("two choices on a single-choice poll: %v", err)
	}
	if _, err := f.c.Vote(ctx, f.robin, p.ID, []string{"opt_nope"}); !errors.Is(err, ErrBad) {
		t.Fatalf("an option that is not on the poll: %v", err)
	}
	f.c.Vote(ctx, f.robin, p.ID, []string{a})
	got, _ := f.c.Vote(ctx, f.robin, p.ID, []string{b})
	if got.MyChoices[0] != b || *got.VoterCount != 1 || *got.Options[0].Votes != 0 || *got.Options[1].Votes != 1 {
		t.Fatalf("a changed vote was counted twice or not moved: %+v", got)
	}
	got, _ = f.c.Vote(ctx, f.robin, p.ID, nil)
	if got.Voted {
		t.Fatal("a withdrawn vote is still there")
	}
	f.c.Vote(ctx, f.robin, p.ID, []string{b})
	if _, err := f.c.Close(ctx, f.jules, p.ID, "close1"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Vote(ctx, f.robin, p.ID, []string{a}); !errors.Is(err, ErrClosed) {
		t.Fatalf("voting after it closed: %v", err)
	}
}

func TestMultipleChoice(t *testing.T) {
	f, ctx := newFx(t)
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	p := f.poll(t, ctx, h.ID, func(in *Input) { in.Multiple = true; in.Options = []string{"Mon", "Tue", "Wed"} })
	got, err := f.c.Vote(ctx, f.robin, p.ID, []string{p.Options[0].ID, p.Options[2].ID})
	if err != nil || len(got.MyChoices) != 2 {
		t.Fatalf("%v %+v", err, got)
	}
	if _, err := f.c.Vote(ctx, f.robin, p.ID, []string{p.Options[0].ID, p.Options[0].ID}); !errors.Is(err, ErrBad) {
		t.Fatalf("the same option twice: %v", err)
	}
}

func TestResultsShowWhenTheSettingSays(t *testing.T) {
	f, ctx := newFx(t)
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	always := f.poll(t, ctx, h.ID, func(in *Input) { in.Results = ResultsAlways })
	afterVote := f.poll(t, ctx, h.ID, nil)
	afterClose := f.poll(t, ctx, h.ID, func(in *Input) { in.Results = ResultsAfterClose })
	if g, _ := f.c.Get(ctx, f.robin, always.ID); !g.ResultsVisible {
		t.Fatal("always: results hidden")
	}
	if g, _ := f.c.Get(ctx, f.robin, afterVote.ID); g.ResultsVisible || g.Options[0].Votes != nil {
		t.Fatal("after_vote: results shown before voting")
	}
	g, _ := f.c.Vote(ctx, f.robin, afterVote.ID, []string{afterVote.Options[0].ID})
	if !g.ResultsVisible || *g.Options[0].Votes != 1 {
		t.Fatalf("after_vote: results hidden after voting: %+v", g)
	}
	g, _ = f.c.Vote(ctx, f.robin, afterClose.ID, []string{afterClose.Options[0].ID})
	if g.ResultsVisible {
		t.Fatal("after_close: results shown while open, even to the voter")
	}
	if own, _ := f.c.Get(ctx, f.jules, afterClose.ID); own.ResultsVisible {
		t.Fatal("after_close: results shown to the poll's maker while open")
	}
	closed, _ := f.c.Close(ctx, f.jules, afterClose.ID, "cl")
	if !closed.ResultsVisible || *closed.Options[0].Votes != 1 {
		t.Fatalf("after_close: results hidden once closed: %+v", closed)
	}
}

func TestAnonymousPollNeverNamesVoters(t *testing.T) {
	f, ctx := newFx(t)
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	named := f.poll(t, ctx, h.ID, func(in *Input) { in.Results = ResultsAlways })
	anon := f.poll(t, ctx, h.ID, func(in *Input) { in.Results = ResultsAlways; in.Anonymous = true })
	for _, p := range []Poll{named, anon} {
		if _, err := f.c.Vote(ctx, f.robin, p.ID, []string{p.Options[0].ID}); err != nil {
			t.Fatal(err)
		}
	}
	n, _ := f.c.Get(ctx, f.jules, named.ID)
	if len(n.Options[0].Voters) != 1 || n.Options[0].Voters[0] != f.robinMem {
		t.Fatalf("a named poll should list who voted: %+v", n.Options[0])
	}
	an, _ := f.c.Get(ctx, f.jules, anon.ID)
	if len(an.Options[0].Voters) != 0 || *an.Options[0].Votes != 1 {
		t.Fatalf("an anonymous poll named a voter or lost the count: %+v", an.Options[0])
	}
	// The stored row holds a hash, not the membership id, and it differs per poll.
	var keys []string
	rows, _ := f.db.Query(`SELECT voter FROM poll_votes WHERE poll_id = ?`, anon.ID)
	for rows.Next() {
		var k string
		rows.Scan(&k)
		keys = append(keys, k)
	}
	rows.Close()
	if len(keys) != 1 || keys[0] == f.robinMem || len(keys) == 0 {
		t.Fatalf("anonymous voter key: %v", keys)
	}
	// The voter can still see and change their own vote.
	me, _ := f.c.Get(ctx, f.robin, anon.ID)
	if !me.Voted || me.MyChoices[0] != anon.Options[0].ID {
		t.Fatalf("the voter lost their own anonymous vote: %+v", me)
	}
	if got, _ := f.c.Vote(ctx, f.robin, anon.ID, []string{anon.Options[1].ID}); *got.VoterCount != 1 || *got.Options[1].Votes != 1 {
		t.Fatalf("changing an anonymous vote: %+v", got)
	}
}

func TestParticipantAddedOptions(t *testing.T) {
	f, ctx := newFx(t)
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	closed := f.poll(t, ctx, h.ID, nil)
	if _, err := f.c.AddOption(ctx, f.robin, closed.ID, "Sushi", "a1"); !errors.Is(err, ErrBad) {
		t.Fatalf("adding to a poll that does not allow it: %v", err)
	}
	p := f.poll(t, ctx, h.ID, func(in *Input) { in.AllowAdd = true })
	got, err := f.c.AddOption(ctx, f.casey, p.ID, "Sushi", "a2")
	if err != nil || len(got.Options) != 3 || got.Options[2].Text != "Sushi" || got.Options[2].AddedBy != f.caseyMem {
		t.Fatalf("%v %+v", err, got)
	}
	if _, err := f.c.AddOption(ctx, f.robin, p.ID, "sushi", "a3"); !errors.Is(err, ErrBad) {
		t.Fatalf("a duplicate option: %v", err)
	}
	f.c.Close(ctx, f.jules, p.ID, "c")
	if _, err := f.c.AddOption(ctx, f.robin, p.ID, "Soup", "a4"); !errors.Is(err, ErrClosed) {
		t.Fatalf("adding after close: %v", err)
	}
}

func TestClosingTimeAndWhoMayCloseByHand(t *testing.T) {
	f, ctx := newFx(t)
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	if _, err := f.c.Create(ctx, f.jules, Input{HostID: h.ID, Question: "q", Options: []string{"a", "b"}, Closes: "2020-01-01T00:00:00Z", ChangeID: "past"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a closing time in the past: %v", err)
	}
	p := f.poll(t, ctx, h.ID, func(in *Input) { in.Closes = f.now.Add(time.Hour).Format(time.RFC3339) })
	if _, err := f.c.Close(ctx, f.casey, p.ID, "x"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child closed someone else's poll: %v", err)
	}
	*f.now = f.now.Add(2 * time.Hour)
	g, _ := f.c.Get(ctx, f.robin, p.ID)
	if !g.Closed {
		t.Fatal("the poll did not close at its time")
	}
	if _, err := f.c.Vote(ctx, f.robin, p.ID, []string{p.Options[0].ID}); !errors.Is(err, ErrClosed) {
		t.Fatalf("voting after the closing time: %v", err)
	}
}

func TestValidation(t *testing.T) {
	f, ctx := newFx(t)
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	for name, in := range map[string]Input{
		"no question":  {HostID: h.ID, Options: []string{"a", "b"}, ChangeID: "1"},
		"one option":   {HostID: h.ID, Question: "q", Options: []string{"a"}, ChangeID: "2"},
		"same twice":   {HostID: h.ID, Question: "q", Options: []string{"a", "A"}, ChangeID: "3"},
		"blank option": {HostID: h.ID, Question: "q", Options: []string{"a", " "}, ChangeID: "4"},
		"bad results":  {HostID: h.ID, Question: "q", Options: []string{"a", "b"}, Results: "sometimes", ChangeID: "5"},
		"no change id": {HostID: h.ID, Question: "q", Options: []string{"a", "b"}},
		"unknown host": {HostID: "board_nope", Question: "q", Options: []string{"a", "b"}, ChangeID: "6"},
	} {
		if _, err := f.c.Create(ctx, f.jules, in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestVotesGoWithAPermanentlyDeletedPoll(t *testing.T) {
	f, ctx := newFx(t)
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	p := f.poll(t, ctx, h.ID, nil)
	f.c.Vote(ctx, f.robin, p.ID, []string{p.Options[0].ID})
	if err := f.c.Delete(ctx, f.jules, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Get(ctx, f.robin, p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("a deleted poll is still readable")
	}
	if err := f.rs.PermanentDelete(ctx, f.jules, p.ID, true); err != nil {
		t.Fatal(err)
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM poll_votes WHERE poll_id = ?`, p.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("%d votes left behind", n)
	}
}
