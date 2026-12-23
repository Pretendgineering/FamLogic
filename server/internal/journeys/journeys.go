// Package journeys is "I'm leaving now" (spec 06I): a destination, the people told and an ETA.
// Departure notice and ETA are separate grants for each recipient, and an ETA recipient never
// receives a position: this package holds no coordinates at all. The ETA is the traveller's own
// estimate (no routing service is needed or called); an ETA that has not been refreshed for a
// while is shown as stale rather than trusted. A journey ends on arrival, cancellation or timeout
// and never turns on history or standing sharing.
package journeys

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the capability area that gates viewing the map and journeys.
const Area = "map"

// Statuses.
const (
	Active    = "active"
	Arrived   = "arrived"
	Cancelled = "cancelled"
	Expired   = "expired"
)

// ETA states a recipient sees.
const (
	EtaOK          = "ok"
	EtaStale       = "stale"
	EtaUnavailable = "unavailable"
)

// Numbers.
const (
	DefaultExpiryMin = 180
	MaxExpiryMin     = 24 * 60
	MaxMinutes       = 24 * 60
	MaxRecipients    = 20
	DelayNoticeMin   = 10 // a new ETA this much later than the one last told is a significant delay
	StaleAfterMin    = 20 // an ETA not refreshed for this long is shown as stale
	maxText          = 120
	maxSaved         = 50
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that journey is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	ErrEnded      = errors.New("that journey has already ended")
)

// Recipient is one person told, with what they may see.
type Recipient struct {
	Member    string `json:"member"`
	Name      string `json:"name"`
	Departure bool   `json:"departure"`
	ETA       bool   `json:"eta"`
}

// Journey is a journey as the traveller sees it.
type Journey struct {
	ID          string      `json:"id"`
	Destination string      `json:"destination"`
	PlaceID     string      `json:"placeId"`
	Status      string      `json:"status"`
	StartedAt   string      `json:"startedAt"`
	ExpiresAt   string      `json:"expiresAt"`
	EtaAt       string      `json:"etaAt"`
	EtaState    string      `json:"etaState"`
	ProximityM  int         `json:"proximityM"`
	NearAt      string      `json:"nearAt"`
	Recipients  []Recipient `json:"recipients"`
}

// Incoming is a journey as a recipient sees it: no position, and an ETA only with the ETA grant.
type Incoming struct {
	ID          string `json:"id"`
	Traveller   string `json:"traveller"`
	TravellerID string `json:"travellerId"`
	Destination string `json:"destination"`
	StartedAt   string `json:"startedAt"`
	ExpiresAt   string `json:"expiresAt"`
	EtaAt       string `json:"etaAt"`
	EtaState    string `json:"etaState"` // ok, stale, unavailable, or "" without the ETA grant
	// NearAt is when the traveller came close to the destination, shown only with the ETA grant; never a position.
	NearAt string `json:"nearAt"`
}

// Input starts a journey.
type Input struct {
	Destination   string
	PlaceID       string
	Recipients    []RecipientInput
	Minutes       int // ETA from now, 0 for none yet
	ExpiresMinute int // 0 for the default
	ProximityM    int // 0 for no "nearly there" notice; otherwise 50 to 5000 metres, with a saved place as the destination
}

// RecipientInput names a person and what they may see.
type RecipientInput struct {
	Member    string
	Departure bool
	ETA       bool
}

// Saved is a trip kept to start again in one tap.
type Saved struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Destination string           `json:"destination"`
	PlaceID     string           `json:"placeId"`
	Recipients  []RecipientInput `json:"recipients"`
	Minutes     int              `json:"minutes"`
}

// Notifier tells a person. The notice names the journey; the words are read from it.
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// Places finds a saved place the traveller may see.
type Places interface {
	Get(ctx context.Context, a records.Actor, id string) (places.Place, error)
}

// Service keeps journeys.
type Service struct {
	DB     *sql.DB
	Allow  records.Authorize
	Places Places
	Notify Notifier
	Clock  func() time.Time
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z") }
func parse(v string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, v)
	return t
}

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

// checkRecipients makes sure everyone named is an active member other than the traveller, once.
func (s *Service) checkRecipients(ctx context.Context, a records.Actor, me string, in []RecipientInput) ([]RecipientInput, error) {
	if len(in) > MaxRecipients {
		return nil, ErrBad
	}
	seen := map[string]bool{}
	out := make([]RecipientInput, 0, len(in))
	for _, r := range in {
		if r.Member == me || seen[r.Member] || (!r.Departure && !r.ETA) {
			return nil, ErrBad
		}
		seen[r.Member] = true
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, r.Member, a.GroupID).Scan(&n); err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, ErrBad
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *Service) destination(ctx context.Context, a records.Actor, label, placeID string) (string, string, error) {
	label = strings.TrimSpace(label)
	if placeID != "" {
		pl, err := s.Places.Get(ctx, a, placeID)
		if err != nil {
			return "", "", err
		}
		return pl.Name, pl.ID, nil
	}
	if label == "" || utf8.RuneCountInString(label) > maxText {
		return "", "", ErrBad
	}
	return label, "", nil
}

func (s *Service) tell(ctx context.Context, groupID, journeyID string, grant string, except string) {
	if s.Notify == nil {
		return
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT m.account_id FROM journey_recipients r JOIN memberships m ON m.id = r.membership_id
		WHERE r.journey_id = ? AND r.`+grant+` = 1 AND m.removed_at IS NULL AND m.id <> ?`, journeyID, except)
	if err != nil {
		return
	}
	var accounts []string
	for rows.Next() {
		var acc string
		if rows.Scan(&acc) == nil {
			accounts = append(accounts, acc)
		}
	}
	rows.Close()
	for _, acc := range accounts {
		_, _, _ = s.Notify.Notify(ctx, notify.Notice{GroupID: groupID, AccountID: acc, Category: "journey", RecordRef: journeyID})
	}
}

// Start begins a journey and tells the people with the departure grant.
func (s *Service) Start(ctx context.Context, a records.Actor, in Input) (Journey, error) {
	if err := s.may(ctx, a); err != nil {
		return Journey{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Journey{}, err
	}
	if in.Minutes < 0 || in.Minutes > MaxMinutes || in.ExpiresMinute < 0 || in.ExpiresMinute > MaxExpiryMin {
		return Journey{}, ErrBad
	}
	if in.ExpiresMinute == 0 {
		in.ExpiresMinute = DefaultExpiryMin
	}
	label, placeID, err := s.destination(ctx, a, in.Destination, in.PlaceID)
	if err != nil {
		return Journey{}, err
	}
	rec, err := s.checkRecipients(ctx, a, me, in.Recipients)
	if err != nil {
		return Journey{}, err
	}
	now := s.now()
	eta, etaUpd := "", ""
	if in.Minutes > 0 {
		eta, etaUpd = stamp(now.Add(time.Duration(in.Minutes)*time.Minute)), stamp(now)
	}
	id := ids.New("jny", now)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Journey{}, err
	}
	defer tx.Rollback()
	if in.ProximityM != 0 && (in.ProximityM < 50 || in.ProximityM > 5000 || placeID == "") {
		return Journey{}, ErrBad
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO journeys (id, group_id, owner, destination, place_id, status, started_at, expires_at, eta_at, eta_updated_at, eta_told_at, proximity_m) VALUES (?, ?, ?, ?, ?, 'active', ?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, me, label, placeID, stamp(now), stamp(now.Add(time.Duration(in.ExpiresMinute)*time.Minute)), eta, etaUpd, eta, in.ProximityM); err != nil {
		return Journey{}, err
	}
	for _, r := range rec {
		if _, err := tx.ExecContext(ctx, `INSERT INTO journey_recipients (journey_id, membership_id, departure, eta) VALUES (?, ?, ?, ?)`, id, r.Member, b(r.Departure), b(r.ETA)); err != nil {
			return Journey{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Journey{}, err
	}
	s.tell(ctx, a.GroupID, id, "departure", me)
	return s.get(ctx, id, me)
}

func b(v bool) int {
	if v {
		return 1
	}
	return 0
}

func etaState(etaAt, updated string, now time.Time) string {
	if etaAt == "" {
		return EtaUnavailable
	}
	if now.Sub(parse(updated)) > StaleAfterMin*time.Minute {
		return EtaStale
	}
	return EtaOK
}

func (s *Service) get(ctx context.Context, id, owner string) (Journey, error) {
	var j Journey
	var upd string
	err := s.DB.QueryRowContext(ctx, `SELECT id, destination, place_id, status, started_at, expires_at, eta_at, eta_updated_at, proximity_m, near_at FROM journeys WHERE id = ? AND owner = ?`, id, owner).
		Scan(&j.ID, &j.Destination, &j.PlaceID, &j.Status, &j.StartedAt, &j.ExpiresAt, &j.EtaAt, &upd, &j.ProximityM, &j.NearAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Journey{}, ErrNotFound
	}
	if err != nil {
		return Journey{}, err
	}
	j.EtaState = etaState(j.EtaAt, upd, s.now())
	j.Recipients = []Recipient{}
	rows, err := s.DB.QueryContext(ctx, `SELECT r.membership_id, m.display_name, r.departure, r.eta FROM journey_recipients r JOIN memberships m ON m.id = r.membership_id WHERE r.journey_id = ? ORDER BY m.display_name, r.membership_id`, id)
	if err != nil {
		return Journey{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Recipient
		var d, e int
		if err := rows.Scan(&r.Member, &r.Name, &d, &e); err != nil {
			return Journey{}, err
		}
		r.Departure, r.ETA = d == 1, e == 1
		j.Recipients = append(j.Recipients, r)
	}
	return j, rows.Err()
}

// Mine lists my active journeys.
func (s *Service) Mine(ctx context.Context, a records.Actor) ([]Journey, error) {
	if err := s.may(ctx, a); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	if err := s.Sweep(ctx); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM journeys WHERE owner = ? AND status = 'active' ORDER BY started_at, id`, me)
	if err != nil {
		return nil, err
	}
	var idsList []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idsList = append(idsList, id)
	}
	rows.Close()
	out := []Journey{}
	for _, id := range idsList {
		j, err := s.get(ctx, id, me)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, nil
}

// owned loads one of my journeys that is still active.
func (s *Service) owned(ctx context.Context, a records.Actor, id string) (string, error) {
	if err := s.may(ctx, a); err != nil {
		return "", err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return "", err
	}
	if err := s.Sweep(ctx); err != nil {
		return "", err
	}
	var status string
	err = s.DB.QueryRowContext(ctx, `SELECT status FROM journeys WHERE id = ? AND owner = ? AND group_id = ?`, id, me, a.GroupID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if status != Active {
		return me, ErrEnded
	}
	return me, nil
}

// SetETA gives a new estimate, in minutes from now. A significant delay tells the people with the ETA grant.
func (s *Service) SetETA(ctx context.Context, a records.Actor, id string, minutes int) (Journey, error) {
	if minutes < 1 || minutes > MaxMinutes {
		return Journey{}, ErrBad
	}
	me, err := s.owned(ctx, a, id)
	if err != nil {
		return Journey{}, err
	}
	now := s.now()
	next := now.Add(time.Duration(minutes) * time.Minute)
	var told string
	if err := s.DB.QueryRowContext(ctx, `SELECT eta_told_at FROM journeys WHERE id = ?`, id).Scan(&told); err != nil {
		return Journey{}, err
	}
	notice := told == "" || next.Sub(parse(told)) >= DelayNoticeMin*time.Minute
	toldNow := told
	if notice {
		toldNow = stamp(next)
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE journeys SET eta_at = ?, eta_updated_at = ?, eta_told_at = ? WHERE id = ?`, stamp(next), stamp(now), toldNow, id); err != nil {
		return Journey{}, err
	}
	if notice {
		s.tell(ctx, a.GroupID, id, "eta", me)
	}
	return s.get(ctx, id, me)
}

func (s *Service) end(ctx context.Context, a records.Actor, id, status string) (Journey, error) {
	me, err := s.owned(ctx, a, id)
	if err != nil {
		return Journey{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE journeys SET status = ?, ended_at = ? WHERE id = ? AND status = 'active'`, status, stamp(s.now()), id); err != nil {
		return Journey{}, err
	}
	s.tellEnd(ctx, a.GroupID, id, me)
	return s.get(ctx, id, me)
}

func (s *Service) tellEnd(ctx context.Context, groupID, id, owner string) {
	s.tell(ctx, groupID, id, "departure", owner)
	s.tellOnlyEta(ctx, groupID, id, owner)
}

// tellOnlyEta tells people who have the ETA grant but not the departure grant, so nobody is told twice.
func (s *Service) tellOnlyEta(ctx context.Context, groupID, id, owner string) {
	if s.Notify == nil {
		return
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT m.account_id FROM journey_recipients r JOIN memberships m ON m.id = r.membership_id
		WHERE r.journey_id = ? AND r.eta = 1 AND r.departure = 0 AND m.removed_at IS NULL AND m.id <> ?`, id, owner)
	if err != nil {
		return
	}
	var accounts []string
	for rows.Next() {
		var acc string
		if rows.Scan(&acc) == nil {
			accounts = append(accounts, acc)
		}
	}
	rows.Close()
	for _, acc := range accounts {
		_, _, _ = s.Notify.Notify(ctx, notify.Notice{GroupID: groupID, AccountID: acc, Category: "journey", RecordRef: id})
	}
}

// Arrive ends a journey: I got there.
func (s *Service) Arrive(ctx context.Context, a records.Actor, id string) (Journey, error) {
	return s.end(ctx, a, id, Arrived)
}

// Cancel ends a journey: I am not going.
func (s *Service) Cancel(ctx context.Context, a records.Actor, id string) (Journey, error) {
	return s.end(ctx, a, id, Cancelled)
}

// Sweep ends journeys whose time ran out, so updates stop without anyone remembering to.
func (s *Service) Sweep(ctx context.Context) error {
	now := stamp(s.now())
	rows, err := s.DB.QueryContext(ctx, `SELECT id, group_id, owner FROM journeys WHERE status = 'active' AND expires_at <= ?`, now)
	if err != nil {
		return err
	}
	type j struct{ id, group, owner string }
	var late []j
	for rows.Next() {
		var x j
		if err := rows.Scan(&x.id, &x.group, &x.owner); err != nil {
			rows.Close()
			return err
		}
		late = append(late, x)
	}
	rows.Close()
	for _, x := range late {
		res, err := s.DB.ExecContext(ctx, `UPDATE journeys SET status = 'expired', ended_at = ? WHERE id = ? AND status = 'active'`, now, x.id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			s.tellEnd(ctx, x.group, x.id, x.owner)
		}
	}
	return nil
}

// Incoming lists the active journeys of others that I am told about. An ETA is shown only with the ETA grant,
// and nothing here is ever a position.
func (s *Service) Incoming(ctx context.Context, a records.Actor) ([]Incoming, error) {
	if err := s.may(ctx, a); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	if err := s.Sweep(ctx); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT j.id, m.display_name, j.owner, j.destination, j.started_at, j.expires_at, j.eta_at, j.eta_updated_at, r.eta, j.near_at
		FROM journeys j JOIN journey_recipients r ON r.journey_id = j.id JOIN memberships m ON m.id = j.owner
		WHERE r.membership_id = ? AND j.group_id = ? AND j.status = 'active' AND m.removed_at IS NULL ORDER BY j.started_at, j.id`, me, a.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Incoming{}
	for rows.Next() {
		var x Incoming
		var upd string
		var eta int
		if err := rows.Scan(&x.ID, &x.Traveller, &x.TravellerID, &x.Destination, &x.StartedAt, &x.ExpiresAt, &x.EtaAt, &upd, &eta, &x.NearAt); err != nil {
			return nil, err
		}
		if eta == 1 {
			x.EtaState = etaState(x.EtaAt, upd, s.now())
		} else {
			x.EtaAt, x.NearAt = "", ""
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Save keeps a trip to start again in one tap.
func (s *Service) Save(ctx context.Context, a records.Actor, name string, in Input) (Saved, error) {
	if err := s.may(ctx, a); err != nil {
		return Saved{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Saved{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxText || in.Minutes < 0 || in.Minutes > MaxMinutes {
		return Saved{}, ErrBad
	}
	label, placeID, err := s.destination(ctx, a, in.Destination, in.PlaceID)
	if err != nil {
		return Saved{}, err
	}
	rec, err := s.checkRecipients(ctx, a, me, in.Recipients)
	if err != nil {
		return Saved{}, err
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM saved_journeys WHERE owner = ? AND removed_at IS NULL`, me).Scan(&n); err != nil {
		return Saved{}, err
	}
	if n >= maxSaved {
		return Saved{}, ErrBad
	}
	raw, _ := json.Marshal(rec)
	id := ids.New("sjn", s.now())
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO saved_journeys (id, group_id, owner, name, destination, place_id, recipients, minutes, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, me, name, label, placeID, string(raw), in.Minutes, stamp(s.now())); err != nil {
		return Saved{}, err
	}
	return Saved{ID: id, Name: name, Destination: label, PlaceID: placeID, Recipients: rec, Minutes: in.Minutes}, nil
}

func (s *Service) loadSaved(ctx context.Context, me, group, id string) (Saved, error) {
	var x Saved
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, destination, place_id, recipients, minutes FROM saved_journeys WHERE id = ? AND owner = ? AND group_id = ? AND removed_at IS NULL`, id, me, group).
		Scan(&x.ID, &x.Name, &x.Destination, &x.PlaceID, &raw, &x.Minutes)
	if errors.Is(err, sql.ErrNoRows) {
		return Saved{}, ErrNotFound
	}
	if err != nil {
		return Saved{}, err
	}
	_ = json.Unmarshal([]byte(raw), &x.Recipients)
	if x.Recipients == nil {
		x.Recipients = []RecipientInput{}
	}
	return x, nil
}

// Saved lists my saved trips.
func (s *Service) Saved(ctx context.Context, a records.Actor) ([]Saved, error) {
	if err := s.may(ctx, a); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM saved_journeys WHERE owner = ? AND group_id = ? AND removed_at IS NULL ORDER BY name, id`, me, a.GroupID)
	if err != nil {
		return nil, err
	}
	var list []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, id)
	}
	rows.Close()
	out := []Saved{}
	for _, id := range list {
		x, err := s.loadSaved(ctx, me, a.GroupID, id)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}

// RemoveSaved deletes one of my saved trips.
func (s *Service) RemoveSaved(ctx context.Context, a records.Actor, id string) error {
	me, err := s.member(ctx, a)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE saved_journeys SET removed_at = ? WHERE id = ? AND owner = ? AND removed_at IS NULL`, stamp(s.now()), id, me)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// StartSaved starts a saved trip. People who have since left the group are skipped.
func (s *Service) StartSaved(ctx context.Context, a records.Actor, id string) (Journey, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Journey{}, err
	}
	x, err := s.loadSaved(ctx, me, a.GroupID, id)
	if err != nil {
		return Journey{}, err
	}
	var keep []RecipientInput
	for _, r := range x.Recipients {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, r.Member, a.GroupID).Scan(&n); err != nil {
			return Journey{}, err
		}
		if n == 1 {
			keep = append(keep, r)
		}
	}
	in := Input{Destination: x.Destination, PlaceID: x.PlaceID, Recipients: keep, Minutes: x.Minutes}
	if x.PlaceID != "" {
		if _, err := s.Places.Get(ctx, a, x.PlaceID); err != nil {
			in.PlaceID = "" // the place was archived: keep the name, drop the link
		}
	}
	return s.Start(ctx, a, in)
}
