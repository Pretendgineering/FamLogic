package trips

import (
	"context"
	"fmt"
)

// Reusing a trip as a template (S32, spec 06S "reusable trip templates"; Proposed). A new trip starts from
// an earlier one the person can read, archived or not: its destination, notes and itinerary come across,
// with each stop's day moved by the same distance as the first day. Nothing private comes across: no
// bookings or confirmation numbers, no travelers or guests, no votes, packing lists or calendar entry.
// The new trip is readable by its maker and the travelers named for it, like any new trip.

// CopyInput names the new trip. Travelers and guests are the new trip's own.
type CopyInput struct {
	Name, Start, End  string
	Travelers, Guests []string
	ChangeID          string
}

// Copy makes a new trip from an earlier one and returns it. A repeated call with the same change id
// returns the same trip and adds no stop twice.
func (s *Service) Copy(ctx context.Context, a Actor, fromID string, in CopyInput) (Trip, error) {
	src, err := s.Get(ctx, a, fromID)
	if err != nil {
		return Trip{}, err
	}
	if in.ChangeID == "" {
		return Trip{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	stops, err := s.Itinerary(ctx, a, fromID)
	if err != nil {
		return Trip{}, err
	}
	nt, err := s.Create(ctx, a, TripInput{Name: in.Name, Destination: src.Destination, Start: in.Start, End: in.End, Notes: src.Notes,
		Travelers: in.Travelers, Guests: in.Guests, ChangeID: in.ChangeID})
	if err != nil {
		return Trip{}, err
	}
	shift, dated := 0, false
	if src.Start != "" && nt.Start != "" {
		a0, ok1 := day(src.Start)
		b0, ok2 := day(nt.Start)
		if ok1 && ok2 {
			shift, dated = int(b0.Sub(a0).Hours()/24), true
		}
	}
	for _, st := range stops {
		in2 := StopInput{Kind: st.Kind, Title: st.Title, Place: st.Place, Notes: st.Notes, ChangeID: in.ChangeID + "/stop/" + st.ID}
		if st.Day != "" && dated {
			if d, ok := day(st.Day); ok {
				in2.Day = d.AddDate(0, 0, shift).Format("2006-01-02")
				in2.Start, in2.End = st.Start, st.End
			}
		}
		if _, err := s.AddStop(ctx, a, nt.ID, in2); err != nil {
			// A stop that falls outside the new dates comes across unscheduled instead of failing the copy.
			in2.Day, in2.Start, in2.End = "", "", ""
			if _, err2 := s.AddStop(ctx, a, nt.ID, in2); err2 != nil {
				return nt, err2
			}
		}
	}
	return nt, nil
}
