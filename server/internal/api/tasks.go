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
	Waiting(ctx context.Context, a records.Actor, t tasks.Task) (tasks.Waiting, error)
	WaitingAll(ctx context.Context, a records.Actor, list []tasks.Task) (map[string]tasks.Waiting, error)
	SetPrerequisites(ctx context.Context, a records.Actor, id string, base int, prereqs []string, changeID string) (tasks.Task, error)
	CompleteOverride(ctx context.Context, a records.Actor, id string, base int, changeID, reason string) (tasks.Task, error)
	SetItem(ctx context.Context, a records.Actor, id string, base int, itemID string, done bool, changeID string) (tasks.Task, error)
	UncheckAll(ctx context.Context, a records.Actor, id string, base int, changeID string) (tasks.Task, error)
	Convert(ctx context.Context, a records.Actor, id string, base int, to string, repeat *tasks.Recurrence, addItems []string, confirmed bool, changeID string) (tasks.Plan, tasks.Task, bool, error)
	PlanConvert(ctx context.Context, a records.Actor, id, to string, repeat *tasks.Recurrence, addItems []string) (tasks.Plan, tasks.Task, error)
	Versions(ctx context.Context, a records.Actor, id string) ([]tasks.Version, error)
	RestoreVersion(ctx context.Context, a records.Actor, id string, revision int, changeID string) (tasks.Task, error)
	HeldReminders(ctx context.Context, a records.Actor, id string) ([]string, error)
}

func taskKindsPtr(k []string) *[]string {
	if len(k) == 0 {
		return nil
	}
	return &k
}

func remindersPtr(l []int) *[]int {
	if len(l) == 0 {
		return nil
	}
	return &l
}

func placePtr(p string) *string {
	if p == "" {
		return nil
	}
	return &p
}

func apiTask(t tasks.Task, w tasks.Waiting) Task {
	out := Task{Id: t.ID, Revision: t.Revision, Kind: TaskKind(t.Kind), Title: t.Title, Notes: t.Notes, Priority: TaskPriority(t.Priority),
		Status: TaskStatus(t.Status), Start: t.Start, Due: t.Due, Assignees: nonNil(t.Assignees), Prerequisites: nonNil(t.Prerequisites), Reminders: remindersPtr(t.Reminders), OnlyKinds: taskKindsPtr(t.OnlyKinds), ExceptKinds: taskKindsPtr(t.ExceptKinds), PlaceId: placePtr(t.PlaceID), Owner: t.Owner,
		Waiting: apiWaiting(w), Private: t.Private, CompletedAt: t.CompletedAt, CompletedBy: t.CompletedBy, Items: make([]TaskItem, 0, len(t.Items)), History: make([]TaskEntry, 0, len(t.History))}
	aud := TaskAudience{Kind: TaskAudienceKind(t.Audience.Kind)}
	if len(t.Audience.IDs) > 0 {
		ids := t.Audience.IDs
		aud.Ids = &ids
	}
	out.Audience = aud
	for _, i := range t.Items {
		it := TaskItem{Id: i.ID, Text: i.Text, Done: i.Done}
		if i.Via != "" {
			v := i.Via
			it.Via = &v
		}
		if i.By != "" {
			by, at := i.By, i.At
			it.By, it.At = &by, &at
		}
		out.Items = append(out.Items, it)
	}
	for _, e := range t.History {
		at, _ := time.Parse(time.RFC3339, e.At)
		te := TaskEntry{At: at, By: e.By, Action: TaskEntryAction(e.Action)}
		if e.Note != "" {
			n := e.Note
			te.Note = &n
		}
		if e.Via != "" {
			v := e.Via
			te.Via = &v
		}
		out.History = append(out.History, te)
	}
	if t.Recurrence != nil {
		out.Repeat = &TaskRepeat{Rule: t.Recurrence.Rule}
	}
	return out
}

func apiWaiting(w tasks.Waiting) TaskWaiting {
	out := TaskWaiting{Blocked: w.Blocked, Hidden: w.Hidden, Blockers: []struct {
		Id    string `json:"id"`
		Title string `json:"title"`
	}{}}
	for _, b := range w.Visible {
		out.Blockers = append(out.Blockers, struct {
			Id    string `json:"id"`
			Title string `json:"title"`
		}{Id: b.ID, Title: b.Title})
	}
	return out
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func taskRoutes(mux *http.ServeMux, id Identity, gs Groups, ts TaskService, ag AgentAuth) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		var cf *records.ConflictError
		switch {
		case errors.As(err, &cf):
			writeError(w, http.StatusConflict, cf.Error())
		case errors.Is(err, tasks.ErrBlocked):
			writeError(w, http.StatusConflict, "this task is waiting on others")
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
	reply := func(w http.ResponseWriter, r *http.Request, a records.Actor, t tasks.Task) {
		wt, err := ts.Waiting(r.Context(), a, t)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTask(t, wt))
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	mux.HandleFunc("GET /v1/groups/{groupId}/tasks", agentOr(id, ag, "tasks", "view", func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := ts.List(r.Context(), a, r.URL.Query().Get("tab"))
		if err != nil {
			fail(w, err)
			return
		}
		wait, err := ts.WaitingAll(r.Context(), a, list)
		if err != nil {
			fail(w, err)
			return
		}
		ready := r.URL.Query().Get("ready") == "true"
		out := TaskList{Tasks: make([]Task, 0, len(list))}
		for _, t := range list {
			if ready && (t.Status != tasks.StatusOpen || wait[t.ID].Blocked) {
				continue
			}
			out.Tasks = append(out.Tasks, apiTask(t, wait[t.ID]))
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
		if in.Reminders != nil {
			c.Reminders = *in.Reminders
		}
		if in.OnlyKinds != nil {
			c.OnlyKinds = *in.OnlyKinds
		}
		if in.ExceptKinds != nil {
			c.ExceptKinds = *in.ExceptKinds
		}
		if in.PlaceId != nil {
			c.PlaceID = *in.PlaceId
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
		writeJSON(w, http.StatusCreated, apiTask(t, tasks.Waiting{}))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/tasks/{taskId}/held-reminders", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		d, err := ts.HeldReminders(r.Context(), a, r.PathValue("taskId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Due []string `json:"due"`
		}{d})
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/tasks/{taskId}", agentOr(id, ag, "tasks", "view", func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		t, err := ts.Get(r.Context(), a, r.PathValue("taskId"))
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, r, a, t)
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
		e := tasks.EditInput{Title: in.Title, Notes: in.Notes, Start: in.Start, Due: in.Due, Reminders: in.Reminders, OnlyKinds: in.OnlyKinds, ExceptKinds: in.ExceptKinds, PlaceID: in.PlaceId}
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
		reply(w, r, a, t)
	}))
	complete := agentOr(id, ag, "tasks", "complete", func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in TaskChangeRequest
		if !decode(w, r, &in) {
			return
		}
		var t tasks.Task
		var err error
		if in.OverrideReason != nil && isAgent(p) {
			// Finishing a task over its prerequisites is a person's decision, never an agent's.
			writeError(w, http.StatusForbidden, "you cannot do that here")
			return
		}
		if in.OverrideReason != nil {
			t, err = ts.CompleteOverride(r.Context(), a, r.PathValue("taskId"), in.BaseRevision, in.ChangeId, *in.OverrideReason)
		} else {
			t, err = ts.Complete(r.Context(), a, r.PathValue("taskId"), in.BaseRevision, in.ChangeId)
		}
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, r, a, t)
	})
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
			reply(w, r, a, t)
		})
	}
	mux.HandleFunc("POST /v1/groups/{groupId}/tasks/{taskId}/complete", complete)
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
		reply(w, r, a, t)
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/tasks/{taskId}/prerequisites", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SetPrerequisitesRequest
		if !decode(w, r, &in) {
			return
		}
		t, err := ts.SetPrerequisites(r.Context(), a, r.PathValue("taskId"), in.BaseRevision, in.Prerequisites, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, r, a, t)
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/tasks/{taskId}/items/{itemId}", agentOr(id, ag, "tasks", "complete", func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SetTaskItemRequest
		if !decode(w, r, &in) {
			return
		}
		t, err := ts.SetItem(r.Context(), a, r.PathValue("taskId"), in.BaseRevision, r.PathValue("itemId"), in.Done, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, r, a, t)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/tasks/{taskId}/uncheck-all", change(ts.UncheckAll))
	mux.HandleFunc("POST /v1/groups/{groupId}/tasks/{taskId}/convert", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ConvertTaskRequest
		if !decode(w, r, &in) {
			return
		}
		var rep *tasks.Recurrence
		if in.Repeat != nil {
			rep = &tasks.Recurrence{Rule: in.Repeat.Rule}
		}
		var add []string
		if in.AddItems != nil {
			add = *in.AddItems
		}
		id := r.PathValue("taskId")
		var plan tasks.Plan
		var t tasks.Task
		applied := false
		var err error
		if in.Preview != nil && *in.Preview {
			plan, _, err = ts.PlanConvert(r.Context(), a, id, string(in.To), rep, add)
		} else {
			plan, t, applied, err = ts.Convert(r.Context(), a, id, in.BaseRevision, string(in.To), rep, add, in.Confirmed != nil && *in.Confirmed, in.ChangeId)
		}
		if err != nil {
			fail(w, err)
			return
		}
		out := ConvertTaskResult{Applied: applied, Plan: ConvertPlan{From: plan.From, To: plan.To, Changes: nonNil(plan.Changes), Loses: nonNil(plan.Loses), NeedsConfirmation: plan.NeedsConfirmation}}
		if applied {
			wt, err := ts.Waiting(r.Context(), a, t)
			if err != nil {
				fail(w, err)
				return
			}
			at := apiTask(t, wt)
			out.Task = &at
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/tasks/{taskId}/versions", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		vs, err := ts.Versions(r.Context(), a, r.PathValue("taskId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := TaskVersionList{Versions: make([]TaskVersion, 0, len(vs))}
		for _, v := range vs {
			out.Versions = append(out.Versions, TaskVersion{Revision: v.Revision, ChangedBy: v.ChangedBy, ChangedAt: v.ChangedAt})
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/tasks/{taskId}/versions/{revision}/restore", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		rev, err := strconv.Atoi(r.PathValue("revision"))
		if err != nil || rev < 1 {
			writeError(w, http.StatusBadRequest, "revision must be a number from 1")
			return
		}
		var in RestoreTaskVersionRequest
		if !decode(w, r, &in) {
			return
		}
		t, err := ts.RestoreVersion(r.Context(), a, r.PathValue("taskId"), rev, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, r, a, t)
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
