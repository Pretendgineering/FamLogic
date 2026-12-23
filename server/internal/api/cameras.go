package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/cameras"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// CameraService is the camera registry the routes need.
type CameraService interface {
	Add(ctx context.Context, a records.Actor, in cameras.Input) (cameras.Camera, error)
	List(ctx context.Context, a records.Actor) ([]cameras.Camera, error)
	Delete(ctx context.Context, a records.Actor, id string) error
	Viewers(ctx context.Context, a records.Actor, id string) ([]cameras.Viewer, error)
	Grant(ctx context.Context, a records.Actor, id, membershipID string) error
	Revoke(ctx context.Context, a records.Actor, id, membershipID string) error
	Snapshot(ctx context.Context, a records.Actor, id string) (cameras.Snapshot, error)
	DisplayGrants(ctx context.Context, a records.Actor, id string) ([]string, error)
	GrantDisplay(ctx context.Context, a records.Actor, id, displayID string) error
	RevokeDisplay(ctx context.Context, a records.Actor, id, displayID string) error
}

// CameraAlertService is camera alerts from Frigate. A camera service that has it gets these routes too.
type CameraAlertService interface {
	SetFrigate(ctx context.Context, a records.Actor, in cameras.FrigateInput) (cameras.FrigateInfo, error)
	Frigate(ctx context.Context, a records.Actor) (cameras.FrigateInfo, error)
	RemoveFrigate(ctx context.Context, a records.Actor) error
	MapCamera(ctx context.Context, a records.Actor, cameraID, frigateName string) error
	AlertPrefs(ctx context.Context, a records.Actor) (cameras.AlertPrefs, error)
	SetAlertPrefs(ctx context.Context, a records.Actor, p cameras.AlertPrefs) (cameras.AlertPrefs, error)
}

func apiFrigate(i cameras.FrigateInfo) CameraFrigate {
	out := CameraFrigate{Connected: i.Connected, Matches: make([]FrigateMatch, 0, len(i.Mappings))}
	if i.Connected {
		h := i.Host
		out.Host = &h
		out.Status = ptrOf(CameraFrigateStatus(i.Status))
		out.CheckedAt = i.CheckedAt
	}
	for _, m := range i.Mappings {
		out.Matches = append(out.Matches, FrigateMatch{CameraId: m.CameraID, FrigateName: m.FrigateName})
	}
	return out
}

func ptrOf[T any](v T) *T { return &v }

func apiCamera(c cameras.Camera) Camera {
	out := Camera{Id: c.ID, Name: c.Name, Created: c.Created, CanView: c.CanView, Status: CameraStatus(c.Status), CheckedAt: c.CheckedAt}
	if c.Host != "" {
		h := c.Host
		out.Host = &h
	}
	return out
}

// cameraFail answers a camera error. Every answer is generic on purpose: nothing a camera or the
// network said, and no address or login, is ever passed on.
func cameraFail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, cameras.ErrNotAllowed):
		writeError(w, http.StatusForbidden, "you cannot do that here")
	case errors.Is(err, cameras.ErrNotFound):
		writeError(w, http.StatusNotFound, "no such camera")
	case errors.Is(err, cameras.ErrHostNotListed):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, cameras.ErrFrigateOff):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, cameras.ErrBad):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, cameras.ErrTooSoon):
		writeError(w, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, cameras.ErrUnreachable):
		writeError(w, http.StatusBadGateway, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "something went wrong")
	}
}

func cameraRoutes(mux *http.ServeMux, id Identity, gs Groups, cs CameraService) {
	resolve := groupActor(gs)
	fail := cameraFail
	route := func(pattern string, write bool, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, write)
			if !ok {
				return
			}
			h(w, r, a)
		}))
	}
	const g = "/v1/groups/{groupId}/cameras"
	route("GET "+g, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := CameraList{Cameras: make([]Camera, 0, len(list))}
		for _, c := range list {
			out.Cameras = append(out.Cameras, apiCamera(c))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddCameraRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		input := cameras.Input{Name: in.Name, SnapshotURL: in.SnapshotUrl}
		if in.Username != nil {
			input.Username = *in.Username
		}
		if in.Password != nil {
			input.Password = *in.Password
		}
		c, err := cs.Add(r.Context(), a, input)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiCamera(c))
	})
	if al, ok := cs.(CameraAlertService); ok {
		route("GET "+g+"/frigate", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			info, err := al.Frigate(r.Context(), a)
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, apiFrigate(info))
		})
		route("PUT "+g+"/frigate", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in SetFrigateRequest
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
				writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
				return
			}
			input := cameras.FrigateInput{Address: in.Address}
			if in.Username != nil {
				input.Username = *in.Username
			}
			if in.Password != nil {
				input.Password = *in.Password
			}
			info, err := al.SetFrigate(r.Context(), a, input)
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, apiFrigate(info))
		})
		route("DELETE "+g+"/frigate", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			if err := al.RemoveFrigate(r.Context(), a); err != nil {
				fail(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		route("PUT "+g+"/{cameraId}/frigate", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in MatchFrigateRequest
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
				writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
				return
			}
			if err := al.MapCamera(r.Context(), a, r.PathValue("cameraId"), in.Name); err != nil {
				fail(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		alerts := func(w http.ResponseWriter, p cameras.AlertPrefs) {
			writeJSON(w, http.StatusOK, CameraAlertPrefs{Enabled: p.Enabled, Labels: append([]string{}, p.Labels...)})
		}
		route("GET "+g+"/alerts", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			p, err := al.AlertPrefs(r.Context(), a)
			if err != nil {
				fail(w, err)
				return
			}
			alerts(w, p)
		})
		route("PUT "+g+"/alerts", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in CameraAlertPrefs
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
				writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
				return
			}
			p, err := al.SetAlertPrefs(r.Context(), a, cameras.AlertPrefs{Enabled: in.Enabled, Labels: in.Labels})
			if err != nil {
				fail(w, err)
				return
			}
			alerts(w, p)
		})
	}
	route("DELETE "+g+"/{cameraId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.Delete(r.Context(), a, r.PathValue("cameraId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+g+"/{cameraId}/viewers", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.Viewers(r.Context(), a, r.PathValue("cameraId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := CameraViewerList{Viewers: make([]CameraViewer, 0, len(list))}
		for _, v := range list {
			out.Viewers = append(out.Viewers, CameraViewer{MembershipId: v.MembershipID, GrantedAt: v.GrantedAt})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("PUT "+g+"/{cameraId}/viewers/{membershipId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.Grant(r.Context(), a, r.PathValue("cameraId"), r.PathValue("membershipId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("DELETE "+g+"/{cameraId}/viewers/{membershipId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.Revoke(r.Context(), a, r.PathValue("cameraId"), r.PathValue("membershipId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+g+"/{cameraId}/displays", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.DisplayGrants(r.Context(), a, r.PathValue("cameraId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, CameraDisplayList{DisplayIds: list})
	})
	route("PUT "+g+"/{cameraId}/displays/{displayId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.GrantDisplay(r.Context(), a, r.PathValue("cameraId"), r.PathValue("displayId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("DELETE "+g+"/{cameraId}/displays/{displayId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.RevokeDisplay(r.Context(), a, r.PathValue("cameraId"), r.PathValue("displayId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+g+"/{cameraId}/snapshot", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		snap, err := cs.Snapshot(r.Context(), a, r.PathValue("cameraId"))
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", snap.ContentType)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(snap.Data)
	})
}
