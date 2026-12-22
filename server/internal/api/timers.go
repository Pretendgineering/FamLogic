package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/timers"
)

// TimerService is the timers and stopwatches the routes use.
type TimerService interface {
	Create(ctx context.Context, a records.Actor, in timers.Input) (timers.Timer, error)
	List(ctx context.Context, a records.Actor) ([]timers.Timer, error)
	Get(ctx context.Context, a records.Actor, id string) (timers.Timer, error)
	Act(ctx context.Context, a records.Actor, id, action string) (timers.Timer, error)
	Lap(ctx context.Context, a records.Actor, id string) (timers.Timer, error)
	SaveResult(ctx context.Context, a records.Actor, id, note string) (timers.Result, error)
	Results(ctx context.Context, a records.Actor, id string) ([]timers.Result, error)
	Share(ctx context.Context, a records.Actor, id, member, level string) error
	Presets(ctx context.Context, a records.Actor) ([]timers.Preset, error)
	SavePreset(ctx context.Context, a records.Actor, name string, secs int, sound string) (timers.Preset, error)
	DeletePreset(ctx context.Context, a records.Actor, id string) error
}

func apiLaps(l []timers.Lap) []TimerLap {
	out := make([]TimerLap, 0, len(l))
	for _, x := range l {
		out = append(out, TimerLap{N: x.N, AtMs: x.AtMs, SplitMs: x.SplitMs})
	}
	return out
}

func apiTimer(t timers.Timer) Timer {
	out := Timer{Id: t.ID, OwnerId: t.OwnerID, Name: t.Name, Kind: TimerKind(t.Kind), Audience: TimerAudience(t.Audience), DurationSecs: t.DurationSecs, Sound: optional(t.Sound),
		State: TimerState(t.State), StartedAt: optional(t.StartedAt), EndsAt: optional(t.EndsAt), RemainingSecs: t.RemainingSecs, ElapsedMs: t.ElapsedMs, Targets: t.Targets,
		SourceRef: optional(t.SourceRef), NextId: optional(t.NextID), FinishedAt: optional(t.FinishedAt), Can: []TimerCan{}}
	for _, c := range t.Can {
		out.Can = append(out.Can, TimerCan(c))
	}
	if len(t.Laps) > 0 {
		l := apiLaps(t.Laps)
		out.Laps = &l
	}
	return out
}

func timerRoutes(mux *http.ServeMux, id Identity, gs Groups, ts TimerService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, timers.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such timer")
		case errors.Is(err, timers.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, timers.ErrOff), errors.Is(err, timers.ErrState):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, timers.ErrBad), errors.Is(err, records.ErrBadInput):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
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
	one := func(w http.ResponseWriter, status int, t timers.Timer, err error) {
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, status, apiTimer(t))
	}
	base := "/v1/groups/{groupId}/timers"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ts.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := TimerList{Timers: make([]Timer, 0, len(list))}
		for _, t := range list {
			out.Timers = append(out.Timers, apiTimer(t))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateTimerRequest
		if !decode(w, r, &in) {
			return
		}
		x := timers.Input{Name: in.Name, Kind: string(in.Kind)}
		if in.DurationSecs != nil {
			x.DurationSecs = *in.DurationSecs
		}
		if in.Shared != nil {
			x.Shared = *in.Shared
		}
		if in.Sound != nil {
			x.Sound = *in.Sound
		}
		if in.Targets != nil {
			x.Targets = *in.Targets
		}
		if in.SourceRef != nil {
			x.SourceRef = *in.SourceRef
		}
		if in.NextId != nil {
			x.NextID = *in.NextId
		}
		t, err := ts.Create(r.Context(), a, x)
		one(w, http.StatusCreated, t, err)
	})
	route("GET "+base+"/presets", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ts.Presets(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := TimerPresetList{Presets: make([]TimerPreset, 0, len(list))}
		for _, p := range list {
			out.Presets = append(out.Presets, TimerPreset{Id: p.ID, Name: p.Name, DurationSecs: p.DurationSecs, Sound: optional(p.Sound)})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/presets", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SaveTimerPresetRequest
		if !decode(w, r, &in) {
			return
		}
		sound := ""
		if in.Sound != nil {
			sound = *in.Sound
		}
		p, err := ts.SavePreset(r.Context(), a, in.Name, in.DurationSecs, sound)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, TimerPreset{Id: p.ID, Name: p.Name, DurationSecs: p.DurationSecs, Sound: optional(p.Sound)})
	})
	route("DELETE "+base+"/presets/{presetId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ts.DeletePreset(r.Context(), a, r.PathValue("presetId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/{timerId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		t, err := ts.Get(r.Context(), a, r.PathValue("timerId"))
		one(w, http.StatusOK, t, err)
	})
	route("POST "+base+"/{timerId}/actions/{action}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		t, err := ts.Act(r.Context(), a, r.PathValue("timerId"), r.PathValue("action"))
		one(w, http.StatusOK, t, err)
	})
	route("POST "+base+"/{timerId}/laps", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		t, err := ts.Lap(r.Context(), a, r.PathValue("timerId"))
		one(w, http.StatusOK, t, err)
	})
	route("GET "+base+"/{timerId}/results", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ts.Results(r.Context(), a, r.PathValue("timerId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := TimerResultList{Results: make([]TimerResult, 0, len(list))}
		for _, x := range list {
			out.Results = append(out.Results, TimerResult{Id: x.ID, TimerId: x.TimerID, Note: optional(x.Note), TotalMs: x.TotalMs, SavedAt: x.SavedAt, Laps: apiLaps(x.Laps)})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/{timerId}/results", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SaveTimerResultRequest
		if r.ContentLength != 0 && !decode(w, r, &in) {
			return
		}
		note := ""
		if in.Note != nil {
			note = *in.Note
		}
		x, err := ts.SaveResult(r.Context(), a, r.PathValue("timerId"), note)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, TimerResult{Id: x.ID, TimerId: x.TimerID, Note: optional(x.Note), TotalMs: x.TotalMs, SavedAt: x.SavedAt, Laps: apiLaps(x.Laps)})
	})
	route("PUT "+base+"/{timerId}/shares/{memberId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ShareTimerRequest
		if !decode(w, r, &in) {
			return
		}
		level := string(in.Level)
		if level == "none" {
			level = ""
		}
		if err := ts.Share(r.Context(), a, r.PathValue("timerId"), r.PathValue("memberId"), level); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
