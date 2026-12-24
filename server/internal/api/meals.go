package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// MealService is the meal plan the routes use.
type MealService interface {
	Slots(ctx context.Context, a records.Actor) ([]string, error)
	SetSlots(ctx context.Context, a records.Actor, slots []string) ([]string, error)
	Plan(ctx context.Context, a records.Actor, in meals.Input) (meals.Entry, error)
	Get(ctx context.Context, a records.Actor, id string) (meals.Entry, error)
	Move(ctx context.Context, a records.Actor, id, day, slot string) (meals.Entry, error)
	SetServings(ctx context.Context, a records.Actor, id string, servings int) (meals.Entry, error)
	UseLatestRecipe(ctx context.Context, a records.Actor, id string) (meals.Entry, error)
	AssignCook(ctx context.Context, a records.Actor, id, member string) (meals.Entry, error)
	Remove(ctx context.Context, a records.Actor, id string) error
	Week(ctx context.Context, a records.Actor, from string, days int) ([]meals.Entry, error)
	Preview(ctx context.Context, a records.Actor, from string, days int) ([]meals.PreviewLine, error)
	SetSwap(ctx context.Context, a records.Actor, id, insteadOf, use string) (meals.Entry, error)
	ClearSwap(ctx context.Context, a records.Actor, id, insteadOf string) (meals.Entry, error)
}

func apiMeal(e meals.Entry) Meal {
	m := Meal{Id: e.ID, Day: e.Day, Slot: e.Slot, Title: e.Title, Servings: e.Servings, RecipeId: optional(e.RecipeID), LeftoverOf: optional(e.LeftoverOf), CookId: optional(e.CookID)}
	if e.RecipeRev > 0 {
		m.RecipeRev = &e.RecipeRev
	}
	if e.NewerRev > 0 {
		m.NewerRev = &e.NewerRev
	}
	if len(e.Swaps) > 0 {
		sw := make([]MealSwap, 0, len(e.Swaps))
		for _, v := range e.Swaps {
			sw = append(sw, MealSwap{InsteadOf: v.InsteadOf, Use: v.Use})
		}
		m.Swaps = &sw
	}
	return m
}

func mealRoutes(mux *http.ServeMux, id Identity, gs Groups, ms MealService, ag AgentAuth) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, meals.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such meal")
		case errors.Is(err, meals.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, meals.ErrBad), errors.Is(err, records.ErrBadInput):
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
	// readRoute is a read an agent credential may also make, when it was given meal plan Read. The handler runs as
	// the credential's maker, so what comes back is what the maker may see and nothing more.
	readRoute := func(pattern string, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, agentOr(id, ag, "meals", "view", func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, false)
			if !ok {
				return
			}
			h(w, r, a)
		}))
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	span := func(r *http.Request) (string, int) {
		from := r.URL.Query().Get("from")
		if from == "" {
			from = time.Now().Format("2006-01-02")
		}
		days, err := strconv.Atoi(r.URL.Query().Get("days"))
		if err != nil {
			days = 7
		}
		return from, days
	}
	base := "/v1/groups/{groupId}/meals"
	readRoute("GET "+base, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		from, days := span(r)
		list, err := ms.Week(r.Context(), a, from, days)
		if err != nil {
			fail(w, err)
			return
		}
		out := MealList{Meals: make([]Meal, 0, len(list))}
		for _, e := range list {
			out.Meals = append(out.Meals, apiMeal(e))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in PlanMealRequest
		if !decode(w, r, &in) {
			return
		}
		x := meals.Input{Day: in.Day, Slot: in.Slot}
		if in.Title != nil {
			x.Title = *in.Title
		}
		if in.RecipeId != nil {
			x.RecipeID = *in.RecipeId
		}
		if in.Servings != nil {
			x.Servings = *in.Servings
		}
		if in.LeftoverOf != nil {
			x.LeftoverOf = *in.LeftoverOf
		}
		e, err := ms.Plan(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiMeal(e))
	})
	route("GET "+base+"/slots", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		s, err := ms.Slots(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, MealSlots{Slots: s})
	})
	route("PUT "+base+"/slots", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in MealSlots
		if !decode(w, r, &in) {
			return
		}
		s, err := ms.SetSlots(r.Context(), a, in.Slots)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, MealSlots{Slots: s})
	})
	route("GET "+base+"/shopping-preview", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		from, days := span(r)
		lines, err := ms.Preview(r.Context(), a, from, days)
		if err != nil {
			fail(w, err)
			return
		}
		out := MealShoppingPreview{Lines: make([]MealPreviewLine, 0, len(lines))}
		for _, l := range lines {
			x := MealPreviewLine{Name: l.Name, Quantity: l.Quantity, Unit: optional(l.Unit), Meals: l.Meals, SwappedFor: optional(l.SwappedFor)}
			if l.ToTaste {
				t := true
				x.ToTaste = &t
			}
			out.Lines = append(out.Lines, x)
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base+"/use-soon", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		us, ok := ms.(interface {
			UseSoon(ctx context.Context, a records.Actor, within int) ([]meals.UseSoon, error)
		})
		if !ok {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		within := 7
		if v := r.URL.Query().Get("within"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 30 {
				writeError(w, http.StatusBadRequest, "within is a number of days, 1 to 30")
				return
			}
			within = n
		}
		list, err := us.UseSoon(r.Context(), a, within)
		if err != nil {
			fail(w, err)
			return
		}
		out := MealUseSoonList{Recipes: make([]MealUseSoon, 0, len(list))}
		for _, x := range list {
			out.Recipes = append(out.Recipes, MealUseSoon{RecipeId: x.RecipeID, Title: x.Title, Uses: x.Uses})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base+"/suggestions", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		sg, ok := ms.(interface {
			Suggestions(ctx context.Context, a records.Actor, day string, avoidDays, limit int) ([]meals.Suggestion, error)
		})
		if !ok {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		q := r.URL.Query()
		avoid, _ := strconv.Atoi(q.Get("avoidDays"))
		limit, _ := strconv.Atoi(q.Get("limit"))
		list, err := sg.Suggestions(r.Context(), a, q.Get("day"), avoid, limit)
		if err != nil {
			fail(w, err)
			return
		}
		out := MealSuggestions{Suggestions: make([]MealSuggestion, 0, len(list))}
		for _, x := range list {
			out.Suggestions = append(out.Suggestions, MealSuggestion{Title: x.Title, RecipeId: optional(x.RecipeID), Times: x.Times, LastPlanned: x.LastPlanned})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("PATCH "+base+"/{mealId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChangeMealRequest
		if !decode(w, r, &in) {
			return
		}
		mid := r.PathValue("mealId")
		var e meals.Entry
		var err error
		if (in.Day == nil) != (in.Slot == nil) {
			writeError(w, http.StatusBadRequest, "send the day and the slot together to move a meal")
			return
		}
		if in.Day == nil && in.Servings == nil && in.UseLatestRecipe == nil && in.CookId == nil {
			e, err = ms.Get(r.Context(), a, mid)
		}
		if err == nil && in.Day != nil {
			e, err = ms.Move(r.Context(), a, mid, *in.Day, *in.Slot)
		}
		if err == nil && in.Servings != nil {
			e, err = ms.SetServings(r.Context(), a, mid, *in.Servings)
		}
		if err == nil && in.UseLatestRecipe != nil && *in.UseLatestRecipe {
			e, err = ms.UseLatestRecipe(r.Context(), a, mid)
		}
		if err == nil && in.CookId != nil {
			e, err = ms.AssignCook(r.Context(), a, mid, *in.CookId)
		}
		if err != nil {
			fail(w, err)
			return
		}
		if e.ID == "" {
			e, err = ms.Get(r.Context(), a, mid)
			if err != nil {
				fail(w, err)
				return
			}
		}
		writeJSON(w, http.StatusOK, apiMeal(e))
	})
	route("DELETE "+base+"/{mealId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ms.Remove(r.Context(), a, r.PathValue("mealId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+base+"/{mealId}/swaps", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SetMealSwapRequest
		if !decode(w, r, &in) {
			return
		}
		e, err := ms.SetSwap(r.Context(), a, r.PathValue("mealId"), in.InsteadOf, in.Use)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMeal(e))
	})
	route("DELETE "+base+"/{mealId}/swaps", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		e, err := ms.ClearSwap(r.Context(), a, r.PathValue("mealId"), r.URL.Query().Get("insteadOf"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMeal(e))
	})
}
