package board

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

func everyone() *policy.Audience { return &policy.Audience{Kind: policy.AudienceEveryone} }

func TestNoticesFollowTheirBoardAndThePermissions(t *testing.T) {
	f, ctx := newFx(t)
	fam, err := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "  Kitchen  ", Audience: everyone(), ChangeID: "b1"})
	if err != nil || fam.Name != "Kitchen" || fam.Private {
		t.Fatalf("%+v %v", fam, err)
	}
	// A younger child can read a family board but cannot make boards or notices.
	if _, err := f.c.CreateBoard(ctx, f.casey, BoardInput{Name: "Mine", Audience: everyone(), ChangeID: "b2"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("%v", err)
	}
	if _, err := f.c.CreateNotice(ctx, f.casey, NoticeInput{BoardID: fam.ID, Text: "hi", ChangeID: "n0"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("%v", err)
	}
	bs, _ := f.c.Boards(ctx, f.casey)
	if len(bs) != 1 || bs[0].ID != fam.ID || bs[0].CanPost || bs[0].CanRemove {
		t.Fatalf("a child is told they may act: %+v", bs)
	}
	if sh, pr, _ := f.c.CanMake(ctx, f.casey); sh || pr {
		t.Fatal("a child may make boards")
	}
	if sh, pr, _ := f.c.CanMake(ctx, f.robin); !sh || !pr {
		t.Fatalf("an adult may not make boards: %v %v", sh, pr)
	}
	if rb, _ := f.c.Boards(ctx, f.robin); len(rb) != 1 || !rb[0].CanPost || !rb[0].CanRemove {
		t.Fatalf("the maker is not told they may act: %+v", rb)
	}
	// Priority and pinning order the board; an expired notice drops out.
	mk := func(in NoticeInput) Notice {
		t.Helper()
		in.BoardID = fam.ID
		n, err := f.c.CreateNotice(ctx, f.robin, in)
		if err != nil {
			t.Fatalf("%+v: %v", in, err)
		}
		return n
	}
	low := mk(NoticeInput{Text: "Recycling is Thursday", Priority: PriorityLow, ChangeID: "n1"})
	*f.now = f.now.Add(time.Minute)
	norm := mk(NoticeInput{Title: "Dentist", Text: "Casey, Monday 4pm", ChangeID: "n2"})
	urgent := mk(NoticeInput{Text: "Back door sticks", Priority: PriorityUrgent, ChangeID: "n3"})
	pin := mk(NoticeInput{Text: "Wifi password is on the fridge", Pinned: true, Priority: PriorityLow, ChangeID: "n4"})
	soon := mk(NoticeInput{Text: "Pizza night", Expires: f.now.Add(time.Hour).Format(time.RFC3339), ChangeID: "n5"})
	got, err := f.c.Notices(ctx, f.casey, fam.ID)
	if err != nil || len(got) != 5 || got[0].ID != pin.ID || got[1].ID != urgent.ID || got[len(got)-1].ID != low.ID {
		t.Fatalf("%v %+v", err, got)
	}
	_ = norm
	*f.now = f.now.Add(2 * time.Hour)
	if got, _ = f.c.Notices(ctx, f.casey, fam.ID); len(got) != 4 {
		t.Fatalf("expired notice still listed: %d (%s)", len(got), soon.ID)
	}
	// The expired notice is archived, not deleted: it is listed there, and only there.
	if arch, err := f.c.Archived(ctx, f.casey, fam.ID); err != nil || len(arch) != 1 || arch[0].ID != soon.ID {
		t.Fatalf("archive: %v %+v", err, arch)
	}
	if _, err := f.c.Archived(ctx, f.casey, "board_nope"); err == nil {
		t.Fatal("an unknown board has no archive")
	}
	// Bad input.
	for i, in := range []NoticeInput{{Text: " "}, {Text: strings.Repeat("a", MaxTextLength+1)}, {Text: "x", Priority: "loud"}, {Text: "x", Expires: "2020-01-01T00:00:00Z"}, {Text: "x", Title: strings.Repeat("t", MaxTitleLength+1)}} {
		in.BoardID, in.ChangeID = fam.ID, "bad"+string(rune('a'+i))
		if _, err := f.c.CreateNotice(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%d: %v", i, err)
		}
	}
	// A child cannot remove a notice; its author can.
	if err := f.c.DeleteNotice(ctx, f.casey, urgent.ID); err == nil {
		t.Fatal("a child removed a notice")
	}
	if err := f.c.DeleteNotice(ctx, f.robin, urgent.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ = f.c.Notices(ctx, f.casey, fam.ID); len(got) != 3 {
		t.Fatalf("%d", len(got))
	}
}

func TestAPrivateBoardAndItsNoticesAreInvisibleToOthers(t *testing.T) {
	f, ctx := newFx(t)
	mine, err := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Robin's list", ChangeID: "b1"})
	if err != nil || !mine.Private {
		t.Fatalf("%+v %v", mine, err)
	}
	if _, err := f.c.CreateNotice(ctx, f.robin, NoticeInput{BoardID: mine.ID, Text: "Buy gift", ChangeID: "n1"}); err != nil {
		t.Fatal(err)
	}
	if bs, _ := f.c.Boards(ctx, f.jules); len(bs) != 0 {
		t.Fatalf("a private board is listed for someone else: %+v", bs)
	}
	if _, err := f.c.Notices(ctx, f.jules, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if _, err := f.c.CreateNotice(ctx, f.jules, NoticeInput{BoardID: mine.ID, Text: "x", ChangeID: "n2"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	// A board shared with one person is theirs to read, and its notices follow.
	pair, err := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Robin and Jules", Audience: &policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.julesMem}}, ChangeID: "b2"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.CreateNotice(ctx, f.robin, NoticeInput{BoardID: pair.ID, Text: "Date night", ChangeID: "n3"}); err != nil {
		t.Fatal(err)
	}
	if ns, err := f.c.Notices(ctx, f.jules, pair.ID); err != nil || len(ns) != 1 {
		t.Fatalf("%v %+v", err, ns)
	}
	if _, err := f.c.Notices(ctx, f.casey, pair.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	// Removing a board takes its notices out of view.
	if err := f.c.DeleteBoard(ctx, f.robin, pair.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Notices(ctx, f.jules, pair.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}

func TestRequiredReadingNeedsADeliberateAcknowledgement(t *testing.T) {
	f, ctx := newFx(t)
	fam, _ := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Kitchen", Audience: everyone(), ChangeID: "b1"})
	req, err := f.c.CreateNotice(ctx, f.robin, NoticeInput{BoardID: fam.ID, Title: "New rules", Text: "Shoes off", Required: true, ChangeID: "n1"})
	if err != nil || !req.Required {
		t.Fatalf("%v %+v", err, req)
	}
	plain, _ := f.c.CreateNotice(ctx, f.robin, NoticeInput{BoardID: fam.ID, Text: "Milk", ChangeID: "n2"})
	// Looking at it acknowledges nothing, for anyone.
	for _, who := range []Actor{f.robin, f.jules, f.casey} {
		ns, _ := f.c.Notices(ctx, who, fam.ID)
		for _, n := range ns {
			if n.Acknowledged || len(n.AcknowledgedBy) != 0 {
				t.Fatalf("seen is not acknowledged: %+v", n)
			}
		}
	}
	if err := f.c.Acknowledge(ctx, f.jules, plain.ID); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	if err := f.c.Acknowledge(ctx, f.casey, req.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child may only read: %v", err)
	}
	for i := 0; i < 2; i++ { // twice changes nothing
		if err := f.c.Acknowledge(ctx, f.jules, req.ID); err != nil {
			t.Fatal(err)
		}
	}
	find := func(who Actor) Notice {
		ns, _ := f.c.Notices(ctx, who, fam.ID)
		for _, n := range ns {
			if n.ID == req.ID {
				return n
			}
		}
		t.Fatal("notice missing")
		return Notice{}
	}
	pub := find(f.robin)
	if len(pub.AcknowledgedBy) != 1 || pub.Acknowledged {
		t.Fatalf("the publisher sees who: %+v", pub)
	}
	j := find(f.jules)
	if !j.Acknowledged || len(j.AcknowledgedBy) != 0 {
		t.Fatalf("a reader sees only their own: %+v", j)
	}
	if find(f.casey).Acknowledged {
		t.Fatal("someone else's acknowledgement showed on another reader")
	}
}

func TestAScreenSeesOnlySharedBoardsAndNoticesWithoutWhoWroteThem(t *testing.T) {
	f, ctx := newFx(t)
	fam, err := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Kitchen", Audience: everyone(), ChangeID: "b1"})
	if err != nil {
		t.Fatal(err)
	}
	mine, err := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Private", ChangeID: "b2"})
	if err != nil {
		t.Fatal(err)
	}
	mk := func(in NoticeInput) Notice {
		t.Helper()
		n, err := f.c.CreateNotice(ctx, f.robin, in)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	low := mk(NoticeInput{BoardID: fam.ID, Text: "Recycling is Thursday", Priority: PriorityLow, ChangeID: "n1"})
	pin := mk(NoticeInput{BoardID: fam.ID, Text: "Wifi is on the fridge", Pinned: true, Required: true, ChangeID: "n2"})
	mk(NoticeInput{BoardID: fam.ID, Text: "Pizza night", Expires: f.now.Add(time.Hour).Format(time.RFC3339), ChangeID: "n3"})
	secret := mk(NoticeInput{BoardID: mine.ID, Text: "Gift list", ChangeID: "n4"})
	*f.now = f.now.Add(2 * time.Hour)
	bs, err := f.c.ScreenBoards(ctx, f.group)
	if err != nil || len(bs) != 1 || bs[0].ID != fam.ID || bs[0].Owner != "" {
		t.Fatalf("only the shared board, with no maker: %+v %v", bs, err)
	}
	ns, err := f.c.ScreenNotices(ctx, f.group, fam.ID)
	if err != nil || len(ns) != 2 || ns[0].ID != pin.ID || ns[1].ID != low.ID {
		t.Fatalf("pinned first, the expired one gone: %+v %v", ns, err)
	}
	for _, n := range ns {
		if n.Author != "" || n.Required || n.CanRemove || len(n.AcknowledgedBy) != 0 {
			t.Fatalf("authors and acknowledgements stay off the wall: %+v", n)
		}
	}
	if _, err := f.c.ScreenNotices(ctx, f.group, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a private board's notices are never shown (%s): %v", secret.ID, err)
	}
	if _, err := f.c.ScreenNotices(ctx, "grp_other", fam.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another group's board is never shown: %v", err)
	}
}

func TestAScreenAnnouncementsAreUrgentOrRequiredNoticesOnSharedBoards(t *testing.T) {
	f, ctx := newFx(t)
	fam, _ := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Kitchen", Audience: everyone(), ChangeID: "b1"})
	mine, _ := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Private", ChangeID: "b2"})
	mk := func(in NoticeInput) Notice {
		t.Helper()
		n, err := f.c.CreateNotice(ctx, f.robin, in)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	mk(NoticeInput{BoardID: fam.ID, Text: "Recycling is Thursday", ChangeID: "n1"})
	req := mk(NoticeInput{BoardID: fam.ID, Text: "Parents evening Friday", Required: true, ChangeID: "n2"})
	*f.now = f.now.Add(time.Minute)
	urg := mk(NoticeInput{BoardID: fam.ID, Text: "Back door sticks", Priority: PriorityUrgent, ChangeID: "n3"})
	mk(NoticeInput{BoardID: mine.ID, Text: "Gift list", Priority: PriorityUrgent, Required: true, ChangeID: "n4"})
	mk(NoticeInput{BoardID: fam.ID, Text: "Gone soon", Required: true, Expires: f.now.Add(time.Hour).Format(time.RFC3339), ChangeID: "n5"})
	*f.now = f.now.Add(2 * time.Hour)
	got, err := f.c.ScreenAnnouncements(ctx, f.group)
	if err != nil || len(got) != 2 || got[0].ID != urg.ID || got[1].ID != req.ID {
		t.Fatalf("urgent first, then required; plain, private and expired ones never: %+v %v", got, err)
	}
	for _, n := range got {
		if n.Author != "" || n.Acknowledged || len(n.AcknowledgedBy) != 0 || n.CanRemove {
			t.Fatalf("authors and acknowledgements stay off the wall: %+v", n)
		}
	}
	if other, _ := f.c.ScreenAnnouncements(ctx, "grp_other"); len(other) != 0 {
		t.Fatalf("another group's announcements are never shown: %+v", other)
	}
}
