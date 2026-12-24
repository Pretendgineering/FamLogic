package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// RecipeService is the recipes the routes use.
type RecipeService interface {
	Save(ctx context.Context, a records.Actor, in recipes.Input) (recipes.Recipe, error)
	Get(ctx context.Context, a records.Actor, id string, rev int) (recipes.Recipe, error)
	List(ctx context.Context, a records.Actor) ([]recipes.Recipe, error)
	Retire(ctx context.Context, a records.Actor, id string) error
	Scaled(ctx context.Context, a records.Actor, id string, rev, servings int) ([]recipes.Ingredient, error)
}

func apiIngredients(in []recipes.Ingredient) []RecipeIngredient {
	out := make([]RecipeIngredient, 0, len(in))
	for _, g := range in {
		x := RecipeIngredient{Name: g.Name, Group: optional(g.Group), Unit: optional(g.Unit), Note: optional(g.Note), Quantity: g.Quantity}
		if g.ToTaste {
			t := true
			x.ToTaste = &t
		}
		out = append(out, x)
	}
	return out
}

func apiRecipe(r recipes.Recipe) Recipe {
	return Recipe{Id: r.ID, OwnerId: r.OwnerID, Audience: RecipeAudience(r.Audience), Rev: r.Rev, LatestRev: r.LatestRev, Title: r.Title, Servings: r.Servings,
		Ingredients: apiIngredients(r.Ingredients), Steps: r.Steps, Source: optional(r.Source), Notes: optional(r.Notes), CanEdit: r.CanEdit}
}

func recipeRoutes(mux *http.ServeMux, id Identity, gs Groups, rs RecipeService, ag AgentAuth) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, recipes.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such recipe")
		case errors.Is(err, recipes.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, recipes.ErrBad), errors.Is(err, records.ErrBadInput):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	route := func(pattern string, write bool, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, write)
			if !ok {
				return
			}
			h(w, r, a)
		}))
	}
	// readRoute is a read an agent credential may also make, when it was given Recipes Read. The handler runs as the
	// credential's maker, so what comes back is what the maker may see and nothing more.
	readRoute := func(pattern string, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, agentOr(id, ag, "recipes", "view", func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, false)
			if !ok {
				return
			}
			h(w, r, a)
		}))
	}
	num := func(r *http.Request, key string) int {
		n, _ := strconv.Atoi(r.URL.Query().Get(key))
		return n
	}
	input := func(w http.ResponseWriter, r *http.Request) (recipes.Input, bool) {
		var in SaveRecipeRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return recipes.Input{}, false
		}
		x := recipes.Input{Title: in.Title, Servings: in.Servings, Body: recipes.Body{Steps: in.Steps}}
		if in.Shared != nil {
			x.Shared = *in.Shared
		}
		if in.Source != nil {
			x.Source = *in.Source
		}
		if in.Notes != nil {
			x.Notes = *in.Notes
		}
		for _, g := range in.Ingredients {
			i := recipes.Ingredient{Name: g.Name, Quantity: g.Quantity}
			if g.Group != nil {
				i.Group = *g.Group
			}
			if g.Unit != nil {
				i.Unit = *g.Unit
			}
			if g.Note != nil {
				i.Note = *g.Note
			}
			if g.ToTaste != nil {
				i.ToTaste = *g.ToTaste
			}
			x.Ingredients = append(x.Ingredients, i)
		}
		return x, true
	}
	base := "/v1/groups/{groupId}/recipes"
	readRoute("GET "+base, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := rs.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := RecipeList{Recipes: make([]Recipe, 0, len(list))}
		for _, x := range list {
			out.Recipes = append(out.Recipes, apiRecipe(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, ok := input(w, r)
		if !ok {
			return
		}
		rc, err := rs.Save(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiRecipe(rc))
	})
	readRoute("GET "+base+"/{recipeId}", func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		rc, err := rs.Get(r.Context(), a, r.PathValue("recipeId"), num(r, "rev"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiRecipe(rc))
	})
	route("PUT "+base+"/{recipeId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, ok := input(w, r)
		if !ok {
			return
		}
		x.ID = r.PathValue("recipeId")
		rc, err := rs.Save(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiRecipe(rc))
	})
	route("DELETE "+base+"/{recipeId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := rs.Retire(r.Context(), a, r.PathValue("recipeId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/{recipeId}/scaled", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		n := num(r, "servings")
		ing, err := rs.Scaled(r.Context(), a, r.PathValue("recipeId"), num(r, "rev"), n)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, ScaledIngredients{Servings: n, Ingredients: apiIngredients(ing)})
	})
}
