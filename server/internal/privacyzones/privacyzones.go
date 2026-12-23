// Package privacyzones keeps a person's private boundaries (spec 06F, IDEA-049). A zone says what
// everyone else may see while the person is inside it: nothing at all (hidden), words of their
// choosing (a custom status), or a coarser position. Rules are evaluated before anything is kept
// for history or shown. A zone's name, place and rule are sealed and belong to its owner alone;
// no reader is ever told a zone exists. Overlapping zones take the most restrictive rule.
package privacyzones

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/thereabouts"
)

// Area gates the map.
const Area = "map"

// Numbers.
const (
	MinRadiusM = 25
	MaxRadiusM = 5000
	MaxZones   = 30
	maxText    = 60
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that private zone is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Zone is one private boundary, as its owner sees it.
type Zone struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	RadiusM int     `json:"radiusM"`
	Mode    string  `json:"mode"`
	Status  string  `json:"status"`
	Until   string  `json:"until"`
}

// Input makes a zone.
type Input struct {
	Name    string
	Lat     float64
	Lng     float64
	RadiusM int
	Mode    string
	Status  string
	Until   string // empty for always; otherwise a time after which the zone no longer applies
}

// Service keeps zones.
type Service struct {
	DB    *sql.DB
	Allow records.Authorize
	Seal  records.Sealer
	Clock func() time.Time
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z") }

func (s *Service) member(ctx context.Context, a records.Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (s *Service) may(ctx context.Context, a records.Actor) error {
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, "view"); err != nil || !ok {
		if err != nil {
			return err
		}
		return ErrNotAllowed
	}
	return nil
}

func aad(id string) []byte { return []byte("zone:" + id) }

// Create keeps a zone for the actor.
func (s *Service) Create(ctx context.Context, a records.Actor, in Input) (Zone, error) {
	if err := s.may(ctx, a); err != nil {
		return Zone{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Zone{}, err
	}
	in.Name, in.Status = strings.TrimSpace(in.Name), strings.TrimSpace(in.Status)
	switch in.Mode {
	case thereabouts.ZoneHidden, thereabouts.ZoneCity, thereabouts.ZoneApproximate:
		in.Status = ""
	case thereabouts.ZoneStatus:
		if in.Status == "" {
			return Zone{}, ErrBad
		}
	default:
		return Zone{}, ErrBad
	}
	if in.Name == "" || utf8.RuneCountInString(in.Name) > maxText || utf8.RuneCountInString(in.Status) > maxText ||
		in.RadiusM < MinRadiusM || in.RadiusM > MaxRadiusM || in.Lat < -90 || in.Lat > 90 || in.Lng < -180 || in.Lng > 180 {
		return Zone{}, ErrBad
	}
	if in.Until != "" {
		t, err := time.Parse(time.RFC3339, in.Until)
		if err != nil || !t.After(s.now()) {
			return Zone{}, ErrBad
		}
		in.Until = stamp(t)
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM privacy_zones WHERE membership_id = ? AND removed_at IS NULL`, me).Scan(&n); err != nil {
		return Zone{}, err
	}
	if n >= MaxZones {
		return Zone{}, ErrBad
	}
	if err := s.Seal.EnsureGroup(ctx, a.GroupID); err != nil {
		return Zone{}, err
	}
	id := ids.New("zon", s.now())
	z := Zone{ID: id, Name: in.Name, Lat: in.Lat, Lng: in.Lng, RadiusM: in.RadiusM, Mode: in.Mode, Status: in.Status, Until: in.Until}
	raw, _ := json.Marshal(z)
	sealed, err := s.Seal.Seal(ctx, a.GroupID, crypto.ClassSensitive, raw, aad(id))
	if err != nil {
		return Zone{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO privacy_zones (id, group_id, membership_id, sealed, until, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, me, sealed, in.Until, stamp(s.now())); err != nil {
		return Zone{}, err
	}
	return z, nil
}

func (s *Service) load(ctx context.Context, group, member string, includeEnded bool) ([]Zone, error) {
	q := `SELECT id, sealed, until FROM privacy_zones WHERE group_id = ? AND membership_id = ? AND removed_at IS NULL`
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY created_at, id`, group, member)
	if err != nil {
		return nil, err
	}
	type row struct {
		id    string
		blob  []byte
		until string
	}
	var rs []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.blob, &r.until); err != nil {
			rows.Close()
			return nil, err
		}
		rs = append(rs, r)
	}
	rows.Close()
	out := []Zone{}
	now := stamp(s.now())
	for _, r := range rs {
		if !includeEnded && r.until != "" && r.until <= now {
			continue
		}
		raw, err := s.Seal.Open(ctx, group, crypto.ClassSensitive, r.blob, aad(r.id))
		if err != nil {
			return nil, err
		}
		var z Zone
		if err := json.Unmarshal(raw, &z); err != nil {
			return nil, err
		}
		out = append(out, z)
	}
	return out, nil
}

// List returns my own zones, including ended temporary ones until I remove them.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Zone, error) {
	if err := s.may(ctx, a); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	return s.load(ctx, a.GroupID, me, true)
}

// Remove deletes one of my zones.
func (s *Service) Remove(ctx context.Context, a records.Actor, id string) error {
	me, err := s.member(ctx, a)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE privacy_zones SET removed_at = ? WHERE id = ? AND membership_id = ? AND removed_at IS NULL`, stamp(s.now()), id, me)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

var strict = map[string]int{thereabouts.ZoneHidden: 4, thereabouts.ZoneStatus: 3, thereabouts.ZoneCity: 2, thereabouts.ZoneApproximate: 1}

// Restrict is what the zones of one person do to a reading: the most restrictive zone it falls in.
func (s *Service) Restrict(ctx context.Context, group, member string, lat, lng float64) (thereabouts.Restriction, error) {
	zs, err := s.load(ctx, group, member, false)
	if err != nil {
		return thereabouts.Restriction{}, err
	}
	best := thereabouts.Restriction{}
	pt := places.Point{Lat: lat, Lng: lng}
	for _, z := range zs {
		if places.DistanceM(pt, places.Point{Lat: z.Lat, Lng: z.Lng}) > float64(z.RadiusM) {
			continue
		}
		if strict[z.Mode] > strict[best.Mode] {
			best = thereabouts.Restriction{Mode: z.Mode, Status: z.Status}
		}
	}
	return best, nil
}

// Preview says what the people I share with would see if I were at a point, under my zones and my
// precision choice. It reads nothing about anyone else.
func (s *Service) Preview(ctx context.Context, a records.Actor, lat, lng float64, precision string) (string, error) {
	if err := s.may(ctx, a); err != nil {
		return "", err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return "", err
	}
	r, err := s.Restrict(ctx, a.GroupID, me, lat, lng)
	if err != nil {
		return "", err
	}
	switch r.Mode {
	case thereabouts.ZoneHidden:
		return "Nothing: you would not appear at all.", nil
	case thereabouts.ZoneStatus:
		return "Only the words: " + r.Status, nil
	case thereabouts.ZoneCity:
		return "A very rough area (about 11 km).", nil
	case thereabouts.ZoneApproximate:
		if precision == thereabouts.City {
			return "A very rough area (about 11 km).", nil
		}
		return "A rough area (about 1 km).", nil
	}
	switch precision {
	case thereabouts.City:
		return "A very rough area (about 11 km).", nil
	case thereabouts.Approximate:
		return "A rough area (about 1 km).", nil
	}
	return "Exactly where you are.", nil
}
