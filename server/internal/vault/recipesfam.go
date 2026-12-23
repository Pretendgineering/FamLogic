package vault

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Recipes mirrors the recipes shown to the whole group, at their latest
// revision. A recipe is a note: the title, how many it serves, the ingredients
// and the steps. Only the notes are written from outside (Proposed): ingredient
// quantities and units drive scaling and shopping lists, so they are changed in
// the app, where they are checked. A note written under "## Notes" saves a new
// revision, so a meal planned with an older revision keeps what it was planned with.
type Recipes struct {
	Service *recipes.Service
}

func (r *Recipes) Folder() string { return "Recipes" }

func (r *Recipes) Items(ctx context.Context, group string) ([]Item, error) {
	list, err := r.Service.SharedLatest(ctx, group)
	if err != nil {
		return nil, err
	}
	out := make([]Item, 0, len(list))
	for _, rc := range list {
		out = append(out, recipeItem(rc, group))
	}
	return out, nil
}

const notesHeading = "## Notes"

func qty(q *float64) string {
	if q == nil {
		return ""
	}
	return strconv.FormatFloat(*q, 'f', -1, 64)
}

func ingredientLine(in recipes.Ingredient) string {
	var parts []string
	if q := qty(in.Quantity); q != "" {
		parts = append(parts, q)
	}
	if in.Unit != "" {
		parts = append(parts, oneLine(in.Unit))
	}
	parts = append(parts, oneLine(in.Name))
	line := strings.Join(parts, " ")
	if in.ToTaste {
		line += " (to taste)"
	}
	if in.Note != "" {
		line += ", " + oneLine(in.Note)
	}
	return "- " + line
}

func recipeItem(rc recipes.Recipe, group string) Item {
	meta := Meta{
		{"schema", 1}, {"type", "recipe"}, {"famlogic_id", rc.ID}, {"group_id", group}, {"owner_id", rc.OwnerID},
		{"visibility", "everyone"}, {"revision", rc.Rev}, {"servings", rc.Servings},
	}
	if rc.Source != "" {
		meta = append(meta, KV{"source", oneLine(rc.Source)})
	}
	var b strings.Builder
	b.WriteString("# " + oneLine(rc.Title) + "\n")
	if len(rc.Ingredients) > 0 {
		b.WriteString("\n## Ingredients\n\n")
		group := ""
		for _, in := range rc.Ingredients {
			if in.Group != group {
				group = in.Group
				if group != "" {
					b.WriteString("\n**" + oneLine(group) + "**\n\n")
				}
			}
			b.WriteString(ingredientLine(in) + "\n")
		}
	}
	if len(rc.Steps) > 0 {
		b.WriteString("\n## Steps\n\n")
		for i, st := range rc.Steps {
			fmt.Fprintf(&b, "%d. %s\n", i+1, oneLine(st))
		}
	}
	b.WriteString("\n" + notesHeading + "\n")
	if strings.TrimSpace(rc.Notes) != "" {
		b.WriteString("\n" + strings.TrimSpace(rc.Notes) + "\n")
	}
	return Item{ID: rc.ID, Revision: rc.Rev, Title: rc.Title, Meta: meta, Body: b.String()}
}

// notesOf is what is written under the last "## Notes" line, or false when the
// note has no such line (a note without it never changes the notes).
func notesOf(body string) (string, bool) {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	i := strings.LastIndex("\n"+body, "\n"+notesHeading+"\n")
	if i < 0 {
		if strings.HasSuffix(body, "\n"+notesHeading) {
			return "", true
		}
		return "", false
	}
	return strings.TrimSpace(body[i+len(notesHeading)+1:]), true
}

func stripNotes(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	if i := strings.LastIndex("\n"+body, "\n"+notesHeading); i >= 0 {
		if i == 0 {
			return ""
		}
		return body[:i-1]
	}
	return body
}

var recipeReadOnly = []string{"schema", "type", "owner_id", "visibility", "revision", "servings", "source"}

func (r *Recipes) Apply(ctx context.Context, editor records.Actor, id string, base int, written, note Note, changeID string) ([]string, error) {
	cur, err := r.Service.Get(ctx, editor, id, 0)
	if err != nil {
		return nil, fmt.Errorf("the vault editor may not change this recipe: %w", err)
	}
	var ignored []string
	for _, k := range recipeReadOnly {
		have, ok := note.Meta.Get(k)
		was, _ := written.Meta.Get(k)
		if ok && !same(have, was) && k != "revision" {
			ignored = append(ignored, k)
		}
	}
	wasNotes, _ := notesOf(written.Body)
	nowNotes, ok := notesOf(note.Body)
	if strings.TrimSpace(stripNotes(note.Body)) != strings.TrimSpace(stripNotes(written.Body)) {
		ignored = append(ignored, "title, ingredients and steps")
	}
	if ok && nowNotes != wasNotes {
		if strings.TrimSpace(cur.Notes) != wasNotes {
			return nil, fmt.Errorf("the notes were also changed in the app; keeping both versions for review")
		}
		if _, err := r.Service.Save(ctx, editor, recipes.Input{ID: id, Title: cur.Title, Servings: cur.Servings, Shared: true,
			Body: recipes.Body{Ingredients: cur.Ingredients, Steps: cur.Steps, Source: cur.Source, Notes: nowNotes}}); err != nil {
			return nil, err
		}
	}
	return uniqStrings(ignored), nil
}
