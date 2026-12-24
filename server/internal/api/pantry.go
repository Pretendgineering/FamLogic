package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/chores"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/pantry"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// PantryService is the pantry the routes use.
type PantryService interface {
	Items(ctx context.Context, a records.Actor) ([]pantry.Item, error)
	AddItem(ctx context.Context, a records.Actor, name, unit, location, category string) (pantry.Item, error)
	Adjust(ctx context.Context, a records.Actor, itemID string, delta float64, reason, note string) (pantry.Item, error)
	History(ctx context.Context, a records.Actor, itemID string) ([]pantry.Adjustment, error)
	Retire(ctx context.Context, a records.Actor, itemID string) error
	ConfirmPurchase(ctx context.Context, a records.Actor, buys []pantry.Purchase) ([]pantry.Item, error)
	AddLot(ctx context.Context, a records.Actor, itemID string, in pantry.LotInput) (pantry.Lot, error)
	Lots(ctx context.Context, a records.Actor, within int) ([]pantry.Lot, error)
	CloseLot(ctx context.Context, a records.Actor, id, how string) (pantry.Lot, pantry.Item, error)
	Reminder(ctx context.Context, a records.Actor) (int, error)
	SetReminder(ctx context.Context, a records.Actor, days int) (int, error)
}

// MealHandoff sends the plan's ingredients to a checklist.
type MealHandoff interface {
	SendToChecklist(ctx context.Context, a records.Actor, taskID, from string, days int, onlyShort bool) (int, int, error)
	CookChore(ctx context.Context, a records.Actor) (string, error)
	LinkCookChore(ctx context.Context, a records.Actor, choreID string) error
	FillCooks(ctx context.Context, a records.Actor, from string, days int) (int, error)
	CanMake(ctx context.Context, a records.Actor, servings int) ([]meals.Cookable, error)
}

func apiPantryItem(i pantry.Item) PantryItem {
	return PantryItem{Id: i.ID, Name: i.Name, Unit: optional(i.Unit), Location: optional(i.Location), Category: optional(i.Category), Quantity: i.Quantity}
}

func apiPantryLot(l pantry.Lot) PantryLot {
	out := PantryLot{Id: l.ID, ItemId: l.ItemID, Name: l.Name, Unit: optional(l.Unit), Quantity: l.Quantity, UseBy: optional(l.UseBy), BestBefore: optional(l.BestBefore),
		BoughtOn: optional(l.BoughtOn), OpenedOn: optional(l.OpenedOn), Note: optional(l.Note), Days: l.Days}
	if l.Due != "" {
		out.Due = optional(l.Due)
		k := PantryLotDueKind(l.DueKind)
		out.DueKind = &k
	}
	return out
}

func pantryRoutes(mux *http.ServeMux, id Identity, gs Groups, ps PantryService, mh MealHandoff, ag AgentAuth) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, pantry.ErrNotFound), errors.Is(err, meals.ErrNotFound), errors.Is(err, tasks.ErrNotFound), errors.Is(err, chores.ErrNotFound):
			writeError(w, http.StatusNotFound, "not found")
		case errors.Is(err, pantry.ErrNotAllowed), errors.Is(err, meals.ErrNotAllowed), errors.Is(err, tasks.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, pantry.ErrBad), errors.Is(err, meals.ErrBad), errors.Is(err, tasks.ErrBad), errors.Is(err, chores.ErrBad), errors.Is(err, records.ErrBadInput):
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
	// readRoute is a read an agent credential may also make, when it was given Pantry Read. The handler runs as the
	// credential's maker, so what comes back is what the maker may see and nothing more.
	readRoute := func(pattern string, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, agentOr(id, ag, "pantry", "view", func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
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
	list := func(w http.ResponseWriter, items []pantry.Item) {
		out := PantryList{Items: make([]PantryItem, 0, len(items))}
		for _, i := range items {
			out.Items = append(out.Items, apiPantryItem(i))
		}
		writeJSON(w, http.StatusOK, out)
	}
	base := "/v1/groups/{groupId}/pantry"
	readRoute("GET "+base, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		items, err := ps.Items(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		list(w, items)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddPantryItemRequest
		if !decode(w, r, &in) {
			return
		}
		str := func(p *string) string {
			if p == nil {
				return ""
			}
			return *p
		}
		it, err := ps.AddItem(r.Context(), a, in.Name, str(in.Unit), str(in.Location), str(in.Category))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiPantryItem(it))
	})
	route("POST "+base+"/purchases", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ConfirmPurchaseRequest
		if !decode(w, r, &in) {
			return
		}
		buys := make([]pantry.Purchase, 0, len(in.Lines))
		for _, l := range in.Lines {
			b := pantry.Purchase{Name: l.Name, Quantity: l.Quantity}
			if l.Unit != nil {
				b.Unit = *l.Unit
			}
			if l.Location != nil {
				b.Location = *l.Location
			}
			buys = append(buys, b)
		}
		if _, err := ps.ConfirmPurchase(r.Context(), a, buys); err != nil {
			fail(w, err)
			return
		}
		items, err := ps.Items(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		list(w, items)
	})
	route("DELETE "+base+"/{itemId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ps.Retire(r.Context(), a, r.PathValue("itemId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/lots", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		within := 0
		if v := r.URL.Query().Get("within"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 3650 {
				writeError(w, http.StatusBadRequest, "within is a number of days")
				return
			}
			within = n
		}
		ls, err := ps.Lots(r.Context(), a, within)
		if err != nil {
			fail(w, err)
			return
		}
		out := PantryLotList{Lots: make([]PantryLot, 0, len(ls))}
		for _, l := range ls {
			out.Lots = append(out.Lots, apiPantryLot(l))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base+"/reminder", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		d, err := ps.Reminder(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, PantryReminder{Days: d})
	})
	route("PUT "+base+"/reminder", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in PantryReminder
		if !decode(w, r, &in) {
			return
		}
		d, err := ps.SetReminder(r.Context(), a, in.Days)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, PantryReminder{Days: d})
	})
	route("POST "+base+"/{itemId}/lots", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddPantryLotRequest
		if !decode(w, r, &in) {
			return
		}
		s := func(p *string) string {
			if p == nil {
				return ""
			}
			return *p
		}
		l, err := ps.AddLot(r.Context(), a, r.PathValue("itemId"), pantry.LotInput{Quantity: in.Quantity, UseBy: s(in.UseBy), BestBefore: s(in.BestBefore), BoughtOn: s(in.BoughtOn), OpenedOn: s(in.OpenedOn), Note: s(in.Note)})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiPantryLot(l))
	})
	route("POST "+base+"/lots/{lotId}/close", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ClosePantryLotRequest
		if !decode(w, r, &in) {
			return
		}
		l, it, err := ps.CloseLot(r.Context(), a, r.PathValue("lotId"), string(in.How))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, PantryLotClosed{Lot: apiPantryLot(l), Item: apiPantryItem(it)})
	})
	route("GET "+base+"/{itemId}/adjustments", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		h, err := ps.History(r.Context(), a, r.PathValue("itemId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := PantryAdjustmentList{Adjustments: make([]PantryAdjustment, 0, len(h))}
		for _, x := range h {
			out.Adjustments = append(out.Adjustments, PantryAdjustment{Id: x.ID, ItemId: x.ItemID, Delta: x.Delta, Reason: x.Reason, Note: optional(x.Note), By: x.By, At: x.At})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/{itemId}/adjustments", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AdjustPantryRequest
		if !decode(w, r, &in) {
			return
		}
		note := ""
		if in.Note != nil {
			note = *in.Note
		}
		it, err := ps.Adjust(r.Context(), a, r.PathValue("itemId"), in.Delta, string(in.Reason), note)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiPantryItem(it))
	})
	if mh != nil {
		cooks := "/v1/groups/{groupId}/meals/cooks"
		route("GET "+cooks, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			c, err := mh.CookChore(r.Context(), a)
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, MealCookChore{ChoreId: c})
		})
		route("PUT "+cooks, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in MealCookChore
			if !decode(w, r, &in) {
				return
			}
			if err := mh.LinkCookChore(r.Context(), a, in.ChoreId); err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, in)
		})
		route("POST "+cooks+"/fill", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in FillMealCooksRequest
			if !decode(w, r, &in) {
				return
			}
			days := 7
			if in.Days != nil {
				days = *in.Days
			}
			n, err := mh.FillCooks(r.Context(), a, in.From, days)
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, FillMealCooksResult{Set: n})
		})
		route("GET /v1/groups/{groupId}/meals/what-can-i-make", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			servings := 0
			if v := r.URL.Query().Get("servings"); v != "" {
				n, err := strconv.Atoi(v)
				if err != nil {
					writeError(w, http.StatusBadRequest, "servings must be a whole number")
					return
				}
				servings = n
			}
			list, err := mh.CanMake(r.Context(), a, servings)
			if err != nil {
				fail(w, err)
				return
			}
			out := MealCookableList{Recipes: make([]MealCookable, 0, len(list))}
			for _, c := range list {
				x := MealCookable{RecipeId: c.RecipeID, Title: c.Title, Servings: c.Servings, Total: c.Total, Unsure: c.Unsure, Missing: make([]MealMissingLine, 0, len(c.Missing))}
				for _, m := range c.Missing {
					l := MealMissingLine{Name: m.Name, Quantity: m.Quantity, Unit: optional(m.Unit), Have: m.Have}
					if m.ToTaste {
						t := true
						l.ToTaste = &t
					}
					if m.Unsure {
						t := true
						l.Unsure = &t
					}
					x.Missing = append(x.Missing, l)
				}
				out.Recipes = append(out.Recipes, x)
			}
			writeJSON(w, http.StatusOK, out)
		})
		route("POST /v1/groups/{groupId}/meals/send-to-checklist", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in SendToChecklistRequest
			if !decode(w, r, &in) {
				return
			}
			days := 7
			if in.Days != nil {
				days = *in.Days
			}
			short := in.OnlyShort != nil && *in.OnlyShort
			added, skipped, err := mh.SendToChecklist(r.Context(), a, in.TaskId, in.From, days, short)
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, SendToChecklistResult{Added: added, Skipped: skipped})
		})
	}
}
