package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/homelayout"
	"github.com/pretendgineering/famlogic/server/internal/identity"
)

// Home stores each member's saved Home layouts.
type Home interface {
	Get(ctx context.Context, k homelayout.Key) (homelayout.Layout, error)
	Save(ctx context.Context, k homelayout.Key, savedBy string, baseVersion int64, in homelayout.Layout) (homelayout.Layout, error)
}

func homeLayout(l homelayout.Layout) HomeLayout {
	items := make([]HomeItem, 0, len(l.Items))
	for _, i := range l.Items {
		items = append(items, HomeItem{Id: i.ID, Tile: i.Tile, W: i.W, H: i.H, Col: i.Col, Row: i.Row})
	}
	return HomeLayout{Version: l.Version, Columns: l.Columns, PageRows: l.PageRows, Items: items}
}

func homeRoutes(mux *http.ServeMux, id Identity, gs Groups, h Home) {
	// A layout belongs to the caller's own membership. Suspended members and
	// groups being deleted are shut out; an archived group is read-only.
	resolve := func(w http.ResponseWriter, r *http.Request, p identity.Principal) (homelayout.Key, groups.Summary, bool) {
		sum, err := gs.Switch(r.Context(), p.AccountID, r.PathValue("groupId"))
		if errors.Is(err, groups.ErrNotFound) {
			writeError(w, http.StatusNotFound, "no such group")
			return homelayout.Key{}, sum, false
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return homelayout.Key{}, sum, false
		}
		if sum.Suspended || sum.DeletionState != "" {
			writeError(w, http.StatusForbidden, "you cannot use this group right now")
			return homelayout.Key{}, sum, false
		}
		q := r.URL.Query()
		surface, mode := q.Get("surface"), q.Get("mode")
		if surface != "phone" && surface != "tablet" && surface != "desktop" {
			writeError(w, http.StatusBadRequest, "surface must be phone, tablet or desktop")
			return homelayout.Key{}, sum, false
		}
		if mode != "standard" && mode != "easy" {
			writeError(w, http.StatusBadRequest, "mode must be standard or easy")
			return homelayout.Key{}, sum, false
		}
		return homelayout.Key{MembershipID: sum.MembershipID, Surface: surface, Mode: mode}, sum, true
	}
	mux.HandleFunc("GET /v1/groups/{groupId}/home", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		k, _, ok := resolve(w, r, p)
		if !ok {
			return
		}
		l, err := h.Get(r.Context(), k)
		switch {
		case errors.Is(err, homelayout.ErrNone):
			writeError(w, http.StatusNotFound, "no saved layout")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			writeJSON(w, http.StatusOK, homeLayout(l))
		}
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/home", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		k, sum, ok := resolve(w, r, p)
		if !ok {
			return
		}
		if sum.Archived {
			writeError(w, http.StatusConflict, "this group is archived and read-only")
			return
		}
		var in SaveHomeRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send baseVersion, columns, pageRows and items")
			return
		}
		l := homelayout.Layout{Columns: in.Columns, PageRows: in.PageRows}
		for _, i := range in.Items {
			l.Items = append(l.Items, homelayout.Item{ID: i.Id, Tile: i.Tile, W: i.W, H: i.H, Col: i.Col, Row: i.Row})
		}
		saved, err := h.Save(r.Context(), k, sum.MembershipID, in.BaseVersion, l)
		switch {
		case errors.Is(err, homelayout.ErrInvalid):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, homelayout.ErrConflict):
			writeError(w, http.StatusConflict, "your layout changed somewhere else; reload it")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			writeJSON(w, http.StatusOK, homeLayout(saved))
		}
	}))
}
