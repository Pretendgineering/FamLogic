package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Changes is the permission-aware change feed.
type Changes interface {
	Changes(ctx context.Context, a records.Actor, after int64, limit int) ([]records.Change, int64, error)
}

func changeRoutes(mux *http.ServeMux, id Identity, c Changes) {
	mux.HandleFunc("GET /v1/groups/{groupId}/changes", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		after, limit := int64(0), 0
		if v := r.URL.Query().Get("after"); v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n < 0 {
				writeError(w, http.StatusBadRequest, "after must be a number from 0")
				return
			}
			after = n
		}
		if v := r.URL.Query().Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 200 {
				writeError(w, http.StatusBadRequest, "limit must be from 1 to 200")
				return
			}
			limit = n
		}
		list, next, err := c.Changes(r.Context(), records.Actor{AccountID: p.AccountID, GroupID: r.PathValue("groupId")}, after, limit)
		switch {
		case errors.Is(err, records.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such group")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			out := make([]Change, 0, len(list))
			for _, x := range list {
				out = append(out, Change{Seq: x.Seq, Kind: x.Kind, RecordId: x.RecordID, At: x.At})
			}
			writeJSON(w, http.StatusOK, ChangeList{Next: next, Changes: out})
		}
	}))
}
