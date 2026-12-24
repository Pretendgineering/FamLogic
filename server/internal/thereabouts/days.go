package thereabouts

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Day is one day of someone's history in a month view (spec 06G, the History calendar): how many readings,
// roughly how far, and how many stays and minutes at saved places. A day with nothing is left out.
type Day struct {
	Day         string `json:"day"`
	Points      int    `json:"points"`
	DistanceM   int    `json:"distanceM"`
	Stays       int    `json:"stays"`
	PlaceMinute int    `json:"placeMinutes"`
}

// Days summarises one person's month, one entry for each day that has anything. It is built only from what History and
// Visits would show this same viewer: the readings are the ones they may see, at the precision they may see (so a blurred
// reading gives a blurred distance), and stays appear only for a viewer who may see Visits. A viewer with no right to the
// history gets the same answers as for a single day, so nothing here shows more than opening each day would.
func (s *Service) Days(ctx context.Context, a records.Actor, person, month string) ([]Day, error) {
	first, err := time.Parse("2006-01", month)
	if err != nil {
		return nil, ErrBad
	}
	out := []Day{}
	for d := first; d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
		day := d.Format("2006-01-02")
		pts, err := s.History(ctx, a, person, day)
		if err != nil {
			return nil, err
		}
		x := Day{Day: day, Points: len(pts), DistanceM: pathMetres(pts)}
		vs, err := s.Visits(ctx, a, person, day)
		switch {
		case err == nil:
			x.Stays = len(vs)
			for _, v := range vs {
				x.PlaceMinute += v.Minutes
			}
		case errors.Is(err, ErrNotFound):
			// This viewer may see the route but not the stays (a blurred share), so there is nothing to add.
		default:
			return nil, err
		}
		if x.Points > 0 || x.Stays > 0 {
			out = append(out, x)
		}
	}
	return out, nil
}

// pathMetres is the length of the line through the points in order, to the nearest ten metres.
func pathMetres(pts []Point) int {
	var m float64
	for i := 1; i < len(pts); i++ {
		m += haversineM(pts[i-1].Lat, pts[i-1].Lng, pts[i].Lat, pts[i].Lng)
	}
	return int(math.Round(m/10)) * 10
}

func haversineM(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371000.0
	rad := math.Pi / 180
	dLat, dLng := (lat2-lat1)*rad, (lng2-lng1)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * r * math.Asin(math.Sqrt(h))
}
