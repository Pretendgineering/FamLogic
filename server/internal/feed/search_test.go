package feed

import (
	"context"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
	"github.com/pretendgineering/famlogic/server/internal/search/searchtest"
)

func TestSearchAdapterConformance(t *testing.T) {
	f, ctx := newFx(t)
	p, err := f.c.CreatePost(ctx, f.robin, PostInput{Text: "Zebrafish visit on Sunday", ChangeID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	searchtest.Run(t, searchtest.Case{
		Adapter: SearchAdapter{f.c},
		Reader:  f.robin, Outsider: records.Actor{AccountID: "acc_nobody", GroupID: f.group}, Term: "zebrafish",
		Open: func(ctx context.Context, a records.Actor, h search.Hit) error {
			posts, err := f.c.Posts(ctx, a, time.Time{}, 100)
			for _, x := range posts {
				if x.ID == h.ID {
					return err
				}
			}
			return ErrNotFound
		},
		Revoke: func(ctx context.Context) error { return f.c.DeletePost(ctx, f.robin, p.ID) },
	})
}

func TestSearchAdapterIsForTheWholeGroup(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.CreatePost(ctx, f.robin, PostInput{Text: "Pizza on Friday", ChangeID: "q2"}); err != nil {
		t.Fatal(err)
	}
	for _, who := range []records.Actor{f.jules, f.casey} {
		if hits, _ := (SearchAdapter{f.c}).Search(ctx, who, search.Query{Text: "pizza"}); len(hits) != 1 {
			t.Fatalf("%s: %+v", who.AccountID, hits)
		}
	}
}
