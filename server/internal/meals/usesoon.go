package meals

import (
	"context"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// DueSource names the food that is due soon.
type DueSource interface {
	DueSoon(ctx context.Context, a records.Actor, within int) ([]string, error)
}

// UseSoon is a recipe that uses food in the pantry that is due soon.
type UseSoon struct {
	RecipeID string   `json:"recipeId"`
	Title    string   `json:"title"`
	Uses     []string `json:"uses"`
}

// UseSoon lists the recipes a person may see that have an ingredient matching food due within the
// given days (7 if left out) or already past its date, the ones using the most first. A recipe
// matches when an ingredient's name is the food's name or contains it as whole words, so "milk"
// matches "whole milk" but not "milkshake". It only suggests: nothing is planned, and a passing date
// removes nothing. A dietary warning is not looked at here, it still shows when the meal is planned.
func (s *Service) UseSoon(ctx context.Context, a records.Actor, within int) ([]UseSoon, error) {
	src, ok := s.Stock.(DueSource)
	if s.Recipes == nil || !ok {
		return nil, ErrNotFound
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	due, err := src.DueSoon(ctx, a, within)
	if err != nil {
		return nil, err
	}
	out := []UseSoon{}
	if len(due) == 0 {
		return out, nil
	}
	all, err := s.Recipes.List(ctx, a)
	if err != nil {
		return nil, err
	}
	for _, r := range all {
		var uses []string
		for _, d := range due {
			for _, g := range r.Ingredients {
				if hasWords(strings.ToLower(g.Name), d) {
					uses = append(uses, d)
					break
				}
			}
		}
		if len(uses) > 0 {
			out = append(out, UseSoon{RecipeID: r.ID, Title: r.Title, Uses: uses})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if len(out[i].Uses) != len(out[j].Uses) {
			return len(out[i].Uses) > len(out[j].Uses)
		}
		return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
	})
	if len(out) > 20 {
		out = out[:20]
	}
	return out, nil
}

// hasWords says whether needle appears in text as whole words.
func hasWords(text, needle string) bool {
	return needle != "" && strings.Contains(" "+strings.Join(strings.FieldsFunc(text, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') && r < 128
	}), " ")+" ", " "+needle+" ")
}
