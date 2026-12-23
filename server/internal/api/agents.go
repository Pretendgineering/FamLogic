package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/agents"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// AgentService is agent credential management as the routes use it. Nothing here accepts a
// credential as a sign-in; that is a separate step.
type AgentService interface {
	Scopes(ctx context.Context, accountID, groupID string) ([]agents.Scope, error)
	List(ctx context.Context, accountID, groupID string) ([]agents.View, error)
	Create(ctx context.Context, accountID string, in agents.CreateInput) (agents.Credential, string, error)
	Suspend(ctx context.Context, accountID, id string) error
	Resume(ctx context.Context, accountID, id string) error
	Revoke(ctx context.Context, accountID, id string) error
	Rotate(ctx context.Context, accountID, id string) (string, error)
}

func apiAgent(v agents.View) AgentCredential {
	out := AgentCredential{Id: v.ID, Name: v.Name, Note: v.Note, Status: AgentCredentialStatus(v.Status), CreatedAt: v.CreatedAt, ExpiresAt: v.ExpiresAt, LastUsedAt: v.LastUsedAt, Grants: []AgentGrantState{}, Events: []AgentEvent{}}
	for _, g := range v.Effective {
		out.Grants = append(out.Grants, AgentGrantState{Area: g.Area, Action: g.Action, Label: agents.Label(g.Grant), Holds: g.Holds})
	}
	for _, e := range v.Events {
		out.Events = append(out.Events, AgentEvent{At: e.At, Kind: AgentEventKind(e.Kind)})
	}
	return out
}

func agentRoutes(mux *http.ServeMux, id Identity, gs Groups, as AgentService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, agents.ErrBad):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, agents.ErrNotAllowed), errors.Is(err, records.ErrNotAllowed):
			writeError(w, http.StatusForbidden, err.Error())
		case errors.Is(err, agents.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such credential")
		case errors.Is(err, agents.ErrState):
			writeError(w, http.StatusConflict, "that credential is not in a state to change that way")
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	base := "/v1/groups/{groupId}/agent-credentials"
	mux.HandleFunc("GET "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := as.List(r.Context(), a.AccountID, a.GroupID)
		if err != nil {
			fail(w, err)
			return
		}
		scopes, err := as.Scopes(r.Context(), a.AccountID, a.GroupID)
		if err != nil {
			fail(w, err)
			return
		}
		out := AgentCredentialList{Credentials: []AgentCredential{}, Scopes: []AgentScope{}}
		for _, v := range list {
			out.Credentials = append(out.Credentials, apiAgent(v))
		}
		for _, sc := range scopes {
			x := AgentScope{Area: sc.Area, Label: sc.Label}
			for _, act := range sc.Actions {
				x.Actions = append(x.Actions, struct {
					Action string `json:"action"`
					Label  string `json:"label"`
				}{act, agents.ActionLabels[act]})
			}
			out.Scopes = append(out.Scopes, x)
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CreateAgentCredentialRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send the fields the contract names")
			return
		}
		ci := agents.CreateInput{GroupID: a.GroupID, Name: in.Name, ExpiresAt: in.ExpiresAt}
		if in.Note != nil {
			ci.Note = *in.Note
		}
		for _, g := range in.Grants {
			ci.Grants = append(ci.Grants, agents.Grant{Area: g.Area, Action: g.Action})
		}
		c, secret, err := as.Create(r.Context(), a.AccountID, ci)
		if err != nil {
			fail(w, err)
			return
		}
		list, err := as.List(r.Context(), a.AccountID, a.GroupID)
		if err != nil {
			fail(w, err)
			return
		}
		for _, v := range list {
			if v.ID == c.ID {
				w.Header().Set("Cache-Control", "no-store")
				writeJSON(w, http.StatusCreated, AgentCredentialCreated{Credential: apiAgent(v), Secret: secret})
				return
			}
		}
		fail(w, agents.ErrNotFound)
	}))
	act := func(name string, do func(ctx context.Context, account, credential string) error) {
		mux.HandleFunc("POST "+base+"/{credentialId}/"+name, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, true)
			if !ok {
				return
			}
			if err := do(r.Context(), a.AccountID, r.PathValue("credentialId")); err != nil {
				fail(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}))
	}
	act("suspend", as.Suspend)
	act("resume", as.Resume)
	act("revoke", as.Revoke)
	mux.HandleFunc("POST "+base+"/{credentialId}/rotate", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		secret, err := as.Rotate(r.Context(), a.AccountID, r.PathValue("credentialId"))
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, AgentSecret{Secret: secret})
	}))
}
