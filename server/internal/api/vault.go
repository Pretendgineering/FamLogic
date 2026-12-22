package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/vault"
)

// VaultService is what the vault routes need.
type VaultService interface {
	EditorMembership(ctx context.Context, group string) (string, error)
	SetEditorMembership(ctx context.Context, group, membership string) error
	Reviews(ctx context.Context, group string) ([]vault.Review, error)
	Resolve(ctx context.Context, group, id string) error
}

func vaultRoutes(mux *http.ServeMux, id Identity, gs Groups, vs VaultService) {
	// Only a Group Admin sees or changes the vault's settings.
	admin := func(w http.ResponseWriter, r *http.Request, p identity.Principal) (string, bool) {
		sum, err := gs.Switch(r.Context(), p.AccountID, r.PathValue("groupId"))
		if err != nil {
			writeError(w, http.StatusNotFound, "no such group")
			return "", false
		}
		if !sum.IsGroupAdmin {
			writeError(w, http.StatusForbidden, "only a Group Admin can use the vault settings")
			return "", false
		}
		if sum.Suspended || sum.DeletionState != "" {
			writeError(w, http.StatusForbidden, "you cannot use this group right now")
			return "", false
		}
		return sum.GroupID, true
	}
	status := func(ctx context.Context, group string) (VaultStatus, error) {
		ed, err := vs.EditorMembership(ctx, group)
		if err != nil {
			return VaultStatus{}, err
		}
		list, err := vs.Reviews(ctx, group)
		if err != nil {
			return VaultStatus{}, err
		}
		out := VaultStatus{EditorMembershipId: ed, Reviews: make([]VaultReview, 0, len(list))}
		for _, r := range list {
			out.Reviews = append(out.Reviews, VaultReview{Id: r.ID, Family: r.Family, Path: r.Path, CopyPath: r.CopyPath, Reason: r.Reason, CreatedAt: r.CreatedAt.Format(time.RFC3339)})
		}
		return out, nil
	}
	mux.HandleFunc("GET /v1/groups/{groupId}/vault", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		g, ok := admin(w, r, p)
		if !ok {
			return
		}
		st, err := status(r.Context(), g)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		writeJSON(w, http.StatusOK, st)
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/vault/editor", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		g, ok := admin(w, r, p)
		if !ok {
			return
		}
		var in VaultEditorRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		if err := vs.SetEditorMembership(r.Context(), g, in.MembershipId); err != nil {
			if errors.Is(err, records.ErrNotFound) {
				writeError(w, http.StatusBadRequest, "choose someone who is a member of this group")
				return
			}
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		st, err := status(r.Context(), g)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		writeJSON(w, http.StatusOK, st)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/vault/reviews/{reviewId}/resolve", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		g, ok := admin(w, r, p)
		if !ok {
			return
		}
		if err := vs.Resolve(r.Context(), g, r.PathValue("reviewId")); err != nil {
			if errors.Is(err, records.ErrNotFound) {
				writeError(w, http.StatusNotFound, "no such review item")
				return
			}
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
