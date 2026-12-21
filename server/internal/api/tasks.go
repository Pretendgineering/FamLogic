package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// TaskService is the task service the routes use.
type TaskService interface {
	Create(ctx context.Context, a records.Actor, in tasks.CreateInput) (tasks.Task, error)
	Get(ctx context.Context, a records.Actor, id string) (tasks.Task, error)
	List(ctx context.Context, a records.Actor, tab string) ([]tasks.Task, error)
	Edit(ctx context.Context, a records.Actor, id string, base int, in tasks.EditInput, changeID string) (tasks.Task, error)
	Complete(ctx context.Context, a records.Actor, id string, base int, changeID string) (tasks.Task, error)
	Reopen(ctx context.Context, a records.Actor, id string, base int, changeID string) (tasks.Task, error)
	Assign(ctx context.Context, a records.Actor, id string, base int, assignees []string, changeID string) (tasks.Task, error)
	Delete(ctx context.Context, a records.Actor, id string) error
	Restore(ctx context.Context, a records.Actor, id string) error
}

func apiTask(t tasks.Task) Task {
	out := Task{Id: t.ID, Revision: t.Revision, Kind: TaskKind(t.Kind), Title: t.Title, Notes: t.Notes, Priority: TaskPriority(t.Priority),
		Status: TaskStatus(t.Status), Start: t.Start, Due: t.Due, Assignees: nonNil(t.Assignees), Prerequisites: nonNil(t.Prerequisites), Owner: t.Owner,
		Private: t.Private, CompletedAt: t.CompletedAt, CompletedBy: t.CompletedBy, Items: make([]TaskItem, 0, len(t.Items)), History: make([]TaskEntry, 0, len(t.History))}
	aud := TaskAudience{Kind: TaskAudienceKind(t.Audience.Kind)}
	if len(t.Audience.IDs) > 0 {
		ids := t.Audience.IDs
		aud.Ids = &ids
	}
	out.Audience = aud
	for _, i := range t.Items {
		out.Items = append(out.Items, TaskItem{Id: i.ID, Text: i.Text, Done: i.Done})
	}
	for _, e := range t.History {
		at, _ := time.Parse(time.RFC3339, e.At)
		out.History = append(out.History, TaskEntry{At: at, By: e.By, Action: TaskEntryAction(e.Action)})
	}
	if t.Recurrence != nil {
		out.Repeat = &TaskRepeat{Rule: t.Recurrence.Rule}
	}
	return out
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func taskRoutes(mux *http.ServeMux, id Identity, gs Groups, ts TaskService) {
	// resolve finds the caller's membership. Suspended members and groups being
	// deleted are shut out; an archived group is read-only (writes only).
	resolve := func(w http.ResponseWriter, r *http.Request, p identity.Principal, write bool) (records.Actor, bool) {
		sum, err := gs.Switch(r.Context(), p.AccountID, r.PathValue("groupId"))
		if errors.Is(err, groups.ErrNotFound) {
			writeError(w, http.StatusNotFound, "no such group")
			return records.Actor{}, false
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return records.Actor{}, false
		}
		if sum.Suspended || sum.DeletionState != "" {
			writeError(w, http.StatusForbidden, "you cannot use this group right now")
			return records.Actor{}, false
		}
		if write && sum.Archived {
			writeError(w, http.StatusConflict, "this group is archived and read-only")
			return records.Actor{}, false
		}
		return records.Actor{AccountID: p.AccountID, GroupID: sum.GroupID}, true
	}
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, tasks.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such task")
		case errors.Is(err, tasks.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.As(err, &res), errors.Is(err, tasks.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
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
	mux.HandleFunc("GET /v1/groups/{groupId}/tasks", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := ts.List(r.Context(), a, r.URL.Query().Get("tab"))
		if err != nil {
			fail(w, err)
			return
		}
		out := TaskList{Tasks: make([]Task, 0, len(list))}
		for _, t := range list {
			out.Tasks = append(out.Tasks, apiTask(t))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/tasks", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CreateTaskRequest
		if !decode(w, r, &in) {
			return
		}
		c := tasks.CreateInput{Title: in.Title, ChangeID: in.ChangeId}
		if in.Notes != nil {
			c.Notes = *in.Notes
		}
		if in.Priority != nil {
			c.Priority = string(*in.Priority)
		}
		if in.Start != nil {
			c.Start = *in.Start
		}
		if in.Due != nil {
			c.Due = *in.Due
		}
		if in.Assignees != nil {
			c.Assignees = *in.Assignees
		}
		if in.Items != nil {
			c.Items = *in.Items
		}
		if in.Repeat != nil {
			c.Recurrence = &tasks.Recurrence{Rule: in.Repeat.Rule}
		}
		if in.Audience != nil {
			aud := policy.Audience{Kind: string(in.Audience.Kind)}
			if in.Audience.Ids != nil {
				aud.IDs = *in.Audience.Ids
			}
			c.Audience = &aud
		}
		t, err := ts.Create(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiTask(t))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/tasks/{taskId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		t, err := ts.Get(r.Context(), a, r.PathValue("taskId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTask(t))
	}))
	mux.HandleFunc("PATCH /v1/groups/{groupId}/tasks/{taskId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in EditTaskRequest
		if !decode(w, r, &in) {
			return
		}
		e := tasks.EditInput{Title: in.Title, Notes: in.Notes, Start: in.Start, Due: in.Due}
		if in.Priority != nil {
			s := string(*in.Priority)
			e.Priority = &s
		}
		if in.Items != nil {
			items := make([]tasks.Item, 0, len(*in.Items))
			for _, i := range *in.Items {
				id := ""
				if i.Id != nil {
					id = *i.Id
				}
				items = append(items, tasks.Item{ID: id, Text: i.Text, Done: i.Done})
			}
			e.Items = &items
		}
		if in.Repeat != nil && in.ClearRepeat != nil && *in.ClearRepeat {
			writeError(w, http.StatusBadRequest, "send repeat or clearRepeat, not both")
			return
		}
		if in.Repeat != nil {
			rec := &tasks.Recurrence{Rule: in.Repeat.Rule}
			e.Recurrence = &rec
		}
		if in.ClearRepeat != nil && *in.ClearRepeat {
			var none *tasks.Recurrence
			e.Recurrence = &none
		}
		t, err := ts.Edit(r.Context(), a, r.PathValue("taskId"), in.BaseRevision, e, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTask(t))
	}))
	change := func(do func(ctx context.Context, a records.Actor, id string, base int, changeID string) (tasks.Task, error)) http.HandlerFunc {
		return authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, true)
			if !ok {
				return
			}
			var in TaskChangeRequest
			if !decode(w, r, &in) {
				return
			}
			t, err := do(r.Context(), a, r.PathValue("taskId"), in.BaseRevision, in.ChangeId)
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, apiTask(t))
		})
	}
	mux.HandleFunc("POST /v1/groups/{groupId}/tasks/{taskId}/complete", change(ts.Complete))
	mux.HandleFunc("POST /v1/groups/{groupId}/tasks/{taskId}/reopen", change(ts.Reopen))
	mux.HandleFunc("PUT /v1/groups/{groupId}/tasks/{taskId}/assignees", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in AssignTaskRequest
		if !decode(w, r, &in) {
			return
		}
		t, err := ts.Assign(r.Context(), a, r.PathValue("taskId"), in.BaseRevision, in.Assignees, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTask(t))
	}))
	mux.HandleFunc("DELETE /v1/groups/{groupId}/tasks/{taskId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ts.Delete(r.Context(), a, r.PathValue("taskId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/tasks/{taskId}/restore", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ts.Restore(r.Context(), a, r.PathValue("taskId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
