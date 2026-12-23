package kudos

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/store"
)

type fakeStars struct {
	balance map[string]int
	entries map[string]struct {
		member string
		amount int
	}
	n int
}

func (f *fakeStars) Award(_ context.Context, _ Actor, member string, amount int, _, changeID string) (string, error) {
	for id, e := range f.entries {
		if id == "e-"+changeID {
			_ = e
			return id, nil
		}
	}
	id := "e-" + changeID
	f.balance[member] += amount
	f.entries[id] = struct {
		member string
		amount int
	}{member, amount}
	return id, nil
}

func (f *fakeStars) Reverse(_ context.Context, _ Actor, entryID, _ string) (string, error) {
	e, ok := f.entries[entryID]
	if !ok {
		return "", ErrNotFound
	}
	f.balance[e.member] -= e.amount
	f.n++
	return fmt.Sprintf("rev%d", f.n), nil
}

type fakeFeed struct{ posts []string }

func (f *fakeFeed) CanPost(context.Context, Actor) (bool, error) { return true, nil }
func (f *fakeFeed) Post(_ context.Context, _ Actor, text, _ string) (string, error) {
	f.posts = append(f.posts, text)
	return fmt.Sprintf("post%d", len(f.posts)), nil
}

func TestKudosAndStars(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	for _, id := range []string{"acc_jules", "acc_robin", "acc_casey", "acc_mo"} {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	g := groups.NewService(db, func() time.Time { return now })
	cedar, err := g.Create(ctx, "acc_jules", "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	mem := map[string]string{"acc_jules": cedar.MembershipID}
	for _, who := range []struct{ acc, name string }{{"acc_robin", "Robin"}, {"acc_casey", "Casey"}, {"acc_mo", "Mo"}} {
		inv, _ := g.Invite(ctx, "acc_jules", cedar.GroupID)
		m, err := g.Accept(ctx, who.acc, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		mem[who.acc] = m.MembershipID
	}
	adjusters := map[string]bool{"acc_jules": true, "acc_robin": true}
	stars := &fakeStars{balance: map[string]int{}, entries: map[string]struct {
		member string
		amount int
	}{}}
	feed := &fakeFeed{}
	s := &Service{DB: db, Stars: stars, Feed: feed, Now: func() time.Time { return now },
		Allow: func(_ context.Context, acc, _, area, action string) (bool, error) {
			return area == "rewards" && action == "adjust" && adjusters[acc], nil
		}}
	act := func(acc string) Actor { return Actor{AccountID: acc, GroupID: cedar.GroupID} }
	robin, casey, mo, jules := act("acc_robin"), act("acc_casey"), act("acc_mo"), act("acc_jules")
	n := 0
	cid := func() string { n++; return fmt.Sprintf("c%d", n) }

	// An adult's stars are credited at once, and a public kudos reaches the Feed.
	k1, err := s.Give(ctx, robin, Input{To: mem["acc_casey"], Note: "Set the table without being asked", Stars: 3, ChangeID: cid()})
	if err != nil || k1.Status != StatusCredited || stars.balance[mem["acc_casey"]] != 3 || len(feed.posts) != 1 || feed.posts[0] != "Thank you, Casey: Set the table without being asked" {
		t.Fatalf("an adult's kudos: %+v %v %v %v", k1, err, stars.balance, feed.posts)
	}
	// The same change never gives twice.
	again, err := s.Give(ctx, robin, Input{To: mem["acc_casey"], Note: "Set the table without being asked", Stars: 3, ChangeID: "c1"})
	if err != nil || again.ID != k1.ID || stars.balance[mem["acc_casey"]] != 3 {
		t.Fatalf("a repeat: %+v %v %v", again, err, stars.balance)
	}
	// A child's stars wait; nothing is credited until an adult approves.
	k2, err := s.Give(ctx, casey, Input{To: mem["acc_mo"], Note: "Helped with my homework", Stars: 2, Private: true, ChangeID: cid()})
	if err != nil || k2.Status != StatusProposed || stars.balance[mem["acc_mo"]] != 0 || len(feed.posts) != 1 {
		t.Fatalf("a child's kudos: %+v %v %v", k2, err, stars.balance)
	}
	if _, err := s.Approve(ctx, casey, k2.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child approved stars: %v", err)
	}
	if l, _ := s.Waiting(ctx, mo); len(l) != 0 {
		t.Fatalf("a non-adult sees the waiting list: %v", l)
	}
	w, err := s.Waiting(ctx, jules)
	if err != nil || len(w) != 1 || w[0].Note != "" || !w[0].Private {
		t.Fatalf("waiting for an adult (private note hidden): %+v %v", w, err)
	}
	// A private kudos is for its two people only.
	if _, err := s.get(ctx, jules, mem["acc_jules"], k2.ID, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a private kudos read by a third person: %v", err)
	}
	if l, _ := s.Mine(ctx, jules, 0); len(l) != 0 {
		t.Fatalf("Mine lists someone else's kudos: %v", l)
	}
	ap, err := s.Approve(ctx, jules, k2.ID)
	if err != nil || ap.Status != StatusCredited || stars.balance[mem["acc_mo"]] != 2 {
		t.Fatalf("approve: %+v %v %v", ap, err, stars.balance)
	}
	if _, err := s.Approve(ctx, jules, k2.ID); !errors.Is(err, ErrBad) {
		t.Fatalf("approved twice: %v", err)
	}
	// A correction is a linked reversal, once.
	rv, err := s.Reverse(ctx, robin, k1.ID, "Given to the wrong child")
	if err != nil || rv.Status != StatusReversed || stars.balance[mem["acc_casey"]] != 0 {
		t.Fatalf("reverse: %+v %v %v", rv, err, stars.balance)
	}
	if _, err := s.Reverse(ctx, robin, k1.ID, "again"); !errors.Is(err, ErrBad) {
		t.Fatalf("reversed twice: %v", err)
	}
	if _, err := s.Reverse(ctx, mo, k2.ID, "no"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a non-adult reversed: %v", err)
	}
	// Declining leaves stars uncredited; the kudos stays.
	k3, _ := s.Give(ctx, mo, Input{To: mem["acc_casey"], Note: "Shared your snack", Stars: 1, ChangeID: cid()})
	dc, err := s.Decline(ctx, robin, k3.ID)
	if err != nil || dc.Status != StatusDeclined || stars.balance[mem["acc_casey"]] != 0 {
		t.Fatalf("decline: %+v %v", dc, err)
	}
	// Rules: someone else, a person in the group, a note, a sane number of stars.
	for _, in := range []Input{
		{To: mem["acc_robin"], Note: "me", ChangeID: cid()},
		{To: "nobody", Note: "x", ChangeID: cid()},
		{To: mem["acc_casey"], Note: " ", ChangeID: cid()},
		{To: mem["acc_casey"], Note: "x", Stars: 99, ChangeID: cid()},
	} {
		if _, err := s.Give(ctx, robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("accepted %+v: %v", in, err)
		}
	}
}
