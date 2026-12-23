package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// PlacesService is the saved places the routes use.
type PlacesService interface {
	Create(ctx context.Context, a records.Actor, in places.Input) (places.Place, error)
	List(ctx context.Context, a records.Actor) ([]places.Place, error)
	Update(ctx context.Context, a records.Actor, id string, in places.Input) (places.Place, error)
	Archive(ctx context.Context, a records.Actor, id string) error
}

func apiPoint(p places.Point) PlacePoint { return PlacePoint{Lat: p.Lat, Lng: p.Lng} }

func apiPlace(p places.Place) Place {
	out := Place{Id: p.ID, OwnerId: p.OwnerID, Shared: p.Shared, Name: p.Name, Icon: p.Icon, Color: PlaceColor(p.Color), Shape: PlaceShape(p.Shape),
		Centre: apiPoint(p.Centre), RadiusM: p.RadiusM, Corners: make([]PlacePoint, 0, len(p.Corners)), Address: p.Address, CanEdit: p.CanEdit, UpdatedAt: p.Updated, TimeZone: &p.TimeZone, Home: &p.Home}
	for _, c := range p.Corners {
		out.Corners = append(out.Corners, apiPoint(c))
	}
	return out
}

func placeInput(r PlaceRequest) places.Input {
	in := places.Input{Name: r.Name, Shape: string(r.Shape)}
	if r.Icon != nil {
		in.Icon = *r.Icon
	}
	if r.Color != nil {
		in.Color = string(*r.Color)
	}
	if r.Centre != nil {
		in.Centre = places.Point{Lat: r.Centre.Lat, Lng: r.Centre.Lng}
	}
	if r.RadiusM != nil {
		in.RadiusM = *r.RadiusM
	}
	if r.Corners != nil {
		for _, c := range *r.Corners {
			in.Corners = append(in.Corners, places.Point{Lat: c.Lat, Lng: c.Lng})
		}
	}
	if r.Address != nil {
		in.Address = *r.Address
	}
	in.Shared = r.Shared != nil && *r.Shared
	in.TimeZone = r.TimeZone
	in.Home = r.Home
	return in
}

func placeRoutes(mux *http.ServeMux, id Identity, gs Groups, ps PlacesService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, places.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such place")
		case errors.Is(err, places.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, places.ErrBad), errors.Is(err, records.ErrBadInput):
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
	decode := func(w http.ResponseWriter, r *http.Request) (places.Input, bool) {
		var in PlaceRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return places.Input{}, false
		}
		return placeInput(in), true
	}
	base := "/v1/groups/{groupId}/places"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ps.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := PlaceList{Places: make([]Place, 0, len(list))}
		for _, p := range list {
			out.Places = append(out.Places, apiPlace(p))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		in, ok := decode(w, r)
		if !ok {
			return
		}
		p, err := ps.Create(r.Context(), a, in)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiPlace(p))
	})
	route("PUT "+base+"/{placeId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		in, ok := decode(w, r)
		if !ok {
			return
		}
		p, err := ps.Update(r.Context(), a, r.PathValue("placeId"), in)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiPlace(p))
	})
	route("DELETE "+base+"/{placeId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ps.Archive(r.Context(), a, r.PathValue("placeId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
