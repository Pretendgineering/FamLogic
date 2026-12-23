package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// TemplateService is checklist templates as the routes use them (spec 06V, IDEA-083).
type TemplateService interface {
	Templates(ctx context.Context, a records.Actor) ([]tasks.Template, error)
	CreateTemplate(ctx context.Context, a records.Actor, in tasks.TemplateInput) (tasks.Template, error)
	EditTemplate(ctx context.Context, a records.Actor, id string, in tasks.TemplateInput) (tasks.Template, error)
	RetireTemplate(ctx context.Context, a records.Actor, id string) error
	Offers(ctx context.Context, a records.Actor, matches []tasks.Link) ([]tasks.Template, error)
	Accept(ctx context.Context, a records.Actor, templateID string, in tasks.AcceptInput) (tasks.Task, error)
}

func apiTemplate(t tasks.Template) ChecklistTemplate {
	out := ChecklistTemplate{Id: t.ID, Name: t.Name, Items: nonNil(t.Items), CreatedBy: t.CreatedBy, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, Links: []ChecklistTemplateLink{}}
	for _, l := range t.Links {
		out.Links = append(out.Links, ChecklistTemplateLink{Kind: ChecklistTemplateLinkKind(l.Kind), Value: l.Value})
	}
	return out
}

func templateList(ts []tasks.Template) ChecklistTemplateList {
	out := ChecklistTemplateList{Templates: []ChecklistTemplate{}}
	for _, t := range ts {
		out.Templates = append(out.Templates, apiTemplate(t))
	}
	return out
}

func templateInput(in ChecklistTemplateRequest) tasks.TemplateInput {
	ti := tasks.TemplateInput{Name: in.Name, Items: in.Items}
	if in.Links != nil {
		for _, l := range *in.Links {
			ti.Links = append(ti.Links, tasks.Link{Kind: string(l.Kind), Value: l.Value})
		}
	}
	return ti
}

func templateRoutes(mux *http.ServeMux, id Identity, gs Groups, ts TemplateService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, tasks.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such template")
		case errors.Is(err, tasks.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, tasks.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	base := "/v1/groups/{groupId}/checklist-templates"
	mux.HandleFunc("GET "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		l, err := ts.Templates(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, templateList(l))
	}))
	mux.HandleFunc("POST "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ChecklistTemplateRequest
		if !decode(w, r, &in) {
			return
		}
		t, err := ts.CreateTemplate(r.Context(), a, templateInput(in))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiTemplate(t))
	}))
	mux.HandleFunc("PUT "+base+"/{templateId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ChecklistTemplateRequest
		if !decode(w, r, &in) {
			return
		}
		t, err := ts.EditTemplate(r.Context(), a, r.PathValue("templateId"), templateInput(in))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTemplate(t))
	}))
	mux.HandleFunc("DELETE "+base+"/{templateId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ts.RetireTemplate(r.Context(), a, r.PathValue("templateId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/checklist-template-offers", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		var in ChecklistTemplateOffersRequest
		if !decode(w, r, &in) {
			return
		}
		var m []tasks.Link
		for _, l := range in.Matches {
			m = append(m, tasks.Link{Kind: string(l.Kind), Value: l.Value})
		}
		l, err := ts.Offers(r.Context(), a, m)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, templateList(l))
	}))
	mux.HandleFunc("POST "+base+"/{templateId}/accept", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in AcceptChecklistTemplateRequest
		if !decode(w, r, &in) {
			return
		}
		ai := tasks.AcceptInput{ChangeID: in.ChangeId}
		if in.Title != nil {
			ai.Title = *in.Title
		}
		if in.For != nil {
			ai.For = *in.For
		}
		if in.Due != nil {
			ai.Due = *in.Due
		}
		t, err := ts.Accept(r.Context(), a, r.PathValue("templateId"), ai)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiTask(t, tasks.Waiting{}))
	}))
}
