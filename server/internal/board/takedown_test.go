package board

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// A new notice tells the other people who can read it unless the poster says not to, once each, and never the poster.
func TestANewNoticeNotifiesUnlessThePosterSaysNot(t *testing.T) {
	f, ctx := newFx(t)
	k := &sink{}
	f.c.Notify = k
	fam, _ := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Family", Audience: everyone(), ChangeID: "tb1"})
	if _, err := f.c.CreateNotice(ctx, f.robin, NoticeInput{BoardID: fam.ID, Title: "Dentist", Text: "Moved to Friday", Notify: false, ChangeID: "tn1"}); err != nil {
		t.Fatal(err)
	}
	if len(k.got) != 0 {
		t.Fatalf("a quiet post told people: %+v", k.got)
	}
	in := NoticeInput{BoardID: fam.ID, Title: "Pool rules", Text: "Walk", Notify: true, ChangeID: "tn2"}
	if _, err := f.c.CreateNotice(ctx, f.robin, in); err != nil {
		t.Fatal(err)
	}
	if len(k.to("acc_jules")) != 1 || len(k.to("acc_casey")) != 1 || len(k.to("acc_robin")) != 0 {
		t.Fatalf("who was told: %+v", k.got)
	}
	if p := k.to("acc_jules")[0].Preview; !strings.Contains(p, "Pool rules") {
		t.Fatalf("%q", p)
	}
	// a retry of the same post (same change id) tells nobody twice
	if _, err := f.c.CreateNotice(ctx, f.robin, in); err != nil {
		t.Fatal(err)
	}
	if len(k.to("acc_jules")) != 1 {
		t.Fatalf("a retry told again: %+v", k.got)
	}
	// a private board's notice reaches nobody else
	mine, err := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Mine", ChangeID: "tb2"})
	if err != nil {
		t.Fatal(err)
	}
	k.got = nil
	if _, err := f.c.CreateNotice(ctx, f.robin, NoticeInput{BoardID: mine.ID, Text: "Gift ideas", Notify: true, ChangeID: "tn3"}); err != nil {
		t.Fatal(err)
	}
	if len(k.got) != 0 {
		t.Fatalf("a private notice told someone: %+v", k.got)
	}
}

// Taken-down notices can be put back for 30 days by their author or a Group Admin, and by no one else.
func TestATakenDownNoticeCanBePutBackForThirtyDays(t *testing.T) {
	f, ctx := newFx(t)
	fam, _ := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Family", Audience: everyone(), ChangeID: "pb1"})
	n, err := f.c.CreateNotice(ctx, f.robin, NoticeInput{BoardID: fam.ID, Title: "Bins", Text: "Tuesday", ChangeID: "pn1"})
	if err != nil {
		t.Fatal(err)
	}
	if l, _ := f.c.TakenDown(ctx, f.robin, fam.ID); len(l) != 0 {
		t.Fatalf("%v", l)
	}
	if err := f.c.DeleteNotice(ctx, f.robin, n.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.c.Notices(ctx, f.casey, fam.ID); len(l) != 0 {
		t.Fatalf("a taken down notice still shows: %v", l)
	}
	l, err := f.c.TakenDown(ctx, f.robin, fam.ID)
	if err != nil || len(l) != 1 || l[0].ID != n.ID || l[0].Text != "Tuesday" {
		t.Fatalf("the author sees it: %+v %v", l, err)
	}
	if l, _ := f.c.TakenDown(ctx, f.jules, fam.ID); len(l) != 1 {
		t.Fatalf("a Group Admin sees it: %v", l)
	}
	if l, _ := f.c.TakenDown(ctx, f.casey, fam.ID); len(l) != 0 {
		t.Fatalf("someone else sees it: %v", l)
	}
	if err := f.c.PutBack(ctx, f.casey, n.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else put it back: %v", err)
	}
	if err := f.c.PutBack(ctx, f.robin, n.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.c.Notices(ctx, f.casey, fam.ID); len(l) != 1 {
		t.Fatalf("not back: %v", l)
	}
	// after thirty days it can no longer be put back from the board
	f.c.DeleteNotice(ctx, f.robin, n.ID)
	*f.now = f.now.Add(31 * 24 * time.Hour)
	if l, _ := f.c.TakenDown(ctx, f.robin, fam.ID); len(l) != 0 {
		t.Fatalf("an old one is listed: %v", l)
	}
	if err := f.c.PutBack(ctx, f.robin, n.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}
