package meals

import (
	"context"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/pantry"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
)

// Cookable is how well the pantry covers one recipe.
type Cookable struct {
	RecipeID string
	Title    string
	Servings int
	// Total is the number of ingredient lines that need stock; Missing lists those the pantry does
	// not fully cover. A line is Unsure when the pantry holds the thing in a different unit.
	Total   int
	Missing []pantry.Short
	Unsure  int
}

// CanMake lists the recipes a person may see against what the pantry holds: whole recipes first,
// then those missing the fewest lines. "To taste" lines need the item to be in the pantry at all.
// Servings of 0 means each recipe as saved. Nothing is converted between units by guesswork.
func (s *Service) CanMake(ctx context.Context, a records.Actor, servings int) ([]Cookable, error) {
	if s.Recipes == nil || s.Stock == nil {
		return nil, ErrNotFound
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	all, err := s.Recipes.List(ctx, a)
	if err != nil {
		return nil, err
	}
	out := []Cookable{}
	for _, r := range all {
		lines := r.Ingredients
		if servings > 0 {
			if lines, err = recipes.Scale(r, servings); err != nil {
				return nil, ErrBad
			}
		}
		needs := make([]pantry.Need, 0, len(lines))
		for _, g := range lines {
			needs = append(needs, pantry.Need{Name: g.Name, Quantity: g.Quantity, Unit: g.Unit, ToTaste: g.ToTaste})
		}
		short, err := s.Stock.Shortages(ctx, a, needs)
		if err != nil {
			return nil, err
		}
		c := Cookable{RecipeID: r.ID, Title: r.Title, Servings: r.Servings, Total: len(needs), Missing: short}
		if servings > 0 {
			c.Servings = servings
		}
		for _, m := range short {
			if m.Unsure {
				c.Unsure++
			}
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if len(out[i].Missing) != len(out[j].Missing) {
			return len(out[i].Missing) < len(out[j].Missing)
		}
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	return out, nil
}
