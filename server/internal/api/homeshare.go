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

// HomeShare is the optional side of Home that keeps personal templates and offers layouts to other members (IDEA-023).
// A Home service that does not implement it leaves these routes off.
type HomeShare interface {
	SaveTemplate(ctx context.Context, groupID, membershipID, name string, in homelayout.Package) (homelayout.Summary, error)
	Templates(ctx context.Context, membershipID string) ([]homelayout.Summary, error)
	Template(ctx context.Context, membershipID, id string) (homelayout.Summary, homelayout.Package, error)
	DeleteTemplate(ctx context.Context, membershipID, id string) error
	Offer(ctx context.Context, groupID, fromID, toID, name string, in homelayout.Package) (homelayout.Summary, error)
	Offers(ctx context.Context, membershipID, box string) ([]homelayout.Summary, error)
	OfferPackage(ctx context.Context, membershipID, id string) (homelayout.Summary, homelayout.Package, error)
	Answer(ctx context.Context, membershipID, id, action string) error
}

func homeSummary(s homelayout.Summary) HomeShareSummary {
	o := HomeShareSummary{Id: s.ID, Name: s.Name, Pages: s.Pages, Tiles: s.Tiles, CreatedAt: s.CreatedAt}
	if s.From != "" {
		o.From = &s.From
		o.To = &s.To
		st := HomeShareSummaryState(s.State)
		o.State = &st
		if s.FromName != "" {
			n := s.FromName
			o.FromName = &n
		}
	}
	return o
}

// shareJSON copies between the generated package type and the service's; both are the same JSON.
func shareJSON(from, to any) error {
	raw, err := json.Marshal(from)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, to)
}

func homeShareRoutes(mux *http.ServeMux, id Identity, gs Groups, hs HomeShare) {
	resolve := func(w http.ResponseWriter, r *http.Request, p identity.Principal, write bool) (groups.Summary, bool) {
		sum, err := gs.Switch(r.Context(), p.AccountID, r.PathValue("groupId"))
		if errors.Is(err, groups.ErrNotFound) {
			writeError(w, http.StatusNotFound, "no such group")
			return sum, false
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return sum, false
		}
		if sum.Suspended || sum.DeletionState != "" {
			writeError(w, http.StatusForbidden, "you cannot use this group right now")
			return sum, false
		}
		if write && sum.Archived {
			writeError(w, http.StatusForbidden, "this group is archived")
			return sum, false
		}
		return sum, true
	}
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, homelayout.ErrBadPackage):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, homelayout.ErrNoSuch):
			writeError(w, http.StatusNotFound, "not found")
		case errors.Is(err, homelayout.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that")
		case errors.Is(err, homelayout.ErrTooMany), errors.Is(err, homelayout.ErrAlreadyShown):
			writeError(w, http.StatusConflict, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	list := func(items []homelayout.Summary) HomeShareList {
		out := HomeShareList{Items: []HomeShareSummary{}}
		for _, s := range items {
			out.Items = append(out.Items, homeSummary(s))
		}
		return out
	}
	pkgResponse := func(w http.ResponseWriter, s homelayout.Summary, p homelayout.Package) {
		var out HomeSharePackage
		out.Summary = homeSummary(s)
		if err := shareJSON(p, &out.Package); err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
	pkgOf := func(w http.ResponseWriter, in any) (homelayout.Package, bool) {
		var p homelayout.Package
		if err := shareJSON(in, &p); err != nil {
			writeError(w, http.StatusBadRequest, "send a layout package")
			return p, false
		}
		return p, true
	}
	mux.HandleFunc("GET /v1/groups/{groupId}/home/templates", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		sum, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		items, err := hs.Templates(r.Context(), sum.MembershipID)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list(items))
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/home/templates", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		sum, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SaveHomeTemplateRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, homelayout.MaxPackageBytes+4096)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		pk, ok := pkgOf(w, in.Package)
		if !ok {
			return
		}
		s, err := hs.SaveTemplate(r.Context(), sum.GroupID, sum.MembershipID, in.Name, pk)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, homeSummary(s))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/home/templates/{templateId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		sum, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		s, pk, err := hs.Template(r.Context(), sum.MembershipID, r.PathValue("templateId"))
		if err != nil {
			fail(w, err)
			return
		}
		pkgResponse(w, s, pk)
	}))
	mux.HandleFunc("DELETE /v1/groups/{groupId}/home/templates/{templateId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		sum, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := hs.DeleteTemplate(r.Context(), sum.MembershipID, r.PathValue("templateId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/home/offers", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		sum, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		box := r.URL.Query().Get("box")
		if box == "" {
			box = "in"
		}
		if box != "in" && box != "out" {
			writeError(w, http.StatusBadRequest, "box must be in or out")
			return
		}
		items, err := hs.Offers(r.Context(), sum.MembershipID, box)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list(items))
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/home/offers", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		sum, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in OfferHomeLayoutRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, homelayout.MaxPackageBytes+4096)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		pk, ok := pkgOf(w, in.Package)
		if !ok {
			return
		}
		s, err := hs.Offer(r.Context(), sum.GroupID, sum.MembershipID, in.To, in.Name, pk)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, homeSummary(s))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/home/offers/{offerId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		sum, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		s, pk, err := hs.OfferPackage(r.Context(), sum.MembershipID, r.PathValue("offerId"))
		if err != nil {
			fail(w, err)
			return
		}
		pkgResponse(w, s, pk)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/home/offers/{offerId}/answer", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		sum, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in AnswerHomeOfferRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		if in.Action != AnswerHomeOfferRequestActionAccept && in.Action != AnswerHomeOfferRequestActionDecline && in.Action != AnswerHomeOfferRequestActionWithdraw {
			writeError(w, http.StatusBadRequest, "action must be accept, decline or withdraw")
			return
		}
		if err := hs.Answer(r.Context(), sum.MembershipID, r.PathValue("offerId"), string(in.Action)); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
