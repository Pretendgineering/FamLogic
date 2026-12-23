package tasks

import (
	"context"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
	"github.com/pretendgineering/famlogic/server/internal/search/searchtest"
)

func TestSearchAdapterConformance(t *testing.T) {
	f, ctx := newFx(t)
	tk, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Renew the zebrafish licence", Notes: "private errand", ChangeID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	if tk.Private != true {
		t.Fatal("expected a private task")
	}
	searchtest.Run(t, searchtest.Case{
		Adapter: SearchAdapter{f.t},
		Reader:  f.robin, Outsider: f.jules, Term: "zebrafish",
		Open: func(ctx context.Context, a records.Actor, h search.Hit) error {
			_, err := f.t.Get(ctx, a, h.ID)
			return err
		},
		Revoke: func(ctx context.Context) error { return f.t.Delete(ctx, f.robin, tk.ID) },
	})
}

func TestSearchAdapterFindsNotesItemsAndSharedTasks(t *testing.T) {
	f, ctx := newFx(t)
	a := SearchAdapter{f.t}
	shared, _ := f.t.Create(ctx, f.robin, CreateInput{Title: "Pack bags", Items: []string{"passport", "umbrella"}, Audience: &policy.Audience{Kind: policy.AudienceEveryone}, ChangeID: "s2"})
	for _, who := range []records.Actor{f.robin, f.jules} {
		hits, _ := a.Search(ctx, who, search.Query{Text: "umbrella"})
		if len(hits) != 1 || hits[0].ID != shared.ID {
			t.Fatalf("%s: %+v", who.AccountID, hits)
		}
	}
	// Two words, any order.
	if hits, _ := a.Search(ctx, f.jules, search.Query{Text: "umbrella bags"}); len(hits) != 1 {
		t.Fatalf("two words: %+v", hits)
	}
	// One word the task lacks fails the match.
	if hits, _ := a.Search(ctx, f.jules, search.Query{Text: "umbrella boots"}); len(hits) != 0 {
		t.Fatalf("a missing word still matched: %+v", hits)
	}
}
