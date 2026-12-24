package thereabouts

import (
	"context"
	"database/sql"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// VisitDays is how long arrival and departure history is kept (spec 06G).
const VisitDays = 90

// Visit is one stay at a saved place, as a reader may see it. LeftAt is empty while the stay goes on.
type Visit struct {
	ID        string `json:"id"`
	PlaceID   string `json:"placeId"`
	PlaceName string `json:"placeName"`
	Icon      string `json:"icon"`
	ArrivedAt string `json:"arrivedAt"`
	LeftAt    string `json:"leftAt"`
	Minutes   int    `json:"minutes"`
}

// PlaceList lists the places a person may see.
type PlaceList interface {
	List(ctx context.Context, a records.Actor) ([]places.Place, error)
}

// RecordVisit keeps one settled arrival or departure. It records only for someone whose history is on, and
// never from a reading a private zone restricts: an arrival inside a zone is not kept, and a departure into
// one drops that stay, so no time at a hidden place or leaving for one is ever stored.
func (s *Service) RecordVisit(ctx context.Context, a records.Actor, member, place, dir string, pt places.Point) error {
	set, err := s.load(ctx, member)
	if err != nil {
		return err
	}
	if !set.History {
		return nil
	}
	var zone Restriction
	if s.Zones != nil {
		if zone, err = s.Zones.Restrict(ctx, a.GroupID, member, pt.Lat, pt.Lng); err != nil {
			return err
		}
	}
	at := stamp(s.now())
	if dir == "arrive" {
		if zone.Mode != "" {
			return nil
		}
		_, err := s.DB.ExecContext(ctx, `INSERT INTO place_visits (id, membership_id, group_id, place_id, arrived_at) VALUES (?, ?, ?, ?, ?)`,
			ids.New("pv", s.now()), member, a.GroupID, place, at)
		return err
	}
	if zone.Mode != "" {
		_, err := s.DB.ExecContext(ctx, `DELETE FROM place_visits WHERE membership_id = ? AND place_id = ? AND left_at IS NULL`, member, place)
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE place_visits SET left_at = ? WHERE membership_id = ? AND place_id = ? AND left_at IS NULL`, at, member, place); err != nil {
		return err
	}
	return s.purgeVisits(ctx, member)
}

func (s *Service) purgeVisits(ctx context.Context, member string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM place_visits WHERE membership_id = ? AND arrived_at < ?`, member, stamp(s.now().AddDate(0, 0, -VisitDays)))
	return err
}

// PurgeVisits removes every visit past its 90 days, for people who stopped recording too.
func (s *Service) PurgeVisits(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM place_visits WHERE arrived_at < ?`, stamp(s.now().AddDate(0, 0, -VisitDays)))
	return err
}

// Visits returns one person's stays that began on one day (yyyy-mm-dd, UTC), oldest first. The owner sees
// their own. Anyone else needs the history grant, must be someone the owner currently shares with, and
// sees visits only when the owner shares exactly, since naming a place is more than an approximate area
// allows. They see only places they can see themselves. Everyone else gets "not found".
func (s *Service) Visits(ctx context.Context, a records.Actor, person, day string) ([]Visit, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	d, err := time.Parse("2006-01-02", day)
	if err != nil {
		return nil, ErrBad
	}
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, "view"); err != nil || !ok {
		if err != nil {
			return nil, err
		}
		return nil, ErrNotAllowed
	}
	set, err := s.load(ctx, person)
	if err != nil {
		return nil, err
	}
	var inGroup int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, person, a.GroupID).Scan(&inGroup); err != nil {
		return nil, err
	}
	owner := person == me
	if inGroup != 1 || (!owner && (!set.History || !contains(set.HistoryViewers, me) || !s.sees(set, me) || set.Precision != Exact)) {
		return nil, ErrNotFound
	}
	visible := map[string]places.Place{}
	if s.Places != nil {
		list, err := s.Places.List(ctx, a)
		if err != nil {
			return nil, err
		}
		for _, p := range list {
			visible[p.ID] = p
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, place_id, arrived_at, left_at FROM place_visits WHERE membership_id = ? AND arrived_at >= ? AND arrived_at < ? ORDER BY arrived_at`,
		person, stamp(d), stamp(d.AddDate(0, 0, 1)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Visit{}
	for rows.Next() {
		var id, place, arrived string
		var left sql.NullString
		if err := rows.Scan(&id, &place, &arrived, &left); err != nil {
			return nil, err
		}
		pl, ok := visible[place]
		if !ok {
			continue
		}
		v := Visit{ID: id, PlaceID: place, PlaceName: pl.Name, Icon: pl.Icon, ArrivedAt: arrived}
		if left.Valid {
			v.LeftAt = left.String
			v.Minutes = int(parse(left.String).Sub(parse(arrived)).Minutes())
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
