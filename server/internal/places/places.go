// Package places holds saved places (spec 06H): a named spot on the map, drawn as a circle or a
// polygon, that alerts, reminders and "who is home" later refer to. A shared place is the group's
// and adults manage it; a personal place is only its owner's and never shown to anyone else.
package places

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area.
const Area = "map"

// Shapes.
const (
	Circle  = "circle"
	Polygon = "polygon"
)

// Colours are names, not values, so every theme can draw them legibly.
var Colours = []string{"red", "orange", "yellow", "green", "teal", "blue", "purple", "pink", "grey"}

// Limits.
const (
	MinRadius   = 25
	MaxRadius   = 5000
	DefaultRad  = 150
	MinCorners  = 3
	MaxCorners  = 50
	maxName     = 60
	maxAddress  = 200
	maxIconRune = 8
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that place is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Point is a latitude and longitude in degrees.
type Point struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// Place is a place as its reader sees it.
type Place struct {
	ID      string  `json:"id"`
	OwnerID string  `json:"ownerId"`
	Shared  bool    `json:"shared"`
	Name    string  `json:"name"`
	Icon    string  `json:"icon"`
	Color   string  `json:"color"`
	Shape   string  `json:"shape"`
	Centre  Point   `json:"centre"`
	RadiusM int     `json:"radiusM"`
	Corners []Point `json:"corners"`
	Address string  `json:"address"`
	// TimeZone is the IANA zone the place is in, empty when unknown. Home marks one of a
	// person's own places as where they live.
	TimeZone string `json:"timeZone"`
	Home     bool   `json:"home"`
	CanEdit  bool   `json:"canEdit"`
	Updated  string `json:"updatedAt"`
}

// Input makes or changes a place. For a polygon the centre is worked out from the corners.
type Input struct {
	Name    string
	Icon    string
	Color   string
	Shape   string
	Centre  Point
	RadiusM int
	Corners []Point
	Address string
	Shared  bool
	// TimeZone and Home are left alone when nil, so a client that does not know them never
	// clears them by saving.
	TimeZone *string
	Home     *bool
}

// Service keeps places.
type Service struct {
	DB    *sql.DB
	Allow records.Authorize
	Clock func() time.Time
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func (s *Service) may(ctx context.Context, a records.Actor, action string) (bool, error) {
	return s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
}

func (s *Service) member(ctx context.Context, a records.Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func validPoint(p Point) bool {
	return !math.IsNaN(p.Lat) && !math.IsNaN(p.Lng) && p.Lat >= -90 && p.Lat <= 90 && p.Lng >= -180 && p.Lng <= 180
}

func (in *Input) check() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Address = strings.TrimSpace(in.Address)
	in.Icon = strings.TrimSpace(in.Icon)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > maxName || utf8.RuneCountInString(in.Address) > maxAddress || utf8.RuneCountInString(in.Icon) > maxIconRune {
		return ErrBad
	}
	if in.Color == "" {
		in.Color = "blue"
	}
	ok := false
	for _, c := range Colours {
		ok = ok || c == in.Color
	}
	if !ok {
		return ErrBad
	}
	if in.TimeZone != nil {
		z := strings.TrimSpace(*in.TimeZone)
		if z != "" {
			if len(z) > 64 {
				return ErrBad
			}
			if _, err := time.LoadLocation(z); err != nil {
				return ErrBad
			}
		}
		in.TimeZone = &z
	}
	if in.Home != nil && *in.Home && in.Shared {
		return ErrBad
	}
	switch in.Shape {
	case Circle:
		if !validPoint(in.Centre) {
			return ErrBad
		}
		if in.RadiusM == 0 {
			in.RadiusM = DefaultRad
		}
		if in.RadiusM < MinRadius || in.RadiusM > MaxRadius {
			return ErrBad
		}
		in.Corners = nil
	case Polygon:
		if len(in.Corners) < MinCorners || len(in.Corners) > MaxCorners {
			return ErrBad
		}
		var la, lo float64
		for _, p := range in.Corners {
			if !validPoint(p) {
				return ErrBad
			}
			la += p.Lat
			lo += p.Lng
		}
		n := float64(len(in.Corners))
		in.Centre = Point{Lat: la / n, Lng: lo / n}
		in.RadiusM = 0
	default:
		return ErrBad
	}
	return nil
}

// Create saves a place.
func (s *Service) Create(ctx context.Context, a records.Actor, in Input) (Place, error) {
	if err := in.check(); err != nil {
		return Place{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Place{}, err
	}
	need, audience := "create_personal", "private"
	if in.Shared {
		need, audience = "create_shared", "group"
	}
	if ok, err := s.may(ctx, a, need); err != nil || !ok {
		if err != nil {
			return Place{}, err
		}
		return Place{}, ErrNotAllowed
	}
	corners, _ := json.Marshal(nonNil(in.Corners))
	at := s.now().UTC().Format(time.RFC3339Nano)
	id := ids.New("pl", s.now())
	zone, home := "", 0
	if in.TimeZone != nil {
		zone = *in.TimeZone
	}
	if in.Home != nil && *in.Home {
		home = 1
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO places (id, group_id, owner_id, audience, name, icon, color, shape, lat, lng, radius_m, polygon, address, time_zone, home, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, a.GroupID, me, audience, in.Name, in.Icon, in.Color, in.Shape, in.Centre.Lat, in.Centre.Lng, in.RadiusM, string(corners), in.Address, zone, home, at, at)
	if err != nil {
		return Place{}, err
	}
	return s.Get(ctx, a, id)
}

func nonNil(p []Point) []Point {
	if p == nil {
		return []Point{}
	}
	return p
}

const cols = `id, owner_id, audience, name, icon, color, shape, lat, lng, radius_m, polygon, address, time_zone, home, updated_at`

func (s *Service) scan(ctx context.Context, a records.Actor, me string, row interface{ Scan(...any) error }) (Place, error) {
	var p Place
	var audience, corners string
	var home int
	if err := row.Scan(&p.ID, &p.OwnerID, &audience, &p.Name, &p.Icon, &p.Color, &p.Shape, &p.Centre.Lat, &p.Centre.Lng, &p.RadiusM, &corners, &p.Address, &p.TimeZone, &home, &p.Updated); err != nil {
		return Place{}, err
	}
	p.Shared = audience == "group"
	p.Home = home == 1
	p.Corners = []Point{}
	if err := json.Unmarshal([]byte(corners), &p.Corners); err != nil {
		return Place{}, err
	}
	if p.Shared {
		ok, err := s.may(ctx, a, "edit_shared")
		if err != nil {
			return Place{}, err
		}
		p.CanEdit = ok
	} else {
		p.CanEdit = p.OwnerID == me
	}
	return p, nil
}

// visible is the rule: a shared place to anyone who may view the map, a personal place to its owner only.
func (s *Service) visible(ctx context.Context, a records.Actor, me string) (bool, error) {
	return s.may(ctx, a, "view")
}

// Get returns one place, or not found when it is archived, in another group or someone else's personal one.
func (s *Service) Get(ctx context.Context, a records.Actor, id string) (Place, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Place{}, err
	}
	if ok, err := s.visible(ctx, a, me); err != nil || !ok {
		if err != nil {
			return Place{}, err
		}
		return Place{}, ErrNotAllowed
	}
	p, err := s.scan(ctx, a, me, s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM places WHERE id = ? AND group_id = ? AND archived_at IS NULL AND (audience = 'group' OR owner_id = ?)`, id, a.GroupID, me))
	if errors.Is(err, sql.ErrNoRows) {
		return Place{}, ErrNotFound
	}
	return p, err
}

// List returns the places the actor may see: the group's and their own, by name.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Place, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	if ok, err := s.visible(ctx, a, me); err != nil || !ok {
		if err != nil {
			return nil, err
		}
		return nil, ErrNotAllowed
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM places WHERE group_id = ? AND archived_at IS NULL AND (audience = 'group' OR owner_id = ?) ORDER BY name COLLATE NOCASE, id`, a.GroupID, me)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Place{}
	for rows.Next() {
		p, err := s.scan(ctx, a, me, rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) editable(ctx context.Context, a records.Actor, id string) (Place, string, error) {
	p, err := s.Get(ctx, a, id)
	if err != nil {
		return Place{}, "", err
	}
	if !p.CanEdit {
		return Place{}, "", ErrNotAllowed
	}
	me, err := s.member(ctx, a)
	return p, me, err
}

// Update changes a place. Whether it is shared cannot change: make a new one instead.
func (s *Service) Update(ctx context.Context, a records.Actor, id string, in Input) (Place, error) {
	if err := in.check(); err != nil {
		return Place{}, err
	}
	p, _, err := s.editable(ctx, a, id)
	if err != nil {
		return Place{}, err
	}
	if in.Shared != p.Shared {
		return Place{}, ErrBad
	}
	corners, _ := json.Marshal(nonNil(in.Corners))
	zone, home := p.TimeZone, p.Home
	if in.TimeZone != nil {
		zone = *in.TimeZone
	}
	if in.Home != nil {
		home = *in.Home
	}
	h := 0
	if home {
		h = 1
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE places SET name = ?, icon = ?, color = ?, shape = ?, lat = ?, lng = ?, radius_m = ?, polygon = ?, address = ?, time_zone = ?, home = ?, updated_at = ? WHERE id = ?`,
		in.Name, in.Icon, in.Color, in.Shape, in.Centre.Lat, in.Centre.Lng, in.RadiusM, string(corners), in.Address, zone, h, s.now().UTC().Format(time.RFC3339Nano), id)
	if err != nil {
		return Place{}, err
	}
	return s.Get(ctx, a, id)
}

// Archive removes a place from view. Whatever refers to it keeps its name.
func (s *Service) Archive(ctx context.Context, a records.Actor, id string) error {
	if _, _, err := s.editable(ctx, a, id); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE places SET archived_at = ? WHERE id = ?`, s.now().UTC().Format(time.RFC3339Nano), id)
	return err
}

// Contains reports whether a point is inside a place. A circle uses the distance on the ground;
// a polygon uses the usual ray test on the corners (places are small, so flat geometry is exact enough).
func (p Place) Contains(pt Point) bool {
	if p.Shape == Circle {
		return DistanceM(p.Centre, pt) <= float64(p.RadiusM)
	}
	in := false
	c := p.Corners
	for i, j := 0, len(c)-1; i < len(c); j, i = i, i+1 {
		if (c[i].Lat > pt.Lat) != (c[j].Lat > pt.Lat) &&
			pt.Lng < (c[j].Lng-c[i].Lng)*(pt.Lat-c[i].Lat)/(c[j].Lat-c[i].Lat)+c[i].Lng {
			in = !in
		}
	}
	return in
}

// DistanceM is the great-circle distance between two points in metres.
func DistanceM(a, b Point) float64 {
	const r = 6371000.0
	rad := math.Pi / 180
	dLat, dLng := (b.Lat-a.Lat)*rad, (b.Lng-a.Lng)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(a.Lat*rad)*math.Cos(b.Lat*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * r * math.Asin(math.Sqrt(h))
}

// HomeZone is the time zone of the first place a person has marked as their home and given a zone (oldest first), or "UTC" when they have none.
// Other modules use it to work out a person's "today" and the day a time falls on.
func (s *Service) HomeZone(ctx context.Context, group, membershipID string) string {
	var z string
	err := s.DB.QueryRowContext(ctx, `SELECT time_zone FROM places WHERE group_id = ? AND owner_id = ? AND home = 1 AND time_zone <> '' ORDER BY created_at, id LIMIT 1`, group, membershipID).Scan(&z)
	if err != nil {
		return "UTC"
	}
	if _, err := time.LoadLocation(z); err != nil {
		return "UTC"
	}
	return z
}
