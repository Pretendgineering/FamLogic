package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/dietary"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// DietaryService is the dietary tag service the routes use.
type DietaryService interface {
	Add(ctx context.Context, a records.Actor, in dietary.Input) (dietary.Tag, error)
	List(ctx context.Context, a records.Actor, person string) ([]dietary.Tag, error)
	Update(ctx context.Context, a records.Actor, id string, base int, c dietary.Change, changeID string) (dietary.Tag, error)
	Remove(ctx context.Context, a records.Actor, id string) error
	Check(ctx context.Context, a records.Actor, diners, ingredients []string) (dietary.Result, error)
}

func apiDietaryTag(t dietary.Tag) DietaryTag {
	return DietaryTag{Id: t.ID, Revision: t.Revision, Person: t.Person, Kind: DietaryTagKind(t.Kind), Label: t.Label, Level: DietaryTagLevel(t.Level), Until: t.Until, Source: DietaryTagSource(t.Source), Event: strp(t.Event), Guest: strp(t.Guest)}
}

func dietaryRoutes(mux *http.ServeMux, id Identity, gs Groups, ds DietaryService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, dietary.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such person or tag")
		case errors.Is(err, dietary.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.As(err, &res), errors.Is(err, dietary.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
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
	const base = "/v1/groups/{groupId}/dietary-tags"
	mux.HandleFunc("GET "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := ds.List(r.Context(), a, r.URL.Query().Get("person"))
		if err != nil {
			fail(w, err)
			return
		}
		out := make([]DietaryTag, 0, len(list))
		for _, t := range list {
			out = append(out, apiDietaryTag(t))
		}
		writeJSON(w, http.StatusOK, DietaryTagList{Tags: out})
	}))
	mux.HandleFunc("POST "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CreateDietaryTagRequest
		if !decode(w, r, &in) {
			return
		}
		c := dietary.Input{Person: in.Person, Kind: string(in.Kind), Label: in.Label, Level: string(in.Level), ChangeID: in.ChangeId}
		if in.Event != nil {
			c.Event = *in.Event
		}
		if in.Guest != nil {
			c.Guest = *in.Guest
		}
		if in.Until != nil {
			c.Until = *in.Until
		}
		if in.Source != nil {
			c.Source = string(*in.Source)
		}
		t, err := ds.Add(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiDietaryTag(t))
	}))
	mux.HandleFunc("PUT "+base+"/{tagId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in UpdateDietaryTagRequest
		if !decode(w, r, &in) {
			return
		}
		c := dietary.Change{Label: in.Label, Until: in.Until}
		if in.Level != nil {
			lv := string(*in.Level)
			c.Level = &lv
		}
		t, err := ds.Update(r.Context(), a, r.PathValue("tagId"), in.BaseRevision, c, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiDietaryTag(t))
	}))
	mux.HandleFunc("DELETE "+base+"/{tagId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ds.Remove(r.Context(), a, r.PathValue("tagId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/dietary-check", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		var in DietaryCheckRequest
		if !decode(w, r, &in) {
			return
		}
		res, err := ds.Check(r.Context(), a, in.Diners, in.Ingredients)
		if err != nil {
			fail(w, err)
			return
		}
		out := DietaryCheckResult{Conflicts: []DietaryConflict{}, Unchecked: nonNil(res.Unchecked), Diners: res.Diners, Note: res.Note}
		for _, c := range res.Conflicts {
			out.Conflicts = append(out.Conflicts, DietaryConflict{Ingredient: c.Ingredient, Person: c.Person, Tag: c.Tag, Label: c.Label, Kind: c.Kind, Level: c.Level})
		}
		writeJSON(w, http.StatusOK, out)
	}))
}
