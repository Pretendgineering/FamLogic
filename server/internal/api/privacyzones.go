package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/privacyzones"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// PrivacyZoneService is private location zones as the routes use them.
type PrivacyZoneService interface {
	Create(ctx context.Context, a records.Actor, in privacyzones.Input) (privacyzones.Zone, error)
	List(ctx context.Context, a records.Actor) ([]privacyzones.Zone, error)
	Remove(ctx context.Context, a records.Actor, id string) error
	Preview(ctx context.Context, a records.Actor, lat, lng float64, precision string) (string, error)
}

func apiPrivacyZone(z privacyzones.Zone) PrivacyZone {
	return PrivacyZone{Id: z.ID, Name: z.Name, Lat: z.Lat, Lng: z.Lng, RadiusM: z.RadiusM, Mode: PrivacyZoneMode(z.Mode), Status: z.Status, Until: z.Until}
}

func privacyZoneRoutes(mux *http.ServeMux, id Identity, gs Groups, zs PrivacyZoneService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, privacyzones.ErrNotFound):
			writeError(w, http.StatusNotFound, "not found")
		case errors.Is(err, privacyzones.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, privacyzones.ErrBad), errors.Is(err, records.ErrBadInput):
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
	base := "/v1/groups/{groupId}/privacy-zones"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := zs.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := PrivacyZoneList{Zones: make([]PrivacyZone, 0, len(list))}
		for _, z := range list {
			out.Zones = append(out.Zones, apiPrivacyZone(z))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in PrivacyZoneInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		z, err := zs.Create(r.Context(), a, privacyzones.Input{Name: in.Name, Lat: in.Lat, Lng: in.Lng, RadiusM: in.RadiusM, Mode: string(in.Mode),
			Status: derefString(in.Status), Until: derefString(in.Until)})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiPrivacyZone(z))
	})
	route("GET "+base+"/preview", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		q := r.URL.Query()
		lat, e1 := strconv.ParseFloat(q.Get("lat"), 64)
		lng, e2 := strconv.ParseFloat(q.Get("lng"), 64)
		if e1 != nil || e2 != nil {
			writeError(w, http.StatusBadRequest, "send lat and lng as numbers")
			return
		}
		text, err := zs.Preview(r.Context(), a, lat, lng, q.Get("precision"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, PrivacyZonePreview{Text: text})
	})
	route("DELETE "+base+"/{zoneId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := zs.Remove(r.Context(), a, r.PathValue("zoneId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
