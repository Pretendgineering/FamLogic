package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/mapservices"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// MapServicesService is the outside map services the routes use.
type MapServicesService interface {
	Config(ctx context.Context) (mapservices.Config, error)
	Set(ctx context.Context, admin string, tiles, search *bool) (mapservices.Config, error)
	Search(ctx context.Context, a records.Actor, query string) ([]mapservices.Result, error)
}

func apiMapServices(c mapservices.Config, forMember bool) MapServices {
	out := MapServices{Tiles: c.Tiles, Search: c.Search, Attribution: c.Attribution, TileUrl: c.TileURL}
	if forMember && !c.Tiles {
		out.TileUrl = "" // nothing to load while map pictures are off
	}
	return out
}

func mapServiceRoutes(mux *http.ServeMux, id Identity, gs Groups, ms MapServicesService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, mapservices.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, mapservices.ErrBad), errors.Is(err, mapservices.ErrOff):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, mapservices.ErrBusy):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, mapservices.ErrFailed):
			writeError(w, http.StatusBadGateway, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	mux.HandleFunc("GET /v1/server/map-services", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		c, err := ms.Config(r.Context())
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMapServices(c, false))
	}))
	mux.HandleFunc("PUT /v1/server/map-services", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in MapServicesRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		c, err := ms.Set(r.Context(), p.AccountID, in.Tiles, in.Search)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMapServices(c, false))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/map-services", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if _, ok := resolve(w, r, p, false); !ok {
			return
		}
		c, err := ms.Config(r.Context())
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMapServices(c, true))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/map-search", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		res, err := ms.Search(r.Context(), a, r.URL.Query().Get("q"))
		if err != nil {
			fail(w, err)
			return
		}
		out := MapSearchResults{Results: make([]MapSearchResult, 0, len(res))}
		for _, x := range res {
			out.Results = append(out.Results, MapSearchResult{Name: x.Name, Lat: x.Lat, Lng: x.Lng})
		}
		writeJSON(w, http.StatusOK, out)
	}))
}
