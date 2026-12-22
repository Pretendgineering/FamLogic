package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tools"
)

// ToolService is the tool catalog and shortcuts the routes use.
type ToolService interface {
	List(ctx context.Context, a records.Actor) ([]tools.Tool, error)
	SetEnabled(ctx context.Context, a records.Actor, toolID string, enabled bool) error
	SetHidden(ctx context.Context, a records.Actor, toolID string, hidden bool) error
}

func toolRoutes(mux *http.ServeMux, id Identity, gs Groups, ts ToolService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, tools.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such tool")
		case errors.Is(err, tools.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, tools.ErrUnavailable):
			writeError(w, http.StatusConflict, err.Error())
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
	base := "/v1/groups/{groupId}/tools"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ts.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := ToolList{Tools: make([]Tool, 0, len(list))}
		for _, t := range list {
			out.Tools = append(out.Tools, Tool{Id: t.ID, Label: t.Label, Description: t.Description, Available: t.Available, Enabled: t.Enabled, Hidden: t.Hidden})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("PUT "+base+"/{toolId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SetToolEnabledRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		if err := ts.SetEnabled(r.Context(), a, r.PathValue("toolId"), in.Enabled); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("PUT "+base+"/{toolId}/shortcut", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SetToolShortcutRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		if err := ts.SetHidden(r.Context(), a, r.PathValue("toolId"), in.Hidden); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
