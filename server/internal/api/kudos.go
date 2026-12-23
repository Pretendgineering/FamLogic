package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/kudos"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// KudosService is the thank-you service the routes use.
type KudosService interface {
	Give(ctx context.Context, a records.Actor, in kudos.Input) (kudos.Kudos, error)
	Mine(ctx context.Context, a records.Actor, limit int) ([]kudos.Kudos, error)
	Waiting(ctx context.Context, a records.Actor) ([]kudos.Kudos, error)
	Approve(ctx context.Context, a records.Actor, id string) (kudos.Kudos, error)
	Decline(ctx context.Context, a records.Actor, id string) (kudos.Kudos, error)
	Reverse(ctx context.Context, a records.Actor, id, reason string) (kudos.Kudos, error)
}

func apiKudos(k kudos.Kudos) Kudos {
	return Kudos{Id: k.ID, FromMemberId: k.From, ToMemberId: k.To, Note: k.Note, Private: k.Private, Stars: k.Stars,
		Status: KudosStatus(k.Status), CreatedAt: k.CreatedAt, CanDecide: k.CanDecide}
}

func kudosList(list []kudos.Kudos) KudosList {
	out := KudosList{Kudos: make([]Kudos, 0, len(list))}
	for _, k := range list {
		out.Kudos = append(out.Kudos, apiKudos(k))
	}
	return out
}

func kudosRoutes(mux *http.ServeMux, id Identity, gs Groups, ks KudosService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, kudos.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such kudos")
		case errors.Is(err, kudos.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, kudos.ErrBad), errors.Is(err, records.ErrBadInput):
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
	base := "/v1/groups/{groupId}/kudos"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		limit := 50
		if v := r.URL.Query().Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 200 {
				writeError(w, http.StatusBadRequest, "limit is a number from 1 to 200")
				return
			}
			limit = n
		}
		list, err := ks.Mine(r.Context(), a, limit)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, kudosList(list))
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in GiveKudosRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		input := kudos.Input{To: in.ToMemberId, Note: in.Note, ChangeID: in.ChangeId}
		if in.Private != nil {
			input.Private = *in.Private
		}
		if in.Stars != nil {
			input.Stars = *in.Stars
		}
		k, err := ks.Give(r.Context(), a, input)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiKudos(k))
	})
	route("GET "+base+"/waiting", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ks.Waiting(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, kudosList(list))
	})
	decide := func(verb string, do func(ctx context.Context, a records.Actor, id string) (kudos.Kudos, error)) {
		route("POST "+base+"/{kudosId}/"+verb, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			k, err := do(r.Context(), a, r.PathValue("kudosId"))
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, apiKudos(k))
		})
	}
	decide("approve", ks.Approve)
	decide("decline", ks.Decline)
	route("POST "+base+"/{kudosId}/reverse", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ReverseKudosRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		k, err := ks.Reverse(r.Context(), a, r.PathValue("kudosId"), in.Reason)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiKudos(k))
	})
}
