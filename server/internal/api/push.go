package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/push"
)

// Push is Web Push registration for a device.
type Push interface {
	PublicKey(ctx context.Context) (string, error)
	Subscribe(ctx context.Context, deviceID string, sub push.Subscription) error
	Unsubscribe(ctx context.Context, deviceID string) error
}

func pushRoutes(mux *http.ServeMux, id Identity, ps Push) {
	mux.HandleFunc("GET /v1/push/key", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		k, err := ps.PublicKey(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		writeJSON(w, http.StatusOK, PushKey{PublicKey: k})
	}))
	mux.HandleFunc("PUT /v1/push/subscription", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in PushSubscription
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "that is not a valid push subscription")
			return
		}
		err := ps.Subscribe(r.Context(), p.DeviceID, push.Subscription{Endpoint: in.Endpoint, P256dh: in.P256dh, Auth: in.Auth})
		switch {
		case errors.Is(err, push.ErrBadSubscription):
			writeError(w, http.StatusBadRequest, "that is not a valid push subscription")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	mux.HandleFunc("DELETE /v1/push/subscription", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if err := ps.Unsubscribe(r.Context(), p.DeviceID); err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
