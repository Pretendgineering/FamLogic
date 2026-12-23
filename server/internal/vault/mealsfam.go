package vault

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// MealWeeks mirrors the meal plan, one note a week (Monday to Sunday). The plan
// belongs to the whole group, so every planned meal is written, without who
// cooks it. The note is read-only (Proposed): a meal links to a pinned recipe
// revision, leftovers and the shopping handoff, which are changed in the app.
type MealWeeks struct {
	Service *meals.Service
}

func (m *MealWeeks) Folder() string { return "Meals" }

func (m *MealWeeks) Items(ctx context.Context, group string) ([]Item, error) {
	weeks, err := m.Service.PlannedWeeks(ctx, group)
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, mon := range weeks {
		entries, err := m.Service.ScreenWeek(ctx, group, mon, 7)
		if err != nil {
			return nil, err
		}
		if len(entries) == 0 {
			continue
		}
		out = append(out, weekItem(group, mon, entries))
	}
	return out, nil
}

func weekItem(group, monday string, entries []meals.Entry) Item {
	title := "Week of " + monday
	meta := Meta{
		{"schema", 1}, {"type", "meal_week"}, {"famlogic_id", "mealweek:" + monday}, {"group_id", group}, {"visibility", "everyone"},
		{"revision", 1}, {"week_start", monday},
	}
	var b strings.Builder
	b.WriteString("# " + title + "\n")
	day := ""
	for _, e := range entries {
		if e.Day != day {
			day = e.Day
			head := day
			if d, err := time.Parse("2006-01-02", day); err == nil {
				head = d.Weekday().String() + " " + day
			}
			b.WriteString("\n## " + head + "\n\n")
		}
		line := "- " + oneLine(e.Slot) + ": " + oneLine(e.Title)
		if e.Servings > 0 {
			line += fmt.Sprintf(" (serves %d)", e.Servings)
		}
		if e.LeftoverOf != "" {
			line += " (leftovers)"
		}
		b.WriteString(line + "\n")
	}
	return Item{ID: "mealweek:" + monday, Revision: 1, Title: title, Meta: meta, Body: b.String()}
}

// Apply changes nothing: the plan is changed in the app. A note that was edited
// is reported, and the next pass writes the plan back.
func (m *MealWeeks) Apply(ctx context.Context, editor records.Actor, id string, base int, written, note Note, changeID string) ([]string, error) {
	if strings.TrimSpace(note.Body) != strings.TrimSpace(written.Body) {
		return []string{"the meal plan (change it in the app)"}, nil
	}
	return nil, nil
}
