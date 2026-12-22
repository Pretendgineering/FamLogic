package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/meetings"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// MeetingService is the Family Meetings service the routes use.
type MeetingService interface {
	Create(ctx context.Context, a records.Actor, in meetings.Input) (meetings.Meeting, error)
	List(ctx context.Context, a records.Actor) ([]meetings.Meeting, error)
	Get(ctx context.Context, a records.Actor, id string) (meetings.Meeting, error)
	Update(ctx context.Context, a records.Actor, id string, base int, e meetings.Edit, changeID string) (meetings.Meeting, error)
	Start(ctx context.Context, a records.Actor, id string, changeID string) (meetings.Meeting, error)
	Volunteer(ctx context.Context, a records.Actor, id, jobID string, take bool, changeID string) (meetings.Meeting, error)
	Preview(ctx context.Context, a records.Actor, id string) (meetings.Preview, error)
	End(ctx context.Context, a records.Actor, id string, accept []string, changeID string) (meetings.Meeting, error)
	Delete(ctx context.Context, a records.Actor, id string) error
	AwardStars(ctx context.Context, a records.Actor, id, member string, amount int, reason, changeID string) (meetings.Meeting, error)
	Next(ctx context.Context, a records.Actor, today string) (*meetings.Meeting, error)
	Settings(ctx context.Context, a records.Actor) (meetings.Settings, error)
	SaveSettings(ctx context.Context, a records.Actor, base int, in meetings.SettingsInput, changeID string) (meetings.Settings, error)
}

func apiMeeting(m meetings.Meeting) Meeting {
	items := make([]MeetingItem, 0, len(m.Items))
	for _, it := range m.Items {
		jobs := make([]MeetingJob, 0, len(it.Jobs))
		for _, j := range it.Jobs {
			jobs = append(jobs, MeetingJob{Id: j.ID, Text: j.Text, Assignee: j.Assignee, Due: j.Due, Task: j.Task})
		}
		items = append(items, MeetingItem{Id: it.ID, Title: it.Title, Text: it.Text, Notes: it.Notes, Jobs: jobs, Standing: it.Standing, Carried: it.Carried})
	}
	return Meeting{Id: m.ID, Revision: m.Revision, Title: m.Title, Scheduled: m.Scheduled, State: MeetingState(m.State), Organizer: m.Organizer, Chair: m.Chair,
		Items: items, Minutes: m.Minutes, EndedAt: m.EndedAt, Stars: apiStars(m.Stars), Can: nonNil(m.Can)}
}

func meetingItemsIn(in *[]MeetingItemInput) []meetings.ItemInput {
	out := []meetings.ItemInput{}
	if in == nil {
		return out
	}
	for _, it := range *in {
		x := meetings.ItemInput{Title: it.Title}
		if it.Id != nil {
			x.ID = *it.Id
		}
		if it.Text != nil {
			x.Text = *it.Text
		}
		if it.Notes != nil {
			x.Notes = *it.Notes
		}
		if it.Jobs != nil {
			for _, j := range *it.Jobs {
				y := meetings.JobInput{Text: j.Text}
				if j.Id != nil {
					y.ID = *j.Id
				}
				if j.Assignee != nil {
					y.Assignee = *j.Assignee
				}
				if j.Due != nil {
					y.Due = *j.Due
				}
				x.Jobs = append(x.Jobs, y)
			}
		}
		out = append(out, x)
	}
	return out
}

func apiPlanned(l []meetings.Planned) []MeetingPlanned {
	out := make([]MeetingPlanned, 0, len(l))
	for _, p := range l {
		out = append(out, MeetingPlanned{Item: p.Item, Job: p.Job, Text: p.Text, Assignee: p.Assignee, Due: p.Due, Done: p.Done})
	}
	return out
}

func meetingRoutes(mux *http.ServeMux, id Identity, gs Groups, ms MeetingService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, meetings.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such meeting")
		case errors.Is(err, meetings.ErrNotAllowed), errors.Is(err, meetings.ErrOff):
			writeError(w, http.StatusForbidden, err.Error())
		case errors.Is(err, meetings.ErrState):
			writeError(w, http.StatusConflict, err.Error())
		case errors.As(err, &res), errors.Is(err, meetings.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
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
	const base = "/v1/groups/{groupId}/meetings"
	mux.HandleFunc("GET "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := ms.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := make([]Meeting, 0, len(list))
		for _, m := range list {
			out = append(out, apiMeeting(m))
		}
		writeJSON(w, http.StatusOK, MeetingList{Meetings: out})
	}))
	mux.HandleFunc("POST "+base, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CreateMeetingRequest
		if !decode(w, r, &in) {
			return
		}
		c := meetings.Input{Title: in.Title, Items: meetingItemsIn(in.Items), ChangeID: in.ChangeId}
		if in.Scheduled != nil {
			c.Scheduled = *in.Scheduled
		}
		m, err := ms.Create(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiMeeting(m))
	}))
	mux.HandleFunc("POST "+base+"/{meetingId}/stars", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in AwardMeetingStarsRequest
		if !decode(w, r, &in) {
			return
		}
		m, err := ms.AwardStars(r.Context(), a, r.PathValue("meetingId"), in.Member, in.Amount, in.Reason, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMeeting(m))
	}))
	mux.HandleFunc("GET "+base+"/next", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		m, err := ms.Next(r.Context(), a, time.Now().UTC().Format("2006-01-02"))
		if err != nil {
			fail(w, err)
			return
		}
		out := NextMeeting{}
		if m != nil {
			am := apiMeeting(*m)
			out.Meeting = &am
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("GET "+base+"/settings", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		set, err := ms.Settings(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMeetingSettings(set))
	}))
	mux.HandleFunc("PUT "+base+"/settings", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SaveMeetingSettingsRequest
		if !decode(w, r, &in) {
			return
		}
		c := meetings.SettingsInput{Standing: []meetings.Standing{}}
		if in.ChairChore != nil {
			c.ChairChore = *in.ChairChore
		}
		for _, st := range in.Standing {
			x := meetings.Standing{Title: st.Title}
			if st.Id != nil {
				x.ID = *st.Id
			}
			if st.Text != nil {
				x.Text = *st.Text
			}
			c.Standing = append(c.Standing, x)
		}
		set, err := ms.SaveSettings(r.Context(), a, in.BaseRevision, c, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMeetingSettings(set))
	}))
	mux.HandleFunc("GET "+base+"/{meetingId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		m, err := ms.Get(r.Context(), a, r.PathValue("meetingId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMeeting(m))
	}))
	mux.HandleFunc("PUT "+base+"/{meetingId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in UpdateMeetingRequest
		if !decode(w, r, &in) {
			return
		}
		e := meetings.Edit{Title: in.Title, Scheduled: in.Scheduled, Minutes: in.Minutes, Chair: in.Chair}
		if in.Items != nil {
			items := meetingItemsIn(in.Items)
			e.Items = &items
		}
		m, err := ms.Update(r.Context(), a, r.PathValue("meetingId"), in.BaseRevision, e, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMeeting(m))
	}))
	mux.HandleFunc("DELETE "+base+"/{meetingId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ms.Delete(r.Context(), a, r.PathValue("meetingId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST "+base+"/{meetingId}/start", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in MeetingChangeRequest
		if !decode(w, r, &in) {
			return
		}
		m, err := ms.Start(r.Context(), a, r.PathValue("meetingId"), in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMeeting(m))
	}))
	mux.HandleFunc("POST "+base+"/{meetingId}/jobs/{jobId}/volunteer", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in VolunteerRequest
		if !decode(w, r, &in) {
			return
		}
		m, err := ms.Volunteer(r.Context(), a, r.PathValue("meetingId"), r.PathValue("jobId"), in.Take, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMeeting(m))
	}))
	mux.HandleFunc("GET "+base+"/{meetingId}/preview", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		pv, err := ms.Preview(r.Context(), a, r.PathValue("meetingId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, MeetingPreview{Planned: apiPlanned(pv.Planned), Unassigned: apiPlanned(pv.Unassigned), Minutes: pv.Minutes})
	}))
	mux.HandleFunc("POST "+base+"/{meetingId}/end", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in EndMeetingRequest
		if !decode(w, r, &in) {
			return
		}
		m, err := ms.End(r.Context(), a, r.PathValue("meetingId"), in.Accept, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMeeting(m))
	}))
}

func apiMeetingSettings(s meetings.Settings) MeetingSettings {
	std := make([]MeetingStanding, 0, len(s.Standing))
	for _, x := range s.Standing {
		id, text := x.ID, x.Text
		std = append(std, MeetingStanding{Id: &id, Title: x.Title, Text: &text})
	}
	out := MeetingSettings{Revision: s.Revision, ChairChore: s.ChairChore, Standing: std}
	if s.ID != "" {
		id := s.ID
		out.Id = &id
	}
	return out
}

func apiStars(in []meetings.StarAward) *[]MeetingStarAward {
	out := make([]MeetingStarAward, 0, len(in))
	for _, g := range in {
		out = append(out, MeetingStarAward{Member: g.Member, Amount: g.Amount, Reason: g.Reason})
	}
	return &out
}
