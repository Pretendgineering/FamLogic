package chat

import (
	"errors"
	"strings"
	"testing"
)

func TestOnlyWhoStartedAGroupConversationCanRemoveSomeoneAndNoticeSaysSo(t *testing.T) {
	f, ctx := newFx(t)
	g, err := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM, f.julesM}, Title: "Plans"})
	if err != nil {
		t.Fatal(err)
	}
	// A Group Admin who did not start it has no such power.
	if err := f.c.RemovePerson(ctx, f.jules, g.ID, f.samM); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a Group Admin removed someone from a private conversation: %v", err)
	}
	if err := f.c.RemovePerson(ctx, f.pat, g.ID, f.patM); !errors.Is(err, ErrBad) {
		t.Fatalf("the starter removed themselves instead of leaving: %v", err)
	}
	if err := f.c.RemovePerson(ctx, f.pat, g.ID, f.samM); err != nil {
		t.Fatal(err)
	}
	ms, _ := f.c.Messages(ctx, f.pat, g.ID, 0)
	if n := strings.Join(noticeTexts(ms), "|"); !strings.Contains(n, "Sam was removed by Pat") {
		t.Fatalf("a notice should say who was removed and by whom: %v", n)
	}
	if _, err := f.c.Messages(ctx, f.sam, g.ID, 0); err == nil {
		// Sam may still read what was sent while in, but sees nothing new.
		f.c.Send(ctx, f.pat, g.ID, "after")
		ms2, _ := f.c.Messages(ctx, f.sam, g.ID, 0)
		for _, m := range ms2 {
			if m.Text == "after" {
				t.Fatal("a removed person reads what was sent after")
			}
		}
	}
	if _, err := f.c.Send(ctx, f.sam, g.ID, "still here?"); err == nil {
		t.Fatal("a removed person can still write")
	}
	// Two people remain: removing another would leave one.
	if err := f.c.RemovePerson(ctx, f.pat, g.ID, f.julesM); !errors.Is(err, ErrBad) {
		t.Fatalf("a conversation was emptied to one person: %v", err)
	}
}

func TestRemovingAChildFromAConversationDoesNotEndSupervisionOfIt(t *testing.T) {
	f, ctx := newFx(t)
	for _, other := range []string{f.patM, f.samM, f.julesM} {
		f.c.ApproveContact(ctx, f.jules, f.robinM, other, true)
	}
	g, err := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM, f.samM}, Title: "Plans"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.SetSupervision(ctx, f.jules, f.robinM, true); err != nil {
		t.Fatal(err)
	}
	f.tick(1)
	if _, err := f.c.Send(ctx, f.robin, g.ID, "hi"); err != nil {
		t.Fatal(err)
	}
	f.tick(1)
	if err := f.c.RemovePerson(ctx, f.pat, g.ID, f.robinM); err != nil {
		t.Fatal(err)
	}
	// Jules still reads, through supervision, what Robin wrote while in the conversation.
	ms, err := f.c.Messages(ctx, f.jules, g.ID, 0)
	if err != nil {
		t.Fatalf("supervision should still read the conversation: %v", err)
	}
	found := false
	for _, m := range ms {
		if m.Text == "hi" {
			found = true
		}
	}
	if !found {
		t.Fatal("the guardian lost what was written while the child was in")
	}
	// But nothing sent after the child was removed: supervision follows the child, who is no longer there.
	f.tick(1)
	if _, err := f.c.Send(ctx, f.pat, g.ID, "after the child left"); err != nil {
		t.Fatal(err)
	}
	ms, err = f.c.Messages(ctx, f.jules, g.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.Text == "after the child left" {
			t.Fatal("the guardian reads messages sent after the supervised child was removed")
		}
	}
}
