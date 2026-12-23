package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/search"
)

func searchRoutes(mux *http.ServeMux, id Identity, ss *search.Service, hist *search.History) {
	fail := func(w http.ResponseWriter) { writeError(w, http.StatusInternalServerError, "something went wrong") }
	toAPI := func(s search.Saved) SavedSearch {
		out := SavedSearch{Id: s.ID, Text: s.Text, Filters: filtersOut(s.Filters)}
		if s.Name != "" {
			n := s.Name
			out.Name = &n
		}
		return out
	}
	list := func(w http.ResponseWriter, xs []search.Saved, err error) {
		if err != nil {
			fail(w)
			return
		}
		out := make([]SavedSearch, 0, len(xs))
		for _, x := range xs {
			out = append(out, toAPI(x))
		}
		writeJSON(w, http.StatusOK, SavedSearchList{Searches: out})
	}

	mux.HandleFunc("GET /v1/search", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		v := r.URL.Query()
		q := search.Query{Text: v.Get("q"), Modules: v["module"], Kinds: v["kind"], Groups: v["group"]}
		if len(q.Text) == 0 || len(q.Text) > search.MaxText {
			writeError(w, http.StatusBadRequest, "send words to look for, up to 200 characters")
			return
		}
		for name, dst := range map[string]*time.Time{"from": &q.From, "to": &q.To} {
			if s := v.Get(name); s != "" {
				t, err := time.Parse(time.RFC3339, s)
				if err != nil {
					writeError(w, http.StatusBadRequest, name+" is not a valid date and time")
					return
				}
				*dst = t
			}
		}
		if s := v.Get("limit"); s != "" {
			n, err := strconv.Atoi(s)
			if err != nil || n < 1 || n > search.MaxLimit {
				writeError(w, http.StatusBadRequest, "limit is 1 to 200")
				return
			}
			q.Limit = n
		}
		res, err := ss.Search(r.Context(), p.AccountID, q)
		if err != nil {
			fail(w)
			return
		}
		_ = hist.Remember(r.Context(), p.AccountID, q.Text, search.Filters{Modules: q.Modules, Kinds: q.Kinds, Groups: q.Groups, From: q.From, To: q.To})
		out := SearchResult{Hits: make([]SearchHit, 0, len(res.Hits)), Counts: res.Counts, Partial: res.Partial}
		for _, h := range res.Hits {
			o := SearchHit{Module: h.Module, Kind: h.Kind, Id: h.ID, Title: h.Title, Link: h.Link, GroupId: h.GroupID, GroupName: h.GroupName}
			if h.Snippet != "" {
				sn := h.Snippet
				o.Snippet = &sn
			}
			if !h.When.IsZero() {
				t := h.When
				o.When = &t
			}
			out.Hits = append(out.Hits, o)
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("GET /v1/search/modules", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		out := SearchModuleList{Modules: []SearchModule{}}
		for _, a := range ss.Modules() {
			out.Modules = append(out.Modules, SearchModule{Module: a.Module(), Label: a.Label(), Kinds: append([]string{}, a.Kinds()...)})
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("GET /v1/search/suggest", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		s, err := hist.Suggest(r.Context(), p.AccountID, r.URL.Query().Get("q"))
		if err != nil {
			fail(w)
			return
		}
		writeJSON(w, http.StatusOK, SearchSuggestions{Suggestions: s})
	}))
	mux.HandleFunc("GET /v1/search/recent", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		xs, err := hist.Recent(r.Context(), p.AccountID)
		list(w, xs, err)
	}))
	mux.HandleFunc("DELETE /v1/search/recent", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if err := hist.ClearRecent(r.Context(), p.AccountID); err != nil {
			fail(w)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /v1/search/saved", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		xs, err := hist.Saved(r.Context(), p.AccountID)
		list(w, xs, err)
	}))
	mux.HandleFunc("POST /v1/search/saved", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var req SaveSearchRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "send a name and the words to look for")
			return
		}
		var f search.Filters
		if req.Filters != nil {
			f = filtersIn(*req.Filters)
		}
		s, err := hist.Save(r.Context(), p.AccountID, req.Name, req.Text, f)
		switch {
		case errors.Is(err, search.ErrBad):
			writeError(w, http.StatusBadRequest, "send a name and the words to look for")
		case errors.Is(err, search.ErrFull):
			writeError(w, http.StatusConflict, "you have the most saved searches allowed")
		case err != nil:
			fail(w)
		default:
			writeJSON(w, http.StatusCreated, toAPI(s))
		}
	}))
	mux.HandleFunc("DELETE /v1/search/saved/{searchId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		switch err := hist.Forget(r.Context(), p.AccountID, r.PathValue("searchId")); {
		case errors.Is(err, search.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such search")
		case err != nil:
			fail(w)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
}

func filtersOut(f search.Filters) SearchFilters {
	out := SearchFilters{}
	if len(f.Modules) > 0 {
		m := f.Modules
		out.Modules = &m
	}
	if len(f.Kinds) > 0 {
		k := f.Kinds
		out.Kinds = &k
	}
	if len(f.Groups) > 0 {
		g := f.Groups
		out.Groups = &g
	}
	if !f.From.IsZero() {
		t := f.From
		out.From = &t
	}
	if !f.To.IsZero() {
		t := f.To
		out.To = &t
	}
	return out
}

func filtersIn(f SearchFilters) search.Filters {
	var out search.Filters
	if f.Modules != nil {
		out.Modules = *f.Modules
	}
	if f.Kinds != nil {
		out.Kinds = *f.Kinds
	}
	if f.Groups != nil {
		out.Groups = *f.Groups
	}
	if f.From != nil {
		out.From = *f.From
	}
	if f.To != nil {
		out.To = *f.To
	}
	return out
}
