package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/progress"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// ProgressService is the Progress Tracker the routes use.
type ProgressService interface {
	Create(ctx context.Context, a records.Actor, in progress.Input) (progress.Tracker, error)
	List(ctx context.Context, a records.Actor) ([]progress.Tracker, error)
	Update(ctx context.Context, a records.Actor, id string, in progress.Input) (progress.Tracker, error)
	Archive(ctx context.Context, a records.Actor, id string) error
	AddEntry(ctx context.Context, a records.Actor, id, day string, value float64, note string) (progress.Tracker, error)
	RemoveEntry(ctx context.Context, a records.Actor, id, entryID string) (progress.Tracker, error)
}

func apiTracker(t progress.Tracker) Tracker {
	out := Tracker{Id: t.ID, OwnerId: t.OwnerID, Name: t.Name, Unit: t.Unit, Kind: TrackerKind(t.Kind), Target: t.Target, Direction: TrackerDirection(t.Direction),
		Deadline: optional(t.Deadline), Audience: TrackerAudience(t.Audience), CanAdd: t.CanAdd, CanEdit: t.CanEdit, Current: t.Current, Fraction: t.Fraction,
		Reached: t.Reached, Streak: t.Streak, Entries: make([]TrackerEntry, 0, len(t.Entries))}
	for _, e := range t.Entries {
		out.Entries = append(out.Entries, TrackerEntry{Id: e.ID, Day: e.Day, Value: e.Value, Note: optional(e.Note), By: e.By})
	}
	if len(t.SharedWith) > 0 {
		sw := make([]TrackerShare, 0, len(t.SharedWith))
		for _, w := range t.SharedWith {
			sw = append(sw, TrackerShare{Member: w.Member, CanAdd: w.CanAdd})
		}
		out.SharedWith = &sw
	}
	if t.Contribute != "" {
		c := TrackerContribute(t.Contribute)
		out.Contribute = &c
	}
	bd := t.Breakdown
	out.Breakdown = &bd
	if len(t.Milestones) > 0 {
		ms := make([]TrackerMilestoneRow, 0, len(t.Milestones))
		for _, m := range t.Milestones {
			ms = append(ms, TrackerMilestoneRow{Label: m.Label, At: m.At, Reached: m.Reached})
		}
		out.Milestones = &ms
	}
	if t.Routine != "" {
		rt := t.Routine
		out.Routine = &rt
	}
	if t.Chore != "" {
		ch := t.Chore
		out.Chore = &ch
	}
	if len(t.Contributions) > 0 {
		cs := make([]TrackerContribution, 0, len(t.Contributions))
		for _, c := range t.Contributions {
			cs = append(cs, TrackerContribution{Member: c.Member, Total: c.Total})
		}
		out.Contributions = &cs
	}
	return out
}

func trackerInput(r TrackerRequest) progress.Input {
	in := progress.Input{Name: r.Name, Kind: string(r.Kind), Target: r.Target}
	if r.Unit != nil {
		in.Unit = *r.Unit
	}
	if r.Direction != nil {
		in.Direction = string(*r.Direction)
	}
	if r.Deadline != nil {
		in.Deadline = *r.Deadline
	}
	in.Shared = r.Shared != nil && *r.Shared
	if r.SharedWith != nil {
		in.With = make([]progress.Share, 0, len(*r.SharedWith))
		for _, w := range *r.SharedWith {
			in.With = append(in.With, progress.Share{Member: w.Member, CanAdd: w.CanAdd})
		}
	}
	if r.Contribute != nil {
		in.Contribute = string(*r.Contribute)
	}
	in.Breakdown = r.Breakdown
	in.Routine = r.Routine
	in.Chore = r.Chore
	if r.Milestones != nil {
		in.Milestones = make([]progress.Milestone, 0, len(*r.Milestones))
		for _, m := range *r.Milestones {
			in.Milestones = append(in.Milestones, progress.Milestone{Label: m.Label, At: m.At})
		}
	}
	return in
}

func progressRoutes(mux *http.ServeMux, id Identity, gs Groups, ps ProgressService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, progress.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such tracker")
		case errors.Is(err, progress.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, progress.ErrOff):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, progress.ErrBad), errors.Is(err, records.ErrBadInput):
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
	one := func(w http.ResponseWriter, status int, t progress.Tracker, err error) {
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, status, apiTracker(t))
	}
	base := "/v1/groups/{groupId}/progress"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ps.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := TrackerList{Trackers: make([]Tracker, 0, len(list))}
		for _, t := range list {
			out.Trackers = append(out.Trackers, apiTracker(t))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in TrackerRequest
		if !decode(w, r, &in) {
			return
		}
		t, err := ps.Create(r.Context(), a, trackerInput(in))
		one(w, http.StatusCreated, t, err)
	})
	route("PUT "+base+"/{trackerId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in TrackerRequest
		if !decode(w, r, &in) {
			return
		}
		t, err := ps.Update(r.Context(), a, r.PathValue("trackerId"), trackerInput(in))
		one(w, http.StatusOK, t, err)
	})
	route("DELETE "+base+"/{trackerId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ps.Archive(r.Context(), a, r.PathValue("trackerId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+base+"/{trackerId}/entries", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in TrackerEntryRequest
		if !decode(w, r, &in) {
			return
		}
		day, note := "", ""
		if in.Day != nil {
			day = *in.Day
		}
		if in.Note != nil {
			note = *in.Note
		}
		t, err := ps.AddEntry(r.Context(), a, r.PathValue("trackerId"), day, in.Value, note)
		one(w, http.StatusOK, t, err)
	})
	route("DELETE "+base+"/{trackerId}/entries/{entryId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		t, err := ps.RemoveEntry(r.Context(), a, r.PathValue("trackerId"), r.PathValue("entryId"))
		one(w, http.StatusOK, t, err)
	})
}
