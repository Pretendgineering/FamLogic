package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/health"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// HealthService is the health records the routes use.
type HealthService interface {
	NameCarer(ctx context.Context, a records.Actor, in health.CareInput) (health.CareGrant, error)
	Care(ctx context.Context, a records.Actor) ([]health.CareGrant, error)
	EndCare(ctx context.Context, a records.Actor, id string) error
	ReadFor(ctx context.Context, a records.Actor, subject string) (health.CareRecords, error)
	CareDose(ctx context.Context, a records.Actor, subject, medicine string, in health.DoseInput) (health.Dose, string, error)
	RemoveCareDose(ctx context.Context, a records.Actor, id string) error
	CareAddAppointment(ctx context.Context, a records.Actor, subject string, in health.AppointmentInput) (health.Appointment, error)
	CareAddIllness(ctx context.Context, a records.Actor, subject string, in health.IllnessInput) (health.Illness, error)
	CareRemoveAppointment(ctx context.Context, a records.Actor, id string) error
	CareRemoveIllness(ctx context.Context, a records.Actor, id string) error
	Add(ctx context.Context, a records.Actor, in health.Input) (health.Entry, error)
	List(ctx context.Context, a records.Actor, f health.Filter) ([]health.Entry, error)
	Edit(ctx context.Context, a records.Actor, id string, base int, in health.Edit, changeID string) (health.Entry, error)
	Remove(ctx context.Context, a records.Actor, id string) error
	AddMedicine(ctx context.Context, a records.Actor, in health.MedicineInput) (health.Medicine, error)
	ListMedicines(ctx context.Context, a records.Actor) ([]health.Medicine, error)
	EditMedicine(ctx context.Context, a records.Actor, id string, base int, in health.MedicineEdit, changeID string) (health.Medicine, error)
	RemoveMedicine(ctx context.Context, a records.Actor, id string) error
	AddDose(ctx context.Context, a records.Actor, medicine string, in health.DoseInput) (health.Dose, string, error)
	ListDoses(ctx context.Context, a records.Actor, medicine string) ([]health.Dose, error)
	RemoveDose(ctx context.Context, a records.Actor, id string) error
	AddCondition(ctx context.Context, a records.Actor, in health.ConditionInput) (health.Condition, error)
	ListConditions(ctx context.Context, a records.Actor) ([]health.Condition, error)
	EditCondition(ctx context.Context, a records.Actor, id string, base int, in health.ConditionEdit, changeID string) (health.Condition, error)
	RemoveCondition(ctx context.Context, a records.Actor, id string) error
	AddAppointment(ctx context.Context, a records.Actor, in health.AppointmentInput) (health.Appointment, error)
	ListAppointments(ctx context.Context, a records.Actor) ([]health.Appointment, error)
	EditAppointment(ctx context.Context, a records.Actor, id string, base int, in health.AppointmentEdit, changeID string) (health.Appointment, error)
	RemoveAppointment(ctx context.Context, a records.Actor, id string) error
	AddIllness(ctx context.Context, a records.Actor, in health.IllnessInput) (health.Illness, error)
	ListIllnesses(ctx context.Context, a records.Actor) ([]health.Illness, error)
	EditIllness(ctx context.Context, a records.Actor, id string, base int, in health.IllnessEdit, changeID string) (health.Illness, error)
	RemoveIllness(ctx context.Context, a records.Actor, id string) error
}

func apiHealthEntry(e health.Entry) HealthEntry {
	out := HealthEntry{Id: e.ID, Revision: e.Revision, Kind: HealthEntryKind(e.Kind), Value: e.Value, Unit: e.Unit, At: e.At,
		Source: HealthEntrySource(e.Source), Metric: optional(e.Metric), StartedAt: optional(e.From), Note: optional(e.Note)}
	if e.Quality > 0 {
		q := e.Quality
		out.Quality = &q
	}
	if e.Kind == health.KindSleep {
		n := e.Nap
		out.Nap = &n
	}
	return out
}

func apiMedicine(m health.Medicine) HealthMedicine {
	return HealthMedicine{Id: m.ID, Revision: m.Revision, Name: m.Name, Dose: m.Dose, Note: m.Note, MinGapMinutes: m.MinGapMinutes, RefillOn: m.RefillOn, StoppedOn: m.StoppedOn}
}

func apiDose(d health.Dose) HealthDose {
	return HealthDose{Id: d.ID, MedicineId: d.MedicineID, At: d.At, Outcome: HealthDoseOutcome(d.Outcome), Note: optional(d.Note), By: optional(d.By)}
}

func apiCondition(c health.Condition) HealthCondition {
	return HealthCondition{Id: c.ID, Revision: c.Revision, Kind: HealthConditionKind(c.Kind), Name: c.Name, Detail: c.Detail, Since: c.Since, EndedOn: c.EndedOn}
}

func apiAppointment(a health.Appointment) HealthAppointment {
	return HealthAppointment{Id: a.ID, Revision: a.Revision, Title: a.Title, Day: a.On, Questions: a.Questions, Notes: a.Notes, Done: a.Done, By: optional(a.By)}
}

func apiIllness(i health.Illness) HealthIllness {
	log := make([]HealthIllnessLine, 0, len(i.Log))
	for _, l := range i.Log {
		log = append(log, HealthIllnessLine{Day: l.On, Text: l.Text})
	}
	return HealthIllness{Id: i.ID, Revision: i.Revision, Title: i.Title, Started: i.Started, Ended: i.Ended, Log: log, By: optional(i.By)}
}

func illnessLines(in []HealthIllnessLine) []health.IllnessLine {
	out := make([]health.IllnessLine, 0, len(in))
	for _, l := range in {
		out = append(out, health.IllnessLine{On: l.Day, Text: l.Text})
	}
	return out
}

func healthRoutes(mux *http.ServeMux, id Identity, gs Groups, hs HealthService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var cf *records.ConflictError
		switch {
		case errors.Is(err, health.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such entry")
		case errors.Is(err, health.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.As(err, &cf):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, health.ErrBad), errors.Is(err, records.ErrBadInput):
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
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	base := "/v1/groups/{groupId}/health/entries"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		q := r.URL.Query()
		f := health.Filter{Kind: q.Get("kind"), Metric: q.Get("metric"), From: q.Get("since"), To: q.Get("until")}
		if v := q.Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 1000 {
				writeError(w, http.StatusBadRequest, "limit is a whole number from 1 to 1000")
				return
			}
			f.Limit = n
		}
		list, err := hs.List(r.Context(), a, f)
		if err != nil {
			fail(w, err)
			return
		}
		out := HealthEntryList{Entries: make([]HealthEntry, 0, len(list))}
		for _, e := range list {
			out.Entries = append(out.Entries, apiHealthEntry(e))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddHealthEntryRequest
		if !decode(w, r, &in) {
			return
		}
		src := ""
		if in.Source != nil {
			src = string(*in.Source)
		}
		q, nap := 0, false
		if in.Quality != nil {
			q = *in.Quality
		}
		if in.Nap != nil {
			nap = *in.Nap
		}
		e, err := hs.Add(r.Context(), a, health.Input{Kind: string(in.Kind), Metric: str(in.Metric), Value: str(in.Value), Unit: str(in.Unit),
			At: str(in.At), From: str(in.StartedAt), Source: src, Note: str(in.Note), Quality: q, Nap: nap, ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiHealthEntry(e))
	})
	route("PATCH "+base+"/{entryId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EditHealthEntryRequest
		if !decode(w, r, &in) {
			return
		}
		ed := health.Edit{Metric: in.Metric, Value: in.Value, Unit: in.Unit, At: in.At, From: in.StartedAt, Note: in.Note, Quality: in.Quality, Nap: in.Nap}
		if in.Source != nil {
			s := string(*in.Source)
			ed.Source = &s
		}
		e, err := hs.Edit(r.Context(), a, r.PathValue("entryId"), in.BaseRevision, ed, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiHealthEntry(e))
	})
	route("DELETE "+base+"/{entryId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := hs.Remove(r.Context(), a, r.PathValue("entryId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET /v1/groups/{groupId}/health/medicines", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := hs.ListMedicines(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := HealthMedicineList{Medicines: make([]HealthMedicine, 0, len(list))}
		for _, m := range list {
			out.Medicines = append(out.Medicines, apiMedicine(m))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST /v1/groups/{groupId}/health/medicines", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddHealthMedicineRequest
		if !decode(w, r, &in) {
			return
		}
		gap := 0
		if in.MinGapMinutes != nil {
			gap = *in.MinGapMinutes
		}
		m, err := hs.AddMedicine(r.Context(), a, health.MedicineInput{Name: in.Name, Dose: str(in.Dose), Note: str(in.Note), RefillOn: str(in.RefillOn), StoppedOn: str(in.StoppedOn), MinGapMinutes: gap, ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiMedicine(m))
	})
	route("PATCH /v1/groups/{groupId}/health/medicines/{medicineId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EditHealthMedicineRequest
		if !decode(w, r, &in) {
			return
		}
		m, err := hs.EditMedicine(r.Context(), a, r.PathValue("medicineId"), in.BaseRevision, health.MedicineEdit{Name: in.Name, Dose: in.Dose, Note: in.Note, RefillOn: in.RefillOn, StoppedOn: in.StoppedOn, MinGapMinutes: in.MinGapMinutes}, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiMedicine(m))
	})
	route("DELETE /v1/groups/{groupId}/health/medicines/{medicineId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := hs.RemoveMedicine(r.Context(), a, r.PathValue("medicineId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET /v1/groups/{groupId}/health/medicines/{medicineId}/doses", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := hs.ListDoses(r.Context(), a, r.PathValue("medicineId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := HealthDoseList{Doses: make([]HealthDose, 0, len(list))}
		for _, d := range list {
			out.Doses = append(out.Doses, apiDose(d))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST /v1/groups/{groupId}/health/medicines/{medicineId}/doses", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddHealthDoseRequest
		if !decode(w, r, &in) {
			return
		}
		outcome := ""
		if in.Outcome != nil {
			outcome = string(*in.Outcome)
		}
		d, warn, err := hs.AddDose(r.Context(), a, r.PathValue("medicineId"), health.DoseInput{At: str(in.At), Outcome: outcome, Note: str(in.Note), ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, HealthDoseAdded{Dose: apiDose(d), Warning: optional(warn)})
	})
	route("DELETE /v1/groups/{groupId}/health/doses/{doseId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := hs.RemoveDose(r.Context(), a, r.PathValue("doseId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET /v1/groups/{groupId}/health/conditions", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := hs.ListConditions(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := HealthConditionList{Conditions: make([]HealthCondition, 0, len(list))}
		for _, c := range list {
			out.Conditions = append(out.Conditions, apiCondition(c))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST /v1/groups/{groupId}/health/conditions", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddHealthConditionRequest
		if !decode(w, r, &in) {
			return
		}
		c, err := hs.AddCondition(r.Context(), a, health.ConditionInput{Kind: string(in.Kind), Name: in.Name, Detail: str(in.Detail), Since: str(in.Since), EndedOn: str(in.EndedOn), ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiCondition(c))
	})
	route("PATCH /v1/groups/{groupId}/health/conditions/{conditionId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EditHealthConditionRequest
		if !decode(w, r, &in) {
			return
		}
		c, err := hs.EditCondition(r.Context(), a, r.PathValue("conditionId"), in.BaseRevision, health.ConditionEdit{Name: in.Name, Detail: in.Detail, Since: in.Since, EndedOn: in.EndedOn}, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiCondition(c))
	})
	route("DELETE /v1/groups/{groupId}/health/conditions/{conditionId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := hs.RemoveCondition(r.Context(), a, r.PathValue("conditionId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET /v1/groups/{groupId}/health/appointments", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := hs.ListAppointments(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := HealthAppointmentList{Appointments: make([]HealthAppointment, 0, len(list))}
		for _, v := range list {
			out.Appointments = append(out.Appointments, apiAppointment(v))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST /v1/groups/{groupId}/health/appointments", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddHealthAppointmentRequest
		if !decode(w, r, &in) {
			return
		}
		qs := []string{}
		if in.Questions != nil {
			qs = *in.Questions
		}
		v, err := hs.AddAppointment(r.Context(), a, health.AppointmentInput{Title: in.Title, On: str(in.Day), Notes: str(in.Notes), Questions: qs, ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiAppointment(v))
	})
	route("PATCH /v1/groups/{groupId}/health/appointments/{appointmentId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EditHealthAppointmentRequest
		if !decode(w, r, &in) {
			return
		}
		v, err := hs.EditAppointment(r.Context(), a, r.PathValue("appointmentId"), in.BaseRevision, health.AppointmentEdit{Title: in.Title, On: in.Day, Notes: in.Notes, Questions: in.Questions, Done: in.Done}, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiAppointment(v))
	})
	route("DELETE /v1/groups/{groupId}/health/appointments/{appointmentId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := hs.RemoveAppointment(r.Context(), a, r.PathValue("appointmentId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET /v1/groups/{groupId}/health/illnesses", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := hs.ListIllnesses(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := HealthIllnessList{Illnesses: make([]HealthIllness, 0, len(list))}
		for _, v := range list {
			out.Illnesses = append(out.Illnesses, apiIllness(v))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST /v1/groups/{groupId}/health/illnesses", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddHealthIllnessRequest
		if !decode(w, r, &in) {
			return
		}
		var log []health.IllnessLine
		if in.Log != nil {
			log = illnessLines(*in.Log)
		}
		v, err := hs.AddIllness(r.Context(), a, health.IllnessInput{Title: in.Title, Started: in.Started, Ended: str(in.Ended), Log: log, ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiIllness(v))
	})
	route("PATCH /v1/groups/{groupId}/health/illnesses/{illnessId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EditHealthIllnessRequest
		if !decode(w, r, &in) {
			return
		}
		ed := health.IllnessEdit{Title: in.Title, Started: in.Started, Ended: in.Ended}
		if in.Log != nil {
			l := illnessLines(*in.Log)
			ed.Log = &l
		}
		v, err := hs.EditIllness(r.Context(), a, r.PathValue("illnessId"), in.BaseRevision, ed, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiIllness(v))
	})
	route("DELETE /v1/groups/{groupId}/health/illnesses/{illnessId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := hs.RemoveIllness(r.Context(), a, r.PathValue("illnessId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET /v1/groups/{groupId}/health/care", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := hs.Care(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := HealthCareList{Grants: make([]HealthCareGrant, 0, len(list))}
		for _, g := range list {
			out.Grants = append(out.Grants, apiCareGrant(g))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST /v1/groups/{groupId}/health/care", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in NameHealthCarerRequest
		if !decode(w, r, &in) {
			return
		}
		ci := health.CareInput{Carer: in.Carer, Subject: str(in.Subject), EndsOn: str(in.EndsOn), LogDoses: in.LogDoses != nil && *in.LogDoses,
			ReadEpisodes: in.ReadEpisodes != nil && *in.ReadEpisodes, AddEpisodes: in.AddEpisodes != nil && *in.AddEpisodes}
		if in.Sections != nil {
			for _, x := range *in.Sections {
				ci.Sections = append(ci.Sections, string(x))
			}
		}
		g, err := hs.NameCarer(r.Context(), a, ci)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiCareGrant(g))
	})
	route("DELETE /v1/groups/{groupId}/health/care/{grantId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := hs.EndCare(r.Context(), a, r.PathValue("grantId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET /v1/groups/{groupId}/health/care/{memberId}/records", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		got, err := hs.ReadFor(r.Context(), a, r.PathValue("memberId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := HealthCareRecords{Sections: []HealthCareRecordsSections{}, Entries: make([]HealthEntry, 0, len(got.Entries)), Medicines: make([]HealthMedicine, 0, len(got.Medicines)), Conditions: make([]HealthCondition, 0, len(got.Conditions))}
		for _, x := range got.Sections {
			out.Sections = append(out.Sections, HealthCareRecordsSections(x))
		}
		for _, e := range got.Entries {
			out.Entries = append(out.Entries, apiHealthEntry(e))
		}
		for _, m := range got.Medicines {
			out.Medicines = append(out.Medicines, apiMedicine(m))
		}
		for _, c := range got.Conditions {
			out.Conditions = append(out.Conditions, apiCondition(c))
		}
		if len(got.Doses) > 0 {
			ds := make([]HealthDose, 0, len(got.Doses))
			for _, d := range got.Doses {
				ds = append(ds, apiDose(d))
			}
			out.Doses = &ds
		}
		if got.CanLog {
			t := true
			out.CanLog = &t
		}
		if got.ReadEpisodes {
			t := true
			out.ReadEpisodes = &t
			if got.CanAddEpisodes {
				out.CanAddEpisodes = &t
			}
			aps := make([]HealthAppointment, 0, len(got.Appointments))
			for _, x := range got.Appointments {
				aps = append(aps, apiAppointment(x))
			}
			ills := make([]HealthIllness, 0, len(got.Illnesses))
			for _, x := range got.Illnesses {
				ills = append(ills, apiIllness(x))
			}
			out.Appointments, out.Illnesses = &aps, &ills
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST /v1/groups/{groupId}/health/care/{memberId}/medicines/{medicineId}/doses", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddHealthDoseRequest
		if !decode(w, r, &in) {
			return
		}
		outcome := ""
		if in.Outcome != nil {
			outcome = string(*in.Outcome)
		}
		d, warn, err := hs.CareDose(r.Context(), a, r.PathValue("memberId"), r.PathValue("medicineId"), health.DoseInput{At: str(in.At), Outcome: outcome, Note: str(in.Note), ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, HealthDoseAdded{Dose: apiDose(d), Warning: optional(warn)})
	})
	route("POST /v1/groups/{groupId}/health/care/{memberId}/appointments", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddHealthAppointmentRequest
		if !decode(w, r, &in) {
			return
		}
		qs := []string{}
		if in.Questions != nil {
			qs = *in.Questions
		}
		v, err := hs.CareAddAppointment(r.Context(), a, r.PathValue("memberId"), health.AppointmentInput{Title: in.Title, On: str(in.Day), Notes: str(in.Notes), Questions: qs, ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiAppointment(v))
	})
	route("POST /v1/groups/{groupId}/health/care/{memberId}/illnesses", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddHealthIllnessRequest
		if !decode(w, r, &in) {
			return
		}
		var log []health.IllnessLine
		if in.Log != nil {
			log = illnessLines(*in.Log)
		}
		v, err := hs.CareAddIllness(r.Context(), a, r.PathValue("memberId"), health.IllnessInput{Title: in.Title, Started: in.Started, Ended: str(in.Ended), Log: log, ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiIllness(v))
	})
	route("DELETE /v1/groups/{groupId}/health/care/appointments/{appointmentId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := hs.CareRemoveAppointment(r.Context(), a, r.PathValue("appointmentId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("DELETE /v1/groups/{groupId}/health/care/illnesses/{illnessId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := hs.CareRemoveIllness(r.Context(), a, r.PathValue("illnessId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("DELETE /v1/groups/{groupId}/health/care/doses/{doseId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := hs.RemoveCareDose(r.Context(), a, r.PathValue("doseId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func apiCareGrant(g health.CareGrant) HealthCareGrant {
	out := HealthCareGrant{Id: g.ID, Subject: g.SubjectID, Carer: g.CarerID, NamedBy: g.NamedBy, CreatedAt: g.CreatedAt, Mine: g.Mine, CanEnd: g.CanEnd, LogDoses: boolPtr(g.LogDoses), ReadEpisodes: boolPtr(g.ReadEpisodes), AddEpisodes: boolPtr(g.AddEpisodes), Sections: make([]HealthCareGrantSections, 0, len(g.Sections))}
	for _, x := range g.Sections {
		out.Sections = append(out.Sections, HealthCareGrantSections(x))
	}
	if g.EndsOn != "" {
		e := g.EndsOn
		out.EndsOn = &e
	}
	return out
}

func boolPtr(b bool) *bool {
	if !b {
		return nil
	}
	return &b
}
