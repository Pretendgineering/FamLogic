package chat

import (
	"testing"
	"time"
)

func TestUnreadForGivesCountAndLatestNeverText(t *testing.T) {
	f, ctx := newFx(t)
	ch := channelOf(t, f)
	got, err := f.c.UnreadFor(ctx, f.sam.GroupID, f.sam.AccountID, ch)
	if err != nil || got.Count != 0 || got.Latest != "" {
		t.Fatalf("nothing yet: %+v %v", got, err)
	}
	f.c.Send(ctx, f.pat, ch, "one")
	f.tick(time.Second)
	f.c.Send(ctx, f.sam, ch, "my own does not count")
	f.tick(time.Second)
	f.c.Send(ctx, f.pat, ch, "two")
	got, err = f.c.UnreadFor(ctx, f.sam.GroupID, f.sam.AccountID, ch)
	if err != nil || got.Count != 2 || got.Latest == "" {
		t.Fatalf("two from others: %+v %v", got, err)
	}
	f.tick(time.Second)
	if err := f.c.MarkRead(ctx, f.sam, ch); err != nil {
		t.Fatal(err)
	}
	got, _ = f.c.UnreadFor(ctx, f.sam.GroupID, f.sam.AccountID, ch)
	if got.Count != 0 || got.Latest != "" {
		t.Fatalf("read: %+v", got)
	}
}

func TestUnreadForIsZeroForSomeoneNotInTheConversation(t *testing.T) {
	f, ctx := newFx(t)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	f.c.Send(ctx, f.pat, dm.ID, "private hello")
	got, err := f.c.UnreadFor(ctx, f.sam.GroupID, f.sam.AccountID, dm.ID)
	if err != nil || got.Count != 0 || got.Latest != "" {
		t.Fatalf("an outsider is told nothing: %+v %v", got, err)
	}
	got, err = f.c.UnreadFor(ctx, f.sam.GroupID, f.sam.AccountID, "no-such-conversation")
	if err != nil || got.Count != 0 {
		t.Fatalf("a missing conversation is nothing to alert about: %+v %v", got, err)
	}
	got, _ = f.c.UnreadFor(ctx, f.robin.GroupID, f.robin.AccountID, dm.ID)
	if got.Count != 1 {
		t.Fatalf("the other person in the DM has one: %+v", got)
	}
}
