package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/displays"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/screenid"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// ScreenPins is a member's own PIN for shared screens.
type ScreenPins interface {
	SetPIN(ctx context.Context, membershipID, pin string) error
	ClearPIN(ctx context.Context, membershipID string) error
	HasPIN(ctx context.Context, membershipID string) (bool, error)
	SetPicturePIN(ctx context.Context, membershipID, pin string) error
	PINStyle(ctx context.Context, membershipID string) (string, error)
}

// ScreenIdentityService is the whole PIN and identification service.
type ScreenIdentityService interface {
	ScreenPins
	screenIdentity
}

// screenIdentity is what a paired screen needs to identify the person at it.
type screenIdentity interface {
	People(ctx context.Context, groupID string) ([]screenid.Person, error)
	Identify(ctx context.Context, groupID, displayID, membershipID, pin string, idle time.Duration) (screenid.Identity, error)
	Current(ctx context.Context, groupID, displayID string, touch bool) (screenid.Identity, bool, error)
	Clear(ctx context.Context, displayID string) error
}

func screenPinRoutes(mux *http.ServeMux, id Identity, gs Groups, pins ScreenPins) {
	const p = "/v1/groups/{groupId}/shared-screen-pin"
	member := func(h func(w http.ResponseWriter, r *http.Request, membershipID string)) http.HandlerFunc {
		return authed(id, func(w http.ResponseWriter, r *http.Request, pr identity.Principal) {
			sum, err := gs.Switch(r.Context(), pr.AccountID, r.PathValue("groupId"))
			if err != nil || sum.Suspended || sum.DeletionState != "" {
				writeError(w, http.StatusNotFound, "no such group")
				return
			}
			h(w, r, sum.MembershipID)
		})
	}
	status := func(w http.ResponseWriter, r *http.Request, m string) {
		set, err := pins.HasPIN(r.Context(), m)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		out := ScreenPinStatus{Set: set}
		if set {
			if st, err := pins.PINStyle(r.Context(), m); err == nil && st != "" {
				out.Style = (*ScreenPinStatusStyle)(&st)
			}
		}
		writeJSON(w, http.StatusOK, out)
	}
	mux.HandleFunc("GET "+p, member(status))
	mux.HandleFunc("PUT "+p, member(func(w http.ResponseWriter, r *http.Request, m string) {
		var in SetScreenPinRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		set := pins.SetPIN
		if in.Style != nil && string(*in.Style) == screenid.StylePictures {
			set = pins.SetPicturePIN
		}
		if err := set(r.Context(), m, in.Pin); errors.Is(err, screenid.ErrBad) || errors.Is(err, screenid.ErrBadPictures) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		} else if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		status(w, r, m)
	}))
	mux.HandleFunc("DELETE "+p, member(func(w http.ResponseWriter, r *http.Request, m string) {
		if err := pins.ClearPIN(r.Context(), m); err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		status(w, r, m)
	}))
}

// myDayLister is the part of the task service a screen uses for the person at it.
type myDayLister interface {
	List(ctx context.Context, a tasks.Actor, tab string) ([]tasks.Task, error)
}

// screenCompleter is the part of Tasks that marks a task done as a person.
type screenCompleter interface {
	Get(ctx context.Context, a tasks.Actor, id string) (tasks.Task, error)
	Complete(ctx context.Context, a tasks.Actor, id string, base int, changeID string) (tasks.Task, error)
}

// screenIdentityRoutes lets a paired screen identify the person at it and show their
// own open tasks until they leave it. The person's tasks are read as that person, with
// their own permissions, so a child never sees more than on their own device.
func screenIdentityRoutes(mux *http.ServeMux, si screenIdentity, tk myDayLister, screenOf func(http.ResponseWriter, *http.Request) (displays.Screen, bool)) {
	allowed := func(w http.ResponseWriter, r *http.Request) (displays.Screen, bool) {
		sc, ok := screenOf(w, r)
		if !ok {
			return sc, false
		}
		if !sc.Viewer.Identify {
			writeError(w, http.StatusNotFound, "this screen does not do that")
			return sc, false
		}
		return sc, true
	}
	idle := func(sc displays.Screen) time.Duration { return time.Duration(sc.Viewer.IdentifySeconds) * time.Second }
	mux.HandleFunc("GET /v1/display/people", func(w http.ResponseWriter, r *http.Request) {
		sc, ok := allowed(w, r)
		if !ok {
			return
		}
		list, err := si.People(r.Context(), sc.GroupID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		out := ScreenPeopleList{People: make([]ScreenPerson, 0, len(list))}
		for _, p := range list {
			if !offered(sc.Viewer, p.MembershipID) {
				continue
			}
			out.People = append(out.People, ScreenPerson{MembershipId: p.MembershipID, FirstName: p.FirstName, Style: personStyle(p.Style)})
		}
		writeJSON(w, http.StatusOK, out)
	})
	answer := func(w http.ResponseWriter, r *http.Request, sc displays.Screen, who screenid.Identity, status int) {
		out := ScreenIdentity{Identified: true, FirstName: &who.FirstName, ExpiresAt: &who.Expires, Tasks: []MyDayTask{}}
		list, err := tk.List(r.Context(), tasks.Actor{AccountID: who.AccountID, GroupID: sc.GroupID}, "tasks")
		if err != nil {
			// Whatever the person may not read is simply not shown; the screen still works.
			list = nil
		}
		for _, t := range list {
			if t.Status != "open" {
				continue
			}
			mine := false
			for _, a := range t.Assignees {
				mine = mine || a == who.MembershipID
			}
			if !mine {
				continue
			}
			x := MyDayTask{Id: t.ID, Title: t.Title, Priority: t.Priority}
			if t.Due != "" {
				d := t.Due
				x.Due = &d
			}
			out.Tasks = append(out.Tasks, x)
		}
		sort.SliceStable(out.Tasks, func(i, j int) bool {
			a, b := out.Tasks[i].Due, out.Tasks[j].Due
			if (a == nil) != (b == nil) {
				return a != nil
			}
			return a != nil && *a < *b
		})
		if len(out.Tasks) > 20 {
			out.Tasks = out.Tasks[:20]
		}
		writeJSON(w, status, out)
	}
	mux.HandleFunc("POST /v1/display/identify", func(w http.ResponseWriter, r *http.Request) {
		sc, ok := allowed(w, r)
		if !ok {
			return
		}
		var in ScreenIdentifyRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		// A screen limited to certain people treats anyone else exactly like a wrong PIN: no hint who has one.
		if !offered(sc.Viewer, in.MembershipId) {
			writeError(w, http.StatusUnauthorized, screenid.ErrWrong.Error())
			return
		}
		who, err := si.Identify(r.Context(), sc.GroupID, sc.Display.ID, in.MembershipId, in.Pin, idle(sc))
		switch {
		case errors.Is(err, screenid.ErrLocked):
			writeError(w, http.StatusTooManyRequests, err.Error())
		case errors.Is(err, screenid.ErrWrong):
			writeError(w, http.StatusUnauthorized, err.Error())
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			answer(w, r, sc, who, http.StatusOK)
		}
	})
	// Only a call with active=true counts as someone using the screen. The screen's own
	// refreshing does not, so being left alone really does end it.
	mux.HandleFunc("GET /v1/display/me", func(w http.ResponseWriter, r *http.Request) {
		sc, ok := allowed(w, r)
		if !ok {
			return
		}
		who, here, err := si.Current(r.Context(), sc.GroupID, sc.Display.ID, r.URL.Query().Get("active") == "true")
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		if !here {
			writeJSON(w, http.StatusOK, ScreenIdentity{Identified: false, Tasks: []MyDayTask{}})
			return
		}
		answer(w, r, sc, who, http.StatusOK)
	})
	if done, ok := tk.(screenCompleter); ok {
		// The person at the screen marks one of their own open tasks done, as themselves and
		// with their own permissions. It runs only where an admin allowed it for this screen,
		// and only for someone identified now; touching the screen extends the time.
		mux.HandleFunc("POST /v1/display/me/tasks/{taskId}/complete", func(w http.ResponseWriter, r *http.Request) {
			sc, ok := allowed(w, r)
			if !ok {
				return
			}
			if !sc.Viewer.IdentifyComplete {
				writeError(w, http.StatusNotFound, "this screen does not do that")
				return
			}
			who, here, err := si.Current(r.Context(), sc.GroupID, sc.Display.ID, true)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "something went wrong")
				return
			}
			if !here {
				writeError(w, http.StatusUnauthorized, "nobody is identified at this screen")
				return
			}
			a := tasks.Actor{AccountID: who.AccountID, GroupID: sc.GroupID}
			t, err := done.Get(r.Context(), a, r.PathValue("taskId"))
			mine := false
			for _, m := range t.Assignees {
				mine = mine || m == who.MembershipID
			}
			if err != nil || t.Status != "open" || !mine {
				writeError(w, http.StatusNotFound, "that is not one of your open tasks")
				return
			}
			if _, err := done.Complete(r.Context(), a, t.ID, t.Revision, fmt.Sprintf("screen-%s-%d", t.ID, t.Revision)); err != nil {
				switch {
				case errors.Is(err, tasks.ErrBlocked):
					writeError(w, http.StatusConflict, "this task is waiting on others")
				case errors.Is(err, tasks.ErrNotAllowed), errors.Is(err, tasks.ErrNotFound):
					writeError(w, http.StatusNotFound, "that is not one of your open tasks")
				default:
					writeError(w, http.StatusInternalServerError, "something went wrong")
				}
				return
			}
			answer(w, r, sc, who, http.StatusOK)
		})
	}
	mux.HandleFunc("DELETE /v1/display/identify", func(w http.ResponseWriter, r *http.Request) {
		sc, ok := allowed(w, r)
		if !ok {
			return
		}
		if err := si.Clear(r.Context(), sc.Display.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

// personStyle is a keypad style for the contract; empty means the default, so it is left out.
func personStyle(s string) *ScreenPersonStyle {
	if s == "" {
		return nil
	}
	v := ScreenPersonStyle(s)
	return &v
}

// offered says whether a screen offers to identify a member: everyone with a PIN, unless the screen names its people.
func offered(v displays.Viewer, membershipID string) bool {
	if len(v.IdentifyPeople) == 0 {
		return true
	}
	for _, m := range v.IdentifyPeople {
		if m == membershipID {
			return true
		}
	}
	return false
}
