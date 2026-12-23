package chat

import (
	"errors"
	"testing"
	"time"
)

func TestBlockingHidesThePersonStopsDirectMessagesBothWaysAndTellsNoOne(t *testing.T) {
	f, ctx := newFx(t)
	dm, err := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Send(ctx, f.sam, dm.ID, "hello"); err != nil {
		t.Fatal(err)
	}
	if err := f.c.Block(ctx, f.pat, f.samM, true); err != nil {
		t.Fatal(err)
	}
	if err := f.c.Block(ctx, f.pat, f.samM, true); err != nil {
		t.Fatalf("blocking twice is the same as once: %v", err)
	}
	if err := f.c.Block(ctx, f.pat, f.patM, true); !errors.Is(err, ErrBad) {
		t.Fatalf("no blocking yourself: %v", err)
	}
	if ms, _ := f.c.Messages(ctx, f.pat, dm.ID, 0); has(ms, "hello") {
		t.Fatal("what a blocked person sent earlier is hidden from the one who blocked")
	}
	if _, err := f.c.Send(ctx, f.sam, dm.ID, "still there?"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("the blocked person cannot send a direct message: %v", err)
	}
	if _, err := f.c.Send(ctx, f.pat, dm.ID, "hi"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("nor can the one who blocked, until they unblock: %v", err)
	}
	if _, err := f.c.Start(ctx, f.sam, StartInput{With: []string{f.patM}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("no new conversation between them: %v", err)
	}
	if _, err := f.c.Start(ctx, f.pat, StartInput{Title: "All three", With: []string{f.samM, f.julesM}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("nor a group with them in it, started by the blocker: %v", err)
	}
	list, _ := f.c.Blocked(ctx, f.pat)
	if len(list) != 1 || list[0].Name != "Sam" {
		t.Fatalf("my block list: %+v", list)
	}
	if other, _ := f.c.Blocked(ctx, f.sam); len(other) != 0 {
		t.Fatalf("the blocked person's own list is empty and shows nothing about being blocked: %+v", other)
	}
	if err := f.c.Block(ctx, f.pat, f.samM, false); err != nil {
		t.Fatal(err)
	}
	if ms, _ := f.c.Messages(ctx, f.pat, dm.ID, 0); !has(ms, "hello") {
		t.Fatal("unblocking brings the messages back")
	}
	if _, err := f.c.Send(ctx, f.sam, dm.ID, "back"); err != nil {
		t.Fatalf("and the conversation again: %v", err)
	}
}

func TestBlockingOnlyHidesInSharedSpacesFromTheOneWhoBlockedAndSendsNothingToThem(t *testing.T) {
	f, ctx := newFx(t)
	ch, _ := f.c.Channel(ctx, f.pat)
	f.c.Send(ctx, f.sam, ch.ID, "from sam")
	f.c.Send(ctx, f.jules, ch.ID, "from jules")
	f.c.Block(ctx, f.pat, f.samM, true)
	ms, _ := f.c.Messages(ctx, f.pat, ch.ID, 0)
	if has(ms, "from sam") || !has(ms, "from jules") {
		t.Fatalf("the family channel hides only the blocked person for the one who blocked: %v", texts(ms))
	}
	if ms, _ := f.c.Messages(ctx, f.jules, ch.ID, 0); !has(ms, "from sam") {
		t.Fatal("everyone else still sees them")
	}
	before := len(f.sent)
	if _, err := f.c.Send(ctx, f.sam, ch.ID, "again"); err != nil {
		t.Fatalf("a blocked person may still post in a shared space: %v", err)
	}
	for _, n := range f.sent[before:] {
		if n.account == "acc_pat" {
			t.Fatal("the one who blocked is not notified of what the blocked person posts")
		}
	}
}

func TestAGuardianWhoBlockedTheChildStillReadsTheSupervisedInterval(t *testing.T) {
	f, ctx := newFx(t)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	f.c.SetSupervision(ctx, f.jules, f.robinM, true)
	f.tick(time.Minute)
	f.c.Send(ctx, f.robin, dm.ID, "during")
	if err := f.c.Block(ctx, f.jules, f.robinM, true); err != nil {
		t.Fatal(err)
	}
	f.tick(time.Minute)
	if got, err := f.c.Messages(ctx, f.jules, dm.ID, 0); err != nil || !has(got, "during") {
		t.Fatalf("a block hides messages from the one who blocked, but never takes away what supervision reads: %v %v", err, got)
	}
}
