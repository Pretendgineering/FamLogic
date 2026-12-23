package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/timelines"
)

// TimelineService is the timelines the routes use.
type TimelineService interface {
	Save(ctx context.Context, a records.Actor, in timelines.Input) (timelines.Timeline, error)
	Get(ctx context.Context, a records.Actor, id string) (timelines.Timeline, error)
	List(ctx context.Context, a records.Actor) ([]timelines.Timeline, error)
	Retire(ctx context.Context, a records.Actor, id string) error
	Assign(ctx context.Context, a records.Actor, id, subject string, weekdays []int) error
	Assignments(ctx context.Context, a records.Actor, id string) (map[string][]int, error)
	AssignKinds(ctx context.Context, a records.Actor, id, subject string, kinds []string) error
	KindAssignments(ctx context.Context, a records.Actor, id string) (map[string][]string, error)
	Now(ctx context.Context, a records.Actor, subject string, at time.Time) (timelines.NowView, error)
}

func apiBlock(b timelines.Block) TimelineBlock {
	return TimelineBlock{Start: b.Start, End: b.End, Label: b.Label, Emoji: optional(b.Emoji), Color: optional(b.Color), RoutineId: optional(b.RoutineID)}
}

func apiBlocks(bs []timelines.Block) []TimelineBlock {
	out := make([]TimelineBlock, 0, len(bs))
	for _, b := range bs {
		out = append(out, apiBlock(b))
	}
	return out
}

func apiTimeline(t timelines.Timeline) Timeline {
	out := Timeline{Id: t.ID, OwnerId: t.OwnerID, Name: t.Name, Zone: t.Zone, Audience: TimelineAudience(t.Audience), Rev: t.Rev, Blocks: apiBlocks(t.Blocks), CanEdit: t.CanEdit}
	if t.NextFrom != "" {
		if at, err := time.Parse(time.RFC3339, t.NextFrom); err == nil {
			nb := apiBlocks(t.NextBlocks)
			out.NextBlocks, out.NextFrom = &nb, &at
		}
	}
	return out
}

func timelineRoutes(mux *http.ServeMux, id Identity, gs Groups, ts TimelineService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, timelines.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such timeline")
		case errors.Is(err, timelines.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, timelines.ErrOff):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, timelines.ErrBad), errors.Is(err, records.ErrBadInput):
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
	input := func(w http.ResponseWriter, r *http.Request) (timelines.Input, bool) {
		var in SaveTimelineRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return timelines.Input{}, false
		}
		x := timelines.Input{Name: in.Name, Zone: in.Zone}
		if in.Shared != nil {
			x.Shared = *in.Shared
		}
		if in.ApplyNow != nil {
			x.ApplyNow = *in.ApplyNow
		}
		for _, b := range in.Blocks {
			nb := timelines.Block{Start: b.Start, End: b.End, Label: b.Label}
			if b.Emoji != nil {
				nb.Emoji = *b.Emoji
			}
			if b.Color != nil {
				nb.Color = *b.Color
			}
			if b.RoutineId != nil {
				nb.RoutineID = *b.RoutineId
			}
			x.Blocks = append(x.Blocks, nb)
		}
		return x, true
	}
	base := "/v1/groups/{groupId}/timelines"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ts.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := TimelineList{Timelines: make([]Timeline, 0, len(list))}
		for _, t := range list {
			out.Timelines = append(out.Timelines, apiTimeline(t))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, ok := input(w, r)
		if !ok {
			return
		}
		t, err := ts.Save(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiTimeline(t))
	})
	route("GET "+base+"/now", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		v, err := ts.Now(r.Context(), a, r.URL.Query().Get("subject"), time.Now())
		if err != nil {
			fail(w, err)
			return
		}
		out := TimelineNow{Minute: v.Minute, Zone: v.Zone, TimelineId: optional(v.TimelineID), Name: optional(v.Name)}
		if v.Current != nil {
			b := apiBlock(*v.Current)
			out.Current = &b
		}
		if v.Next != nil {
			b := apiBlock(*v.Next)
			out.Next = &b
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base+"/{timelineId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		t, err := ts.Get(r.Context(), a, r.PathValue("timelineId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTimeline(t))
	})
	route("PUT "+base+"/{timelineId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, ok := input(w, r)
		if !ok {
			return
		}
		x.ID = r.PathValue("timelineId")
		t, err := ts.Save(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTimeline(t))
	})
	route("DELETE "+base+"/{timelineId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ts.Retire(r.Context(), a, r.PathValue("timelineId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/{timelineId}/assignments", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		m, err := ts.Assignments(r.Context(), a, r.PathValue("timelineId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, TimelineAssignments{Assignments: m})
	})
	route("PUT "+base+"/{timelineId}/assignments/{subject}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SetTimelineAssignmentRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		if err := ts.Assign(r.Context(), a, r.PathValue("timelineId"), r.PathValue("subject"), in.Weekdays); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/{timelineId}/kind-assignments", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		m, err := ts.KindAssignments(r.Context(), a, r.PathValue("timelineId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, TimelineKindAssignments{Assignments: m})
	})
	route("PUT "+base+"/{timelineId}/kind-assignments/{subject}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SetTimelineKindAssignmentRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		if err := ts.AssignKinds(r.Context(), a, r.PathValue("timelineId"), r.PathValue("subject"), in.Kinds); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
