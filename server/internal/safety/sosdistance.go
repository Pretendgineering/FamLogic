package safety

import (
	"context"
	"math"
	"time"
)

// Distance rules for an SOS answer of "on my way" that also says "show how far away I am".
const (
	DistanceFor    = 90 * time.Minute // how long after the answer the distance may be shown
	CloseWithinM   = 150.0            // within this the contact is simply "close" and no distance is shown
	distanceRoundM = 100.0            // distances are rounded to this, so they never give away an exact spot
)

// Nearby says where a contact is, as the reader would see them on the map: it applies that contact's own
// sharing choices (audience, precision, pause) and their private zones, and says no when the reader may not
// see them or they are not sharing. It never returns a position the reader could not already see.
type Nearby func(ctx context.Context, group, reader, member string) (lat, lng float64, ok bool)

// addDistances fills in the distance for contacts who answered "on my way" and chose to show it. Only the
// sender calls this (the caller checks), so a contact never learns anything from another's distance. Nothing
// is stored: it is worked out now from what the sender may already see.
func (s *Service) addDistances(ctx context.Context, group string, x *SOS) {
	if s.Nearby == nil || x.Position == nil {
		return
	}
	now := s.now()
	for i := range x.Recipients {
		r := &x.Recipients[i]
		if !r.SharingDistance || r.Response != ResponseOnMyWay {
			continue
		}
		at, err := time.Parse(time.RFC3339, r.AnsweredAt)
		if err != nil || now.Sub(at) > DistanceFor {
			continue
		}
		lat, lng, ok := s.Nearby(ctx, group, x.SubjectID, r.MembershipID)
		if !ok {
			continue
		}
		m := metresBetween(x.Position.Lat, x.Position.Lng, lat, lng)
		if m <= CloseWithinM {
			r.Close = true
			continue
		}
		r.DistanceM = int(math.Round(m/distanceRoundM) * distanceRoundM)
	}
}

func metresBetween(lat1, lng1, lat2, lng2 float64) float64 {
	const earthM = 6371000.0
	rad := math.Pi / 180
	dLat := (lat2 - lat1) * rad
	dLng := (lng2 - lng1) * rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthM * math.Asin(math.Sqrt(a))
}
