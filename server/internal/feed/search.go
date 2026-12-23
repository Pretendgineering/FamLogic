package feed

import (
	"context"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
)

// SearchAdapter lets Universal Search find Family Feed posts through the
// module's own Posts, so an expired post is left out as on the Feed screen.
// It looks through the latest 100 readable posts.
type SearchAdapter struct{ S *Service }

var _ search.Adapter = SearchAdapter{}

func (SearchAdapter) Module() string  { return "feed" }
func (SearchAdapter) Label() string   { return "Family Feed" }
func (SearchAdapter) Kinds() []string { return []string{"post"} }

func (a SearchAdapter) Search(ctx context.Context, act records.Actor, q search.Query) ([]search.Hit, error) {
	posts, err := a.S.Posts(ctx, act, time.Time{}, 100)
	if err != nil {
		return nil, nil
	}
	m := search.NewMatcher(q.Text)
	var out []search.Hit
	for _, p := range posts {
		snip, ok := m.Match(p.Text)
		if !ok {
			continue
		}
		title := p.Text
		if r := []rune(title); len(r) > 80 {
			title = string(r[:80]) + "..."
		}
		out = append(out, search.Hit{Kind: "post", ID: p.ID, Title: title, Snippet: snip, When: p.Posted})
	}
	return out, nil
}
