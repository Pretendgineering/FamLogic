package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/safety"
)

// SafetyService is check-ins and arrival windows as the routes use them.
type SafetyService interface {
	Contacts(ctx context.Context, a records.Actor) ([]safety.Contact, error)
	SetContacts(ctx context.Context, a records.Actor, in []safety.ContactInput) ([]safety.Contact, error)
	CheckIn(ctx context.Context, a records.Actor, in safety.CheckInInput) (safety.CheckIn, error)
	Alerts(ctx context.Context, a records.Actor) ([]safety.Alert, error)
	Acknowledge(ctx context.Context, a records.Actor, alertID string) error
	CreatePlan(ctx context.Context, a records.Actor, in safety.PlanInput) (safety.Plan, error)
	Plans(ctx context.Context, a records.Actor) ([]safety.Plan, error)
	RemovePlan(ctx context.Context, a records.Actor, id string) error
}

func apiSafetyContacts(list []safety.Contact) SafetyContactList {
	out := SafetyContactList{Contacts: make([]SafetyContact, 0, len(list))}
	for _, c := range list {
		out.Contacts = append(out.Contacts, SafetyContact{MembershipId: c.MembershipID, Name: c.Name, Role: SafetyContactRole(c.Role)})
	}
	return out
}

func apiSafetyPlan(p safety.Plan) SafetyPlan {
	return SafetyPlan{Id: p.ID, Subject: p.Subject, SubjectId: p.SubjectID, SetBy: p.SetBy, SetById: p.SetByID, Label: p.Label, Days: p.Days, StartMin: p.StartMin, EndMin: p.EndMin,
		Zone: p.Zone, GraceMin: p.GraceMin, EscalateMin: p.EscalateMin, Practice: p.Practice, Today: p.Today}
}

func safetyRoutes(mux *http.ServeMux, id Identity, gs Groups, ss SafetyService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, safety.ErrNotFound):
			writeError(w, http.StatusNotFound, "not found")
		case errors.Is(err, safety.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, safety.ErrBad), errors.Is(err, records.ErrBadInput):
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
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	base := "/v1/groups/{groupId}/safety"
	route("GET "+base+"/contacts", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ss.Contacts(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSafetyContacts(list))
	})
	route("PUT "+base+"/contacts", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafetyContactsRequest
		if !decode(w, r, &in) {
			return
		}
		cs := make([]safety.ContactInput, 0, len(in.Contacts))
		for _, c := range in.Contacts {
			cs = append(cs, safety.ContactInput{MembershipID: c.MembershipId, Role: string(c.Role)})
		}
		list, err := ss.SetContacts(r.Context(), a, cs)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSafetyContacts(list))
	})
	route("POST "+base+"/checkins", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafetyCheckInRequest
		if !decode(w, r, &in) {
			return
		}
		c, err := ss.CheckIn(r.Context(), a, safety.CheckInInput{Kind: string(in.Kind), Note: derefString(in.Note), Practice: in.Practice != nil && *in.Practice})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, SafetyCheckIn{Id: c.ID, Kind: SafetyCheckInKind(c.Kind), Note: c.Note, Practice: c.Practice, At: c.At, AlertId: c.AlertID})
	})
	route("GET "+base+"/alerts", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ss.Alerts(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := SafetyAlertList{Alerts: make([]SafetyAlert, 0, len(list))}
		for _, x := range list {
			al := SafetyAlert{Id: x.ID, Subject: x.Subject, SubjectId: x.SubjectID, Kind: SafetyAlertKind(x.Kind), Ref: x.Ref, Practice: x.Practice, At: x.At, Recipients: make([]SafetyRecipient, 0, len(x.Recipients))}
			for _, v := range x.Recipients {
				al.Recipients = append(al.Recipients, SafetyRecipient{MembershipId: v.MembershipID, Name: v.Name, Role: SafetyRecipientRole(v.Role), State: SafetyRecipientState(v.State), SentAt: v.SentAt, AcknowledgedAt: v.AcknowledgedAt})
			}
			out.Alerts = append(out.Alerts, al)
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/alerts/{alertId}/acknowledge", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ss.Acknowledge(r.Context(), a, r.PathValue("alertId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/plans", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ss.Plans(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := SafetyPlanList{Plans: make([]SafetyPlan, 0, len(list))}
		for _, p := range list {
			out.Plans = append(out.Plans, apiSafetyPlan(p))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/plans", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafetyPlanRequest
		if !decode(w, r, &in) {
			return
		}
		p, err := ss.CreatePlan(r.Context(), a, safety.PlanInput{Subject: derefString(in.Subject), Label: in.Label, Days: in.Days, StartMin: in.StartMin, EndMin: in.EndMin,
			Zone: in.Zone, GraceMin: derefInt(in.GraceMin), EscalateMin: derefInt(in.EscalateMin), Practice: in.Practice != nil && *in.Practice})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiSafetyPlan(p))
	})
	route("DELETE "+base+"/plans/{planId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ss.RemovePlan(r.Context(), a, r.PathValue("planId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
