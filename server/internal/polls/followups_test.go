package polls

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

type bell struct{ got []notify.Notice }

func (b *bell) Notify(_ context.Context, n notify.Notice) (notify.Outcome, int, error) {
	b.got = append(b.got, n)
	return "", 1, nil
}

type dest struct {
	calls  int
	winner string
	params SendParams
	fail   error
}

func (d *dest) Send(_ context.Context, _ records.Actor, _ Poll, w Option, p SendParams) (string, error) {
	d.calls++
	d.winner, d.params = w.Text, p
	if d.fail != nil {
		return "", d.fail
	}
	return "ml_1", nil
}

func TestClosingNoticeGoesOutOnceToEveryoneItIsFor(t *testing.T) {
	f, ctx := newFx(t)
	b := &bell{}
	f.c.Notify = b
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	p := f.poll(t, ctx, h.ID, nil)
	if n, _ := f.c.SweepClosed(ctx); n != 0 {
		t.Fatalf("a notice for a poll still open: %d", n)
	}
	f.c.Close(ctx, f.jules, p.ID, "c")
	n, err := f.c.SweepClosed(ctx)
	if err != nil || n != 3 || len(b.got) != 3 {
		t.Fatalf("%v %d %+v", err, n, b.got)
	}
	for _, g := range b.got {
		if g.Category != Family || g.RecordRef != p.ID || g.GroupID != f.group {
			t.Fatalf("notice: %+v", g)
		}
	}
	if n, _ := f.c.SweepClosed(ctx); n != 0 {
		t.Fatalf("the notice went out twice: %d", n)
	}
}

func TestAPollThatClosesByTimeIsNoticedAndAChosenAudienceOnlyHearsItself(t *testing.T) {
	f, ctx := newFx(t)
	b := &bell{}
	f.c.Notify = b
	h := f.host(t, ctx, f.jules, policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.robinMem}}, "h1")
	f.poll(t, ctx, h.ID, func(in *Input) { in.Closes = f.now.Add(time.Hour).Format(time.RFC3339) })
	*f.now = f.now.Add(2 * time.Hour)
	n, _ := f.c.SweepClosed(ctx)
	if n != 2 {
		t.Fatalf("maker and the one chosen person only, got %d: %+v", n, b.got)
	}
	for _, g := range b.got {
		if g.AccountID == "acc_casey" {
			t.Fatal("someone outside the audience was told")
		}
	}
}

func TestSendingTheWinner(t *testing.T) {
	f, ctx := newFx(t)
	d := &dest{}
	f.c.Destinations = map[string]Destination{"meal": d}
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	p := f.poll(t, ctx, h.ID, nil)
	if _, err := f.c.Send(ctx, f.jules, p.ID, "meal", "", SendParams{}); !errors.Is(err, ErrBad) {
		t.Fatalf("sending before it closed: %v", err)
	}
	f.c.Vote(ctx, f.robin, p.ID, []string{p.Options[1].ID})
	f.c.Close(ctx, f.jules, p.ID, "c")
	if _, err := f.c.Send(ctx, f.jules, p.ID, "nowhere", "", SendParams{}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unknown destination: %v", err)
	}
	got, err := f.c.Send(ctx, f.jules, p.ID, "meal", "", SendParams{Day: "2026-12-25", Slot: "dinner"})
	if err != nil || d.winner != "Tacos" || d.params.Day != "2026-12-25" || len(got.SentTo) != 1 || got.SentTo[0] != "meal" {
		t.Fatalf("%v %+v %+v", err, d, got.SentTo)
	}
	if _, err := f.c.Send(ctx, f.robin, p.ID, "meal", "", SendParams{}); !errors.Is(err, ErrAlreadySent) || d.calls != 1 {
		t.Fatalf("sent twice: %v %d", err, d.calls)
	}
}

func TestSendingNeedsAClearWinnerOrAChoice(t *testing.T) {
	f, ctx := newFx(t)
	d := &dest{}
	f.c.Destinations = map[string]Destination{"meal": d}
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	p := f.poll(t, ctx, h.ID, nil)
	f.c.Vote(ctx, f.robin, p.ID, []string{p.Options[0].ID})
	f.c.Vote(ctx, f.jules, p.ID, []string{p.Options[1].ID})
	f.c.Close(ctx, f.jules, p.ID, "c")
	if _, err := f.c.Send(ctx, f.jules, p.ID, "meal", "", SendParams{}); !errors.Is(err, ErrBad) || d.calls != 0 {
		t.Fatalf("a tie was sent: %v", err)
	}
	if _, err := f.c.Send(ctx, f.jules, p.ID, "meal", "opt_nope", SendParams{}); !errors.Is(err, ErrBad) {
		t.Fatalf("an option that is not on the poll: %v", err)
	}
	if _, err := f.c.Send(ctx, f.jules, p.ID, "meal", p.Options[0].ID, SendParams{}); err != nil || d.winner != "Pizza" {
		t.Fatalf("a chosen option: %v %q", err, d.winner)
	}
}

func TestAFailedSendCanBeTriedAgain(t *testing.T) {
	f, ctx := newFx(t)
	d := &dest{fail: records.ErrNotAllowed}
	f.c.Destinations = map[string]Destination{"meal": d}
	h := f.host(t, ctx, f.jules, everyone(), "h1")
	p := f.poll(t, ctx, h.ID, nil)
	f.c.Vote(ctx, f.robin, p.ID, []string{p.Options[0].ID})
	f.c.Close(ctx, f.jules, p.ID, "c")
	if _, err := f.c.Send(ctx, f.robin, p.ID, "meal", "", SendParams{}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("%v", err)
	}
	d.fail = nil
	if _, err := f.c.Send(ctx, f.jules, p.ID, "meal", "", SendParams{}); err != nil {
		t.Fatalf("the failed attempt blocked a good one: %v", err)
	}
}

func TestRealignMakesPollsFollowTheirHostsNewAudience(t *testing.T) {
	f, ctx := newFx(t)
	h := f.host(t, ctx, f.jules, everyone(), "ra1")
	p := f.poll(t, ctx, h.ID, nil)
	other := f.host(t, ctx, f.jules, everyone(), "ra2")
	q := f.poll(t, ctx, other.ID, nil)
	if _, err := f.c.Get(ctx, f.robin, p.ID); err != nil {
		t.Fatalf("Robin cannot see it before: %v", err)
	}
	// The host is unshared from Robin: only Jules (its owner) sees it now.
	only := HostInfo{Owner: f.julesMem, Class: records.ClassShared, Audience: policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.julesMem}}}
	n, err := f.c.Realign(ctx, f.group, h.ID, only)
	if err != nil || n != 1 {
		t.Fatalf("realigned %d: %v", n, err)
	}
	if _, err := f.c.Get(ctx, f.robin, p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Robin still reads a poll on a host he lost: %v", err)
	}
	if _, err := f.c.Get(ctx, f.jules, p.ID); err != nil {
		t.Fatalf("the owner lost the poll: %v", err)
	}
	// A poll on another host is untouched.
	if _, err := f.c.Get(ctx, f.robin, q.ID); err != nil {
		t.Fatalf("a poll on another host changed: %v", err)
	}
	// Sharing it again brings Robin back.
	if _, err := f.c.Realign(ctx, f.group, h.ID, HostInfo{Owner: f.julesMem, Class: records.ClassShared, Audience: everyone()}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Get(ctx, f.robin, p.ID); err != nil {
		t.Fatalf("Robin cannot see it after sharing again: %v", err)
	}
	if n, err := f.c.Realign(ctx, f.group, "no-such-host", only); err != nil || n != 0 {
		t.Fatalf("a host with no polls: %d %v", n, err)
	}
}
