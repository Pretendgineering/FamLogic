package chat

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestStartingAndJoiningAGroupConversationLeavesPermanentNoticesAndNoHistory(t *testing.T) {
	f, ctx := newFx(t)
	m3, err := f.c.Start(ctx, f.pat, StartInput{Title: "Trio", With: []string{f.samM, f.julesM}})
	if err != nil {
		t.Fatal(err)
	}
	ms, _ := f.c.Messages(ctx, f.sam, m3.ID, 0)
	if n := noticeTexts(ms); len(n) != 1 || !strings.Contains(n[0], "Pat started this conversation with Sam and Jules") || !strings.Contains(n[0], "only messages sent from now on") {
		t.Fatalf("a start notice: %v", n)
	}
	f.c.Send(ctx, f.pat, m3.ID, "secret plan")
	f.tick(time.Minute)
	if _, err := f.c.AddPeople(ctx, f.sam, m3.ID, []string{f.robinM}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child who may only message approved contacts cannot be added by someone they have not approved: %v", err)
	}
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.samM, true)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.julesM, true)
	if _, err := f.c.AddPeople(ctx, f.sam, m3.ID, []string{f.robinM}); err != nil {
		t.Fatal(err)
	}
	rm, err := f.c.Messages(ctx, f.robin, m3.ID, 0)
	if err != nil || has(rm, "secret plan") {
		t.Fatalf("a new person sees nothing from before: %v %v", err, texts(rm))
	}
	n := noticeTexts(rm)
	if len(n) == 0 || !strings.Contains(n[0], "Sam added Robin") || !strings.Contains(n[0], "none from before") {
		t.Fatalf("a join notice that says what history they got: %v", n)
	}
	if _, err := f.c.AddPeople(ctx, f.sam, m3.ID, []string{f.robinM}); !errors.Is(err, ErrBad) {
		t.Fatalf("already here: %v", err)
	}
}

func TestAddingAThirdPersonToAOneToOneMakesASeparateConversationAndLeavingIsAnnounced(t *testing.T) {
	f, ctx := newFx(t)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	f.c.Send(ctx, f.pat, dm.ID, "just us")
	g, err := f.c.AddPeople(ctx, f.pat, dm.ID, []string{f.julesM})
	if err != nil || g.ID == dm.ID || g.Kind != KindMulti {
		t.Fatalf("a separate group conversation: %v %+v", err, g)
	}
	if ms, _ := f.c.Messages(ctx, f.jules, dm.ID, 0); len(ms) != 0 {
		t.Fatalf("the original stays private: %v", texts(ms))
	}
	if ms, _ := f.c.Messages(ctx, f.jules, g.ID, 0); has(ms, "just us") {
		t.Fatal("and nothing from it comes along")
	}
	if err := f.c.Leave(ctx, f.pat, dm.ID); !errors.Is(err, ErrBad) {
		t.Fatalf("a one to one chat is not left: %v", err)
	}
	ch, _ := f.c.Channel(ctx, f.pat)
	if err := f.c.Leave(ctx, f.pat, ch.ID); !errors.Is(err, ErrBad) {
		t.Fatalf("nor the family channel: %v", err)
	}
	if _, err := f.c.AddPeople(ctx, f.pat, ch.ID, []string{f.julesM}); !errors.Is(err, ErrBad) {
		t.Fatalf("the channel is not added to this way: %v", err)
	}
	f.tick(time.Minute)
	if err := f.c.Leave(ctx, f.sam, g.ID); err != nil {
		t.Fatal(err)
	}
	jm, _ := f.c.Messages(ctx, f.jules, g.ID, 0)
	n := noticeTexts(jm)
	if len(n) < 2 || !strings.Contains(n[0], "Sam left") {
		t.Fatalf("a leave notice for the people who stay: %v", n)
	}
	f.tick(time.Minute)
	f.c.Send(ctx, f.pat, g.ID, "after Sam left")
	if sm, _ := f.c.Messages(ctx, f.sam, g.ID, 0); has(sm, "after Sam left") {
		t.Fatal("a person who left reads nothing sent afterwards")
	}
	if _, err := f.c.Send(ctx, f.sam, g.ID, "hello?"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("and cannot send: %v", err)
	}
	if _, err := f.c.AddPeople(ctx, f.pat, g.ID, []string{f.samM}); !errors.Is(err, ErrBad) {
		t.Fatalf("someone who left is not added back this way: %v", err)
	}
	if err := f.c.Leave(ctx, f.sam, g.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("twice: %v", err)
	}
}

func TestAddingASupervisedChildOrBlockedPersonFollowsTheSameRules(t *testing.T) {
	f, ctx := newFx(t)
	g, _ := f.c.Start(ctx, f.pat, StartInput{Title: "Three", With: []string{f.samM, f.julesM}})
	f.c.Block(ctx, f.sam, f.patM, true)
	if _, err := f.c.AddPeople(ctx, f.pat, g.ID, []string{f.julesM}); !errors.Is(err, ErrBad) {
		t.Fatalf("already in: %v", err)
	}
	if _, err := f.c.AddPeople(ctx, f.sam, g.ID, []string{f.robinM}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("approved contacts first: %v", err)
	}
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.samM, true)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.julesM, true)
	f.c.SetSupervision(ctx, f.jules, f.robinM, true)
	got, err := f.c.AddPeople(ctx, f.jules, g.ID, []string{f.robinM})
	if err != nil || !got.Supervised {
		t.Fatalf("a supervised child joining makes the conversation show as supervised to everyone: %v %+v", err, got)
	}
}
