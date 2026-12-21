package api

import (
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// groupActor finds the caller's membership in the group named by the path.
// Suspended members and groups being deleted are shut out; an archived group is
// read-only (writes only).
func groupActor(gs Groups) func(w http.ResponseWriter, r *http.Request, p identity.Principal, write bool) (records.Actor, bool) {
	return func(w http.ResponseWriter, r *http.Request, p identity.Principal, write bool) (records.Actor, bool) {
		sum, err := gs.Switch(r.Context(), p.AccountID, r.PathValue("groupId"))
		if errors.Is(err, groups.ErrNotFound) {
			writeError(w, http.StatusNotFound, "no such group")
			return records.Actor{}, false
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return records.Actor{}, false
		}
		if sum.Suspended || sum.DeletionState != "" {
			writeError(w, http.StatusForbidden, "you cannot use this group right now")
			return records.Actor{}, false
		}
		if write && sum.Archived {
			writeError(w, http.StatusConflict, "this group is archived and read-only")
			return records.Actor{}, false
		}
		return records.Actor{AccountID: p.AccountID, GroupID: sum.GroupID}, true
	}
}
