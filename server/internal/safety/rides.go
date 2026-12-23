package safety

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Ride numbers and answers.
const (
	RideMinutes    = 90 // a request ends by itself after this long
	StaleAfterMin  = 20 // an estimate not refreshed for this long is shown as stale
	maxETA         = 120
	maxRideTargets = 10

	RideOpen      = "open"
	RideDone      = "done"
	RideCancelled = "cancelled"
	RideExpired   = "expired"

	AnswerNone     = ""
	AnswerOnMyWay  = "on_my_way"
	AnswerCannot   = "cannot"
	EtaOK          = "ok"
	EtaStale       = "stale"
	EtaUnavailable = "unavailable"
)

// RideAnswer is one person's reply to a ride request.
type RideAnswer struct {
	MembershipID string `json:"membershipId"`
	Name         string `json:"name"`
	Answer       string `json:"answer"`
	EtaMin       int    `json:"etaMin"`
	EtaState     string `json:"etaState"`
	AnsweredAt   string `json:"answeredAt"`
}

// Ride is a "pick me up" request as the asker sees it, and as a recipient sees it (with only their own answer).
type Ride struct {
	ID        string       `json:"id"`
	Asker     string       `json:"asker"`
	AskerID   string       `json:"askerId"`
	Note      string       `json:"note"`
	Status    string       `json:"status"`
	At        string       `json:"at"`
	ExpiresAt string       `json:"expiresAt"`
	Answers   []RideAnswer `json:"answers"`
}

// RequestRide asks chosen people for a lift. It names no place and shares no position: the note says where.
func (s *Service) RequestRide(ctx context.Context, a records.Actor, note string, to []string) (Ride, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return Ride{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Ride{}, err
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxNote || len(to) == 0 || len(to) > maxRideTargets {
		return Ride{}, ErrBad
	}
	seen := map[string]bool{}
	accounts := map[string]string{}
	for _, t := range to {
		if t == me || seen[t] {
			return Ride{}, ErrBad
		}
		seen[t] = true
		acc, _, err := s.account(ctx, a.GroupID, t)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return Ride{}, ErrBad
			}
			return Ride{}, err
		}
		accounts[t] = acc
	}
	now := s.now()
	id := ids.New("sfr", now)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Ride{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO safety_rides (id, group_id, asker, note, status, created_at, expires_at) VALUES (?, ?, ?, ?, 'open', ?, ?)`,
		id, a.GroupID, me, note, stamp(now), stamp(now.Add(RideMinutes*time.Minute))); err != nil {
		return Ride{}, err
	}
	for _, t := range to {
		if _, err := tx.ExecContext(ctx, `INSERT INTO safety_ride_answers (ride_id, membership_id) VALUES (?, ?)`, id, t); err != nil {
			return Ride{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Ride{}, err
	}
	if s.Notify != nil {
		for _, t := range to {
			_, _, _ = s.Notify.Notify(ctx, notify.Notice{GroupID: a.GroupID, AccountID: accounts[t], Category: "safety", RecordRef: id, Priority: notify.Important})
		}
	}
	return s.ride(ctx, a.GroupID, id, me)
}

func etaState(answer string, eta int, answered string, now time.Time) string {
	if answer != AnswerOnMyWay || eta <= 0 {
		return EtaUnavailable
	}
	if now.Sub(parse(answered)) > StaleAfterMin*time.Minute {
		return EtaStale
	}
	return EtaOK
}

func (s *Service) ride(ctx context.Context, group, id, viewer string) (Ride, error) {
	var r Ride
	err := s.DB.QueryRowContext(ctx, `SELECT x.id, m.display_name, x.asker, x.note, x.status, x.created_at, x.expires_at FROM safety_rides x JOIN memberships m ON m.id = x.asker WHERE x.id = ? AND x.group_id = ?`, id, group).
		Scan(&r.ID, &r.Asker, &r.AskerID, &r.Note, &r.Status, &r.At, &r.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Ride{}, ErrNotFound
	}
	if err != nil {
		return Ride{}, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT a.membership_id, m.display_name, a.answer, a.eta_min, a.answered_at FROM safety_ride_answers a JOIN memberships m ON m.id = a.membership_id WHERE a.ride_id = ? ORDER BY m.display_name, a.membership_id`, id)
	if err != nil {
		return Ride{}, err
	}
	defer rows.Close()
	r.Answers = []RideAnswer{}
	involved := r.AskerID == viewer
	for rows.Next() {
		var x RideAnswer
		if err := rows.Scan(&x.MembershipID, &x.Name, &x.Answer, &x.EtaMin, &x.AnsweredAt); err != nil {
			return Ride{}, err
		}
		if x.MembershipID == viewer {
			involved = true
		}
		x.EtaState = etaState(x.Answer, x.EtaMin, x.AnsweredAt, s.now())
		if r.AskerID == viewer || x.MembershipID == viewer {
			r.Answers = append(r.Answers, x)
		}
	}
	if !involved {
		return Ride{}, ErrNotFound
	}
	return r, rows.Err()
}

// AnswerRide replies to a ride request sent to me: "on my way" with my own estimate in minutes, or "cannot".
func (s *Service) AnswerRide(ctx context.Context, a records.Actor, id, answer string, etaMin int) (Ride, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return Ride{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Ride{}, err
	}
	if (answer != AnswerOnMyWay && answer != AnswerCannot) || etaMin < 0 || etaMin > maxETA || (answer == AnswerOnMyWay && etaMin == 0) {
		return Ride{}, ErrBad
	}
	if answer == AnswerCannot {
		etaMin = 0
	}
	if err := s.sweepRides(ctx); err != nil {
		return Ride{}, err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE safety_ride_answers SET answer = ?, eta_min = ?, answered_at = ? WHERE ride_id = ? AND membership_id = ?
		AND ride_id IN (SELECT id FROM safety_rides WHERE status = 'open' AND group_id = ?)`, answer, etaMin, stamp(s.now()), id, me, a.GroupID)
	if err != nil {
		return Ride{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Ride{}, ErrNotFound
	}
	var asker string
	if err := s.DB.QueryRowContext(ctx, `SELECT asker FROM safety_rides WHERE id = ?`, id).Scan(&asker); err == nil && s.Notify != nil {
		if acc, _, err := s.account(ctx, a.GroupID, asker); err == nil {
			_, _, _ = s.Notify.Notify(ctx, notify.Notice{GroupID: a.GroupID, AccountID: acc, Category: "safety", RecordRef: id, Priority: notify.Important})
		}
	}
	return s.ride(ctx, a.GroupID, id, me)
}

// EndRide closes my own request: picked up, or no longer needed.
func (s *Service) EndRide(ctx context.Context, a records.Actor, id string, done bool) (Ride, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return Ride{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Ride{}, err
	}
	status := RideCancelled
	if done {
		status = RideDone
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE safety_rides SET status = ?, ended_at = ? WHERE id = ? AND asker = ? AND group_id = ? AND status = 'open'`, status, stamp(s.now()), id, me, a.GroupID)
	if err != nil {
		return Ride{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Ride{}, ErrNotFound
	}
	return s.ride(ctx, a.GroupID, id, me)
}

// Rides lists the requests I made and the ones sent to me, newest first.
func (s *Service) Rides(ctx context.Context, a records.Actor) ([]Ride, error) {
	if err := s.can(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	if err := s.sweepRides(ctx); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT x.id FROM safety_rides x WHERE x.group_id = ? AND (x.asker = ? OR x.id IN (SELECT ride_id FROM safety_ride_answers WHERE membership_id = ?))
		ORDER BY x.created_at DESC, x.id DESC LIMIT 30`, a.GroupID, me, me)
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
	out := []Ride{}
	for _, id := range idsList {
		r, err := s.ride(ctx, a.GroupID, id, me)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// sweepRides ends requests that ran past their 90 minutes.
func (s *Service) sweepRides(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE safety_rides SET status = 'expired', ended_at = ? WHERE status = 'open' AND expires_at <= ?`, stamp(s.now()), stamp(s.now()))
	return err
}
