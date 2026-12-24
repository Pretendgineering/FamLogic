package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/routines"
)

// RoutineService is the routine bank and runs the routes use.
type RoutineService interface {
	Save(ctx context.Context, a records.Actor, in routines.Routine) (routines.Routine, error)
	Retire(ctx context.Context, a records.Actor, id string) error
	Get(ctx context.Context, a records.Actor, id string) (routines.Routine, error)
	List(ctx context.Context, a records.Actor, withRetired bool) ([]routines.Routine, error)
	Schedule(ctx context.Context, a records.Actor, from, to time.Time) ([]routines.Slot, error)
	Start(ctx context.Context, a records.Actor, routineID, member string, once bool) (routines.Run, error)
	Runs(ctx context.Context, a records.Actor, all, openOnly bool) ([]routines.Run, error)
	GetRun(ctx context.Context, a records.Actor, id string) (routines.Run, error)
	CompleteStep(ctx context.Context, a records.Actor, runID string, pos int) (routines.Run, error)
	UndoStep(ctx context.Context, a records.Actor, runID string, pos int) (routines.Run, error)
	End(ctx context.Context, a records.Actor, runID string) (routines.Run, error)
	RequestHelp(ctx context.Context, a records.Actor, runID string, pos int, kind string) (routines.Help, error)
	OpenHelp(ctx context.Context, a records.Actor) ([]routines.Help, error)
	AnswerHelp(ctx context.Context, a records.Actor, id string, extraSecs int) (routines.Help, error)
}

func apiRoutine(r routines.Routine) Routine {
	out := Routine{Id: r.ID, Title: r.Title, Emoji: optional(r.Emoji), Kind: RoutineKind(r.Kind), Members: r.Members, Start: optional(r.Start), Zone: optional(r.Zone),
		Rule: optional(r.Rule), EndsAfterMin: r.EndsAfterMin, EndWhenDone: r.EndWhenDone, Carryover: r.Carryover, Guided: r.Guided, Essential: &r.Essential, OnlyKinds: &r.OnlyKinds, ExceptKinds: &r.ExceptKinds, EndsOnLeaving: optional(r.EndsOnLeaving), StartsOnArriving: optional(r.StartsOnArriving), Retired: r.Retired, Steps: []RoutineStep{}}
	for _, st := range r.Steps {
		k := RoutineStepDurationKind(st.DurationKind)
		out.Steps = append(out.Steps, RoutineStep{Id: optional(st.ID), Text: st.Text, Picture: optional(st.Picture), DurationKind: &k, DurationSecs: &st.DurationSecs})
	}
	return out
}

func apiHelp(h routines.Help) RoutineHelp {
	var extra *int
	if h.ExtraSecs > 0 {
		extra = &h.ExtraSecs
	}
	return RoutineHelp{Id: h.ID, RunId: h.RunID, Position: h.Position, MemberId: h.MemberID, Kind: RoutineHelpKind(h.Kind), CreatedAt: h.CreatedAt,
		AnsweredBy: optional(h.AnsweredBy), AnsweredAt: optional(h.AnsweredAt), ExtraSecs: extra}
}

func apiRun(r routines.Run) RoutineRun {
	out := RoutineRun{Id: r.ID, RoutineId: r.RoutineID, MemberId: r.MemberID, Source: RoutineRunSource(r.Source), Title: r.Title, Emoji: optional(r.Emoji),
		StartedAt: r.StartedAt, EndsAt: optional(r.EndsAt), ClosedAt: optional(r.ClosedAt), Complete: r.Complete, Steps: []RoutineRunStep{}}
	if r.CloseReason != "" {
		c := RoutineRunCloseReason(r.CloseReason)
		out.CloseReason = &c
	}
	for _, st := range r.Steps {
		out.Steps = append(out.Steps, RoutineRunStep{Position: st.Position, Text: st.Text, Picture: optional(st.Picture), DurationKind: RoutineRunStepDurationKind(st.DurationKind),
			DurationSecs: st.DurationSecs, ExtraSecs: st.ExtraSecs, Carried: st.Carried, MissedBefore: st.MissedBefore, DoneAt: optional(st.DoneAt), DoneBy: optional(st.DoneBy)})
	}
	if len(r.Help) > 0 {
		hs := make([]RoutineHelp, 0, len(r.Help))
		for _, h := range r.Help {
			hs = append(hs, apiHelp(h))
		}
		out.Help = &hs
	}
	return out
}

func routineRoutes(mux *http.ServeMux, id Identity, gs Groups, rs RoutineService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, routines.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such routine, run or step")
		case errors.Is(err, routines.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, routines.ErrClosed):
			writeError(w, http.StatusConflict, err.Error())
		case errors.As(err, &res), errors.Is(err, routines.ErrBad), errors.Is(err, records.ErrBadInput):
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
	pos := func(w http.ResponseWriter, r *http.Request) (int, bool) {
		n, err := strconv.Atoi(r.PathValue("position"))
		if err != nil || n < 0 {
			writeError(w, http.StatusNotFound, "no such step")
			return 0, false
		}
		return n, true
	}
	run := func(w http.ResponseWriter, status int, r routines.Run, err error) {
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, status, apiRun(r))
	}
	input := func(w http.ResponseWriter, r *http.Request, id string) (routines.Routine, bool) {
		var in RoutineInput
		if !decode(w, r, &in) {
			return routines.Routine{}, false
		}
		out := routines.Routine{ID: id, Title: in.Title, Kind: string(in.Kind), EndWhenDone: true}
		if in.Emoji != nil {
			out.Emoji = *in.Emoji
		}
		if in.Members != nil {
			out.Members = *in.Members
		}
		if in.Start != nil {
			out.Start = *in.Start
		}
		if in.Zone != nil {
			out.Zone = *in.Zone
		}
		if in.Rule != nil {
			out.Rule = *in.Rule
		}
		if in.EndsAfterMin != nil {
			out.EndsAfterMin = *in.EndsAfterMin
		}
		if in.EndWhenDone != nil {
			out.EndWhenDone = *in.EndWhenDone
		}
		if in.Carryover != nil {
			out.Carryover = *in.Carryover
		}
		if in.Guided != nil {
			out.Guided = *in.Guided
		}
		if in.OnlyKinds != nil || in.ExceptKinds != nil {
			if in.OnlyKinds != nil {
				out.OnlyKinds = *in.OnlyKinds
			}
			if in.ExceptKinds != nil {
				out.ExceptKinds = *in.ExceptKinds
			}
		} else {
			out.KeepKinds = true
		}
		if in.Essential != nil {
			out.Essential = *in.Essential
		} else {
			out.KeepEssential = true
		}
		if in.EndsOnLeaving != nil {
			out.EndsOnLeaving = *in.EndsOnLeaving
		} else {
			out.KeepLeaving = true
		}
		if in.StartsOnArriving != nil {
			out.StartsOnArriving = *in.StartsOnArriving
		} else {
			out.KeepArriving = true
		}
		for _, st := range in.Steps {
			s := routines.Step{Text: st.Text}
			if st.Id != nil {
				s.ID = *st.Id
			}
			if st.Picture != nil {
				s.Picture = *st.Picture
			}
			if st.DurationKind != nil {
				s.DurationKind = string(*st.DurationKind)
			}
			if st.DurationSecs != nil {
				s.DurationSecs = *st.DurationSecs
			}
			out.Steps = append(out.Steps, s)
		}
		return out, true
	}
	base := "/v1/groups/{groupId}/routines"
	route("GET "+base+"/schedule", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		from, err1 := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
		to, err2 := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
		if err1 != nil || err2 != nil {
			writeError(w, http.StatusBadRequest, "from and to must look like 2026-12-25T00:00:00Z")
			return
		}
		list, err := rs.Schedule(r.Context(), a, from, to)
		if err != nil {
			fail(w, err)
			return
		}
		out := RoutineScheduleList{Entries: make([]RoutineScheduleEntry, 0, len(list))}
		for _, x := range list {
			members := x.Members
			if members == nil {
				members = []string{}
			}
			out.Entries = append(out.Entries, RoutineScheduleEntry{RoutineId: x.RoutineID, Title: x.Title, Emoji: x.Emoji, Members: members, Zone: x.Zone, Key: x.Key, Start: x.Start, End: x.End})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := rs.List(r.Context(), a, r.URL.Query().Get("retired") == "true")
		if err != nil {
			fail(w, err)
			return
		}
		out := RoutineList{Routines: make([]Routine, 0, len(list))}
		for _, x := range list {
			out.Routines = append(out.Routines, apiRoutine(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		in, ok := input(w, r, "")
		if !ok {
			return
		}
		got, err := rs.Save(r.Context(), a, in)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiRoutine(got))
	})
	route("GET "+base+"/{routineId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		got, err := rs.Get(r.Context(), a, r.PathValue("routineId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiRoutine(got))
	})
	route("PUT "+base+"/{routineId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		in, ok := input(w, r, r.PathValue("routineId"))
		if !ok {
			return
		}
		got, err := rs.Save(r.Context(), a, in)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiRoutine(got))
	})
	route("DELETE "+base+"/{routineId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := rs.Retire(r.Context(), a, r.PathValue("routineId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+base+"/{routineId}/start", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in StartRoutineRequest
		if r.ContentLength != 0 && !decode(w, r, &in) {
			return
		}
		member, once := "", false
		if in.MemberId != nil {
			member = *in.MemberId
		}
		if in.Once != nil {
			once = *in.Once
		}
		got, err := rs.Start(r.Context(), a, r.PathValue("routineId"), member, once)
		run(w, http.StatusCreated, got, err)
	})
	route("GET "+base+"/runs", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := rs.Runs(r.Context(), a, r.URL.Query().Get("all") == "true", r.URL.Query().Get("open") == "true")
		if err != nil {
			fail(w, err)
			return
		}
		out := RoutineRunList{Runs: make([]RoutineRun, 0, len(list))}
		for _, x := range list {
			out.Runs = append(out.Runs, apiRun(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base+"/runs/{runId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		got, err := rs.GetRun(r.Context(), a, r.PathValue("runId"))
		run(w, http.StatusOK, got, err)
	})
	route("POST "+base+"/runs/{runId}/steps/{position}/complete", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		n, ok := pos(w, r)
		if !ok {
			return
		}
		got, err := rs.CompleteStep(r.Context(), a, r.PathValue("runId"), n)
		run(w, http.StatusOK, got, err)
	})
	route("POST "+base+"/runs/{runId}/steps/{position}/undo", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		n, ok := pos(w, r)
		if !ok {
			return
		}
		got, err := rs.UndoStep(r.Context(), a, r.PathValue("runId"), n)
		run(w, http.StatusOK, got, err)
	})
	route("POST "+base+"/runs/{runId}/end", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		got, err := rs.End(r.Context(), a, r.PathValue("runId"))
		run(w, http.StatusOK, got, err)
	})
	route("POST "+base+"/runs/{runId}/steps/{position}/help", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		n, ok := pos(w, r)
		if !ok {
			return
		}
		var in RoutineHelpRequest
		if !decode(w, r, &in) {
			return
		}
		h, err := rs.RequestHelp(r.Context(), a, r.PathValue("runId"), n, string(in.Kind))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiHelp(h))
	})
	route("GET "+base+"/help", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := rs.OpenHelp(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := RoutineHelpList{Help: make([]RoutineHelp, 0, len(list))}
		for _, h := range list {
			out.Help = append(out.Help, apiHelp(h))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/help/{helpId}/answer", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AnswerRoutineHelpRequest
		if r.ContentLength != 0 && !decode(w, r, &in) {
			return
		}
		extra := 0
		if in.ExtraSecs != nil {
			extra = *in.ExtraSecs
		}
		h, err := rs.AnswerHelp(r.Context(), a, r.PathValue("helpId"), extra)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiHelp(h))
	})
}
