package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// BlobService is the file store the routes use.
type BlobService interface {
	Put(ctx context.Context, a records.Actor, purpose, name string, src io.Reader) (blobs.Blob, error)
	Open(ctx context.Context, a records.Actor, id string) (blobs.Blob, io.ReadCloser, error)
	Forget(ctx context.Context, a records.Actor, id string) error
}

func apiBlob(b blobs.Blob) Blob {
	out := Blob{Id: b.ID, Purpose: b.Purpose, ContentType: b.ContentType, Name: b.Name, Size: b.Size, Sha256: b.SHA256, State: BlobState(b.State), CreatedAt: b.CreatedAt}
	if b.RecordID != "" {
		out.RecordId = &b.RecordID
	}
	return out
}

func blobRoutes(mux *http.ServeMux, id Identity, gs Groups, bs BlobService, maxBytes int64) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var tooBig *http.MaxBytesError
		switch {
		case errors.Is(err, blobs.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such file")
		case errors.Is(err, blobs.ErrTooLarge), errors.As(err, &tooBig):
			writeError(w, http.StatusRequestEntityTooLarge, "that file is too large")
		case errors.Is(err, blobs.ErrType):
			writeError(w, http.StatusUnsupportedMediaType, "that kind of file is not accepted: use a JPEG, PNG, GIF or WebP picture, a PDF or a plain text file")
		case errors.Is(err, blobs.ErrTooManyOpen):
			writeError(w, http.StatusTooManyRequests, err.Error())
		case errors.Is(err, blobs.ErrBad):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	mux.HandleFunc("POST /v1/groups/{groupId}/blobs", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if maxBytes <= 0 {
			maxBytes = blobs.DefaultMaxBytes
		}
		q := r.URL.Query()
		b, err := bs.Put(r.Context(), a, q.Get("purpose"), q.Get("name"), http.MaxBytesReader(w, r.Body, maxBytes+4096))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiBlob(b))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/blobs/{blobId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		b, rc, err := bs.Open(r.Context(), a, r.PathValue("blobId"))
		if err != nil {
			fail(w, err)
			return
		}
		defer rc.Close()
		h := w.Header()
		h.Set("Content-Type", b.ContentType)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		h.Set("Cache-Control", "private, no-store")
		h.Set("Content-Length", strconv.FormatInt(b.Size, 10))
		disp := "attachment"
		if blobs.Inline(b.ContentType) {
			disp = "inline"
		}
		h.Set("Content-Disposition", disp+"; filename="+strconv.Quote(safeFilename(b.Name)))
		w.WriteHeader(http.StatusOK)
		// The bytes are checked as they stream; if they turn out damaged the
		// response is cut short, so a client never mistakes it for the whole file.
		if _, err := io.Copy(w, rc); err != nil {
			panic(http.ErrAbortHandler)
		}
	}))
	mux.HandleFunc("DELETE /v1/groups/{groupId}/blobs/{blobId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := bs.Forget(r.Context(), a, r.PathValue("blobId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}

// safeFilename keeps a display name usable in a header: no quotes, slashes or
// control characters, and a plain fallback.
func safeFilename(n string) string {
	var b strings.Builder
	for _, r := range n {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\\' || r == '/' || r > 0x7e {
			continue
		}
		b.WriteRune(r)
	}
	if b.Len() == 0 {
		return "file"
	}
	return b.String()
}
