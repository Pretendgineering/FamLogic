package recipes

import (
	"context"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
)

// SearchAdapter lets Universal Search find recipes. It uses the module's own
// List, so a person's private recipes and a retired recipe behave as on the
// Recipes screen.
type SearchAdapter struct{ S *Service }

var _ search.Adapter = SearchAdapter{}

func (SearchAdapter) Module() string  { return "recipes" }
func (SearchAdapter) Label() string   { return "Recipes" }
func (SearchAdapter) Kinds() []string { return []string{"recipe"} }

func (a SearchAdapter) Search(ctx context.Context, act records.Actor, q search.Query) ([]search.Hit, error) {
	list, err := a.S.List(ctx, act)
	if err != nil {
		return nil, nil // not allowed, or not a member: nothing to reveal
	}
	m := search.NewMatcher(q.Text)
	var out []search.Hit
	for _, r := range list {
		names := make([]string, 0, len(r.Ingredients))
		for _, i := range r.Ingredients {
			names = append(names, i.Name)
		}
		snip, ok := m.Match(r.Title, strings.Join(names, ", "), r.Notes, r.Source)
		if !ok {
			continue
		}
		out = append(out, search.Hit{Kind: "recipe", ID: r.ID, Title: r.Title, Snippet: snip})
	}
	return out, nil
}
