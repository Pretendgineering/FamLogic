package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/immich"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// ImmichService is the Immich side the routes need: the server admin's allow-list
// of addresses, a group's shared-link sources, and what a screen reads.
type ImmichService interface {
	Hosts(ctx context.Context) ([]string, error)
	AllowHost(ctx context.Context, byAccount, host string) (string, error)
	RemoveHost(ctx context.Context, host string) error
	Sources(ctx context.Context, groupID string) ([]immich.Source, error)
	AddSource(ctx context.Context, groupID, byAccount, name, link string) (immich.Source, error)
	DeleteSource(ctx context.Context, groupID, id string) error
	screenAlbums
}

func apiImmichSource(x immich.Source) ImmichSource {
	return ImmichSource{Id: x.ID, Name: x.Name, Host: x.Host, Created: x.Created}
}

func immichRoutes(mux *http.ServeMux, id Identity, gs Groups, as AlbumService, im ImmichService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, immich.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such Immich source")
		case errors.Is(err, immich.ErrHostNotListed):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, immich.ErrBad):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, immich.ErrUnreachable):
			writeError(w, http.StatusBadGateway, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	// Adding or removing a source takes the same right as making a shared album.
	route := func(pattern string, write, needShared bool, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, write)
			if !ok {
				return
			}
			if needShared {
				shared, _, err := as.Can(r.Context(), a)
				if err != nil {
					fail(w, err)
					return
				}
				if !shared {
					writeError(w, http.StatusForbidden, "you cannot do that here")
					return
				}
			}
			h(w, r, a)
		}))
	}
	const g = "/v1/groups/{groupId}/immich-sources"
	route("GET "+g, false, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := im.Sources(r.Context(), a.GroupID)
		if err != nil {
			fail(w, err)
			return
		}
		out := ImmichSourceList{Sources: make([]ImmichSource, 0, len(list))}
		for _, x := range list {
			out.Sources = append(out.Sources, apiImmichSource(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g, true, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddImmichSourceRequest
		if !decode(w, r, &in) {
			return
		}
		x, err := im.AddSource(r.Context(), a.GroupID, a.AccountID, in.Name, in.Link)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiImmichSource(x))
	})
	route("DELETE "+g+"/{sourceId}", true, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := im.DeleteSource(r.Context(), a.GroupID, r.PathValue("sourceId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	// The server admin's allow-list (Server Admin Mode).
	hosts := func(w http.ResponseWriter, r *http.Request) {
		list, err := im.Hosts(r.Context())
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, OutboundHostList{Hosts: list})
	}
	mux.HandleFunc("GET /v1/server/outbound-hosts", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) { hosts(w, r) }))
	mux.HandleFunc("POST /v1/server/outbound-hosts", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in AllowOutboundHostRequest
		if !decode(w, r, &in) {
			return
		}
		if _, err := im.AllowHost(r.Context(), p.AccountID, in.Host); err != nil {
			fail(w, err)
			return
		}
		hosts(w, r)
	}))
	mux.HandleFunc("DELETE /v1/server/outbound-hosts/{host}", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if err := im.RemoveHost(r.Context(), r.PathValue("host")); err != nil {
			fail(w, err)
			return
		}
		hosts(w, r)
	}))
}
