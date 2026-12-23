package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/export"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// ExportService is Export My Data: what the routes need.
type ExportService interface {
	Preview(ctx context.Context, a records.Actor, r export.Request) (export.Preview, error)
	Write(ctx context.Context, a records.Actor, r export.Request, w io.Writer) error
}

// exportLine is one line of the generated ExportPreview, which the generator leaves unnamed.
type exportLine = struct {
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
			out.Included = append(out.Included, struct {
				Count   int     `json:"count"`
				Formats string  `json:"formats"`
				Id      string  `json:"id"`
				Label   string  `json:"label"`
				Note    *string `json:"note,omitempty"`
			}{Count: l.Count, Formats: l.Formats, Id: l.ID, Label: l.Label, Note: optional(l.Note)})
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
		// Built whole before anything is sent, so a failure part-way is an error and never a short zip.
		var buf bytes.Buffer
		if err := es.Write(r.Context(), a, req, &buf); err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="famlogic-export.zip"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(buf.Bytes())
	}))
}
