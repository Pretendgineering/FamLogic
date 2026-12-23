// Package recipes keeps recipes as a kitchen reference and an ingredient source
// (spec 06AC). Every save is a numbered revision, so a planned meal can pin the
// revision it was planned with. Authored quantities are canonical: scaling
// produces a preview and never rewrites the saved recipe.
package recipes

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area.
const Area = "recipes"

// Errors, safe to show.
var (
	ErrBad        = errors.New("that recipe is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Ingredient is one line. Quantity is nil for lines such as "salt, to taste".
type Ingredient struct {
	Group    string   `json:"group,omitempty"`
	Name     string   `json:"name"`
	Quantity *float64 `json:"quantity,omitempty"`
	Unit     string   `json:"unit,omitempty"`
	Note     string   `json:"note,omitempty"`
	// ToTaste lines never scale.
	ToTaste bool `json:"toTaste,omitempty"`
}

// Body is what a revision holds besides its title and yield.
type Body struct {
	Ingredients []Ingredient `json:"ingredients"`
	Steps       []string     `json:"steps"`
	Source      string       `json:"source,omitempty"`
	Notes       string       `json:"notes,omitempty"`
}

// Recipe is a recipe at one revision.
type Recipe struct {
	ID        string `json:"id"`
	OwnerID   string `json:"ownerId"`
	Audience  string `json:"audience"`
	Rev       int    `json:"rev"`
	LatestRev int    `json:"latestRev"`
	Title     string `json:"title"`
	Servings  int    `json:"servings"`
	Body
	CanEdit bool `json:"canEdit"`
}

// Input saves a recipe as a new revision.
type Input struct {
	ID       string
	Title    string
	Servings int
	Shared   bool
	Body
}

// Check validates a recipe.
func Check(in Input) error {
	if t := strings.TrimSpace(in.Title); t == "" || len(t) > 120 {
		return fmt.Errorf("%w: a title of up to 120 characters is needed", ErrBad)
	}
	if in.Servings < 1 || in.Servings > 200 {
		return fmt.Errorf("%w: servings are 1 to 200", ErrBad)
	}
	if len(in.Ingredients) > 200 || len(in.Steps) > 200 || len(in.Notes) > 20000 || len(in.Source) > 2000 {
		return fmt.Errorf("%w: too long", ErrBad)
	}
	for i, g := range in.Ingredients {
		if strings.TrimSpace(g.Name) == "" || len(g.Name) > 160 || len(g.Unit) > 24 || len(g.Note) > 200 || len(g.Group) > 80 {
			return fmt.Errorf("%w: ingredient %d needs a name", ErrBad, i+1)
		}
		if g.Quantity != nil && (math.IsNaN(*g.Quantity) || math.IsInf(*g.Quantity, 0) || *g.Quantity < 0 || *g.Quantity > 100000) {
			return fmt.Errorf("%w: ingredient %d has an odd quantity", ErrBad, i+1)
		}
	}
	for i, st := range in.Steps {
		if strings.TrimSpace(st) == "" || len(st) > 4000 {
			return fmt.Errorf("%w: step %d is empty or too long", ErrBad, i+1)
		}
	}
	return nil
}

// Scale returns the ingredients for a different number of servings. Only
// numeric quantities scale; "to taste" lines and lines with no quantity are
// kept exactly. The original is never changed.
func Scale(r Recipe, servings int) ([]Ingredient, error) {
	if servings < 1 || servings > 200 || r.Servings < 1 {
		return nil, fmt.Errorf("%w: servings are 1 to 200", ErrBad)
	}
	f := float64(servings) / float64(r.Servings)
	out := make([]Ingredient, len(r.Ingredients))
	for i, g := range r.Ingredients {
		out[i] = g
		if g.Quantity != nil && !g.ToTaste {
			q := math.Round(*g.Quantity*f*1000) / 1000
			out[i].Quantity = &q
		}
	}
	return out, nil
}

// Service runs recipes.
type Service struct {
	DB    *sql.DB
	Allow records.Authorize
	Clock func() time.Time
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func (s *Service) may(ctx context.Context, a records.Actor, action string) bool {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
	return err == nil && ok
}

func (s *Service) me(ctx context.Context, a records.Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// Save adds a recipe or a new revision of one. Needs create_personal, or
// create_shared for a group recipe; changing another person's group recipe
// needs edit_shared.
func (s *Service) Save(ctx context.Context, a records.Actor, in Input) (Recipe, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return Recipe{}, err
	}
	need := "create_personal"
	if in.Shared {
		need = "create_shared"
	}
	if !s.may(ctx, a, need) {
		return Recipe{}, ErrNotAllowed
	}
	if err := Check(in); err != nil {
		return Recipe{}, err
	}
	if in.Ingredients == nil {
		in.Ingredients = []Ingredient{}
	}
	if in.Steps == nil {
		in.Steps = []string{}
	}
	raw, _ := json.Marshal(in.Body)
	now := s.now().UTC().Format(time.RFC3339)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Recipe{}, err
	}
	defer tx.Rollback()
	rev := 1
	if in.ID == "" {
		in.ID = ids.New("rc", s.now())
		aud := "private"
		if in.Shared {
			aud = "group"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO recipes (id, group_id, owner_id, audience, created_at) VALUES (?, ?, ?, ?, ?)`, in.ID, a.GroupID, me, aud, now); err != nil {
			return Recipe{}, err
		}
	} else {
		var owner, aud string
		if err := tx.QueryRowContext(ctx, `SELECT owner_id, audience FROM recipes WHERE id = ? AND group_id = ? AND retired_at IS NULL`, in.ID, a.GroupID).Scan(&owner, &aud); err != nil {
			return Recipe{}, ErrNotFound
		}
		if owner != me && aud != "group" {
			return Recipe{}, ErrNotFound
		}
		if owner != me && !s.may(ctx, a, "edit_shared") {
			return Recipe{}, ErrNotAllowed
		}
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(rev), 0) + 1 FROM recipe_revisions WHERE recipe_id = ?`, in.ID).Scan(&rev)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO recipe_revisions (recipe_id, rev, title, servings, body, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		in.ID, rev, strings.TrimSpace(in.Title), in.Servings, string(raw), me, now); err != nil {
		return Recipe{}, err
	}
	if err := tx.Commit(); err != nil {
		return Recipe{}, err
	}
	return s.Get(ctx, a, in.ID, 0)
}

// Get returns a recipe at a revision; 0 means the latest. A planned meal asks
// for its pinned revision so later edits do not change it.
func (s *Service) Get(ctx context.Context, a records.Actor, id string, rev int) (Recipe, error) {
	me, err := s.me(ctx, a)
	if err != nil {
		return Recipe{}, err
	}
	if !s.may(ctx, a, "view") {
		return Recipe{}, ErrNotAllowed
	}
	var r Recipe
	var retired sql.NullString
	err = s.DB.QueryRowContext(ctx, `SELECT id, owner_id, audience, retired_at FROM recipes WHERE id = ? AND group_id = ?`, id, a.GroupID).Scan(&r.ID, &r.OwnerID, &r.Audience, &retired)
	if errors.Is(err, sql.ErrNoRows) || retired.Valid || (err == nil && r.OwnerID != me && r.Audience != "group") {
		return Recipe{}, ErrNotFound
	}
	if err != nil {
		return Recipe{}, err
	}
	_ = s.DB.QueryRowContext(ctx, `SELECT MAX(rev) FROM recipe_revisions WHERE recipe_id = ?`, id).Scan(&r.LatestRev)
	if rev <= 0 {
		rev = r.LatestRev
	}
	var raw string
	if err := s.DB.QueryRowContext(ctx, `SELECT title, servings, body FROM recipe_revisions WHERE recipe_id = ? AND rev = ?`, id, rev).Scan(&r.Title, &r.Servings, &raw); err != nil {
		return Recipe{}, ErrNotFound
	}
	r.Rev = rev
	_ = json.Unmarshal([]byte(raw), &r.Body)
	if r.Ingredients == nil {
		r.Ingredients = []Ingredient{}
	}
	if r.Steps == nil {
		r.Steps = []string{}
	}
	r.CanEdit = r.OwnerID == me || (r.Audience == "group" && s.may(ctx, a, "edit_shared"))
	return r, nil
}

// List shows my recipes and those shown to the group, at their latest revision.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Recipe, error) {
	if _, err := s.me(ctx, a); err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM recipes WHERE group_id = ? AND retired_at IS NULL ORDER BY created_at, id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	var idl []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idl = append(idl, id)
	}
	rows.Close()
	out := []Recipe{}
	for _, id := range idl {
		r, err := s.Get(ctx, a, id, 0)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// SharedLatest lists the recipes shown to the whole group at their latest
// revision, with no viewer: it is for the vault mirror, which only ever writes
// what everyone in the group may already read.
func (s *Service) SharedLatest(ctx context.Context, group string) ([]Recipe, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.owner_id, r.audience FROM recipes r WHERE r.group_id = ? AND r.audience = 'group' AND r.retired_at IS NULL ORDER BY r.created_at, r.id`, group)
	if err != nil {
		return nil, err
	}
	var out []Recipe
	for rows.Next() {
		var r Recipe
		if err := rows.Scan(&r.ID, &r.OwnerID, &r.Audience); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	rows.Close()
	for i := range out {
		_ = s.DB.QueryRowContext(ctx, `SELECT MAX(rev) FROM recipe_revisions WHERE recipe_id = ?`, out[i].ID).Scan(&out[i].LatestRev)
		out[i].Rev = out[i].LatestRev
		var raw string
		if err := s.DB.QueryRowContext(ctx, `SELECT title, servings, body FROM recipe_revisions WHERE recipe_id = ? AND rev = ?`, out[i].ID, out[i].Rev).Scan(&out[i].Title, &out[i].Servings, &raw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(raw), &out[i].Body)
	}
	return out, nil
}

// Retire removes a recipe from use, keeping its revisions for planned meals.
func (s *Service) Retire(ctx context.Context, a records.Actor, id string) error {
	r, err := s.Get(ctx, a, id, 0)
	if err != nil {
		return err
	}
	if !r.CanEdit {
		return ErrNotAllowed
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE recipes SET retired_at = ? WHERE id = ?`, s.now().UTC().Format(time.RFC3339), id)
	return err
}

// Scaled previews a recipe's ingredients at another servings count.
func (s *Service) Scaled(ctx context.Context, a records.Actor, id string, rev, servings int) ([]Ingredient, error) {
	r, err := s.Get(ctx, a, id, rev)
	if err != nil {
		return nil, err
	}
	return Scale(r, servings)
}
