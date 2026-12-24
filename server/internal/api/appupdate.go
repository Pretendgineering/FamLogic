package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/appupdate"
	"github.com/pretendgineering/famlogic/server/internal/identity"
)

// AppUpdateService is the app files this server carries, as the routes use them.
type AppUpdateService interface {
	Status(ctx context.Context) (appupdate.Status, error)
	SetServing(ctx context.Context, admin string, on bool) (appupdate.Status, error)
	Check(ctx context.Context, pkg string, have int64) (appupdate.Answer, error)
	Open(ctx context.Context, pkg string) (*appupdate.Download, error)
}

func apiAppBuild(b appupdate.Build) AppBuild {
	return AppBuild{Package: b.Package, Product: AppBuildProduct(b.Product), Edition: AppBuildEdition(b.Edition),
		VersionName: b.VersionName, VersionCode: b.VersionCode, Size: b.Size, Sha256: b.SHA256, SignerSha256: b.SignerSHA256}
}

func apiAppUpdatesAdmin(s appupdate.Status) AppUpdatesAdmin {
	out := AppUpdatesAdmin{Serving: s.Serving, HasFiles: s.HasFiles, Builds: make([]AppBuild, 0, len(s.Builds))}
	if s.Release != "" {
		out.Release = &s.Release
	}
	for _, b := range s.Builds {
		out.Builds = append(out.Builds, apiAppBuild(b))
	}
	return out
}

func appUpdateRoutes(mux *http.ServeMux, id Identity, au AppUpdateService) {
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, appupdate.ErrBad):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, appupdate.ErrNotFound):
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, appupdate.ErrBusy):
			w.Header().Set("Retry-After", "5")
			writeError(w, http.StatusTooManyRequests, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	mux.HandleFunc("GET /v1/app-update", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		q := r.URL.Query()
		have, err := parseVersionCode(q.Get("versionCode"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "versionCode must be a whole number, 0 or more")
			return
		}
		a, err := au.Check(r.Context(), q.Get("package"), have)
		if err != nil {
			fail(w, err)
			return
		}
		out := AppUpdateAnswer{State: AppUpdateAnswerState(a.State)}
		if a.Reason != "" {
			reason := AppUpdateAnswerReason(a.Reason)
			out.Reason = &reason
		}
		if a.Release != "" {
			out.Release = &a.Release
		}
		if a.Notes != "" {
			out.Notes = &a.Notes
		}
		if a.Build != nil {
			b := apiAppBuild(*a.Build)
			out.Build = &b
			if a.State == appupdate.Newer {
				path := "/v1/app-update/file/" + a.Build.Package
				out.DownloadPath = &path
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("GET /v1/app-update/file/{package}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		d, err := au.Open(r.Context(), r.PathValue("package"))
		if err != nil {
			fail(w, err)
			return
		}
		defer d.Close()
		fi, err := d.Stat()
		if err != nil {
			fail(w, err)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "application/vnd.android.package-archive")
		h.Set("Content-Disposition", `attachment; filename="`+d.Build.File+`"`)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "private, no-store")
		http.ServeContent(w, r, d.Build.File, fi.ModTime(), d.File)
	}))
	mux.HandleFunc("GET /v1/server/app-updates", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		s, err := au.Status(r.Context())
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiAppUpdatesAdmin(s))
	}))
	mux.HandleFunc("PUT /v1/server/app-updates", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in AppUpdatesServingRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		s, err := au.SetServing(r.Context(), p.AccountID, in.Serving)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiAppUpdatesAdmin(s))
	}))
}

func parseVersionCode(s string) (int64, error) {
	var n int64
	if s == "" || len(s) > 18 {
		return 0, errors.New("bad")
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errors.New("bad")
		}
		n = n*10 + int64(c-'0')
	}
	return n, nil
}
