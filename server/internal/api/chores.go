package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/chores"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// ChoreService is the chore service the routes use.
type ChoreService interface {
	Configure(ctx context.Context, a records.Actor, taskID string, in chores.Settings) (chores.Settings, error)
	Settings(ctx context.Context, a records.Actor, taskID string) (chores.Settings, error)
	Retire(ctx context.Context, a records.Actor, taskID string) error
	List(ctx context.Context, a records.Actor, tab string, mine bool) ([]chores.Occurrence, error)
	Get(ctx context.Context, a records.Actor, id string) (chores.Occurrence, error)
	Complete(ctx context.Context, a records.Actor, id string, in chores.CompleteInput) (chores.Occurrence, error)
	Undo(ctx context.Context, a records.Actor, id string) (chores.Occurrence, error)
	Skip(ctx context.Context, a records.Actor, id, reason string) (chores.Occurrence, error)
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func apiChoreSettings(s chores.Settings) ChoreSettings {
	open, due, retired := s.OpensBeforeMin, s.DueAfterMin, s.Retired
	return ChoreSettings{ChoreId: &s.ChoreID, Mode: ChoreSettingsMode(s.Mode), Members: nonNil(s.Members), Zone: s.Zone, Start: s.Start, Rule: s.Rule,
		OpensBeforeMinutes: &open, DueAfterMinutes: &due, Retired: &retired, UpdatedAt: &s.UpdatedAt}
}

func apiOccurrence(o chores.Occurrence) ChoreOccurrence {
	out := ChoreOccurrence{Id: o.ID, ChoreId: o.ChoreID, Title: o.Title, Key: o.Key, Assignee: optional(o.Assignee), Status: ChoreOccurrenceStatus(o.Status),
		StartsAt: o.StartsAt, DueAt: o.DueAt, OpensAt: o.OpensAt}
	if o.Completion != nil {
		c := o.Completion
		out.Completion = &ChoreCompletion{Id: c.ID, Performers: nonNil(c.Performers), RecordedBy: c.RecordedBy, OnBehalf: c.OnBehalf, Note: optional(c.Note), At: c.At}
	}
	if len(o.History) > 0 {
		h := make([]ChoreEntry, 0, len(o.History))
		for _, e := range o.History {
			h = append(h, ChoreEntry{At: e.At, By: e.By, Action: ChoreEntryAction(e.Action), Note: optional(e.Note)})
		}
		out.History = &h
	}
	return out
}

func choreRoutes(mux *http.ServeMux, id Identity, gs Groups, cs ChoreService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, chores.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such chore")
		case errors.Is(err, chores.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, chores.ErrTaken), errors.Is(err, chores.ErrClosed):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, chores.ErrNotYet):
			writeError(w, http.StatusTooEarly, err.Error())
		case errors.As(err, &res), errors.Is(err, chores.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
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
	reply := func(w http.ResponseWriter, o chores.Occurrence, err error) {
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiOccurrence(o))
	}
	mux.HandleFunc("GET /v1/groups/{groupId}/tasks/{taskId}/chore", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		s, err := cs.Settings(r.Context(), a, r.PathValue("taskId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiChoreSettings(s))
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/tasks/{taskId}/chore", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ChoreSettings
		if !decode(w, r, &in) {
			return
		}
		set := chores.Settings{Mode: string(in.Mode), Members: in.Members, Zone: in.Zone, Start: in.Start, Rule: in.Rule}
		if in.OpensBeforeMinutes != nil {
			set.OpensBeforeMin = *in.OpensBeforeMinutes
		}
		if in.DueAfterMinutes != nil {
			set.DueAfterMin = *in.DueAfterMinutes
		}
		s, err := cs.Configure(r.Context(), a, r.PathValue("taskId"), set)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiChoreSettings(s))
	}))
	mux.HandleFunc("DELETE /v1/groups/{groupId}/tasks/{taskId}/chore", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := cs.Retire(r.Context(), a, r.PathValue("taskId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/chores/occurrences", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := cs.List(r.Context(), a, r.URL.Query().Get("tab"), r.URL.Query().Get("mine") == "true")
		if err != nil {
			fail(w, err)
			return
		}
		out := ChoreOccurrenceList{Occurrences: make([]ChoreOccurrence, 0, len(list))}
		for _, o := range list {
			out.Occurrences = append(out.Occurrences, apiOccurrence(o))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/chores/occurrences/{occurrenceId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		o, err := cs.Get(r.Context(), a, r.PathValue("occurrenceId"))
		reply(w, o, err)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/occurrences/{occurrenceId}/complete", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CompleteChoreRequest
		if !decode(w, r, &in) {
			return
		}
		c := chores.CompleteInput{ChangeID: in.ChangeId}
		if in.Note != nil {
			c.Note = *in.Note
		}
		if in.Performers != nil {
			c.Performers = *in.Performers
		}
		o, err := cs.Complete(r.Context(), a, r.PathValue("occurrenceId"), c)
		reply(w, o, err)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/occurrences/{occurrenceId}/undo", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		o, err := cs.Undo(r.Context(), a, r.PathValue("occurrenceId"))
		reply(w, o, err)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/occurrences/{occurrenceId}/skip", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SkipChoreRequest
		if r.ContentLength != 0 && !decode(w, r, &in) {
			return
		}
		reason := ""
		if in.Reason != nil {
			reason = *in.Reason
		}
		o, err := cs.Skip(r.Context(), a, r.PathValue("occurrenceId"), reason)
		reply(w, o, err)
	}))
}
