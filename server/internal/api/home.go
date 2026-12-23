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
	SaveManaged(ctx context.Context, k homelayout.Key, adminMembershipID string, baseVersion int64, in homelayout.Layout, lock bool) (homelayout.Layout, error)
	Starters(ctx context.Context, membershipID string) (string, []homelayout.Starter, error)
	ActionBadges(ctx context.Context, membershipID string) (bool, error)
}

func homeItem(i HomeItem) homelayout.Item {
	it := homelayout.Item{ID: i.Id, Tile: i.Tile, W: i.W, H: i.H, Col: i.Col, Row: i.Row}
	if i.Settings != nil {
		it.Settings = *i.Settings
	}
	return it
}

func homeLayout(l homelayout.Layout) HomeLayout {
	items := make([]HomeItem, 0, len(l.Items))
	for _, i := range l.Items {
		it := HomeItem{Id: i.ID, Tile: i.Tile, W: i.W, H: i.H, Col: i.Col, Row: i.Row}
		if len(i.Settings) > 0 {
			st := i.Settings
			it.Settings = &st
		}
		items = append(items, it)
	}
	out := HomeLayout{Version: l.Version, Columns: l.Columns, PageRows: l.PageRows, Items: items, Managed: l.Managed}
	if len(l.PageNames) > 0 {
		names := l.PageNames
		out.PageNames = &names
	}
	out.PageRules = homePageRules(l.PageRules)
	return out
}

func homePageRules(r *homelayout.PageRules) *HomePageRules {
	if r == nil {
		return nil
	}
	out := HomePageRules{Mode: HomePageRulesMode(r.Mode), Rules: make([]HomePageRule, 0, len(r.Rules))}
	for _, x := range r.Rules {
		o := HomePageRule{Page: x.Page}
		if len(x.Days) > 0 {
			d := make([]HomePageRuleDays, 0, len(x.Days))
			for _, v := range x.Days {
				d = append(d, HomePageRuleDays(v))
			}
			o.Days = &d
		}
		if x.From != "" {
			f, t := x.From, x.To
			o.From, o.To = &f, &t
		}
		if x.Kind != "" {
			k := x.Kind
			o.Kind = &k
		}
		out.Rules = append(out.Rules, o)
	}
	return &out
}

func layoutPageRules(r *HomePageRules) *homelayout.PageRules {
	if r == nil {
		return nil
	}
	out := homelayout.PageRules{Mode: string(r.Mode), Rules: make([]homelayout.PageRule, 0, len(r.Rules))}
	for _, x := range r.Rules {
		o := homelayout.PageRule{Page: x.Page}
		if x.Days != nil {
			for _, d := range *x.Days {
				o.Days = append(o.Days, string(d))
			}
		}
		if x.From != nil {
			o.From = *x.From
		}
		if x.To != nil {
			o.To = *x.To
		}
		if x.Kind != nil {
			o.Kind = *x.Kind
		}
		out.Rules = append(out.Rules, o)
	}
	return &out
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
		if in.PageNames != nil {
			l.PageNames = *in.PageNames
		}
		l.PageRules = layoutPageRules(in.PageRules)
		for _, i := range in.Items {
			l.Items = append(l.Items, homeItem(i))
		}
		saved, err := h.Save(r.Context(), k, sum.MembershipID, in.BaseVersion, l)
		switch {
		case errors.Is(err, homelayout.ErrLocked):
			writeError(w, http.StatusForbidden, "a group admin manages your Home and has locked it")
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
	mux.HandleFunc("GET /v1/groups/{groupId}/home/badges", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		sum, err := gs.Switch(r.Context(), p.AccountID, r.PathValue("groupId"))
		if errors.Is(err, groups.ErrNotFound) {
			writeError(w, http.StatusNotFound, "no such group")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		if sum.Suspended || sum.DeletionState != "" {
			writeError(w, http.StatusForbidden, "you cannot use this group right now")
			return
		}
		on, err := h.ActionBadges(r.Context(), sum.MembershipID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		writeJSON(w, http.StatusOK, HomeBadges{Action: on})
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/home/starters", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		sum, err := gs.Switch(r.Context(), p.AccountID, r.PathValue("groupId"))
		if errors.Is(err, groups.ErrNotFound) {
			writeError(w, http.StatusNotFound, "no such group")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		if sum.Suspended || sum.DeletionState != "" {
			writeError(w, http.StatusForbidden, "you cannot use this group right now")
			return
		}
		suggested, list, err := h.Starters(r.Context(), sum.MembershipID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		out := HomeStarters{Suggested: suggested, Templates: make([]HomeStarter, 0, len(list))}
		for _, t := range list {
			tl := make([]HomeStarterTile, 0, len(t.Tiles))
			for _, x := range t.Tiles {
				tl = append(tl, HomeStarterTile{Tile: x.Tile, Size: x.Size})
			}
			out.Templates = append(out.Templates, HomeStarter{Id: t.ID, Label: t.Label, Tiles: tl})
		}
		writeJSON(w, http.StatusOK, out)
	}))

	// A Group Admin manages another member's Home. The target must be an active
	// member of the same group, and the caller must be a Group Admin of it.
	managed := func(w http.ResponseWriter, r *http.Request, p identity.Principal) (homelayout.Key, groups.Summary, bool) {
		sum, err := gs.Switch(r.Context(), p.AccountID, r.PathValue("groupId"))
		if errors.Is(err, groups.ErrNotFound) {
			writeError(w, http.StatusNotFound, "no such group")
			return homelayout.Key{}, sum, false
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return homelayout.Key{}, sum, false
		}
		if !sum.IsGroupAdmin || sum.Suspended || sum.DeletionState != "" {
			writeError(w, http.StatusForbidden, "only a group admin can manage someone else's Home")
			return homelayout.Key{}, sum, false
		}
		members, err := gs.Members(r.Context(), p.AccountID, r.PathValue("groupId"))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return homelayout.Key{}, sum, false
		}
		found := false
		for _, m := range members {
			if m.MembershipID == r.PathValue("membershipId") {
				found = true
			}
		}
		if !found {
			writeError(w, http.StatusNotFound, "no such member")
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
		return homelayout.Key{MembershipID: r.PathValue("membershipId"), Surface: surface, Mode: mode}, sum, true
	}
	mux.HandleFunc("GET /v1/groups/{groupId}/members/{membershipId}/home", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		k, _, ok := managed(w, r, p)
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
	mux.HandleFunc("PUT /v1/groups/{groupId}/members/{membershipId}/home", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		k, sum, ok := managed(w, r, p)
		if !ok {
			return
		}
		if sum.Archived {
			writeError(w, http.StatusConflict, "this group is archived and read-only")
			return
		}
		var in SaveMemberHomeRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send baseVersion, columns, pageRows, items and locked")
			return
		}
		l := homelayout.Layout{Columns: in.Columns, PageRows: in.PageRows}
		if in.PageNames != nil {
			l.PageNames = *in.PageNames
		}
		l.PageRules = layoutPageRules(in.PageRules)
		for _, i := range in.Items {
			l.Items = append(l.Items, homeItem(i))
		}
		saved, err := h.SaveManaged(r.Context(), k, sum.MembershipID, in.BaseVersion, l, in.Locked)
		switch {
		case errors.Is(err, homelayout.ErrInvalid):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, homelayout.ErrConflict):
			writeError(w, http.StatusConflict, "that Home changed somewhere else; reload it")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			writeJSON(w, http.StatusOK, homeLayout(saved))
		}
	}))
}
