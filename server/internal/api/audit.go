package api

import (
	"context"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/audit"
	"github.com/pretendgineering/famlogic/server/internal/identity"
)

// AuditService is the audit log the console reads.
type AuditService interface {
	List(ctx context.Context, f audit.Filter) ([]audit.Row, error)
	Check(ctx context.Context) (rows int, brokenAt string, err error)
}

func auditRoutes(mux *http.ServeMux, id Identity, as AuditService) {
	// Reading the log is itself something done with Server Admin Mode, so it is recorded like the rest.
	mux.HandleFunc("GET /v1/server/audit", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		list, err := as.List(r.Context(), audit.Filter{Actor: q.Get("actor"), Subject: q.Get("subject"), Action: q.Get("action"), Limit: limit})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		rows, broken, err := as.Check(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		out := AuditLog{Entries: make([]AuditEntry, 0, len(list)), Chain: AuditChain{Rows: rows, Intact: broken == ""}}
		if broken != "" {
			out.Chain.BrokenAt = &broken
		}
		for _, x := range list {
			e := AuditEntry{Id: x.ID, At: x.At, Action: x.Action, Late: x.Late}
			if x.Group != "" {
				e.GroupId = &x.Group
			}
			if x.Actor != "" {
				e.Actor = &x.ActorName
			}
			if x.Subject != "" {
				e.Subject = &x.SubjectName
			}
			if x.Target != "" {
				e.Target = &x.Target
			}
			if x.Detail != "" {
				e.Detail = &x.Detail
			}
			out.Entries = append(out.Entries, e)
		}
		writeJSON(w, http.StatusOK, out)
	}))
}
