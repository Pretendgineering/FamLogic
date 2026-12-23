package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/recoverykit"
)

// RecoveryKit makes the recovery kit and records that it was saved.
type RecoveryKit interface {
	Export(passphrase string) ([]byte, error)
	Confirm(ctx context.Context, file []byte, passphrase string) error
	Saved(ctx context.Context) (bool, time.Time, error)
}

func recoveryKitRoutes(mux *http.ServeMux, id Identity, k RecoveryKit) {
	status := func(w http.ResponseWriter, r *http.Request, code int) {
		saved, at, err := k.Saved(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		out := RecoveryKitStatus{Saved: saved}
		if saved {
			out.SavedAt = &at
		}
		writeJSON(w, code, out)
	}
	elevated := func(h func(http.ResponseWriter, *http.Request, identity.Principal)) http.HandlerFunc {
		return elevatedOnly(id, h)
	}
	mux.HandleFunc("GET /v1/recovery-kit", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		status(w, r, http.StatusOK)
	}))
	mux.HandleFunc("POST /v1/recovery-kit", elevated(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in ExportRecoveryKitRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil || in.Passphrase == "" {
			writeError(w, http.StatusBadRequest, "send a passphrase")
			return
		}
		file, err := k.Export(in.Passphrase)
		if err != nil {
			// The only expected failure is a short passphrase, which is safe to show.
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, RecoveryKitFile{File: string(file)})
	}))
	mux.HandleFunc("POST /v1/recovery-kit/confirm", elevated(func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in ConfirmRecoveryKitRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil || in.File == "" || in.Passphrase == "" {
			writeError(w, http.StatusBadRequest, "send the saved kit file and its passphrase")
			return
		}
		err := k.Confirm(r.Context(), []byte(in.File), in.Passphrase)
		switch {
		case errors.Is(err, recoverykit.ErrNotThisServer):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, crypto.ErrKitPassphrase):
			writeError(w, http.StatusBadRequest, "the passphrase is wrong, or the file is damaged")
		case err != nil:
			// A file that is not a kit or is in another format: the message is plain words.
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			status(w, r, http.StatusOK)
		}
	}))
}

// elevatedOnly runs h for a signed-in person who has turned on Server Admin
// Mode (their password again). Everything the server console does goes through
// it, so the permission is checked on the server, not by a hidden screen.
func elevatedOnly(id Identity, h func(http.ResponseWriter, *http.Request, identity.Principal)) http.HandlerFunc {
	return authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		e, ok, err := id.Elevated(r.Context(), p)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		if !ok {
			writeError(w, http.StatusForbidden, "turn on Server Admin Mode first (it asks for your password again)")
			return
		}
		// Anything done with Server Admin Mode is on the record before it answers; if it cannot be recorded it does not happen.
		action := "server.change"
		if r.Method == http.MethodGet {
			action = "server.read"
		}
		if err := id.RecordElevatedUse(r.Context(), p, e.GroupID, action, r.Pattern); err != nil {
			writeError(w, http.StatusInternalServerError, "that could not be recorded in the audit log, so it was not done")
			return
		}
		h(w, r, p)
	})
}
