package board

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
	b, err := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Robin and Jules", Audience: &policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.robinMem, f.julesMem}}, ChangeID: "b1"})
	if err != nil {
		t.Fatal(err)
	}
	n, err := f.c.CreateNotice(ctx, f.robin, NoticeInput{BoardID: b.ID, Title: "Zebrafish rota", Text: "Feeding times", ChangeID: "n1"})
	if err != nil {
		t.Fatal(err)
	}
	searchtest.Run(t, searchtest.Case{
		Adapter: SearchAdapter{f.c},
		Reader:  f.jules, Outsider: f.casey, Term: "zebrafish",
		Open: func(ctx context.Context, a records.Actor, h search.Hit) error {
			ns, err := f.c.Notices(ctx, a, b.ID)
			for _, x := range ns {
				if x.ID == h.ID {
					return err
				}
			}
			return ErrNotFound
		},
		Revoke: func(ctx context.Context) error { return f.c.DeleteNotice(ctx, f.robin, n.ID) },
	})
}
