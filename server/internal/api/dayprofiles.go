package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/dayprofiles"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// DayProfileService is what the Day Profiles routes need.
type DayProfileService interface {
	Me(ctx context.Context, a records.Actor) (string, error)
	Abilities(ctx context.Context, a records.Actor) (canMake, canAssign, canSetMine bool)
	Profiles(ctx context.Context, a records.Actor) ([]dayprofiles.Profile, error)
	SaveProfile(ctx context.Context, a records.Actor, in dayprofiles.ProfileInput) (dayprofiles.Profile, error)
	RetireProfile(ctx context.Context, a records.Actor, id string) error
	AddRule(ctx context.Context, a records.Actor, in dayprofiles.RuleInput) (dayprofiles.Rule, error)
	AddOverride(ctx context.Context, a records.Actor, in dayprofiles.OverrideInput) (dayprofiles.Override, error)
	Remove(ctx context.Context, a records.Actor, id string) error
	Assignments(ctx context.Context, a records.Actor, subject string) (dayprofiles.Assignments, error)
	Days(ctx context.Context, a records.Actor, subject, from string, days int) ([]dayprofiles.Resolution, error)
	Preview(ctx context.Context, a records.Actor, subject, from string, days int, c dayprofiles.Change) ([]dayprofiles.Difference, error)
	ImportSchool(ctx context.Context, a records.Actor, subject, kindID, zone string, ics []byte, apply bool) (dayprofiles.SchoolImport, error)
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func apiDayRule(r dayprofiles.Rule) DayRule {
	return DayRule{Id: r.ID, Subject: optional(r.Subject), ProfileId: r.ProfileID, Weekdays: dayprofiles.WeekdaysList(r.Weekdays), From: optional(r.From), To: optional(r.To), EveryWeeks: &r.EveryWeeks}
}

func apiDayOverride(o dayprofiles.Override) DayOverride {
	return DayOverride{Id: o.ID, Subject: optional(o.Subject), ProfileId: o.ProfileID, From: o.From, To: o.To}
}

func apiDayResolution(r dayprofiles.Resolution) DayResolution {
	out := DayResolution{Date: r.Date, ProfileId: optional(r.ProfileID), Source: DayResolutionSource(r.Source), Conflict: r.Conflict, By: optional(r.By), Packing: optional(r.Packing)}
	if r.Scope != "" {
		sc := DayResolutionScope(r.Scope)
		out.Scope = &sc
	}
	if len(r.Others) > 0 {
		o := r.Others
		out.Others = &o
	}
	return out
}

func dayProfilesRoutes(mux *http.ServeMux, id Identity, gs Groups, ds DayProfileService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, dayprofiles.ErrNotFound):
			writeError(w, http.StatusNotFound, "No such person or kind of day.")
		case errors.Is(err, dayprofiles.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "You cannot do that here.")
		case errors.Is(err, dayprofiles.ErrBad), errors.Is(err, records.ErrBadInput):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "Something went wrong.")
		}
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "Send valid JSON with the fields the contract names.")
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
	// subject is the person asked about: the query value, or the caller.
	subject := func(r *http.Request, a records.Actor) (string, error) {
		if s := r.URL.Query().Get("subject"); s != "" {
			return s, nil
		}
		return ds.Me(r.Context(), a)
	}
	base := "/v1/groups/{groupId}/day-profiles"

	route("GET "+base+"/kinds", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ds.Profiles(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		me, err := ds.Me(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		canMake, canAssign, canSetMine := ds.Abilities(r.Context(), a)
		out := DayProfileList{Profiles: make([]DayProfile, 0, len(list)), Me: me, CanMake: canMake, CanAssign: canAssign, CanSetMine: &canSetMine}
		for _, p := range list {
			out.Profiles = append(out.Profiles, DayProfile{Id: p.ID, Name: p.Name, Color: p.Color, Icon: p.Icon, Handover: &p.Handover, Packing: optional(p.Packing)})
		}
		writeJSON(w, http.StatusOK, out)
	})
	save := func(status int, idFrom func(r *http.Request) string) func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		return func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in DayProfileRequest
			if !decode(w, r, &in) {
				return
			}
			p, err := ds.SaveProfile(r.Context(), a, dayprofiles.ProfileInput{ID: idFrom(r), Name: in.Name, Color: in.Color, Icon: str(in.Icon), Handover: in.Handover, Packing: in.Packing})
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, status, DayProfile{Id: p.ID, Name: p.Name, Color: p.Color, Icon: p.Icon, Handover: &p.Handover, Packing: optional(p.Packing)})
		}
	}
	route("POST "+base+"/kinds", true, save(http.StatusCreated, func(*http.Request) string { return "" }))
	route("PUT "+base+"/kinds/{profileId}", true, save(http.StatusOK, func(r *http.Request) string { return r.PathValue("profileId") }))
	route("DELETE "+base+"/kinds/{profileId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ds.RetireProfile(r.Context(), a, r.PathValue("profileId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/assignments", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		sub, err := subject(r, a)
		if err != nil {
			fail(w, err)
			return
		}
		as, err := ds.Assignments(r.Context(), a, sub)
		if err != nil {
			fail(w, err)
			return
		}
		out := DayAssignments{Rules: make([]DayRule, 0, len(as.Rules)), Overrides: make([]DayOverride, 0, len(as.Overrides))}
		for _, x := range as.Rules {
			out.Rules = append(out.Rules, apiDayRule(x))
		}
		for _, x := range as.Overrides {
			out.Overrides = append(out.Overrides, apiDayOverride(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	// who is the subject of a new rule or override: the named member, the whole group, or me.
	who := func(r *http.Request, a records.Actor, named *string, group *bool) (string, error) {
		if group != nil && *group {
			return "", nil
		}
		if named != nil && *named != "" {
			return *named, nil
		}
		return ds.Me(r.Context(), a)
	}
	ruleInput := func(r *http.Request, a records.Actor, in DayRuleRequest) (dayprofiles.RuleInput, error) {
		sub, err := who(r, a, in.Subject, in.Group)
		if err != nil {
			return dayprofiles.RuleInput{}, err
		}
		ri := dayprofiles.RuleInput{Subject: sub, ProfileID: in.ProfileId, From: str(in.From), To: str(in.To)}
		if in.Weekdays != nil {
			ri.Weekdays = *in.Weekdays
		}
		if in.EveryWeeks != nil {
			ri.EveryWeeks = *in.EveryWeeks
		}
		return ri, nil
	}
	overrideInput := func(r *http.Request, a records.Actor, in DayOverrideRequest) (dayprofiles.OverrideInput, error) {
		sub, err := who(r, a, in.Subject, in.Group)
		if err != nil {
			return dayprofiles.OverrideInput{}, err
		}
		return dayprofiles.OverrideInput{Subject: sub, ProfileID: in.ProfileId, From: in.From, To: in.To}, nil
	}
	route("POST "+base+"/rules", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in DayRuleRequest
		if !decode(w, r, &in) {
			return
		}
		ri, err := ruleInput(r, a, in)
		if err != nil {
			fail(w, err)
			return
		}
		rule, err := ds.AddRule(r.Context(), a, ri)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiDayRule(rule))
	})
	route("POST "+base+"/overrides", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in DayOverrideRequest
		if !decode(w, r, &in) {
			return
		}
		oi, err := overrideInput(r, a, in)
		if err != nil {
			fail(w, err)
			return
		}
		o, err := ds.AddOverride(r.Context(), a, oi)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiDayOverride(o))
	})
	route("POST "+base+"/school-import", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SchoolImportRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send the school calendar file as text, up to 2 MB")
			return
		}
		apply := in.Apply != nil && *in.Apply
		res, err := ds.ImportSchool(r.Context(), a, in.Subject, in.KindId, str(in.Zone), []byte(in.Ics), apply)
		if err != nil {
			fail(w, err)
			return
		}
		out := SchoolImportResult{Skipped: res.Skipped, Replaced: res.Replaced, Saved: res.Saved, Spans: []SchoolSpan{}}
		for _, sp := range res.Spans {
			out.Spans = append(out.Spans, SchoolSpan{From: sp.From, To: sp.To})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("DELETE "+base+"/assignments/{assignmentId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ds.Remove(r.Context(), a, r.PathValue("assignmentId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/days", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		sub, err := subject(r, a)
		if err != nil {
			fail(w, err)
			return
		}
		n := 14
		if v := r.URL.Query().Get("days"); v != "" {
			if n, err = strconv.Atoi(v); err != nil {
				writeError(w, http.StatusBadRequest, "That number of days is not valid.")
				return
			}
		}
		days, err := ds.Days(r.Context(), a, sub, r.URL.Query().Get("from"), n)
		if err != nil {
			fail(w, err)
			return
		}
		out := DayProfileDays{Days: make([]DayResolution, 0, len(days))}
		for _, d := range days {
			out.Days = append(out.Days, apiDayResolution(d))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/preview", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in DayPreviewRequest
		if !decode(w, r, &in) {
			return
		}
		sub := str(in.Subject)
		if sub == "" {
			var err error
			if sub, err = ds.Me(r.Context(), a); err != nil {
				fail(w, err)
				return
			}
		}
		from, n := str(in.From), 14
		if from == "" {
			from = time.Now().UTC().Format("2006-01-02")
		}
		if in.Days != nil {
			n = *in.Days
		}
		c := dayprofiles.Change{Group: in.Group != nil && *in.Group}
		if in.Rule != nil {
			ri, err := ruleInput(r, a, *in.Rule)
			if err != nil {
				fail(w, err)
				return
			}
			c.Rule = &ri
		}
		if in.Override != nil {
			oi, err := overrideInput(r, a, *in.Override)
			if err != nil {
				fail(w, err)
				return
			}
			c.Override = &oi
		}
		diffs, err := ds.Preview(r.Context(), a, sub, from, n, c)
		if err != nil {
			fail(w, err)
			return
		}
		out := DayPreview{Changes: make([]struct {
			After  DayResolution `json:"after"`
			Before DayResolution `json:"before"`
			Date   string        `json:"date"`
		}, 0, len(diffs))}
		for _, d := range diffs {
			out.Changes = append(out.Changes, struct {
				After  DayResolution `json:"after"`
				Before DayResolution `json:"before"`
				Date   string        `json:"date"`
			}{After: apiDayResolution(d.After), Before: apiDayResolution(d.Before), Date: d.Date})
		}
		writeJSON(w, http.StatusOK, out)
	})
}
