package board

import (
	"context"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
)

// SearchAdapter lets Universal Search find notices on the boards the actor may
// read, through the module's own Boards and Notices (so an expired notice and
// a board shown to other people are left out as on the Board screen).
type SearchAdapter struct{ S *Service }

var _ search.Adapter = SearchAdapter{}

func (SearchAdapter) Module() string  { return "board" }
func (SearchAdapter) Label() string   { return "Bulletin Board" }
func (SearchAdapter) Kinds() []string { return []string{"notice"} }

func (a SearchAdapter) Search(ctx context.Context, act records.Actor, q search.Query) ([]search.Hit, error) {
	boards, err := a.S.Boards(ctx, act)
	if err != nil {
		return nil, nil
	}
	m := search.NewMatcher(q.Text)
	var out []search.Hit
	for _, b := range boards {
		ns, err := a.S.Notices(ctx, act, b.ID)
		if err != nil {
			continue
		}
		for _, n := range ns {
			snip, ok := m.Match(n.Title, n.Text)
			if !ok {
				continue
			}
			title := n.Title
			if title == "" {
				title = b.Name
			}
			out = append(out, search.Hit{Kind: "notice", ID: n.ID, Title: title, Snippet: snip, When: n.Posted})
		}
	}
	return out, nil
}
