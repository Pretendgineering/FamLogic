// Package fences turns a reading into arrivals and departures at saved places and fires personal
// place reminders (spec 06H). A reading counts only after two in a row on the same side, and a circle is
// left only once a margin further out, so standing at the edge or a jump in the signal never fires
// twice. The first reading ever at a place sets the starting state quietly: switching sharing on
// while at home is not an arrival. A reminder involves only its owner; alerts about someone else
// need their own permission and come later.
package fences

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Directions.
const (
	Arrive = "arrive"
	Leave  = "leave"
)

// Settling numbers.
const (
	Settle          = 2 // consecutive readings on the other side before the state changes
	MinMarginM      = 30.0
	MarginFraction  = 0.2
	DefaultCooldown = 30
	MaxCooldown     = 24 * 60
	maxText         = 200
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that reminder is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Reminder is one place reminder, as its owner sees it.
type Reminder struct {
	ID          string `json:"id"`
	PlaceID     string `json:"placeId"`
	PlaceName   string `json:"placeName"`
	Direction   string `json:"direction"`
	Text        string `json:"text"`
	Once        bool   `json:"once"`
	CooldownMin int    `json:"cooldownMin"`
	LastFired   string `json:"lastFired"`
	Done        bool   `json:"done"`
}

// Input makes a reminder.
type Input struct {
	PlaceID     string
	Direction   string
	Text        string
	Once        bool
	CooldownMin int
}

// Notifier tells a person. The notice names the reminder; the words are read from it.
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// Places lists the places a person may see.
type Places interface {
	List(ctx context.Context, a records.Actor) ([]places.Place, error)
	Get(ctx context.Context, a records.Actor, id string) (places.Place, error)
}

// Service keeps reminders and presence.
type Service struct {
	DB     *sql.DB
	Places Places
	Notify Notifier
	Clock  func() time.Time
	// OnArrive, when set, is told of every settled arrival (account and place), for things that wait for one, such as a snooze.
	OnArrive func(ctx context.Context, group, account, place string) error
	// OnVisit, when set, is told of every settled arrival and departure with the reading that settled it, so the
	// map can keep arrival history under the same sharing and private zone rules as everything else.
	OnVisit func(ctx context.Context, a records.Actor, member, place, dir string, pt places.Point) error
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

// Create saves a reminder for the actor at a place they can see.
func (s *Service) Create(ctx context.Context, a records.Actor, in Input) (Reminder, error) {
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" || utf8.RuneCountInString(in.Text) > maxText || (in.Direction != Arrive && in.Direction != Leave) {
		return Reminder{}, ErrBad
	}
	if in.CooldownMin == 0 {
		in.CooldownMin = DefaultCooldown
	}
	if in.CooldownMin < 0 || in.CooldownMin > MaxCooldown {
		return Reminder{}, ErrBad
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Reminder{}, err
	}
	pl, err := s.Places.Get(ctx, a, in.PlaceID)
	if err != nil {
		return Reminder{}, err
	}
	once := 0
	if in.Once {
		once = 1
	}
	id := ids.New("pr", s.now())
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO place_reminders (id, group_id, membership_id, place_id, direction, text, once, cooldown_min, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, me, pl.ID, in.Direction, in.Text, once, in.CooldownMin, stamp(s.now())); err != nil {
		return Reminder{}, err
	}
	return Reminder{ID: id, PlaceID: pl.ID, PlaceName: pl.Name, Direction: in.Direction, Text: in.Text, Once: in.Once, CooldownMin: in.CooldownMin}, nil
}

// List returns my reminders, with the place's name. A reminder at a place that has since been archived is shown with a blank name.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Reminder, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id, r.place_id, COALESCE(p.name, ''), r.direction, r.text, r.once, r.cooldown_min, r.last_fired, r.done_at IS NOT NULL
		FROM place_reminders r LEFT JOIN places p ON p.id = r.place_id AND p.archived_at IS NULL
		WHERE r.membership_id = ? AND r.removed_at IS NULL ORDER BY r.created_at, r.id`, me)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reminder{}
	for rows.Next() {
		var r Reminder
		var once int
		if err := rows.Scan(&r.ID, &r.PlaceID, &r.PlaceName, &r.Direction, &r.Text, &once, &r.CooldownMin, &r.LastFired, &r.Done); err != nil {
			return nil, err
		}
		r.Once = once == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

// Remove deletes my reminder.
func (s *Service) Remove(ctx context.Context, a records.Actor, id string) error {
	me, err := s.member(ctx, a)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE place_reminders SET removed_at = ? WHERE id = ? AND membership_id = ? AND removed_at IS NULL`, stamp(s.now()), id, me)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func margin(radius int) float64 {
	m := float64(radius) * MarginFraction
	if m < MinMarginM {
		return MinMarginM
	}
	return m
}

// Observe takes one reading of a person. It updates their presence at every place they can see and fires
// the reminders for any arrival or departure that settled.
func (s *Service) Observe(ctx context.Context, a records.Actor, member string, pt places.Point) error {
	list, err := s.Places.List(ctx, a)
	if err != nil {
		return err
	}
	for _, pl := range list {
		var inside, pending int
		err := s.DB.QueryRowContext(ctx, `SELECT inside, pending FROM place_presence WHERE membership_id = ? AND place_id = ?`, member, pl.ID).Scan(&inside, &pending)
		known := !errors.Is(err, sql.ErrNoRows)
		if err != nil && known {
			return err
		}
		in := pl.Contains(pt)
		// Leaving a circle takes a margin; a polygon is left when the reading is outside it.
		out := !in
		if pl.Shape == places.Circle {
			out = places.DistanceM(pl.Centre, pt) > float64(pl.RadiusM)+margin(pl.RadiusM)
		}
		if !known {
			start := 0
			if in {
				start = 1
			}
			if _, err := s.DB.ExecContext(ctx, `INSERT INTO place_presence (membership_id, place_id, inside, pending, since) VALUES (?, ?, ?, 0, ?)`, member, pl.ID, start, stamp(s.now())); err != nil {
				return err
			}
			continue
		}
		flip := (inside == 1 && out) || (inside == 0 && in)
		if !flip {
			if pending != 0 {
				if _, err := s.DB.ExecContext(ctx, `UPDATE place_presence SET pending = 0 WHERE membership_id = ? AND place_id = ?`, member, pl.ID); err != nil {
					return err
				}
			}
			continue
		}
		pending++
		if pending < Settle {
			if _, err := s.DB.ExecContext(ctx, `UPDATE place_presence SET pending = ? WHERE membership_id = ? AND place_id = ?`, pending, member, pl.ID); err != nil {
				return err
			}
			continue
		}
		now := 1 - inside
		if _, err := s.DB.ExecContext(ctx, `UPDATE place_presence SET inside = ?, pending = 0, since = ? WHERE membership_id = ? AND place_id = ?`, now, stamp(s.now()), member, pl.ID); err != nil {
			return err
		}
		dir := Leave
		if now == 1 {
			dir = Arrive
		}
		if dir == Arrive && s.OnArrive != nil {
			if err := s.OnArrive(ctx, a.GroupID, a.AccountID, pl.ID); err != nil {
				return err
			}
		}
		if s.OnVisit != nil {
			if err := s.OnVisit(ctx, a, member, pl.ID, dir, pt); err != nil {
				return err
			}
		}
		if err := s.fire(ctx, a, member, pl.ID, dir); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) fire(ctx context.Context, a records.Actor, member, place, dir string) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, once, cooldown_min, last_fired FROM place_reminders
		WHERE membership_id = ? AND place_id = ? AND direction = ? AND removed_at IS NULL AND done_at IS NULL`, member, place, dir)
	if err != nil {
		return err
	}
	type due struct {
		id   string
		once bool
	}
	var fire []due
	now := s.now()
	for rows.Next() {
		var id, last string
		var once, cool int
		if err := rows.Scan(&id, &once, &cool, &last); err != nil {
			rows.Close()
			return err
		}
		if last != "" {
			if t, err := time.Parse(time.RFC3339Nano, last); err == nil && now.Sub(t) < time.Duration(cool)*time.Minute {
				continue
			}
		}
		fire = append(fire, due{id, once == 1})
	}
	rows.Close()
	if len(fire) == 0 {
		return nil
	}
	var account string
	if err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ?`, member).Scan(&account); err != nil {
		return err
	}
	for _, d := range fire {
		// Mark first so a failure to notify never fires the same reminder twice for one arrival.
		done := ""
		if d.once {
			done = stamp(now)
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE place_reminders SET last_fired = ?, done_at = NULLIF(?, '') WHERE id = ?`, stamp(now), done, d.id); err != nil {
			return err
		}
		if s.Notify != nil {
			if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: a.GroupID, AccountID: account, Category: "map", RecordRef: d.id}); err != nil {
				return err
			}
		}
	}
	return nil
}
