package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/trips"
)

// TripService is the trip planner the routes use.
type TripService interface {
	Create(ctx context.Context, a records.Actor, in trips.TripInput) (trips.Trip, error)
	Get(ctx context.Context, a records.Actor, id string) (trips.Trip, error)
	Trips(ctx context.Context, a records.Actor) ([]trips.Trip, error)
	Edit(ctx context.Context, a records.Actor, id string, base int, in trips.TripEdit, changeID string) (trips.Trip, error)
	SetAudience(ctx context.Context, a records.Actor, id string, aud policy.Audience) (trips.Trip, error)
	Remove(ctx context.Context, a records.Actor, id string) error
	AddStop(ctx context.Context, a records.Actor, tripID string, in trips.StopInput) (trips.Stop, error)
	EditStop(ctx context.Context, a records.Actor, id string, base int, in trips.StopEdit, changeID string) (trips.Stop, error)
	RemoveStop(ctx context.Context, a records.Actor, id string) error
	Itinerary(ctx context.Context, a records.Actor, tripID string) ([]trips.Stop, error)
	Reorder(ctx context.Context, a records.Actor, tripID string, order []trips.Move) ([]trips.Stop, error)
	AddBooking(ctx context.Context, a records.Actor, tripID string, in trips.BookingInput) (trips.Booking, error)
	Bookings(ctx context.Context, a records.Actor, tripID string) ([]trips.Booking, error)
	EditBooking(ctx context.Context, a records.Actor, id string, base int, in trips.BookingEdit, changeID string) (trips.Booking, error)
	RemoveBooking(ctx context.Context, a records.Actor, id string) error
	SetBookingReaders(ctx context.Context, a records.Actor, tripID string, readers []string) (trips.Trip, error)
	Copy(ctx context.Context, a records.Actor, fromID string, in trips.CopyInput) (trips.Trip, error)
	StartPacking(ctx context.Context, a records.Actor, tripID, templateID string, forMembers []string, changeID string) (trips.Packing, error)
	Packing(ctx context.Context, a records.Actor, tripID string) ([]trips.Packing, error)
	AddToCalendar(ctx context.Context, a records.Actor, tripID, calendarID, zone string) (trips.CalendarLink, error)
	RemoveFromCalendar(ctx context.Context, a records.Actor, tripID string) error
}

func apiTrip(t trips.Trip) Trip {
	aud := TaskAudience{Kind: TaskAudienceKind(t.Audience.Kind)}
	if len(t.Audience.IDs) > 0 {
		ids := t.Audience.IDs
		aud.Ids = &ids
	}
	readers := nonNil(t.BookingReaders)
	var cal *TripCalendarLink
	if t.Calendar != nil {
		cal = &TripCalendarLink{CalendarId: t.Calendar.Calendar, EventId: t.Calendar.Event, Zone: t.Calendar.Zone}
	}
	return Trip{Id: t.ID, Revision: t.Revision, Name: t.Name, Destination: t.Destination, Start: t.Start, End: t.End, Notes: t.Notes,
		Travelers: nonNil(t.Travelers), Guests: nonNil(t.Guests), Archived: t.Archived, Owner: t.Owner, Audience: aud, BookingReaders: &readers, Calendar: cal}
}

func apiTripStop(s trips.Stop) TripStop {
	return TripStop{Id: s.ID, Revision: s.Revision, TripId: s.Trip, Day: s.Day, Position: s.Position, Kind: TripStopKind(s.Kind), Title: s.Title,
		Place: s.Place, Start: s.Start, End: s.End, Notes: s.Notes}
}

func apiBooking(b trips.Booking) TripBooking {
	return TripBooking{Id: b.ID, Revision: b.Revision, TripId: b.Trip, Stop: b.Stop, Kind: TripBookingKind(b.Kind), Title: b.Title, Provider: b.Provider, Reference: b.Reference, Notes: b.Notes, Expires: &b.Expires}
}

func apiTripStops(l []trips.Stop) TripStopList {
	out := TripStopList{Stops: make([]TripStop, 0, len(l))}
	for _, s := range l {
		out.Stops = append(out.Stops, apiTripStop(s))
	}
	return out
}

func tripRoutes(mux *http.ServeMux, id Identity, gs Groups, ts TripService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, trips.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such trip")
		case errors.Is(err, trips.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, trips.ErrBad), errors.Is(err, records.ErrBadInput):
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
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	const base = "/v1/groups/{groupId}/trips"
	route("GET "+base, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ts.Trips(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := TripList{Trips: make([]Trip, 0, len(list))}
		for _, t := range list {
			out.Trips = append(out.Trips, apiTrip(t))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateTripRequest
		if !decode(w, r, &in) {
			return
		}
		c := trips.TripInput{Name: in.Name, Destination: deref(in.Destination), Start: deref(in.Start), End: deref(in.End), Notes: deref(in.Notes), ChangeID: in.ChangeId}
		if in.Travelers != nil {
			c.Travelers = *in.Travelers
		}
		if in.Guests != nil {
			c.Guests = *in.Guests
		}
		t, err := ts.Create(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiTrip(t))
	})
	route("POST "+base+"/{tripId}/copy", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CopyTripRequest
		if !decode(w, r, &in) {
			return
		}
		c := trips.CopyInput{Name: in.Name, Start: deref(in.Start), End: deref(in.End), ChangeID: in.ChangeId}
		if in.Travelers != nil {
			c.Travelers = *in.Travelers
		}
		if in.Guests != nil {
			c.Guests = *in.Guests
		}
		t, err := ts.Copy(r.Context(), a, r.PathValue("tripId"), c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiTrip(t))
	})
	route("GET "+base+"/{tripId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		t, err := ts.Get(r.Context(), a, r.PathValue("tripId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTrip(t))
	})
	route("PATCH "+base+"/{tripId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EditTripRequest
		if !decode(w, r, &in) {
			return
		}
		e := trips.TripEdit{Name: in.Name, Destination: in.Destination, Notes: in.Notes, Start: in.Start, End: in.End, Travelers: in.Travelers, Guests: in.Guests, Archived: in.Archived}
		t, err := ts.Edit(r.Context(), a, r.PathValue("tripId"), in.BaseRevision, e, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTrip(t))
	})
	route("DELETE "+base+"/{tripId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ts.Remove(r.Context(), a, r.PathValue("tripId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("PUT "+base+"/{tripId}/audience", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in TripAudienceRequest
		if !decode(w, r, &in) {
			return
		}
		t, err := ts.SetAudience(r.Context(), a, r.PathValue("tripId"), audienceOf(in.Audience))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTrip(t))
	})
	route("GET "+base+"/{tripId}/stops", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		l, err := ts.Itinerary(r.Context(), a, r.PathValue("tripId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTripStops(l))
	})
	route("POST "+base+"/{tripId}/stops", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateTripStopRequest
		if !decode(w, r, &in) {
			return
		}
		s, err := ts.AddStop(r.Context(), a, r.PathValue("tripId"), trips.StopInput{Day: deref(in.Day), Kind: string(in.Kind), Title: in.Title,
			Place: deref(in.Place), Start: deref(in.Start), End: deref(in.End), Notes: deref(in.Notes), ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiTripStop(s))
	})
	route("PATCH "+base+"/{tripId}/stops/{stopId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EditTripStopRequest
		if !decode(w, r, &in) {
			return
		}
		e := trips.StopEdit{Day: in.Day, Title: in.Title, Place: in.Place, Start: in.Start, End: in.End, Notes: in.Notes}
		if in.Kind != nil {
			k := string(*in.Kind)
			e.Kind = &k
		}
		s, err := ts.EditStop(r.Context(), a, r.PathValue("stopId"), in.BaseRevision, e, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTripStop(s))
	})
	route("DELETE "+base+"/{tripId}/stops/{stopId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ts.RemoveStop(r.Context(), a, r.PathValue("stopId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("PUT "+base+"/{tripId}/stop-order", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ReorderTripStopsRequest
		if !decode(w, r, &in) {
			return
		}
		order := make([]trips.Move, 0, len(in.Stops))
		for _, x := range in.Stops {
			order = append(order, trips.Move{ID: x.Id, Day: x.Day})
		}
		l, err := ts.Reorder(r.Context(), a, r.PathValue("tripId"), order)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTripStops(l))
	})
	route("GET "+base+"/{tripId}/bookings", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		l, err := ts.Bookings(r.Context(), a, r.PathValue("tripId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := TripBookingList{Bookings: make([]TripBooking, 0, len(l))}
		for _, b := range l {
			out.Bookings = append(out.Bookings, apiBooking(b))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/{tripId}/bookings", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateTripBookingRequest
		if !decode(w, r, &in) {
			return
		}
		b, err := ts.AddBooking(r.Context(), a, r.PathValue("tripId"), trips.BookingInput{Stop: deref(in.Stop), Kind: string(in.Kind), Title: in.Title,
			Provider: deref(in.Provider), Reference: deref(in.Reference), Notes: deref(in.Notes), Expires: deref(in.Expires), ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiBooking(b))
	})
	route("PATCH "+base+"/{tripId}/bookings/{bookingId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EditTripBookingRequest
		if !decode(w, r, &in) {
			return
		}
		e := trips.BookingEdit{Stop: in.Stop, Title: in.Title, Provider: in.Provider, Reference: in.Reference, Notes: in.Notes, Expires: in.Expires}
		if in.Kind != nil {
			k := string(*in.Kind)
			e.Kind = &k
		}
		b, err := ts.EditBooking(r.Context(), a, r.PathValue("bookingId"), in.BaseRevision, e, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiBooking(b))
	})
	route("DELETE "+base+"/{tripId}/bookings/{bookingId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ts.RemoveBooking(r.Context(), a, r.PathValue("bookingId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("PUT "+base+"/{tripId}/booking-readers", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in TripBookingReadersRequest
		if !decode(w, r, &in) {
			return
		}
		t, err := ts.SetBookingReaders(r.Context(), a, r.PathValue("tripId"), in.Readers)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTrip(t))
	})
	route("GET "+base+"/{tripId}/packing", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		l, err := ts.Packing(r.Context(), a, r.PathValue("tripId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := TripPackingList{Lists: make([]TripPacking, 0, len(l))}
		for _, p := range l {
			out.Lists = append(out.Lists, TripPacking{Id: p.ID, Title: p.Title})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/{tripId}/packing", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in StartTripPackingRequest
		if !decode(w, r, &in) {
			return
		}
		var forWho []string
		if in.For != nil {
			forWho = *in.For
		}
		p, err := ts.StartPacking(r.Context(), a, r.PathValue("tripId"), in.TemplateId, forWho, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, TripPacking{Id: p.ID, Title: p.Title})
	})
	route("PUT "+base+"/{tripId}/calendar", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in TripCalendarRequest
		if !decode(w, r, &in) {
			return
		}
		if _, err := ts.AddToCalendar(r.Context(), a, r.PathValue("tripId"), in.CalendarId, in.Zone); err != nil {
			fail(w, err)
			return
		}
		t, err := ts.Get(r.Context(), a, r.PathValue("tripId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiTrip(t))
	})
	route("DELETE "+base+"/{tripId}/calendar", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ts.RemoveFromCalendar(r.Context(), a, r.PathValue("tripId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
