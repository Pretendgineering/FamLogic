package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/snooze"
)

// SnoozeService is the snoozes the routes use.
type SnoozeService interface {
	Add(ctx context.Context, a records.Actor, ref string, until time.Time) (snooze.Snooze, error)
	AddAtPlace(ctx context.Context, a records.Actor, ref, placeID string, latest time.Time) (snooze.Snooze, error)
	List(ctx context.Context, a records.Actor) ([]snooze.Snooze, error)
	Cancel(ctx context.Context, a records.Actor, id string) error
}

func apiSnooze(s snooze.Snooze) ReminderSnooze {
	out := ReminderSnooze{Id: s.ID, RecordRef: s.RecordRef, WakeAt: s.WakeAt}
	if s.PlaceID != "" {
		out.PlaceId = &s.PlaceID
	}
	return out
}

func snoozeRoutes(mux *http.ServeMux, id Identity, gs Groups, ss SnoozeService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, snooze.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such reminder to snooze")
		case errors.Is(err, snooze.ErrBad):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	base := "/v1/groups/{groupId}/snoozes"
	mux.HandleFunc("GET "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := ss.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := ReminderSnoozeList{Snoozes: make([]ReminderSnooze, 0, len(list))}
		for _, s := range list {
			out.Snoozes = append(out.Snoozes, apiSnooze(s))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SnoozeReminderRequest
		if !decode(w, r, &in) {
			return
		}
		var s snooze.Snooze
		var err error
		if in.PlaceId != nil && *in.PlaceId != "" {
			s, err = ss.AddAtPlace(r.Context(), a, in.RecordRef, *in.PlaceId, in.Until)
		} else {
			s, err = ss.Add(r.Context(), a, in.RecordRef, in.Until)
		}
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiSnooze(s))
	}))
	mux.HandleFunc("DELETE "+base+"/{snoozeId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ss.Cancel(r.Context(), a, r.PathValue("snoozeId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
