package journeys

import (
	"context"
	"errors"

	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Near is told of each reading of a traveller that no privacy zone restricts. When an active journey
// to a saved place chose a "nearly there" distance and the traveller is now within it, the people with
// the ETA grant are told once. They learn only that the traveller is close, never where.
func (s *Service) Near(ctx context.Context, a records.Actor, member string, pt places.Point) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, place_id, proximity_m FROM journeys
		WHERE owner = ? AND group_id = ? AND status = 'active' AND proximity_m > 0 AND near_at = '' AND place_id <> '' AND expires_at > ?`, member, a.GroupID, stamp(s.now()))
	if err != nil {
		return err
	}
	type j struct {
		id, place string
		m         int
	}
	var list []j
	for rows.Next() {
		var x j
		if err := rows.Scan(&x.id, &x.place, &x.m); err != nil {
			rows.Close()
			return err
		}
		list = append(list, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, x := range list {
		pl, err := s.Places.Get(ctx, a, x.place)
		if err != nil {
			if errors.Is(err, records.ErrNotFound) || errors.Is(err, records.ErrNotAllowed) {
				continue
			}
			return err
		}
		if !isClose(pl, pt, float64(x.m)) {
			continue
		}
		res, err := s.DB.ExecContext(ctx, `UPDATE journeys SET near_at = ? WHERE id = ? AND near_at = ''`, stamp(s.now()), x.id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			s.tell(ctx, a.GroupID, x.id, "eta", member)
		}
	}
	return nil
}

// isClose is whether a point is inside the place or within the distance of its edge.
func isClose(pl places.Place, pt places.Point, within float64) bool {
	if pl.Contains(pt) {
		return true
	}
	if pl.Shape == places.Circle {
		return places.DistanceM(pl.Centre, pt)-float64(pl.RadiusM) <= within
	}
	for _, c := range pl.Corners {
		if places.DistanceM(c, pt) <= within {
			return true
		}
	}
	return false
}
