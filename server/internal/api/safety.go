package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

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
	SendNudge(ctx context.Context, a records.Actor, to, kind string) (safety.Nudge, error)
	Nudges(ctx context.Context, a records.Actor) ([]safety.Nudge, error)
	SeeNudge(ctx context.Context, a records.Actor, id string) error
	RequestRide(ctx context.Context, a records.Actor, note string, to []string) (safety.Ride, error)
	Rides(ctx context.Context, a records.Actor) ([]safety.Ride, error)
	AnswerRide(ctx context.Context, a records.Actor, id, answer string, etaMin int) (safety.Ride, error)
	EndRide(ctx context.Context, a records.Actor, id string, done bool) (safety.Ride, error)
	StartSOS(ctx context.Context, a records.Actor, note string, practice bool) (safety.SOS, error)
	SOSList(ctx context.Context, a records.Actor) ([]safety.SOS, error)
	RespondSOSWith(ctx context.Context, a records.Actor, id, response string, etaMin int, shareDistance bool) (safety.SOS, error)
	ResolveSOS(ctx context.Context, a records.Actor, id string) (safety.SOS, error)
	ShareSOSPosition(ctx context.Context, a records.Actor, id string, current, lastKnown *safety.Fix) (safety.SOS, error)
	ShareJourneyPosition(ctx context.Context, a records.Actor, id string, current, lastKnown *safety.Fix) (safety.Journey, error)
	SaveCard(ctx context.Context, a records.Actor, in safety.CardInput) (safety.Card, error)
	MyCard(ctx context.Context, a records.Actor) (safety.Card, error)
	CardOf(ctx context.Context, a records.Actor, owner string) (safety.Card, error)
	SharedWithMe(ctx context.Context, a records.Actor) ([]safety.Contact, error)
	RemoveCard(ctx context.Context, a records.Actor) error
	StartJourney(ctx context.Context, a records.Actor, in safety.JourneyInput) (safety.Journey, error)
	Journeys(ctx context.Context, a records.Actor) ([]safety.Journey, error)
	WatchJourney(ctx context.Context, a records.Actor, id string) (safety.Journey, error)
	JourneyCheckIn(ctx context.Context, a records.Actor, id string) (safety.Journey, error)
	ExtendJourney(ctx context.Context, a records.Actor, id string, minutes int) (safety.Journey, error)
	ArriveJourney(ctx context.Context, a records.Actor, id string) (safety.Journey, error)
	EndJourney(ctx context.Context, a records.Actor, id string) (safety.Journey, error)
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
	route("GET "+base+"/nudges", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ss.Nudges(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := SafetyNudgeList{Nudges: make([]SafetyNudge, 0, len(list))}
		for _, n := range list {
			out.Nudges = append(out.Nudges, apiNudge(n))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/nudges", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafetyNudgeRequest
		if !decode(w, r, &in) {
			return
		}
		n, err := ss.SendNudge(r.Context(), a, in.To, string(in.Kind))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiNudge(n))
	})
	route("POST "+base+"/nudges/{nudgeId}/seen", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ss.SeeNudge(r.Context(), a, r.PathValue("nudgeId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/sos", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ss.SOSList(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := SafetySosList{Sos: make([]SafetySos, 0, len(list))}
		for _, x := range list {
			out.Sos = append(out.Sos, apiSOS(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/sos", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafetySosRequest
		if r.ContentLength != 0 && !decode(w, r, &in) {
			return
		}
		x, err := ss.StartSOS(r.Context(), a, derefString(in.Note), in.Practice != nil && *in.Practice)
		if err != nil {
			fail(w, err)
			return
		}
		if in.Position != nil || in.LastKnown != nil {
			// The SOS is already sent; a position that cannot be added must not turn that into a failure.
			if y, perr := ss.ShareSOSPosition(r.Context(), a, x.ID, apiFix(in.Position), apiFix(in.LastKnown)); perr == nil {
				x = y
			}
		}
		writeJSON(w, http.StatusCreated, apiSOS(x))
	})
	route("POST "+base+"/sos/{sosId}/position", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafetyPositionReport
		if !decode(w, r, &in) {
			return
		}
		x, err := ss.ShareSOSPosition(r.Context(), a, r.PathValue("sosId"), apiFix(in.Position), apiFix(in.LastKnown))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSOS(x))
	})
	route("POST "+base+"/journeys/{journeyId}/position", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafetyPositionReport
		if !decode(w, r, &in) {
			return
		}
		j, err := ss.ShareJourneyPosition(r.Context(), a, r.PathValue("journeyId"), apiFix(in.Position), apiFix(in.LastKnown))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSafeJourney(j))
	})
	route("POST "+base+"/sos/{sosId}/respond", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafetySosRespondRequest
		if !decode(w, r, &in) {
			return
		}
		x, err := ss.RespondSOSWith(r.Context(), a, r.PathValue("sosId"), string(in.Response), derefInt(in.EtaMin), in.ShareDistance != nil && *in.ShareDistance)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSOS(x))
	})
	route("POST "+base+"/sos/{sosId}/resolve", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, err := ss.ResolveSOS(r.Context(), a, r.PathValue("sosId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSOS(x))
	})
	route("GET "+base+"/emergency", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		c, err := ss.MyCard(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiEmergencyCard(c))
	})
	route("PUT "+base+"/emergency", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EmergencyCardInput
		if !decode(w, r, &in) {
			return
		}
		list := func(p *[]string) []string {
			if p == nil {
				return nil
			}
			return *p
		}
		c, err := ss.SaveCard(r.Context(), a, safety.CardInput{Conditions: list(in.Conditions), Allergies: list(in.Allergies), Medications: list(in.Medications),
			Notes: derefString(in.Notes), LockScreen: in.LockScreen != nil && *in.LockScreen, Viewers: list(in.Viewers)})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiEmergencyCard(c))
	})
	route("DELETE "+base+"/emergency", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ss.RemoveCard(r.Context(), a); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/emergency/shared", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ss.SharedWithMe(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := EmergencyPeopleList{People: make([]SafetyPerson, 0, len(list))}
		for _, c := range list {
			out.People = append(out.People, SafetyPerson{MembershipId: c.MembershipID, Name: c.Name})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base+"/emergency/{membershipId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		c, err := ss.CardOf(r.Context(), a, r.PathValue("membershipId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiEmergencyCard(c))
	})
	route("GET "+base+"/journeys", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ss.Journeys(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := SafeJourneyList{Journeys: make([]SafeJourney, 0, len(list))}
		for _, j := range list {
			out.Journeys = append(out.Journeys, apiSafeJourney(j))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/journeys", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafeJourneyInput
		if !decode(w, r, &in) {
			return
		}
		ws := []string{}
		if in.Watchers != nil {
			ws = *in.Watchers
		}
		j, err := ss.StartJourney(r.Context(), a, safety.JourneyInput{Destination: derefString(in.Destination), DurationMin: in.DurationMin, CheckInEvery: derefInt(in.CheckInEveryMin),
			GraceMin: derefInt(in.GraceMin), Watchers: ws, Practice: in.Practice != nil && *in.Practice, ShareLocation: in.ShareLocation != nil && *in.ShareLocation, DestinationPlaceID: derefString(in.DestinationPlaceId)})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiSafeJourney(j))
	})
	route("POST "+base+"/journeys/{journeyId}/watch", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		j, err := ss.WatchJourney(r.Context(), a, r.PathValue("journeyId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSafeJourney(j))
	})
	route("POST "+base+"/journeys/{journeyId}/checkin", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		j, err := ss.JourneyCheckIn(r.Context(), a, r.PathValue("journeyId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSafeJourney(j))
	})
	route("POST "+base+"/journeys/{journeyId}/extend", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafeJourneyExtend
		if !decode(w, r, &in) {
			return
		}
		j, err := ss.ExtendJourney(r.Context(), a, r.PathValue("journeyId"), in.Minutes)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSafeJourney(j))
	})
	route("POST "+base+"/journeys/{journeyId}/arrived", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		j, err := ss.ArriveJourney(r.Context(), a, r.PathValue("journeyId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSafeJourney(j))
	})
	route("POST "+base+"/journeys/{journeyId}/end", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		j, err := ss.EndJourney(r.Context(), a, r.PathValue("journeyId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSafeJourney(j))
	})
	route("GET "+base+"/rides", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ss.Rides(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := SafetyRideList{Rides: make([]SafetyRide, 0, len(list))}
		for _, x := range list {
			out.Rides = append(out.Rides, apiRide(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/rides", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafetyRideRequest
		if !decode(w, r, &in) {
			return
		}
		x, err := ss.RequestRide(r.Context(), a, derefString(in.Note), in.To)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiRide(x))
	})
	route("POST "+base+"/rides/{rideId}/answer", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafetyRideAnswerRequest
		if !decode(w, r, &in) {
			return
		}
		x, err := ss.AnswerRide(r.Context(), a, r.PathValue("rideId"), string(in.Answer), derefInt(in.EtaMin))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiRide(x))
	})
	route("POST "+base+"/rides/{rideId}/end", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SafetyRideEndRequest
		if !decode(w, r, &in) {
			return
		}
		x, err := ss.EndRide(r.Context(), a, r.PathValue("rideId"), in.Done)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiRide(x))
	})
}

func apiNudge(n safety.Nudge) SafetyNudge {
	return SafetyNudge{Id: n.ID, Kind: SafetyNudgeKind(n.Kind), From: n.From, FromId: n.FromID, To: n.To, ToId: n.ToID, At: n.At, Seen: n.Seen}
}

func apiRide(r safety.Ride) SafetyRide {
	out := SafetyRide{Id: r.ID, Asker: r.Asker, AskerId: r.AskerID, Note: r.Note, Status: SafetyRideStatus(r.Status), At: r.At, ExpiresAt: r.ExpiresAt, Answers: make([]SafetyRideAnswer, 0, len(r.Answers))}
	for _, a := range r.Answers {
		out.Answers = append(out.Answers, SafetyRideAnswer{MembershipId: a.MembershipID, Name: a.Name, Answer: a.Answer, EtaMin: a.EtaMin, EtaState: SafetyRideAnswerEtaState(a.EtaState), AnsweredAt: a.AnsweredAt})
	}
	return out
}

func apiFix(f *SafetyFix) *safety.Fix {
	if f == nil {
		return nil
	}
	out := safety.Fix{Lat: f.Lat, Lng: f.Lng}
	if f.AccuracyM != nil {
		out.AccuracyM = *f.AccuracyM
	}
	if f.At != nil {
		if t, err := time.Parse(time.RFC3339, *f.At); err == nil {
			out.At = t
		}
	}
	return &out
}

func apiPosition(p *safety.Position) *SafetyPosition {
	if p == nil {
		return nil
	}
	return &SafetyPosition{Lat: p.Lat, Lng: p.Lng, AccuracyM: p.AccuracyM, At: p.At, Live: p.Live}
}

func apiSOS(x safety.SOS) SafetySos {
	out := SafetySos{Id: x.ID, Subject: x.Subject, SubjectId: x.SubjectID, Note: x.Note, Practice: x.Practice, State: SafetySosState(x.State), At: x.At, LastSentAt: x.LastSentAt, ResolvedAt: x.ResolvedAt, Recipients: make([]SafetySosRecipient, 0, len(x.Recipients))}
	for _, r := range x.Recipients {
		out.Recipients = append(out.Recipients, SafetySosRecipient{MembershipId: r.MembershipID, Name: r.Name, State: SafetySosRecipientState(r.State), SentAt: r.SentAt, Response: r.Response, EtaMin: r.EtaMin, AnsweredAt: r.AnsweredAt, SharingDistance: truePtr(r.SharingDistance), DistanceM: positivePtr(r.DistanceM), Close: truePtr(r.Close)})
	}
	out.Position = apiPosition(x.Position)
	return out
}

func apiEmergencyCard(c safety.Card) EmergencyCard {
	out := EmergencyCard{MembershipId: c.MembershipID, Name: c.Name, Mine: c.Mine, Exists: c.Exists, Conditions: c.Conditions, Allergies: c.Allergies, Medications: c.Medications, Notes: c.Notes, LockScreen: c.LockScreen, UpdatedAt: c.UpdatedAt}
	if c.Mine {
		vs := make([]SafetyPerson, 0, len(c.Viewers))
		for _, v := range c.Viewers {
			vs = append(vs, SafetyPerson{MembershipId: v.MembershipID, Name: v.Name})
		}
		ws := make([]EmergencyCardView, 0, len(c.Views))
		for _, v := range c.Views {
			ws = append(ws, EmergencyCardView{ViewerId: v.ViewerID, Viewer: v.Viewer, At: v.At})
		}
		out.Viewers, out.Views = &vs, &ws
	}
	return out
}

func apiSafeJourney(j safety.Journey) SafeJourney {
	out := SafeJourney{Id: j.ID, Subject: j.Subject, SubjectId: j.SubjectID, Destination: j.Destination, Practice: j.Practice, State: j.State, StartedAt: j.StartedAt, ExpiresAt: j.ExpiresAt,
		CheckInEveryMin: j.CheckInEvery, NextCheckInAt: j.NextCheckInAt, GraceMin: j.GraceMin, Extensions: j.Extensions, ClosedAt: j.ClosedAt, Mine: j.Mine, Watching: j.Watching, Watchers: make([]SafeJourneyWatcher, 0, len(j.Watchers))}
	for _, w := range j.Watchers {
		out.Watchers = append(out.Watchers, SafeJourneyWatcher{MembershipId: w.MembershipID, Name: w.Name, State: w.State, RequestedAt: w.RequestedAt, AcknowledgedAt: w.AcknowledgedAt})
	}
	out.ShareLocation = &j.ShareLocation
	out.Position = apiPosition(j.Position)
	out.DetectsArrival = &j.DetectsArrival
	return out
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// truePtr and positivePtr leave an optional field out of the answer unless it carries something.
func truePtr(b bool) *bool {
	if !b {
		return nil
	}
	return &b
}

func positivePtr(n int) *int {
	if n <= 0 {
		return nil
	}
	return &n
}
