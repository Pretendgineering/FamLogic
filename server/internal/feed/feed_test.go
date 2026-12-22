package feed

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPostsReadWriteAndRemovalFollowPermissions(t *testing.T) {
	f, ctx := newFx(t)
	p, err := f.c.CreatePost(ctx, f.robin, PostInput{Text: "  Pizza on Friday  ", ChangeID: "c1"})
	if err != nil || p.Text != "Pizza on Friday" {
		t.Fatalf("%+v %v", p, err)
	}
	// An adult's post reaches everyone who can read the feed.
	if got, err := f.c.Posts(ctx, f.casey, time.Time{}, 0); err != nil || len(got) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	// A younger child can read but not post.
	if _, err := f.c.CreatePost(ctx, f.casey, PostInput{Text: "hi", ChangeID: "c2"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("%v", err)
	}
	// Empty, over-long and past-expiry posts are refused.
	for i, in := range []PostInput{{Text: " ", ChangeID: "c3"}, {Text: strings.Repeat("a", MaxPostLength+1), ChangeID: "c4"}, {Text: "x", Expires: "2020-01-01T00:00:00Z", ChangeID: "c5"}, {Text: "x"}} {
		if _, err := f.c.CreatePost(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%d: %v", i, err)
		}
	}
	// Pinned first, then newest first; an expired post drops out of the list.
	*f.now = f.now.Add(time.Hour)
	exp := f.now.Add(time.Hour).Format(time.RFC3339)
	if _, err := f.c.CreatePost(ctx, f.jules, PostInput{Text: "Later", ChangeID: "c6", Expires: exp}); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(time.Minute)
	pin, _ := f.c.CreatePost(ctx, f.robin, PostInput{Text: "Pinned", Pinned: true, ChangeID: "c7"})
	got, _ := f.c.Posts(ctx, f.casey, time.Time{}, 0)
	if len(got) != 3 || got[0].ID != pin.ID || got[1].Text != "Later" || got[2].Text != "Pizza on Friday" {
		t.Fatalf("%+v", got)
	}
	*f.now = f.now.Add(2 * time.Hour)
	if got, _ = f.c.Posts(ctx, f.casey, time.Time{}, 0); len(got) != 2 {
		t.Fatalf("expired post still listed: %+v", got)
	}
	// Paging by time.
	if got, _ = f.c.Posts(ctx, f.casey, got[1].Posted, 0); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	// A child cannot remove a post; its author can.
	if err := f.c.DeletePost(ctx, f.casey, p.ID); err == nil {
		t.Fatal("a child removed someone's post")
	}
	if err := f.c.DeletePost(ctx, f.robin, p.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ = f.c.Posts(ctx, f.casey, time.Time{}, 0); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
}
