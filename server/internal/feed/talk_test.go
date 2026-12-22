package feed

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCommentsAndReactions(t *testing.T) {
	f, ctx := newFx(t)
	post, err := f.c.CreatePost(ctx, f.robin, PostInput{Text: "Pizza Friday", ChangeID: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	// An older child could interact; a younger child can only read.
	if _, err := f.c.AddComment(ctx, f.casey, post.ID, "yay", "c0"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child commented: %v", err)
	}
	if err := f.c.React(ctx, f.casey, post.ID, "like"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child reacted: %v", err)
	}
	c, err := f.c.AddComment(ctx, f.jules, post.ID, " Count me in ", "c1")
	if err != nil || c.Text != "Count me in" || !c.CanRemove {
		t.Fatalf("%v %+v", err, c)
	}
	if _, err := f.c.AddComment(ctx, f.jules, post.ID, "   ", "c2"); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	if _, err := f.c.AddComment(ctx, f.jules, post.ID, strings.Repeat("x", MaxCommentLength+1), "c3"); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	if _, err := f.c.AddComment(ctx, f.jules, "nope", "hi", "c4"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	// Reacting twice counts once; two people count twice; unknown kinds are refused.
	for i := 0; i < 2; i++ {
		if err := f.c.React(ctx, f.jules, post.ID, "like"); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.c.React(ctx, f.robin, post.ID, "like"); err != nil {
		t.Fatal(err)
	}
	if err := f.c.React(ctx, f.robin, post.ID, "love"); err != nil {
		t.Fatal(err)
	}
	if err := f.c.React(ctx, f.robin, post.ID, "nope"); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	list, _ := f.c.Posts(ctx, f.casey, time.Time{}, 0)
	if len(list) != 1 || list[0].Comments != 1 || len(list[0].Reactions) != 2 {
		t.Fatalf("%+v", list)
	}
	if r := list[0].Reactions[0]; r.Kind != "like" || r.Count != 2 || r.Mine {
		t.Fatalf("%+v", r)
	}
	mine, _ := f.c.Posts(ctx, f.jules, time.Time{}, 0)
	if r := mine[0].Reactions[0]; !r.Mine || mine[0].Reactions[1].Mine {
		t.Fatalf("%+v", mine[0].Reactions)
	}
	// Taking a reaction back works, and again does nothing; it can be given again.
	for i := 0; i < 2; i++ {
		if err := f.c.Unreact(ctx, f.jules, post.ID, "like"); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.c.React(ctx, f.jules, post.ID, "like"); err != nil {
		t.Fatal(err)
	}
	after, _ := f.c.Posts(ctx, f.robin, time.Time{}, 0)
	if after[0].Reactions[0].Count != 2 {
		t.Fatalf("%+v", after[0].Reactions)
	}
	// Comments list oldest first; only the author or a moderator removes one.
	if err := f.c.DeleteComment(ctx, f.casey, c.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("%v", err)
	}
	got, _ := f.c.Comments(ctx, f.casey, post.ID)
	if len(got) != 1 || got[0].CanRemove {
		t.Fatalf("%+v", got)
	}
	if err := f.c.DeleteComment(ctx, f.jules, c.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.c.Comments(ctx, f.casey, post.ID); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}
