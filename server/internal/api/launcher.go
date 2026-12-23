package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/launcher"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// LauncherService is the Launcher rules the routes use.
type LauncherService interface {
	SaveDevice(ctx context.Context, a records.Actor, in launcher.DeviceInput) (launcher.Device, error)
	GetDevice(ctx context.Context, a records.Actor, id string) (launcher.Device, error)
	ListDevices(ctx context.Context, a records.Actor) ([]launcher.Device, error)
	RetireDevice(ctx context.Context, a records.Actor, id string) error
	GetPolicy(ctx context.Context, a records.Actor, deviceID string) (launcher.PolicyView, error)
	SavePolicy(ctx context.Context, a records.Actor, deviceID string, version int64, p launcher.Policy) (launcher.PolicyView, error)
	GetCar(ctx context.Context, a records.Actor, deviceID string) (launcher.CarProfile, error)
	SaveCar(ctx context.Context, a records.Actor, deviceID string, in launcher.CarInput) (launcher.CarProfile, error)
	Evaluate(ctx context.Context, a records.Actor, deviceID string, apps []string, usage launcher.Usage) (launcher.Evaluation, error)
	Grant(ctx context.Context, a records.Actor, deviceID string, in launcher.GrantInput) (launcher.Grant, error)
	Revoke(ctx context.Context, a records.Actor, deviceID, app string) error
	Ask(ctx context.Context, a records.Actor, deviceID, kind, app, label string, minutes int, note string) (launcher.Request, error)
	Requests(ctx context.Context, a records.Actor, openOnly bool) ([]launcher.Request, error)
	Decide(ctx context.Context, a records.Actor, requestID string, approve bool) error
}

// viaJSON copies one value into another through JSON. The launcher types and the
// contract types share their field names on purpose, so this stays one line per call.
func viaJSON[T any](from any) T {
	var out T
	b, _ := json.Marshal(from)
	_ = json.Unmarshal(b, &out)
	return out
}

func apiLauncherFacts(f launcher.Facts) LauncherFacts {
	out := LauncherFacts{TimelineKnown: f.TimelineKnown, RespsKnown: f.RespsKnown, Resps: []LauncherResp{}, Wake: optional(f.Wake)}
	if f.Block != nil {
		out.BlockLabel = &f.Block.Label
	}
	for _, r := range f.Resps {
		out.Resps = append(out.Resps, LauncherResp{Kind: r.Kind, Id: r.ID, Title: r.Title, Done: r.Done})
	}
	return out
}

func launcherRoutes(mux *http.ServeMux, id Identity, gs Groups, ls LauncherService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, launcher.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such device or request")
		case errors.Is(err, launcher.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, launcher.ErrConflict), errors.Is(err, launcher.ErrOff):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, launcher.ErrBad), errors.Is(err, records.ErrBadInput):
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
	deviceIn := func(w http.ResponseWriter, r *http.Request) (launcher.DeviceInput, bool) {
		var in SaveLauncherDeviceRequest
		if !decode(w, r, &in) {
			return launcher.DeviceInput{}, false
		}
		x := launcher.DeviceInput{Name: in.Name, Mode: in.Mode, Managed: in.Managed, Zone: in.Zone, Level: in.Level}
		if in.SubjectId != nil {
			x.SubjectID = *in.SubjectId
		}
		return x, true
	}
	b := "/v1/groups/{groupId}/launcher"
	route("GET "+b+"/devices", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ls.ListDevices(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, LauncherDeviceList{Devices: viaJSON[[]LauncherDevice](list)})
	})
	route("POST "+b+"/devices", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, ok := deviceIn(w, r)
		if !ok {
			return
		}
		d, err := ls.SaveDevice(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, viaJSON[LauncherDevice](d))
	})
	route("GET "+b+"/devices/{deviceId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		d, err := ls.GetDevice(r.Context(), a, r.PathValue("deviceId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, viaJSON[LauncherDevice](d))
	})
	route("PUT "+b+"/devices/{deviceId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, ok := deviceIn(w, r)
		if !ok {
			return
		}
		x.ID = r.PathValue("deviceId")
		d, err := ls.SaveDevice(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, viaJSON[LauncherDevice](d))
	})
	route("DELETE "+b+"/devices/{deviceId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ls.RetireDevice(r.Context(), a, r.PathValue("deviceId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+b+"/devices/{deviceId}/policy", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		v, err := ls.GetPolicy(r.Context(), a, r.PathValue("deviceId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, viaJSON[LauncherPolicyView](v))
	})
	route("PUT "+b+"/devices/{deviceId}/policy", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SaveLauncherPolicyRequest
		if !decode(w, r, &in) {
			return
		}
		v, err := ls.SavePolicy(r.Context(), a, r.PathValue("deviceId"), in.Version, viaJSON[launcher.Policy](in.Policy))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, viaJSON[LauncherPolicyView](v))
	})
	route("GET "+b+"/devices/{deviceId}/car", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		v, err := ls.GetCar(r.Context(), a, r.PathValue("deviceId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, viaJSON[LauncherCarProfile](v))
	})
	route("PUT "+b+"/devices/{deviceId}/car", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SaveLauncherCarProfileRequest
		if !decode(w, r, &in) {
			return
		}
		v, err := ls.SaveCar(r.Context(), a, r.PathValue("deviceId"), launcher.CarInput{VehicleID: derefString(in.VehicleId), Drivers: in.Drivers, OpenWhileDriving: in.OpenWhileDriving})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, viaJSON[LauncherCarProfile](v))
	})
	route("POST "+b+"/devices/{deviceId}/evaluate", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LauncherEvaluateRequest
		if !decode(w, r, &in) {
			return
		}
		var usage launcher.Usage
		if in.Usage != nil {
			usage = launcher.Usage(*in.Usage)
		}
		ev, err := ls.Evaluate(r.Context(), a, r.PathValue("deviceId"), in.Apps, usage)
		if err != nil {
			fail(w, err)
			return
		}
		out := LauncherEvaluation{
			Device: viaJSON[LauncherDevice](ev.Device), Policy: viaJSON[LauncherPolicyView](ev.Policy), Facts: apiLauncherFacts(ev.Facts),
			Grants: viaJSON[[]LauncherGrant](ev.Grants), Global: viaJSON[LauncherGlobal](ev.Global), Decisions: viaJSON[[]LauncherDecision](ev.Decisions),
			UsedTotal: ev.UsedTotal, Used: ev.Used, Level: ev.Level,
		}
		out.At, _ = time.Parse(time.RFC3339, ev.At)
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+b+"/devices/{deviceId}/grants", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LauncherGrantRequest
		if !decode(w, r, &in) {
			return
		}
		x := launcher.GrantInput{Kind: in.Kind}
		if in.App != nil {
			x.App = *in.App
		}
		if in.Minutes != nil {
			x.Minutes = *in.Minutes
		}
		if in.ForMinutes != nil {
			x.ForMinutes = *in.ForMinutes
		}
		if in.Reason != nil {
			x.Reason = *in.Reason
		}
		g, err := ls.Grant(r.Context(), a, r.PathValue("deviceId"), x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, viaJSON[LauncherGrant](g))
	})
	route("DELETE "+b+"/devices/{deviceId}/grants", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ls.Revoke(r.Context(), a, r.PathValue("deviceId"), r.URL.Query().Get("app")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+b+"/devices/{deviceId}/requests", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AskLauncherRequest
		if !decode(w, r, &in) {
			return
		}
		var app, label, note string
		var minutes int
		if in.App != nil {
			app = *in.App
		}
		if in.Label != nil {
			label = *in.Label
		}
		if in.Note != nil {
			note = *in.Note
		}
		if in.Minutes != nil {
			minutes = *in.Minutes
		}
		q, err := ls.Ask(r.Context(), a, r.PathValue("deviceId"), in.Kind, app, label, minutes, note)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, viaJSON[LauncherRequest](q))
	})
	route("GET "+b+"/requests", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ls.Requests(r.Context(), a, r.URL.Query().Get("open") == "true")
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, LauncherRequestList{Requests: viaJSON[[]LauncherRequest](list)})
	})
	route("POST "+b+"/requests/{requestId}/answer", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AnswerLauncherRequest
		if !decode(w, r, &in) {
			return
		}
		if err := ls.Decide(r.Context(), a, r.PathValue("requestId"), in.Approve); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
