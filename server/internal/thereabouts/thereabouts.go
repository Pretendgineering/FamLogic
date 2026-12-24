// Package thereabouts is location sharing (spec 06F): who shares where they are, with whom, at
// what precision and for how long. Sharing is off until a person turns it on, in each group
// separately. A position is only kept while its owner is actively sharing, sealed at rest, and
// every reader sees it blurred to the precision its owner chose for that group.
package thereabouts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area (the Map area: view is needed to see anyone).
const Area = "map"

// Precision and audience values.
const (
	Exact       = "exact"
	Approximate = "approximate"
	City        = "city"
	Everyone    = "everyone"
	Selected    = "selected"
	Indefinite  = "indefinite"
	Until       = "until"
)

// Freshness states shown with every person, so an old spot is never read as where someone is now.
const (
	Live        = "live"
	Recent      = "recent"
	Stale       = "stale"
	Paused      = "paused"
	Unavailable = "unavailable"
)

// Freshness limits.
const (
	LiveFor   = 5 * time.Minute
	RecentFor = time.Hour
	MaxPause  = 24 * time.Hour
	// HistoryDays is how long detailed points are kept (06G default), and HistoryGap the least time between two kept points.
	HistoryDays = 30
	// KeepForever is the explicit indefinite-retention choice for HistoryDays.
	KeepForever = -1
	HistoryGap  = 20 * time.Second
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that setting is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Settings are one person's sharing choices in one group.
type Settings struct {
	Enabled   bool     `json:"enabled"`
	Audience  string   `json:"audience"`
	Viewers   []string `json:"viewers"`
	Precision string   `json:"precision"`
	Mode      string   `json:"mode"`
	Until     string   `json:"until"`
	History   bool     `json:"history"`
	// HistoryViewers are the people who may replay my past movements; it is a separate grant from seeing me now.
	HistoryViewers []string `json:"historyViewers"`
	PausedUntil    string   `json:"pausedUntil"`
	// HistoryDays is how many days detailed points are kept. Zero (not chosen) means the 30-day default;
	// KeepForever is the explicit choice to keep them until the person deletes them.
	HistoryDays int `json:"historyDays"`
	// Battery is its own choice: when on, the people who see me also see my battery level and whether it is charging.
	Battery bool `json:"battery"`
	// Sharing is true while a position is actually being kept and shown.
	Sharing bool `json:"sharing"`
}

// Position is a reading from a phone.
type Position struct {
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	AccuracyM float64 `json:"accuracyM"`
	// BatteryPercent and Charging come from the phone and are shown only when the person chose to share battery.
	BatteryPercent *int  `json:"batteryPercent,omitempty"`
	Charging       *bool `json:"charging,omitempty"`
}

// Shown is a position as a reader may see it: already blurred to the owner's precision.
type Shown struct {
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	AccuracyM float64 `json:"accuracyM"`
	Precision string  `json:"precision"`
}

// Person is one member as the reader sees them on the map.
type Person struct {
	MembershipID string `json:"membershipId"`
	State        string `json:"state"`
	At           string `json:"at"`
	Position     *Shown `json:"position,omitempty"`
	// Status is the words the person chose to show instead of a position while inside a private zone.
	Status string `json:"status,omitempty"`
	// Battery is set only when its owner chose to share it and a reading carried it.
	Battery *Battery `json:"battery,omitempty"`
}

// Battery is a phone's charge as a reader may see it.
type Battery struct {
	Percent  int  `json:"percent"`
	Charging bool `json:"charging"`
}

// Restriction is what a private zone does to a reading. Mode is empty when no zone applies.
type Restriction struct {
	Mode   string // hidden, status, city or approximate
	Status string
}

// Zones finds the strictest private zone a reading of a person falls in. The zone's name and place never
// leave it: only the mode and the person's own status words do.
type Zones interface {
	Restrict(ctx context.Context, group, member string, lat, lng float64) (Restriction, error)
}

// Zone modes, most restrictive first.
const (
	ZoneHidden      = "hidden"
	ZoneStatus      = "status"
	ZoneCity        = City
	ZoneApproximate = Approximate
)

// coarser returns the less exact of two precisions.
func coarser(a, b string) string {
	rank := map[string]int{Exact: 0, Approximate: 1, City: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// Viewer is someone who can see me, and how closely.
type Viewer struct {
	MembershipID string `json:"membershipId"`
	Precision    string `json:"precision"`
}

// Service runs location sharing.
type Service struct {
	DB    *sql.DB
	Allow records.Authorize
	Seal  records.Sealer
	// Observer sees each valid reading of a person at their own exact position, sharing or not, so personal place
	// reminders work without sharing with anyone. It must never store the position.
	Observer Observer
	// Near is told of each reading that no private zone restricts, sharing or not, so a journey's "nearly there" notice
	// follows the same zone rules as sharing. Nil leaves it off.
	Near Nearby
	// Zones applies private zones before anything is kept for history or shown. Nil means none.
	Zones Zones
	// Places names the places a reader of arrival history can see. Nil means none are named.
	Places PlaceList
	Clock  func() time.Time
}

// Nearby is told of a reading outside every restricting zone.
type Nearby interface {
	Near(ctx context.Context, a records.Actor, member string, pt places.Point) error
}

// Observer is told of each reading.
type Observer interface {
	Observe(ctx context.Context, a records.Actor, member string, pt places.Point) error
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func (s *Service) member(ctx context.Context, a records.Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func parse(v string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, v)
	return t
}

func (s *Service) active(set Settings) bool {
	if !set.Enabled {
		return false
	}
	now := s.now()
	if set.Mode == Until && !now.Before(parse(set.Until)) {
		return false
	}
	return set.PausedUntil == "" || !now.Before(parse(set.PausedUntil))
}

func (s *Service) load(ctx context.Context, me string) (Settings, error) {
	set := Settings{Audience: Selected, Precision: Approximate, Mode: Indefinite, Viewers: []string{}, HistoryDays: HistoryDays}
	var enabled, history, battery int
	err := s.DB.QueryRowContext(ctx, `SELECT enabled, audience, precision, mode, until_at, history, paused_until, battery, history_days FROM location_sharing WHERE membership_id = ?`, me).
		Scan(&enabled, &set.Audience, &set.Precision, &set.Mode, &set.Until, &history, &set.PausedUntil, &battery, &set.HistoryDays)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return set, err
	}
	set.Enabled, set.History, set.Battery = enabled == 1, history == 1, battery == 1
	if set.HistoryDays == 0 {
		set.HistoryDays = KeepForever
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT viewer_id FROM location_viewers WHERE membership_id = ? ORDER BY viewer_id`, me)
	if err != nil {
		return set, err
	}
	defer rows.Close()
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return set, err
		}
		set.Viewers = append(set.Viewers, v)
	}
	set.Sharing = s.active(set)
	if err := rows.Err(); err != nil {
		return set, err
	}
	hv, err := s.DB.QueryContext(ctx, `SELECT viewer_id FROM location_history_viewers WHERE membership_id = ? ORDER BY viewer_id`, me)
	if err != nil {
		return set, err
	}
	defer hv.Close()
	set.HistoryViewers = []string{}
	for hv.Next() {
		var v string
		if err := hv.Scan(&v); err != nil {
			return set, err
		}
		set.HistoryViewers = append(set.HistoryViewers, v)
	}
	return set, hv.Err()
}

// Settings returns my own choices.
func (s *Service) Settings(ctx context.Context, a records.Actor) (Settings, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Settings{}, err
	}
	return s.load(ctx, me)
}

// SetSettings replaces my choices. Turning sharing off, or choosing a window that has ended,
// deletes the position kept. Viewers must be other current members of this group.
func (s *Service) SetSettings(ctx context.Context, a records.Actor, in Settings) (Settings, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Settings{}, err
	}
	if in.Audience != Everyone && in.Audience != Selected {
		return Settings{}, ErrBad
	}
	if in.Precision != Exact && in.Precision != Approximate && in.Precision != City {
		return Settings{}, ErrBad
	}
	switch in.Mode {
	case Indefinite:
		in.Until = ""
	case Until:
		t := parse(in.Until)
		if t.IsZero() || !t.After(s.now()) || t.After(s.now().AddDate(0, 0, 366)) {
			return Settings{}, ErrBad
		}
		in.Until = t.UTC().Format(time.RFC3339Nano)
	default:
		return Settings{}, ErrBad
	}
	viewers, err := s.others(ctx, a, me, in.Viewers)
	if err != nil {
		return Settings{}, err
	}
	days := in.HistoryDays
	switch {
	case days == 0:
		days = HistoryDays
	case days == KeepForever:
		days = 0 // stored as 0: no limit
	case days < 0 || days > 365:
		return Settings{}, ErrBad
	}
	hviewers, err := s.others(ctx, a, me, in.HistoryViewers)
	if err != nil {
		return Settings{}, err
	}
	if !in.History {
		hviewers = []string{}
	}
	cur, err := s.load(ctx, me)
	if err != nil {
		return Settings{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO location_sharing (membership_id, group_id, enabled, audience, precision, mode, until_at, history, paused_until, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (membership_id) DO UPDATE SET enabled = excluded.enabled, audience = excluded.audience, precision = excluded.precision, mode = excluded.mode,
		  until_at = excluded.until_at, history = excluded.history, paused_until = excluded.paused_until, updated_at = excluded.updated_at`,
		me, a.GroupID, b2i(in.Enabled), in.Audience, in.Precision, in.Mode, in.Until, b2i(in.History), cur.PausedUntil, s.now().UTC().Format(time.RFC3339Nano)); err != nil {
		return Settings{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM location_viewers WHERE membership_id = ?`, me); err != nil {
		return Settings{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE location_sharing SET battery = ?, history_days = ? WHERE membership_id = ?`, b2i(in.Battery), days, me); err != nil {
		return Settings{}, err
	}
	for _, v := range viewers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO location_viewers (membership_id, viewer_id) VALUES (?, ?)`, me, v); err != nil {
			return Settings{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM location_history_viewers WHERE membership_id = ?`, me); err != nil {
		return Settings{}, err
	}
	for _, v := range hviewers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO location_history_viewers (membership_id, viewer_id) VALUES (?, ?)`, me, v); err != nil {
			return Settings{}, err
		}
	}
	if !in.Enabled {
		if _, err := tx.ExecContext(ctx, `DELETE FROM location_positions WHERE membership_id = ?`, me); err != nil {
			return Settings{}, err
		}
	}
	if !in.History {
		// Turning history off deletes it, as turning a trail off always did.
		if _, err := tx.ExecContext(ctx, `DELETE FROM location_history WHERE membership_id = ?`, me); err != nil {
			return Settings{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Settings{}, err
	}
	return s.load(ctx, me)
}

// others checks that every id is a different, current member of the group and returns them sorted and once each.
func (s *Service) others(ctx context.Context, a records.Actor, me string, ids []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range ids {
		if v == me || seen[v] {
			continue
		}
		seen[v] = true
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, v, a.GroupID).Scan(&n); err != nil {
			return nil, err
		}
		if n != 1 {
			return nil, ErrBad
		}
		out = append(out, v)
	}
	sort.Strings(out)
	return out, nil
}

// Pause stops sharing for a while without changing anything else. Minutes of 0 resumes.
func (s *Service) Pause(ctx context.Context, a records.Actor, minutes int) (Settings, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Settings{}, err
	}
	if minutes < 0 || time.Duration(minutes)*time.Minute > MaxPause {
		return Settings{}, ErrBad
	}
	until := ""
	if minutes > 0 {
		until = s.now().Add(time.Duration(minutes) * time.Minute).UTC().Format(time.RFC3339Nano)
	}
	cur, err := s.load(ctx, me)
	if err != nil {
		return Settings{}, err
	}
	if !cur.Enabled && minutes > 0 {
		return Settings{}, ErrBad
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE location_sharing SET paused_until = ?, updated_at = ? WHERE membership_id = ?`, until, s.now().UTC().Format(time.RFC3339Nano), me); err != nil {
		return Settings{}, err
	}
	if minutes > 0 {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM location_positions WHERE membership_id = ?`, me); err != nil {
			return Settings{}, err
		}
	}
	return s.load(ctx, me)
}

func validPosition(p Position) bool {
	return !math.IsNaN(p.Lat) && !math.IsNaN(p.Lng) && p.Lat >= -90 && p.Lat <= 90 && p.Lng >= -180 && p.Lng <= 180 && p.AccuracyM >= 0 && p.AccuracyM < 1e6 &&
		(p.BatteryPercent == nil || (*p.BatteryPercent >= 0 && *p.BatteryPercent <= 100))
}

// Report keeps a reading when, and only when, the person is actively sharing. It says whether it
// was kept so the phone can stop collecting when it is not wanted.
func (s *Service) Report(ctx context.Context, a records.Actor, p Position) (bool, error) {
	if !validPosition(p) {
		return false, ErrBad
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return false, err
	}
	set, err := s.load(ctx, me)
	if err != nil {
		return false, err
	}
	if s.Observer != nil {
		if err := s.Observer.Observe(ctx, a, me, places.Point{Lat: p.Lat, Lng: p.Lng}); err != nil {
			return false, err
		}
	}
	if s.Near != nil {
		var restricted Restriction
		if s.Zones != nil {
			if restricted, err = s.Zones.Restrict(ctx, a.GroupID, me, p.Lat, p.Lng); err != nil {
				return false, err
			}
		}
		if restricted.Mode == "" {
			if err := s.Near.Near(ctx, a, me, places.Point{Lat: p.Lat, Lng: p.Lng}); err != nil {
				return false, err
			}
		}
	}
	if !set.Sharing {
		_, err := s.DB.ExecContext(ctx, `DELETE FROM location_positions WHERE membership_id = ?`, me)
		return false, err
	}
	if err := s.Seal.EnsureGroup(ctx, a.GroupID); err != nil {
		return false, err
	}
	var zone Restriction
	if s.Zones != nil {
		if zone, err = s.Zones.Restrict(ctx, a.GroupID, me, p.Lat, p.Lng); err != nil {
			return false, err
		}
	}
	if zone.Mode == ZoneHidden {
		// Inside a hidden zone nothing is kept: no position, no time, no trace of a gap.
		_, err := s.DB.ExecContext(ctx, `DELETE FROM location_positions WHERE membership_id = ?`, me)
		return true, err
	}
	raw, _ := json.Marshal(p)
	sealed, err := s.Seal.Seal(ctx, a.GroupID, crypto.ClassSensitive, raw, []byte("loc:"+me))
	if err != nil {
		return false, err
	}
	at := s.now().UTC().Format(time.RFC3339Nano)
	if _, err = s.DB.ExecContext(ctx, `INSERT INTO location_positions (membership_id, group_id, sealed, at) VALUES (?, ?, ?, ?)
		ON CONFLICT (membership_id) DO UPDATE SET sealed = excluded.sealed, at = excluded.at`, me, a.GroupID, sealed, at); err != nil {
		return false, err
	}
	if set.History && zone.Mode == "" {
		if err := s.record(ctx, a, me, raw, at); err != nil {
			return false, err
		}
	}
	return true, nil
}

// Blur snaps a position to the grid of the chosen precision, so the reader never receives the
// exact point. City-only is a coarse area (about 11 km) until a place-name source is chosen.
func Blur(p Position, precision string) Shown {
	snap := func(v, step float64) float64 { return math.Round((math.Floor(v/step)+0.5)*step*1e6) / 1e6 }
	switch precision {
	case Approximate:
		return Shown{Lat: snap(p.Lat, 0.01), Lng: snap(p.Lng, 0.01), AccuracyM: 1000, Precision: Approximate}
	case City:
		return Shown{Lat: snap(p.Lat, 0.1), Lng: snap(p.Lng, 0.1), AccuracyM: 10000, Precision: City}
	}
	return Shown{Lat: p.Lat, Lng: p.Lng, AccuracyM: p.AccuracyM, Precision: Exact}
}

// People returns everyone sharing with me, the freshness of what they shared and, unless paused or
// not yet reported, where, blurred to what each of them chose. Someone not sharing with me is absent.
func (s *Service) People(ctx context.Context, a records.Actor) ([]Person, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, "view"); err != nil || !ok {
		if err != nil {
			return nil, err
		}
		return nil, ErrNotAllowed
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT l.membership_id FROM location_sharing l
		JOIN memberships m ON m.id = l.membership_id AND m.removed_at IS NULL
		WHERE l.group_id = ? AND l.enabled = 1 AND l.membership_id <> ?
		  AND (l.audience = 'everyone' OR EXISTS (SELECT 1 FROM location_viewers v WHERE v.membership_id = l.membership_id AND v.viewer_id = ?))
		ORDER BY l.membership_id`, a.GroupID, me, me)
	if err != nil {
		return nil, err
	}
	var owners []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		owners = append(owners, id)
	}
	rows.Close()
	out := []Person{}
	for _, id := range owners {
		set, err := s.load(ctx, id)
		if err != nil {
			return nil, err
		}
		now := s.now()
		if set.Mode == Until && !now.Before(parse(set.Until)) {
			continue // the window ended; nothing to show
		}
		p := Person{MembershipID: id, State: Unavailable}
		if set.PausedUntil != "" && now.Before(parse(set.PausedUntil)) {
			p.State = Paused
			out = append(out, p)
			continue
		}
		var sealed []byte
		var at string
		err = s.DB.QueryRowContext(ctx, `SELECT sealed, at FROM location_positions WHERE membership_id = ?`, id).Scan(&sealed, &at)
		if errors.Is(err, sql.ErrNoRows) {
			out = append(out, p)
			continue
		}
		if err != nil {
			return nil, err
		}
		raw, err := s.Seal.Open(ctx, a.GroupID, crypto.ClassSensitive, sealed, []byte("loc:"+id))
		if err != nil {
			return nil, err
		}
		var pos Position
		if err := json.Unmarshal(raw, &pos); err != nil {
			return nil, err
		}
		precision := set.Precision
		var shown *Shown
		if s.Zones != nil {
			z, err := s.Zones.Restrict(ctx, a.GroupID, id, pos.Lat, pos.Lng)
			if err != nil {
				return nil, err
			}
			switch z.Mode {
			case ZoneHidden:
				out = append(out, Person{MembershipID: id, State: Unavailable})
				continue
			case ZoneStatus:
				p.Status = z.Status
			case ZoneCity, ZoneApproximate:
				precision = coarser(precision, z.Mode)
			}
		}
		if p.Status == "" {
			b := Blur(pos, precision)
			shown = &b
		}
		if set.Battery && pos.BatteryPercent != nil {
			p.Battery = &Battery{Percent: *pos.BatteryPercent, Charging: pos.Charging != nil && *pos.Charging}
		}
		p.Position, p.At = shown, at
		switch age := now.Sub(parse(at)); {
		case age <= LiveFor:
			p.State = Live
		case age <= RecentFor:
			p.State = Recent
		default:
			p.State = Stale
		}
		out = append(out, p)
	}
	return out, nil
}

// Viewers lists who can see me right now and how closely, so nobody has to guess.
func (s *Service) Viewers(ctx context.Context, a records.Actor) ([]Viewer, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	set, err := s.load(ctx, me)
	if err != nil {
		return nil, err
	}
	out := []Viewer{}
	if !set.Sharing {
		return out, nil
	}
	ids := set.Viewers
	if set.Audience == Everyone {
		ids = nil
		rows, err := s.DB.QueryContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND removed_at IS NULL AND id <> ? ORDER BY id`, a.GroupID, me)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
	}
	for _, id := range ids {
		out = append(out, Viewer{MembershipID: id, Precision: set.Precision})
	}
	return out, nil
}

// InPlace reports whether a shown position is inside a place. It only ever sees the blurred
// position, so a place alert can never be more precise than the owner agreed to.
func InPlace(p Shown, pl places.Place) bool {
	return pl.Contains(places.Point{Lat: p.Lat, Lng: p.Lng})
}

// stamp is a fixed-width UTC time, so comparing two of them as text compares them in time.
func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z") }

// record keeps one point of history, at most one every HistoryGap, and drops points past their retention.
func (s *Service) record(ctx context.Context, a records.Actor, me string, raw []byte, at string) error {
	var last string
	_ = s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(at), '') FROM location_history WHERE membership_id = ?`, me).Scan(&last)
	if last != "" && s.now().Sub(parse(last)) < HistoryGap {
		return nil
	}
	sealed, err := s.Seal.Seal(ctx, a.GroupID, crypto.ClassSensitive, raw, []byte("his:"+me))
	if err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO location_history (id, membership_id, group_id, sealed, at) VALUES (?, ?, ?, ?, ?)`, ids.New("lh", s.now()), me, a.GroupID, sealed, stamp(parse(at))); err != nil {
		return err
	}
	return s.purgeMember(ctx, me)
}

// purgeMember removes one person's points that are past their own retention. Points exactly at the
// limit are kept; only older ones go. A retention of 0 keeps everything.
func (s *Service) purgeMember(ctx context.Context, me string) error {
	days := HistoryDays
	err := s.DB.QueryRowContext(ctx, `SELECT history_days FROM location_sharing WHERE membership_id = ?`, me).Scan(&days)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if days == 0 {
		return nil
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM location_history WHERE membership_id = ? AND at < ?`, me, stamp(s.now().AddDate(0, 0, -days)))
	return err
}

// Purge applies every person's retention, including people who stopped sharing and so never record
// another point. It deletes only what is past its limit.
func (s *Service) Purge(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT membership_id FROM location_history`)
	if err != nil {
		return err
	}
	var members []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			rows.Close()
			return err
		}
		members = append(members, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, m := range members {
		if err := s.purgeMember(ctx, m); err != nil {
			return err
		}
	}
	return s.PurgeVisits(ctx)
}

// Point is one point of history as a reader may see it: blurred to the owner's precision.
type Point struct {
	At        string  `json:"at"`
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	AccuracyM float64 `json:"accuracyM"`
	Precision string  `json:"precision"`
}

// History returns one person's points for one day (yyyy-mm-dd, UTC), oldest first. The owner always
// sees their own at full precision; anyone else needs the history grant and must also be someone the owner currently
// shares with, and gets points blurred to the owner's precision. Everyone else gets "not found", the
// same answer as no history, so nothing reveals that history exists.
func (s *Service) History(ctx context.Context, a records.Actor, person, day string) ([]Point, error) {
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
	if inGroup != 1 || (!owner && (!set.History || !contains(set.HistoryViewers, me) || !s.sees(set, me))) {
		return nil, ErrNotFound
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT sealed, at FROM location_history WHERE membership_id = ? AND at >= ? AND at < ? ORDER BY at`,
		person, stamp(d), stamp(d.AddDate(0, 0, 1)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Point{}
	for rows.Next() {
		var sealed []byte
		var at string
		if err := rows.Scan(&sealed, &at); err != nil {
			return nil, err
		}
		raw, err := s.Seal.Open(ctx, a.GroupID, crypto.ClassSensitive, sealed, []byte("his:"+person))
		if err != nil {
			return nil, err
		}
		var pos Position
		if err := json.Unmarshal(raw, &pos); err != nil {
			return nil, err
		}
		shown := Shown{Lat: pos.Lat, Lng: pos.Lng, AccuracyM: pos.AccuracyM, Precision: Exact}
		if !owner {
			shown = Blur(pos, set.Precision)
		}
		out = append(out, Point{At: at, Lat: shown.Lat, Lng: shown.Lng, AccuracyM: shown.AccuracyM, Precision: shown.Precision})
	}
	return out, rows.Err()
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// sees reports whether the owner's current audience includes a viewer.
func (s *Service) sees(set Settings, viewer string) bool {
	return set.Enabled && (set.Audience == Everyone || contains(set.Viewers, viewer))
}

// DeleteHistory removes my own history, all of it or from a day on (yyyy-mm-dd, empty for all).
func (s *Service) DeleteHistory(ctx context.Context, a records.Actor, from string) error {
	me, err := s.member(ctx, a)
	if err != nil {
		return err
	}
	if from == "" {
		if _, err = s.DB.ExecContext(ctx, `DELETE FROM place_visits WHERE membership_id = ?`, me); err != nil {
			return err
		}
		_, err = s.DB.ExecContext(ctx, `DELETE FROM location_history WHERE membership_id = ?`, me)
		return err
	}
	d, err := time.Parse("2006-01-02", from)
	if err != nil {
		return ErrBad
	}
	if _, err = s.DB.ExecContext(ctx, `DELETE FROM place_visits WHERE membership_id = ? AND arrived_at >= ?`, me, stamp(d)); err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `DELETE FROM location_history WHERE membership_id = ? AND at >= ?`, me, stamp(d))
	return err
}
