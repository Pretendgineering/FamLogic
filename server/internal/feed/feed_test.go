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
	// What each person may do is reported, so a screen can show only that.
	if ok, _ := f.c.CanPost(ctx, f.casey); ok {
		t.Fatal("a younger child can post")
	}
	if ok, _ := f.c.CanPost(ctx, f.robin); !ok {
		t.Fatal("an adult cannot post")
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
	// Only the author, or someone with delete_shared, may remove a post.
	for _, p := range got {
		if p.CanRemove {
			t.Fatalf("a child may remove %q", p.Text)
		}
	}
	if mine, _ := f.c.Posts(ctx, f.robin, time.Time{}, 0); len(mine) != 2 || !mine[0].CanRemove || mine[1].Author == mine[0].Author && !mine[1].CanRemove {
		t.Fatalf("author flags: %+v", mine)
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

func TestScreenPostsGiveFirstNamesOnlyAndNothingElse(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.rs.DB.Exec(`UPDATE memberships SET display_name = 'Robin Hartwell' WHERE id = ?`, f.robinMem); err != nil {
		t.Fatal(err)
	}
	exp := f.now.Add(time.Hour).Format(time.RFC3339)
	for i, in := range []PostInput{{Text: "Pizza on Friday", ChangeID: "s1"}, {Text: "Pinned", Pinned: true, ChangeID: "s2"}, {Text: "Short lived", Expires: exp, ChangeID: "s3"}} {
		if _, err := f.c.CreatePost(ctx, f.robin, in); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
	got, err := f.c.ScreenPosts(ctx, f.group)
	if err != nil || len(got) != 3 || got[0].Text != "Pinned" {
		t.Fatalf("%+v %v", got, err)
	}
	for _, p := range got {
		if p.Author != "" || p.AuthorName != "Robin" || p.CanRemove || p.Comments != 0 || len(p.Reactions) != 0 {
			t.Fatalf("a screen was told too much: %+v", p)
		}
	}
	*f.now = f.now.Add(2 * time.Hour)
	if got, _ := f.c.ScreenPosts(ctx, f.group); len(got) != 2 {
		t.Fatalf("an expired post stays on screen: %+v", got)
	}
	if got, _ := f.c.ScreenPosts(ctx, "grp_other"); len(got) != 0 {
		t.Fatal("another group's posts")
	}
}
