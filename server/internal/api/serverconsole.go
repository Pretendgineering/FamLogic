package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/serverstatus"
)

// ServerConsole is the server administration page's side (spec 06BD).
type ServerConsole interface {
	Status(ctx context.Context) (serverstatus.Status, error)
	VerifyNewest(ctx context.Context) (bool, string, error)
	ReleaseOutbound(ctx context.Context, accountID string) error
}

func serverConsoleRoutes(mux *http.ServeMux, id Identity, c ServerConsole) {
	send := func(w http.ResponseWriter, r *http.Request) {
		st, err := c.Status(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		out := ServerStatus{
			Version: st.Version, StartedAt: st.StartedAt, UptimeSeconds: st.UptimeSeconds, SchemaVersion: st.SchemaVersion,
			DiskTotalBytes: int64(st.DiskTotalBytes), DiskFreeBytes: int64(st.DiskFreeBytes), DatabaseBytes: st.DatabaseBytes,
			BackupsOn: st.BackupsOn, BackupsKept: st.BackupsKept, BackupCount: st.BackupCount,
			NewestBackupAt: st.NewestBackupAt, NewestBackupBytes: st.NewestBackupBytes,
			LastCheckAt: st.LastVerifiedAt, LastCheckOk: st.LastVerifiedOK,
			KitSaved: st.KitSaved, OutboundHeld: st.OutboundHeld,
			JobsFailed: st.JobsFailed, JobsOverdue: st.JobsOverdue, OldestOverdueSeconds: st.OldestOverdueSecs,
			Undelivered7d: st.Undelivered7d, Problems: append([]string{}, st.Problems...),
		}
		if len(st.Apps) > 0 {
			apps := make([]AppVersionCount, 0, len(st.Apps))
			for _, a := range st.Apps {
				apps = append(apps, AppVersionCount{App: a.App, Version: a.Version, Devices: a.Devices})
			}
			out.Apps = &apps
		}
		if st.LastVerifiedNote != "" {
			out.LastCheckNote = &st.LastVerifiedNote
		}
		writeJSON(w, http.StatusOK, out)
	}
	// The Home tile's one line: Server Admins only, no Server Admin Mode, and
	// nothing but whether something needs attention. The sentences stay behind
	// Server Admin Mode on the status call.
	mux.HandleFunc("GET /v1/server/health", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		admin, err := id.IsServerAdmin(r.Context(), p.AccountID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		if !admin {
			writeError(w, http.StatusForbidden, "only Server Admins can see this")
			return
		}
		st, err := c.Status(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		out := ServerHealth{State: "ok", ProblemCount: len(st.Problems), NewestBackupAt: st.NewestBackupAt}
		if len(st.Problems) > 0 {
			out.State = "attention"
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("GET /v1/server/status", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		send(w, r)
	}))
	mux.HandleFunc("POST /v1/server/backups/check", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if _, _, err := c.VerifyNewest(r.Context()); err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		send(w, r)
	}))
	mux.HandleFunc("POST /v1/server/outbound/release", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if err := c.ReleaseOutbound(r.Context(), p.AccountID); errors.Is(err, serverstatus.ErrDemo) {
			writeError(w, http.StatusConflict, err.Error())
			return
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		send(w, r)
	}))
}
