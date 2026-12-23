package recipes

import (
	"context"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
	"github.com/pretendgineering/famlogic/server/internal/search/searchtest"
)

func TestSearchAdapterConformance(t *testing.T) {
	f, ctx := newFx(t)
	in := pasta()
	in.Title = "Zebrafish stew"
	in.Shared = false
	r, err := f.c.Save(ctx, f.robin, in)
	if err != nil {
		t.Fatal(err)
	}
	searchtest.Run(t, searchtest.Case{
		Adapter: SearchAdapter{f.c},
		Reader:  f.robin, Outsider: f.jules, Term: "zebrafish",
		Open: func(ctx context.Context, a records.Actor, h search.Hit) error {
			_, err := f.c.Get(ctx, a, h.ID, 0)
			return err
		},
		Revoke: func(ctx context.Context) error { return f.c.Retire(ctx, f.robin, r.ID) },
	})
}

func TestSearchAdapterFindsIngredientsInSharedRecipes(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.Save(ctx, f.robin, pasta()); err != nil {
		t.Fatal(err)
	}
	for _, who := range []records.Actor{f.robin, f.jules} {
		if hits, _ := (SearchAdapter{f.c}).Search(ctx, who, search.Query{Text: "pepper"}); len(hits) != 1 || hits[0].Title != "Pasta" {
			t.Fatalf("%s: %+v", who.AccountID, hits)
		}
	}
}
