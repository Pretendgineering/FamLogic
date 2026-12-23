package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/wakeclock"
)

// WakeClockService is the Wake Up Clock the routes use.
type WakeClockService interface {
	Save(ctx context.Context, a records.Actor, in wakeclock.Input) (wakeclock.Schedule, error)
	Get(ctx context.Context, a records.Actor, id string) (wakeclock.Schedule, error)
	List(ctx context.Context, a records.Actor) ([]wakeclock.Schedule, error)
	Retire(ctx context.Context, a records.Actor, id string) error
	Override(ctx context.Context, a records.Actor, id, day string, d wakeclock.Day) (wakeclock.Schedule, error)
	Now(ctx context.Context, a records.Actor, id string) (wakeclock.State, error)
}

func apiWakeDay(d wakeclock.Day) WakeDay {
	return WakeDay{Nearly: d.Nearly, Wake: d.Wake, Bedtime: d.Bedtime}
}

func apiWake(s wakeclock.Schedule) WakeSchedule {
	out := WakeSchedule{Id: s.ID, SubjectId: s.SubjectID, Label: s.Label, Icon: s.Icon, Color: s.Color, HomeZone: s.HomeZone, TravelZone: optional(s.TravelZone), CanEdit: s.CanEdit, Days: map[string]WakeDay{}}
	for k, d := range s.Days {
		out.Days[strconv.Itoa(k)] = apiWakeDay(d)
	}
	if len(s.Exceptions) > 0 {
		ex := map[string]WakeDay{}
		for k, d := range s.Exceptions {
			ex[k] = apiWakeDay(d)
		}
		out.Exceptions = &ex
	}
	for _, m := range []struct {
		from map[string]wakeclock.Day
		to   **map[string]WakeDay
	}{{s.KindDays, &out.KindDays}, {s.Resolved, &out.Resolved}} {
		if len(m.from) > 0 {
			x := map[string]WakeDay{}
			for k, d := range m.from {
				x[k] = apiWakeDay(d)
			}
			*m.to = &x
		}
	}
	return out
}

func wakeRoutes(mux *http.ServeMux, id Identity, gs Groups, ws WakeClockService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, wakeclock.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such clock")
		case errors.Is(err, wakeclock.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, wakeclock.ErrOff):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, wakeclock.ErrBad), errors.Is(err, records.ErrBadInput):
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
	input := func(w http.ResponseWriter, r *http.Request) (wakeclock.Input, bool) {
		var in SaveWakeScheduleRequest
		if !decode(w, r, &in) {
			return wakeclock.Input{}, false
		}
		x := wakeclock.Input{SubjectID: in.SubjectId, Label: in.Label, Icon: in.Icon, Color: in.Color, HomeZone: in.HomeZone, Days: map[int]wakeclock.Day{}}
		if in.TravelZone != nil {
			x.TravelZone = *in.TravelZone
		}
		for k, d := range in.Days {
			n, err := strconv.Atoi(k)
			if err != nil {
				writeError(w, http.StatusBadRequest, "days are keyed 0 for Monday to 6 for Sunday")
				return wakeclock.Input{}, false
			}
			x.Days[n] = wakeclock.Day{Nearly: d.Nearly, Wake: d.Wake, Bedtime: d.Bedtime}
		}
		if in.KindDays != nil {
			x.KindDays = map[string]wakeclock.Day{}
			for k, d := range *in.KindDays {
				x.KindDays[k] = wakeclock.Day{Nearly: d.Nearly, Wake: d.Wake, Bedtime: d.Bedtime}
			}
		}
		return x, true
	}
	base := "/v1/groups/{groupId}/wake-schedules"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ws.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := WakeScheduleList{Schedules: make([]WakeSchedule, 0, len(list))}
		for _, s := range list {
			out.Schedules = append(out.Schedules, apiWake(s))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, ok := input(w, r)
		if !ok {
			return
		}
		s, err := ws.Save(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiWake(s))
	})
	route("GET "+base+"/{scheduleId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		s, err := ws.Get(r.Context(), a, r.PathValue("scheduleId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiWake(s))
	})
	route("PUT "+base+"/{scheduleId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, ok := input(w, r)
		if !ok {
			return
		}
		x.ID = r.PathValue("scheduleId")
		s, err := ws.Save(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiWake(s))
	})
	route("DELETE "+base+"/{scheduleId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ws.Retire(r.Context(), a, r.PathValue("scheduleId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/{scheduleId}/now", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		st, err := ws.Now(r.Context(), a, r.PathValue("scheduleId"))
		if err != nil {
			fail(w, err)
			return
		}
		at, _ := time.Parse(time.RFC3339, st.ChangeAt)
		writeJSON(w, http.StatusOK, WakeState{ScheduleId: st.ScheduleID, Label: st.Label, Icon: st.Icon, Color: st.Color, State: WakeStateState(st.State), Symbol: WakeStateSymbol(st.Symbol), Words: st.Words, Zone: st.Zone, Minute: st.Minute, ChangeAt: at})
	})
	route("PUT "+base+"/{scheduleId}/exceptions/{day}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in WakeDay
		if !decode(w, r, &in) {
			return
		}
		s, err := ws.Override(r.Context(), a, r.PathValue("scheduleId"), r.PathValue("day"), wakeclock.Day{Nearly: in.Nearly, Wake: in.Wake, Bedtime: in.Bedtime})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiWake(s))
	})
}
