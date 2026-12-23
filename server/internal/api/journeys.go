package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/journeys"
	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// JourneyService is the journeys the routes use.
type JourneyService interface {
	Start(ctx context.Context, a records.Actor, in journeys.Input) (journeys.Journey, error)
	Mine(ctx context.Context, a records.Actor) ([]journeys.Journey, error)
	Incoming(ctx context.Context, a records.Actor) ([]journeys.Incoming, error)
	SetETA(ctx context.Context, a records.Actor, id string, minutes int) (journeys.Journey, error)
	Arrive(ctx context.Context, a records.Actor, id string) (journeys.Journey, error)
	Cancel(ctx context.Context, a records.Actor, id string) (journeys.Journey, error)
	Save(ctx context.Context, a records.Actor, name string, in journeys.Input) (journeys.Saved, error)
	Saved(ctx context.Context, a records.Actor) ([]journeys.Saved, error)
	RemoveSaved(ctx context.Context, a records.Actor, id string) error
	StartSaved(ctx context.Context, a records.Actor, id string) (journeys.Journey, error)
}

func apiJourney(j journeys.Journey) Journey {
	out := Journey{Id: j.ID, Destination: j.Destination, PlaceId: j.PlaceID, Status: JourneyStatus(j.Status), StartedAt: j.StartedAt, ExpiresAt: j.ExpiresAt, EtaAt: j.EtaAt, EtaState: JourneyEtaState(j.EtaState), ProximityM: &j.ProximityM, NearAt: &j.NearAt, Recipients: []JourneyRecipient{}}
	for _, r := range j.Recipients {
		out.Recipients = append(out.Recipients, JourneyRecipient{Member: r.Member, Name: r.Name, Departure: r.Departure, Eta: r.ETA})
	}
	return out
}

func journeyInput(dest, place *string, rec *[]JourneyRecipientInput, minutes, expires *int, proximity ...*int) journeys.Input {
	in := journeys.Input{}
	if dest != nil {
		in.Destination = *dest
	}
	if place != nil {
		in.PlaceID = *place
	}
	if rec != nil {
		for _, r := range *rec {
			in.Recipients = append(in.Recipients, journeys.RecipientInput{Member: r.Member, Departure: r.Departure, ETA: r.Eta})
		}
	}
	if minutes != nil {
		in.Minutes = *minutes
	}
	if expires != nil {
		in.ExpiresMinute = *expires
	}
	if len(proximity) > 0 && proximity[0] != nil {
		in.ProximityM = *proximity[0]
	}
	return in
}

func journeyRoutes(mux *http.ServeMux, id Identity, gs Groups, js JourneyService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, journeys.ErrNotFound), errors.Is(err, places.ErrNotFound):
			writeError(w, http.StatusNotFound, "not found")
		case errors.Is(err, journeys.ErrNotAllowed), errors.Is(err, places.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, journeys.ErrEnded):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, journeys.ErrBad), errors.Is(err, records.ErrBadInput):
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
	decode := func(w http.ResponseWriter, r *http.Request, into any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(into); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	apiSaved := func(x journeys.Saved) SavedJourney {
		out := SavedJourney{Id: x.ID, Name: x.Name, Destination: x.Destination, PlaceId: x.PlaceID, Minutes: x.Minutes, Recipients: []JourneyRecipientInput{}}
		for _, r := range x.Recipients {
			out.Recipients = append(out.Recipients, JourneyRecipientInput{Member: r.Member, Departure: r.Departure, Eta: r.ETA})
		}
		return out
	}
	base := "/v1/groups/{groupId}/journeys"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := js.Mine(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := JourneyList{Journeys: make([]Journey, 0, len(list))}
		for _, j := range list {
			out.Journeys = append(out.Journeys, apiJourney(j))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in StartJourneyRequest
		if !decode(w, r, &in) {
			return
		}
		j, err := js.Start(r.Context(), a, journeyInput(in.Destination, in.PlaceId, in.Recipients, in.Minutes, in.ExpiresMinutes, in.ProximityM))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiJourney(j))
	})
	route("GET "+base+"/incoming", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := js.Incoming(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := IncomingJourneyList{Journeys: make([]IncomingJourney, 0, len(list))}
		for _, x := range list {
			out.Journeys = append(out.Journeys, IncomingJourney{Id: x.ID, Traveller: x.Traveller, TravellerId: x.TravellerID, Destination: x.Destination, StartedAt: x.StartedAt, ExpiresAt: x.ExpiresAt, EtaAt: x.EtaAt, EtaState: x.EtaState, NearAt: &x.NearAt})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base+"/saved", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := js.Saved(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := SavedJourneyList{Journeys: make([]SavedJourney, 0, len(list))}
		for _, x := range list {
			out.Journeys = append(out.Journeys, apiSaved(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/saved", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SaveJourneyRequest
		if !decode(w, r, &in) {
			return
		}
		x, err := js.Save(r.Context(), a, in.Name, journeyInput(in.Destination, in.PlaceId, in.Recipients, in.Minutes, nil))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiSaved(x))
	})
	route("DELETE "+base+"/saved/{savedId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := js.RemoveSaved(r.Context(), a, r.PathValue("savedId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+base+"/saved/{savedId}/start", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		j, err := js.StartSaved(r.Context(), a, r.PathValue("savedId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiJourney(j))
	})
	route("POST "+base+"/{journeyId}/eta", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in JourneyEtaRequest
		if !decode(w, r, &in) {
			return
		}
		j, err := js.SetETA(r.Context(), a, r.PathValue("journeyId"), in.Minutes)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiJourney(j))
	})
	end := func(name string, f func(ctx context.Context, a records.Actor, id string) (journeys.Journey, error)) {
		route("POST "+base+"/{journeyId}/"+name, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			j, err := f(r.Context(), a, r.PathValue("journeyId"))
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, apiJourney(j))
		})
	}
	end("arrive", js.Arrive)
	end("cancel", js.Cancel)
}
