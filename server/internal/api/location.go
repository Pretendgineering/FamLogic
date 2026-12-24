package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/thereabouts"
)

// LocationService is location sharing as the routes use it.
type LocationService interface {
	Settings(ctx context.Context, a records.Actor) (thereabouts.Settings, error)
	SetSettings(ctx context.Context, a records.Actor, in thereabouts.Settings) (thereabouts.Settings, error)
	Pause(ctx context.Context, a records.Actor, minutes int) (thereabouts.Settings, error)
	Report(ctx context.Context, a records.Actor, p thereabouts.Position) (bool, error)
	People(ctx context.Context, a records.Actor) ([]thereabouts.Person, error)
	Viewers(ctx context.Context, a records.Actor) ([]thereabouts.Viewer, error)
	Visits(ctx context.Context, a records.Actor, person, day string) ([]thereabouts.Visit, error)
	Days(ctx context.Context, a records.Actor, person, month string) ([]thereabouts.Day, error)
	History(ctx context.Context, a records.Actor, person, day string) ([]thereabouts.Point, error)
	DeleteHistory(ctx context.Context, a records.Actor, from string) error
	Export(ctx context.Context, a records.Actor, from, to, format string) ([]byte, string, string, error)
}

func apiLocationSettings(s thereabouts.Settings) LocationSettings {
	v := s.Viewers
	if v == nil {
		v = []string{}
	}
	hv := s.HistoryViewers
	if hv == nil {
		hv = []string{}
	}
	return LocationSettings{Enabled: s.Enabled, Audience: LocationSettingsAudience(s.Audience), Viewers: v, Precision: LocationSettingsPrecision(s.Precision),
		Mode: LocationSettingsMode(s.Mode), Until: s.Until, History: s.History, HistoryViewers: &hv, PausedUntil: s.PausedUntil, Sharing: s.Sharing, Battery: &s.Battery, HistoryDays: apiHistoryDays(s.HistoryDays)}
}

func locationRoutes(mux *http.ServeMux, id Identity, gs Groups, ls LocationService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, thereabouts.ErrNotFound):
			writeError(w, http.StatusNotFound, "not found")
		case errors.Is(err, thereabouts.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, thereabouts.ErrBad), errors.Is(err, records.ErrBadInput):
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
	settings := func(w http.ResponseWriter, s thereabouts.Settings, err error) {
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiLocationSettings(s))
	}
	base := "/v1/groups/{groupId}/location"
	route("GET "+base+"/settings", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		s, err := ls.Settings(r.Context(), a)
		settings(w, s, err)
	})
	route("PUT "+base+"/settings", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LocationSettings
		if !decode(w, r, &in) {
			return
		}
		s, err := ls.SetSettings(r.Context(), a, thereabouts.Settings{Enabled: in.Enabled, Audience: string(in.Audience), Viewers: in.Viewers, Precision: string(in.Precision),
			Mode: string(in.Mode), Until: in.Until, History: in.History, HistoryViewers: derefStrings(in.HistoryViewers), Battery: in.Battery != nil && *in.Battery, HistoryDays: historyDays(in.HistoryDays)})
		settings(w, s, err)
	})
	route("POST "+base+"/pause", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LocationPause
		if !decode(w, r, &in) {
			return
		}
		s, err := ls.Pause(r.Context(), a, in.Minutes)
		settings(w, s, err)
	})
	route("DELETE "+base+"/pause", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		s, err := ls.Pause(r.Context(), a, 0)
		settings(w, s, err)
	})
	route("POST "+base+"/report", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LocationReading
		if !decode(w, r, &in) {
			return
		}
		acc := 0.0
		if in.AccuracyM != nil {
			acc = *in.AccuracyM
		}
		kept, err := ls.Report(r.Context(), a, thereabouts.Position{Lat: in.Lat, Lng: in.Lng, AccuracyM: acc, BatteryPercent: in.BatteryPercent, Charging: in.Charging})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, LocationReportResult{Kept: kept})
	})
	route("GET "+base+"/people", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ls.People(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := LocationPeople{People: make([]LocationPerson, 0, len(list))}
		for _, p := range list {
			x := LocationPerson{MembershipId: p.MembershipID, State: LocationPersonState(p.State), At: p.At}
			if p.Position != nil {
				x.Position = &LocationShown{Lat: p.Position.Lat, Lng: p.Position.Lng, AccuracyM: p.Position.AccuracyM, Precision: LocationShownPrecision(p.Position.Precision)}
			}
			if p.Status != "" {
				st := p.Status
				x.Status = &st
			}
			if p.Battery != nil {
				x.Battery = &LocationBattery{Percent: p.Battery.Percent, Charging: p.Battery.Charging}
			}
			out.People = append(out.People, x)
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base+"/history", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		pts, err := ls.History(r.Context(), a, r.URL.Query().Get("person"), r.URL.Query().Get("day"))
		if err != nil {
			fail(w, err)
			return
		}
		out := LocationHistory{Points: make([]LocationHistoryPoint, 0, len(pts))}
		for _, p := range pts {
			out.Points = append(out.Points, LocationHistoryPoint{At: p.At, Lat: p.Lat, Lng: p.Lng, AccuracyM: p.AccuracyM, Precision: LocationHistoryPointPrecision(p.Precision)})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base+"/history/days", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		ds, err := ls.Days(r.Context(), a, r.URL.Query().Get("person"), r.URL.Query().Get("month"))
		if err != nil {
			fail(w, err)
			return
		}
		out := LocationHistoryDays{Days: make([]LocationHistoryDay, 0, len(ds))}
		for _, d := range ds {
			out.Days = append(out.Days, LocationHistoryDay{Day: d.Day, Points: d.Points, DistanceM: d.DistanceM, Stays: d.Stays, PlaceMinutes: d.PlaceMinute})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base+"/history/visits", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		vs, err := ls.Visits(r.Context(), a, r.URL.Query().Get("person"), r.URL.Query().Get("day"))
		if err != nil {
			fail(w, err)
			return
		}
		out := LocationVisits{Visits: make([]LocationVisit, 0, len(vs))}
		for _, v := range vs {
			out.Visits = append(out.Visits, LocationVisit{Id: v.ID, PlaceId: v.PlaceID, PlaceName: v.PlaceName, Icon: v.Icon, ArrivedAt: v.ArrivedAt, LeftAt: v.LeftAt, Minutes: v.Minutes})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base+"/history/export", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		q := r.URL.Query()
		body, ct, name, err := ls.Export(r.Context(), a, q.Get("from"), q.Get("to"), q.Get("format"))
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})
	route("DELETE "+base+"/history", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ls.DeleteHistory(r.Context(), a, r.URL.Query().Get("from")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/viewers", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ls.Viewers(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := LocationViewers{Viewers: make([]LocationViewer, 0, len(list))}
		for _, v := range list {
			out.Viewers = append(out.Viewers, LocationViewer{MembershipId: v.MembershipID, Precision: LocationViewerPrecision(v.Precision)})
		}
		writeJSON(w, http.StatusOK, out)
	})
}

func derefStrings(p *[]string) []string {
	if p == nil {
		return nil
	}
	return *p
}

// historyDays reads the optional retention: left out means the 06G default of 30 days, and 0 on the
// wire is the explicit keep-until-deleted choice.
func historyDays(p *int) int {
	switch {
	case p == nil:
		return thereabouts.HistoryDays
	case *p == 0:
		return thereabouts.KeepForever
	}
	return *p
}

func apiHistoryDays(d int) *int {
	if d == thereabouts.KeepForever {
		d = 0
	}
	return &d
}
