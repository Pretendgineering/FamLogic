package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/webhooks"
)

// WebhookService is what the routes need of outgoing webhooks. Nothing is sent until a
// server admin lists a host, so these routes change nothing outside until a person asks.
type WebhookService interface {
	Hosts(ctx context.Context) ([]string, error)
	AllowHost(ctx context.Context, byAccount, host string) (string, error)
	RemoveHost(ctx context.Context, host string) error
	Create(ctx context.Context, accountID, credentialID, url string, kinds []string) (webhooks.Subscription, string, error)
	List(ctx context.Context, accountID, credentialID string) ([]webhooks.Subscription, error)
	Delete(ctx context.Context, accountID, id string) error
	Resume(ctx context.Context, accountID, id string) error
	Test(ctx context.Context, accountID, id string) (string, error)
}

func apiWebhook(x webhooks.Subscription) Webhook {
	out := Webhook{Id: x.ID, Url: x.URL, Kinds: x.Kinds, Paused: x.Paused, PausedWhy: x.PausedWhy, LastResult: x.LastResult}
	if out.Kinds == nil {
		out.Kinds = []string{}
	}
	out.CreatedAt, _ = time.Parse(time.RFC3339, x.CreatedAt)
	if x.LastAt != "" {
		if t, err := time.Parse(time.RFC3339, x.LastAt); err == nil {
			out.LastAt = &t
		}
	}
	return out
}

func webhookRoutes(mux *http.ServeMux, id Identity, gs Groups, ws WebhookService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, webhooks.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such webhook")
		case errors.Is(err, webhooks.ErrHostNotListed):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, webhooks.ErrBad):
			writeError(w, http.StatusBadRequest, err.Error())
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
	base := "/v1/groups/{groupId}/agent-credentials/{credentialId}/webhooks"
	mux.HandleFunc("GET "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := ws.List(r.Context(), a.AccountID, r.PathValue("credentialId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := WebhookList{Webhooks: []Webhook{}, Kinds: webhooks.Kinds}
		for _, x := range list {
			out.Webhooks = append(out.Webhooks, apiWebhook(x))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CreateWebhookRequest
		if !decode(w, r, &in) {
			return
		}
		sub, secret, err := ws.Create(r.Context(), a.AccountID, r.PathValue("credentialId"), in.Url, in.Kinds)
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusCreated, WebhookCreated{Webhook: apiWebhook(sub), Secret: secret})
	}))
	mux.HandleFunc("DELETE "+base+"/{webhookId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ws.Delete(r.Context(), a.AccountID, r.PathValue("webhookId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST "+base+"/{webhookId}/resume", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ws.Resume(r.Context(), a.AccountID, r.PathValue("webhookId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST "+base+"/{webhookId}/test", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		res, err := ws.Test(r.Context(), a.AccountID, r.PathValue("webhookId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, WebhookTestResult{Result: res})
	}))

	// The server admin's own list of places webhooks may go (Server Admin Mode).
	hosts := func(w http.ResponseWriter, r *http.Request) {
		list, err := ws.Hosts(r.Context())
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, OutboundHostList{Hosts: list})
	}
	mux.HandleFunc("GET /v1/server/webhook-hosts", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) { hosts(w, r) }))
	mux.HandleFunc("POST /v1/server/webhook-hosts", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in AllowOutboundHostRequest
		if !decode(w, r, &in) {
			return
		}
		if _, err := ws.AllowHost(r.Context(), p.AccountID, in.Host); err != nil {
			fail(w, err)
			return
		}
		hosts(w, r)
	}))
	mux.HandleFunc("DELETE /v1/server/webhook-hosts/{host}", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if err := ws.RemoveHost(r.Context(), r.PathValue("host")); err != nil {
			fail(w, err)
			return
		}
		hosts(w, r)
	}))
}
