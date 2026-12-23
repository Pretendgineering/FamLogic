package meals

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Suggestion is a meal the family has had before and could have again.
type Suggestion struct {
	Title    string `json:"title"`
	RecipeID string `json:"recipeId,omitempty"`
	// Times is how often it was planned in the last six months; LastPlanned is the most recent day.
	Times       int    `json:"times"`
	LastPlanned string `json:"lastPlanned"`
}

// DefaultAvoidDays is how long a meal is left out of suggestions after it was last planned.
const DefaultAvoidDays = 10

// Suggestions offers meals from the plan's own history for a day (IDEA-124), without AI: the ones
// the family plans most often, leaving out anything planned within avoidDays before the day or
// already planned on it. Leftovers are not counted. A meal whose recipe is gone or that the person
// may no longer see is offered as plain text only when it was planned that way. It reads only what
// the person may already see on the plan and changes nothing.
func (s *Service) Suggestions(ctx context.Context, a records.Actor, day string, avoidDays, limit int) ([]Suggestion, error) {
	if _, err := s.me(ctx, a); err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	on, err := time.Parse("2006-01-02", day)
	if err != nil {
		return nil, fmt.Errorf("%w: a day such as 2026-12-21", ErrBad)
	}
	if avoidDays <= 0 {
		avoidDays = DefaultAvoidDays
	}
	if avoidDays > 60 {
		avoidDays = 60
	}
	if limit <= 0 || limit > 20 {
		limit = 8
	}
	since := on.AddDate(0, 0, -183).Format("2006-01-02")
	recent := on.AddDate(0, 0, -avoidDays).Format("2006-01-02")
	rows, err := s.DB.QueryContext(ctx, `SELECT title, recipe_id, day FROM meal_entries
		WHERE group_id = ? AND removed_at IS NULL AND leftover_of = '' AND day >= ? AND day <= ? ORDER BY day`, a.GroupID, since, on.AddDate(0, 0, 60).Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	type tally struct {
		Suggestion
		blocked bool
	}
	by := map[string]*tally{}
	var order []string
	for rows.Next() {
		var title, rid, d string
		if err := rows.Scan(&title, &rid, &d); err != nil {
			rows.Close()
			return nil, err
		}
		key := strings.ToLower(strings.TrimSpace(title)) + "\x00" + rid
		t := by[key]
		if t == nil {
			t = &tally{Suggestion: Suggestion{Title: title, RecipeID: rid}}
			by[key] = t
			order = append(order, key)
		}
		if d > on.Format("2006-01-02") {
			// Planned for a later day: it is already coming up, so it is not a new idea.
			if d <= on.AddDate(0, 0, avoidDays).Format("2006-01-02") {
				t.blocked = true
			}
			continue
		}
		if d >= recent {
			t.blocked = true
		}
		t.Times++
		if d > t.LastPlanned {
			t.LastPlanned = d
		}
	}
	rows.Close()
	var out []Suggestion
	for _, k := range order {
		t := by[k]
		if t.blocked || t.Times == 0 {
			continue
		}
		if t.RecipeID != "" {
			if _, err := s.Recipes.Get(ctx, a, t.RecipeID, 0); err != nil {
				continue // gone, or not visible to this person
			}
		}
		out = append(out, t.Suggestion)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Times != out[j].Times {
			return out[i].Times > out[j].Times
		}
		return out[i].LastPlanned < out[j].LastPlanned
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
