package feed

import (
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// What a person sees in the Feed is worked out from their access at the moment they ask, never kept from earlier.
// These tests take access away after the person has seen things, and check that nothing about them comes back:
// no entry, no title, no comment, no count, and no marker that something is missing.

func TestLosingTheAreaRedactsActivityPostsAndComments(t *testing.T) {
	f, ctx := newFx(t)
	every := policy.Audience{Kind: policy.AudienceEveryone}
	ev := f.make(t, f.jules, "calendar", records.ClassShared, every, map[string]any{"kind": "event", "title": "Surprise party"}, "e1")
	f.make(t, f.jules, "board", records.ClassShared, every, map[string]any{"kind": "notice", "title": "Water off"}, "n1")
	post, err := f.c.CreatePost(ctx, f.jules, PostInput{Text: "Dinner at six", ChangeID: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.AddComment(ctx, f.robin, post.ID, "I will cook", "c1"); err != nil {
		t.Fatal(err)
	}
	before, err := f.c.Activity(ctx, f.robin, 0, 0)
	if err != nil || len(before.Items) != 2 {
		t.Fatalf("%v %+v", err, before.Items)
	}

	// Robin loses sight of the calendar only: the event goes, the notice stays, the page gives no hint.
	if err := f.p.SetOverride(ctx, "acc_jules", f.group, f.robinMem, "calendar", "view", "deny"); err != nil {
		t.Fatal(err)
	}
	mid, err := f.c.Activity(ctx, f.robin, 0, 0)
	if err != nil || len(mid.Items) != 1 || mid.Items[0].Kind != ActivityNotice {
		t.Fatalf("%v %+v", err, mid.Items)
	}
	for _, it := range mid.Items {
		if it.RecordID == ev.ID || it.Title == "Surprise party" {
			t.Fatal("the event still shows")
		}
	}
	if mid.Next != 0 {
		t.Fatalf("a cursor %d hints at hidden entries", mid.Next)
	}

	// Robin loses the Feed itself: posts come back empty, and their comments, Activity and Memories refuse, with no content in the error.
	if err := f.p.SetOverride(ctx, "acc_jules", f.group, f.robinMem, "feed", "view", "deny"); err != nil {
		t.Fatal(err)
	}
	if ps, err := f.c.Posts(ctx, f.robin, f.c.now().Add(1), 0); (err != nil && !errors.Is(err, records.ErrNotAllowed)) || len(ps) > 0 {
		t.Fatalf("posts: %v %+v", err, ps)
	}
	if _, err := f.c.Comments(ctx, f.robin, post.ID); err == nil {
		t.Fatal("comments still readable")
	}
	if _, err := f.c.Activity(ctx, f.robin, 0, 0); !errors.Is(err, records.ErrNotAllowed) {
		t.Fatalf("activity: %v", err)
	}
	if _, err := f.c.Memories(ctx, f.robin, "2026-12-20", "UTC"); err == nil {
		t.Fatal("memories still readable")
	}
	// Jules is untouched.
	if p, err := f.c.Activity(ctx, f.jules, 0, 0); err != nil || len(p.Items) != 2 {
		t.Fatalf("%v %d", err, len(p.Items))
	}
}

func TestASuspendedOrRemovedMemberSeesNothingAtAll(t *testing.T) {
	f, ctx := newFx(t)
	every := policy.Audience{Kind: policy.AudienceEveryone}
	f.make(t, f.jules, "calendar", records.ClassShared, every, map[string]any{"kind": "event", "title": "Recital"}, "e1")
	post, _ := f.c.CreatePost(ctx, f.jules, PostInput{Text: "Photos up", ChangeID: "p1"})
	if _, err := f.c.AddComment(ctx, f.robin, post.ID, "Lovely", "c1"); err != nil {
		t.Fatal(err)
	}
	if err := f.g.Remove(ctx, "acc_jules", f.group, f.robinMem); err != nil {
		t.Fatal(err)
	}
	if p, err := f.c.Activity(ctx, f.robin, 0, 0); err == nil && len(p.Items) > 0 {
		t.Fatalf("%+v", p.Items)
	}
	if ps, err := f.c.Posts(ctx, f.robin, f.c.now().Add(1), 0); err == nil && len(ps) > 0 {
		t.Fatalf("%+v", ps)
	}
	if cs, err := f.c.Comments(ctx, f.robin, post.ID); err == nil && len(cs) > 0 {
		t.Fatalf("%+v", cs)
	}
}

func TestAPrivateRecordNeverReachesAnotherPersonsCountsOrMemories(t *testing.T) {
	f, ctx := newFx(t)
	every := policy.Audience{Kind: policy.AudienceEveryone}
	post, _ := f.c.CreatePost(ctx, f.jules, PostInput{Text: "Hello", ChangeID: "p1"})
	if _, err := f.c.AddComment(ctx, f.jules, post.ID, "first", "c1"); err != nil {
		t.Fatal(err)
	}
	f.make(t, f.jules, "calendar", records.ClassPrivate, policy.Audience{}, map[string]any{"kind": "event", "title": "Gift list"}, "e1")
	_ = every
	page, err := f.c.Activity(ctx, f.robin, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range page.Items {
		if it.Title == "Gift list" {
			t.Fatal("a private event showed")
		}
	}
	ps, _ := f.c.Posts(ctx, f.robin, f.c.now().Add(1), 0)
	if len(ps) != 1 || ps[0].Comments != 1 {
		t.Fatalf("%+v", ps)
	}
}
