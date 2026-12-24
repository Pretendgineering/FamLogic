package meals

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

func swapWord(s string) (string, bool) {
	s = strings.TrimSpace(s)
	return s, s != "" && utf8.RuneCountInString(s) <= 80 && !strings.ContainsAny(s, "\x00\n\r")
}

// SetSwap records, on one meal, that an ingredient of its recipe is swapped for another. It needs
// edit_shared. It changes that meal's shopping lines only: the recipe is not edited, and a dietary
// warning on the meal is not cleared or hidden by it. A second swap for the same ingredient
// replaces the first.
func (s *Service) SetSwap(ctx context.Context, a records.Actor, id, insteadOf, use string) (Entry, error) {
	if _, err := s.me(ctx, a); err != nil {
		return Entry{}, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return Entry{}, ErrNotAllowed
	}
	from, ok1 := swapWord(insteadOf)
	to, ok2 := swapWord(use)
	if !ok1 || !ok2 || strings.EqualFold(from, to) {
		return Entry{}, fmt.Errorf("%w: name the ingredient and what to use instead", ErrBad)
	}
	e, err := s.entry(ctx, a.GroupID, id)
	if err != nil {
		return Entry{}, err
	}
	if e.RecipeID == "" || e.LeftoverOf != "" {
		return Entry{}, fmt.Errorf("%w: only a meal made from a recipe can have a swap", ErrBad)
	}
	r, err := s.Recipes.Get(ctx, a, e.RecipeID, e.RecipeRev)
	if err != nil {
		return Entry{}, ErrNotFound
	}
	found := ""
	for _, g := range r.Ingredients {
		if strings.EqualFold(strings.TrimSpace(g.Name), from) {
			found = g.Name
			break
		}
	}
	if found == "" {
		return Entry{}, fmt.Errorf("%w: that ingredient is not in this recipe", ErrBad)
	}
	kept := []Variation{}
	for _, v := range e.Swaps {
		if !strings.EqualFold(v.InsteadOf, found) {
			kept = append(kept, v)
		}
	}
	if len(kept) >= 20 {
		return Entry{}, fmt.Errorf("%w: a meal can have up to 20 swaps", ErrBad)
	}
	kept = append(kept, Variation{InsteadOf: found, Use: to})
	return s.saveSwaps(ctx, a, id, kept)
}

// ClearSwap takes one swap off a meal, so the recipe's own ingredient is used again.
func (s *Service) ClearSwap(ctx context.Context, a records.Actor, id, insteadOf string) (Entry, error) {
	if _, err := s.me(ctx, a); err != nil {
		return Entry{}, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return Entry{}, ErrNotAllowed
	}
	e, err := s.entry(ctx, a.GroupID, id)
	if err != nil {
		return Entry{}, err
	}
	kept := []Variation{}
	for _, v := range e.Swaps {
		if !strings.EqualFold(strings.TrimSpace(v.InsteadOf), strings.TrimSpace(insteadOf)) {
			kept = append(kept, v)
		}
	}
	return s.saveSwaps(ctx, a, id, kept)
}

func (s *Service) saveSwaps(ctx context.Context, a records.Actor, id string, v []Variation) (Entry, error) {
	raw, _ := json.Marshal(v)
	if _, err := s.DB.ExecContext(ctx, `UPDATE meal_entries SET swaps = ? WHERE id = ? AND group_id = ?`, string(raw), id, a.GroupID); err != nil {
		return Entry{}, err
	}
	return s.entry(ctx, a.GroupID, id)
}
