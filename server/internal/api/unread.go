package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
)

// Unread is the per-group unread counter (03J).
type Unread interface {
	Unread(ctx context.Context, accountID string) (map[string]int, error)
	MarkOpened(ctx context.Context, groupID, accountID string) error
}

func unreadRoutes(mux *http.ServeMux, id Identity, gs Groups, u Unread) {
	mux.HandleFunc("GET /v1/unread", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		counts, err := u.Unread(r.Context(), p.AccountID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		writeJSON(w, http.StatusOK, UnreadCounts{Counts: counts})
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/open", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		// Only a member can clear a group's counter, so this also checks membership.
		if _, err := gs.Switch(r.Context(), p.AccountID, r.PathValue("groupId")); err != nil {
			if errors.Is(err, groups.ErrNotFound) {
				writeError(w, http.StatusNotFound, "no such group")
				return
			}
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		if err := u.MarkOpened(r.Context(), r.PathValue("groupId"), p.AccountID); err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
