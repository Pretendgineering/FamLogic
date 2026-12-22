package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/albums"
	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// AlbumService is the album store the routes need.
type AlbumService interface {
	CreateAlbum(ctx context.Context, a records.Actor, in albums.AlbumInput) (albums.Album, error)
	Albums(ctx context.Context, a records.Actor) ([]albums.Album, error)
	DeleteAlbum(ctx context.Context, a records.Actor, id string) error
	AddPhoto(ctx context.Context, a records.Actor, in albums.PhotoInput) (albums.Photo, error)
	Photos(ctx context.Context, a records.Actor, albumID string) ([]albums.Photo, error)
	DeletePhoto(ctx context.Context, a records.Actor, id string) error
	Can(ctx context.Context, a records.Actor) (shared, private bool, err error)
}

func apiAlbum(x albums.Album) Album {
	aud := CalendarAudience{Kind: CalendarAudienceKind(x.Audience.Kind)}
	if len(x.Audience.IDs) > 0 {
		ids := x.Audience.IDs
		aud.Ids = &ids
	}
	return Album{Id: x.ID, Revision: x.Revision, Name: x.Name, Owner: x.Owner, Private: x.Private, Audience: aud, Photos: x.Photos, CanAdd: x.CanAdd, CanRemove: x.CanRemove}
}

func apiAlbumPhoto(p albums.Photo) AlbumPhoto {
	return AlbumPhoto{Id: p.ID, Revision: p.Revision, AlbumId: p.AlbumID, FileId: p.BlobID, Caption: p.Caption, Taken: p.Taken, Added: p.Added, CanRemove: p.CanRemove}
}

func albumRoutes(mux *http.ServeMux, id Identity, gs Groups, as AlbumService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, albums.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such album or photo")
		case errors.Is(err, albums.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.As(err, &res), errors.Is(err, albums.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved), errors.Is(err, blobs.ErrNotPending):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	route := func(pattern string, write bool, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, write)
			if !ok {
				return
			}
			h(w, r, a)
		}))
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	const g = "/v1/groups/{groupId}"
	route("GET "+g+"/albums", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := as.Albums(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		shared, private, err := as.Can(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := AlbumList{Albums: make([]Album, 0, len(list)), CanMakeShared: shared, CanMakePrivate: private}
		for _, x := range list {
			out.Albums = append(out.Albums, apiAlbum(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g+"/albums", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateAlbumRequest
		if !decode(w, r, &in) {
			return
		}
		var aud *policy.Audience
		if in.Audience != nil {
			x := policy.Audience{Kind: string(in.Audience.Kind)}
			if in.Audience.Ids != nil {
				x.IDs = *in.Audience.Ids
			}
			aud = &x
		}
		x, err := as.CreateAlbum(r.Context(), a, albums.AlbumInput{Name: in.Name, Audience: aud, ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiAlbum(x))
	})
	route("DELETE "+g+"/albums/{albumId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := as.DeleteAlbum(r.Context(), a, r.PathValue("albumId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+g+"/albums/{albumId}/photos", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := as.Photos(r.Context(), a, r.PathValue("albumId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := AlbumPhotoList{Photos: make([]AlbumPhoto, 0, len(list))}
		for _, p := range list {
			out.Photos = append(out.Photos, apiAlbumPhoto(p))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g+"/albums/{albumId}/photos", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddAlbumPhotoRequest
		if !decode(w, r, &in) {
			return
		}
		pi := albums.PhotoInput{AlbumID: r.PathValue("albumId"), BlobID: in.FileId, ChangeID: in.ChangeId}
		if in.Caption != nil {
			pi.Caption = *in.Caption
		}
		if in.Taken != nil {
			pi.Taken = *in.Taken
		}
		p, err := as.AddPhoto(r.Context(), a, pi)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiAlbumPhoto(p))
	})
	route("DELETE "+g+"/album-photos/{photoId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := as.DeletePhoto(r.Context(), a, r.PathValue("photoId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// screenAlbums is what a paired screen may read from the albums.
type screenAlbums interface {
	ScreenAlbums(ctx context.Context, groupID string, ids []string) ([]albums.Album, error)
	ScreenPhotos(ctx context.Context, groupID string, ids []string) ([]albums.Photo, error)
	ScreenPhotoFile(ctx context.Context, groupID string, ids []string, blobID string) (blobs.Blob, io.ReadCloser, error)
}

func serveScreenPicture(w http.ResponseWriter, b blobs.Blob, rc io.ReadCloser) {
	defer rc.Close()
	h := w.Header()
	h.Set("Content-Type", b.ContentType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Length", strconv.FormatInt(b.Size, 10))
	h.Set("Content-Disposition", "inline")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, rc); err != nil {
		panic(http.ErrAbortHandler)
	}
}
