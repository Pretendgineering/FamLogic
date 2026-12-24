package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/stores"
)

// StoreService keeps stores and their aisle order, and groups a checklist by it.
type StoreService interface {
	List(ctx context.Context, a records.Actor) ([]stores.Store, error)
	Add(ctx context.Context, a records.Actor, name string) (stores.Store, error)
	Update(ctx context.Context, a records.Actor, id, name string, aisles []string) (stores.Store, error)
	Remove(ctx context.Context, a records.Actor, id string) error
	SetItem(ctx context.Context, a records.Actor, id, item, aisle string) (stores.Store, error)
	Link(ctx context.Context, a records.Actor, taskID, storeID string) (stores.Grouping, error)
	Grouped(ctx context.Context, a records.Actor, taskID string) (stores.Grouping, error)
}

func apiShopStore(s stores.Store) ShopStore {
	out := ShopStore{Id: s.ID, Name: s.Name, Aisles: nonNil(s.Aisles), Items: make([]ShopKnownItem, 0, len(s.Items))}
	for _, k := range s.Items {
		out.Items = append(out.Items, ShopKnownItem{Name: k.Name, Aisle: k.Aisle})
	}
	return out
}

func apiAisles(g stores.Grouping) AisleGrouping {
	out := AisleGrouping{StoreId: g.StoreID, Store: g.Store, Groups: make([]AisleGroup, 0, len(g.Groups))}
	for _, x := range g.Groups {
		out.Groups = append(out.Groups, AisleGroup{Aisle: x.Aisle, ItemIds: nonNil(x.ItemIDs)})
	}
	return out
}

func storeRoutes(mux *http.ServeMux, id Identity, gs Groups, ss StoreService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, stores.ErrNotFound):
			writeError(w, http.StatusNotFound, "not found")
		case errors.Is(err, stores.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, stores.ErrBad):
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
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	const base = "/v1/groups/{groupId}/stores"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ss.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := ShopStoreList{Stores: make([]ShopStore, 0, len(list))}
		for _, s := range list {
			out.Stores = append(out.Stores, apiShopStore(s))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddShopStoreRequest
		if !decode(w, r, &in) {
			return
		}
		s, err := ss.Add(r.Context(), a, in.Name)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiShopStore(s))
	})
	route("PUT "+base+"/{storeId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in UpdateShopStoreRequest
		if !decode(w, r, &in) {
			return
		}
		s, err := ss.Update(r.Context(), a, r.PathValue("storeId"), in.Name, in.Aisles)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiShopStore(s))
	})
	route("DELETE "+base+"/{storeId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ss.Remove(r.Context(), a, r.PathValue("storeId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("PUT "+base+"/{storeId}/items", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SetShopStoreItemRequest
		if !decode(w, r, &in) {
			return
		}
		s, err := ss.SetItem(r.Context(), a, r.PathValue("storeId"), in.Name, in.Aisle)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiShopStore(s))
	})
	route("PUT /v1/groups/{groupId}/tasks/{taskId}/store", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LinkChecklistStoreRequest
		if !decode(w, r, &in) {
			return
		}
		g, err := ss.Link(r.Context(), a, r.PathValue("taskId"), in.StoreId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiAisles(g))
	})
	route("GET /v1/groups/{groupId}/tasks/{taskId}/aisles", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		g, err := ss.Grouped(r.Context(), a, r.PathValue("taskId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiAisles(g))
	})
}
