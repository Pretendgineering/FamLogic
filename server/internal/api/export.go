package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/export"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// ExportService is Export My Data: what the routes need.
type ExportService interface {
	Preview(ctx context.Context, a records.Actor, r export.Request) (export.Preview, error)
	Write(ctx context.Context, a records.Actor, r export.Request, w io.Writer) (export.Result, error)
}

// exportLine is one line of the generated ExportPreview, which the generator leaves unnamed.
type exportLine = struct {
	Bytes   *int64  `json:"bytes,omitempty"`
	Count   int     `json:"count"`
	Formats string  `json:"formats"`
	Id      string  `json:"id"`
	Label   string  `json:"label"`
	Note    *string `json:"note,omitempty"`
}

func exportRoutes(mux *http.ServeMux, id Identity, gs Groups, es ExportService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, export.ErrBad):
			writeError(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, records.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "You cannot export that here.")
		default:
			writeError(w, http.StatusInternalServerError, "Could not make the export.")
		}
	}
	read := func(w http.ResponseWriter, r *http.Request) (export.Request, bool) {
		var in ExportRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "That request was not understood.")
			return export.Request{}, false
		}
		req := export.Request{}
		for _, m := range in.Modules {
			req.Modules = append(req.Modules, string(m))
		}
		if in.From != nil {
			req.From = *in.From
		}
		if in.To != nil {
			req.To = *in.To
		}
		return req, true
	}
	mux.HandleFunc("POST /v1/groups/{groupId}/exports/preview", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		req, ok := read(w, r)
		if !ok {
			return
		}
		pv, err := es.Preview(r.Context(), a, req)
		if err != nil {
			fail(w, err)
			return
		}
		out := ExportPreview{Excluded: pv.Excluded, Included: make([]exportLine, 0, len(pv.Included))}
		for _, l := range pv.Included {
			out.Included = append(out.Included, exportLine{Bytes: optionalBytes(l.Bytes), Count: l.Count, Formats: l.Formats, Id: l.ID, Label: l.Label, Note: optional(l.Note)})
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/exports", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		req, ok := read(w, r)
		if !ok {
			return
		}
		// Built whole, in a temporary file that is removed straight after, before anything is sent: a failure
		// part-way is an error and never a short zip, and a large export does not sit in memory.
		tmp, err := os.CreateTemp("", "famlogic-export-*.zip")
		if err != nil {
			fail(w, err)
			return
		}
		defer os.Remove(tmp.Name())
		defer tmp.Close()
		res, err := es.Write(r.Context(), a, req, tmp)
		if err != nil {
			fail(w, err)
			return
		}
		size, err := tmp.Seek(0, io.SeekCurrent)
		if err == nil {
			_, err = tmp.Seek(0, io.SeekStart)
		}
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="famlogic-export.zip"`)
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Export-Not-Included", strconv.Itoa(len(res.Skipped)))
		w.Header().Set("Access-Control-Expose-Headers", "X-Export-Not-Included")
		_, _ = io.Copy(w, tmp)
	}))
}

func optionalBytes(n int64) *int64 {
	if n == 0 {
		return nil
	}
	return &n
}
