package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/health"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// HealthService is the health records the routes use.
type HealthService interface {
	Add(ctx context.Context, a records.Actor, in health.Input) (health.Entry, error)
	List(ctx context.Context, a records.Actor, f health.Filter) ([]health.Entry, error)
	Edit(ctx context.Context, a records.Actor, id string, base int, in health.Edit, changeID string) (health.Entry, error)
	Remove(ctx context.Context, a records.Actor, id string) error
}

func apiHealthEntry(e health.Entry) HealthEntry {
	out := HealthEntry{Id: e.ID, Revision: e.Revision, Kind: HealthEntryKind(e.Kind), Value: e.Value, Unit: e.Unit, At: e.At,
		Source: HealthEntrySource(e.Source), Metric: optional(e.Metric), StartedAt: optional(e.From), Note: optional(e.Note)}
	if e.Quality > 0 {
		q := e.Quality
		out.Quality = &q
	}
	if e.Kind == health.KindSleep {
		n := e.Nap
		out.Nap = &n
	}
	return out
}

func healthRoutes(mux *http.ServeMux, id Identity, gs Groups, hs HealthService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var cf *records.ConflictError
		switch {
		case errors.Is(err, health.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such entry")
		case errors.Is(err, health.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.As(err, &cf):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, health.ErrBad), errors.Is(err, records.ErrBadInput):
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
	route := func(pattern string, write bool, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, write)
			if !ok {
				return
			}
			h(w, r, a)
		}))
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	base := "/v1/groups/{groupId}/health/entries"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		q := r.URL.Query()
		f := health.Filter{Kind: q.Get("kind"), Metric: q.Get("metric"), From: q.Get("since"), To: q.Get("until")}
		if v := q.Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 1000 {
				writeError(w, http.StatusBadRequest, "limit is a whole number from 1 to 1000")
				return
			}
			f.Limit = n
		}
		list, err := hs.List(r.Context(), a, f)
		if err != nil {
			fail(w, err)
			return
		}
		out := HealthEntryList{Entries: make([]HealthEntry, 0, len(list))}
		for _, e := range list {
			out.Entries = append(out.Entries, apiHealthEntry(e))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddHealthEntryRequest
		if !decode(w, r, &in) {
			return
		}
		src := ""
		if in.Source != nil {
			src = string(*in.Source)
		}
		q, nap := 0, false
		if in.Quality != nil {
			q = *in.Quality
		}
		if in.Nap != nil {
			nap = *in.Nap
		}
		e, err := hs.Add(r.Context(), a, health.Input{Kind: string(in.Kind), Metric: str(in.Metric), Value: str(in.Value), Unit: str(in.Unit),
			At: str(in.At), From: str(in.StartedAt), Source: src, Note: str(in.Note), Quality: q, Nap: nap, ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiHealthEntry(e))
	})
	route("PATCH "+base+"/{entryId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EditHealthEntryRequest
		if !decode(w, r, &in) {
			return
		}
		ed := health.Edit{Metric: in.Metric, Value: in.Value, Unit: in.Unit, At: in.At, From: in.StartedAt, Note: in.Note, Quality: in.Quality, Nap: in.Nap}
		if in.Source != nil {
			s := string(*in.Source)
			ed.Source = &s
		}
		e, err := hs.Edit(r.Context(), a, r.PathValue("entryId"), in.BaseRevision, ed, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiHealthEntry(e))
	})
	route("DELETE "+base+"/{entryId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := hs.Remove(r.Context(), a, r.PathValue("entryId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
