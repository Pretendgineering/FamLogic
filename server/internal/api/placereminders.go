package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/fences"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// PlaceReminderService is the place reminders the routes use.
type PlaceReminderService interface {
	Create(ctx context.Context, a records.Actor, in fences.Input) (fences.Reminder, error)
	List(ctx context.Context, a records.Actor) ([]fences.Reminder, error)
	Remove(ctx context.Context, a records.Actor, id string) error
}

func apiReminder(r fences.Reminder) PlaceReminder {
	return PlaceReminder{Id: r.ID, PlaceId: r.PlaceID, PlaceName: r.PlaceName, Direction: PlaceReminderDirection(r.Direction), Text: r.Text, Once: r.Once, CooldownMin: r.CooldownMin, LastFired: r.LastFired, Done: r.Done}
}

func placeReminderRoutes(mux *http.ServeMux, id Identity, gs Groups, rs PlaceReminderService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, fences.ErrNotFound), errors.Is(err, places.ErrNotFound):
			writeError(w, http.StatusNotFound, "not found")
		case errors.Is(err, fences.ErrNotAllowed), errors.Is(err, places.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, fences.ErrBad), errors.Is(err, records.ErrBadInput):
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
	base := "/v1/groups/{groupId}/place-reminders"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := rs.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := PlaceReminderList{Reminders: make([]PlaceReminder, 0, len(list))}
		for _, x := range list {
			out.Reminders = append(out.Reminders, apiReminder(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in PlaceReminderRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		inp := fences.Input{PlaceID: in.PlaceId, Direction: string(in.Direction), Text: in.Text, Once: in.Once != nil && *in.Once}
		if in.CooldownMin != nil {
			inp.CooldownMin = *in.CooldownMin
		}
		x, err := rs.Create(r.Context(), a, inp)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiReminder(x))
	})
	route("DELETE "+base+"/{reminderId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := rs.Remove(r.Context(), a, r.PathValue("reminderId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
