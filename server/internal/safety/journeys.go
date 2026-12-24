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

// Safe Journey limits and states.
const (
	JourneyActive  = "active"
	JourneyArrived = "arrived"
	JourneyEnded   = "ended"
	JourneyMissed  = "missed"

	WatcherRequested    = "requested"
	WatcherAcknowledged = "acknowledged"

	MinJourneyMin   = 5
	MaxJourneyMin   = 480
	MaxExtensions   = 3
	MaxJourneyWatch = 10
	maxDestination  = 80
	escalateAfter   = 15 * time.Minute
	recentFor       = 24 * time.Hour
)

// JourneyInput starts a Safe Journey. Watchers must be chosen by name; nobody is asked by default.
type JourneyInput struct {
	Destination  string
	DurationMin  int
	CheckInEvery int // minutes, 0 for none
	GraceMin     int // 0 means the default of 10
	Watchers     []string
	Practice     bool
	// ShareLocation lets the people who acknowledged watching see where I am for as long as the journey is active.
	ShareLocation bool
	// DestinationPlaceID names a saved place the person can see. Settling in there, outside every private zone, ends the journey as arrived.
	DestinationPlaceID string
}

// Watcher is one person asked to watch.
type Watcher struct {
	MembershipID   string
	Name           string
	State          string
	RequestedAt    string
	AcknowledgedAt string
}

// Journey is one Safe Journey as its subject or a watcher sees it. A watcher sees only their own row.
type Journey struct {
	ID            string
	Subject       string
	SubjectID     string
	Destination   string
	Practice      bool
	State         string
	StartedAt     string
	ExpiresAt     string
	CheckInEvery  int
	NextCheckInAt string
	GraceMin      int
	Extensions    int
	ClosedAt      string
	Mine          bool
	Watching      string // "waiting", "watched" or "nobody" while active
	Watchers      []Watcher
	ShareLocation bool
	// DetectsArrival is true when arriving at the named place ends the journey by itself.
	DetectsArrival bool
	// Position is where I was last outside my private zones, for me and for the people who acknowledged watching, only while active.
	Position *Position
}

func (s *Service) tellOne(ctx context.Context, group, member, ref, priority string) {
	if s.Notify == nil {
		return
	}
	if acc, _, err := s.account(ctx, group, member); err == nil {
		_, _, _ = s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: acc, Category: "safety", RecordRef: ref, Priority: priority})
	}
}

// StartJourney begins a Safe Journey: a duration, an optional destination label, and the people asked to
// watch. Nobody is shown as watching until they acknowledge. No position is carried.
func (s *Service) StartJourney(ctx context.Context, a records.Actor, in JourneyInput) (Journey, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return Journey{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Journey{}, err
	}
	dest := strings.TrimSpace(in.Destination)
	if in.DestinationPlaceID != "" {
		name, ok := "", false
		if s.PlaceName != nil {
			name, ok = s.PlaceName(ctx, a, in.DestinationPlaceID)
		}
		if !ok {
			return Journey{}, ErrBad
		}
		if dest == "" {
			dest = name
		}
	}
	if utf8.RuneCountInString(dest) > maxDestination || in.DurationMin < MinJourneyMin || in.DurationMin > MaxJourneyMin ||
		in.CheckInEvery < 0 || (in.CheckInEvery != 0 && (in.CheckInEvery < 5 || in.CheckInEvery > in.DurationMin)) || in.GraceMin < 0 || in.GraceMin > 60 {
		return Journey{}, ErrBad
	}
	grace := in.GraceMin
	if grace == 0 {
		grace = 10
	}
	watchers := []string{}
	seen := map[string]bool{me: true}
	for _, w := range in.Watchers {
		if seen[w] {
			continue
		}
		seen[w] = true
		if _, _, err := s.account(ctx, a.GroupID, w); err != nil {
			return Journey{}, ErrBad
		}
		watchers = append(watchers, w)
	}
	if len(watchers) > MaxJourneyWatch {
		return Journey{}, ErrBad
	}
	var active int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM safety_journeys WHERE group_id = ? AND subject = ? AND state = ?`, a.GroupID, me, JourneyActive).Scan(&active); err != nil {
		return Journey{}, err
	}
	if active > 0 {
		return Journey{}, ErrBad
	}
	now := s.now()
	id := ids.New("sfj", now)
	next := ""
	if in.CheckInEvery > 0 {
		next = stamp(now.Add(time.Duration(in.CheckInEvery) * time.Minute))
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Journey{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO safety_journeys (id, group_id, subject, destination, practice, state, started_at, expires_at, checkin_every_min, next_checkin_at, grace_min, share_location, place_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, a.GroupID, me, dest, b(in.Practice), JourneyActive, stamp(now), stamp(now.Add(time.Duration(in.DurationMin)*time.Minute)), in.CheckInEvery, next, grace, b(in.ShareLocation && !in.Practice), in.DestinationPlaceID); err != nil {
		return Journey{}, err
	}
	for _, w := range watchers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO safety_journey_watchers (journey_id, membership_id, state, requested_at) VALUES (?, ?, ?, ?)`, id, w, WatcherRequested, stamp(now)); err != nil {
			return Journey{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Journey{}, err
	}
	if !in.Practice {
		for _, w := range watchers {
			s.tellOne(ctx, a.GroupID, w, id, notify.Normal)
		}
	}
	return s.journey(ctx, a, id)
}

type dbJourney struct {
	id, group, subject, dest, state, started, expires, next, alert, closed string
	practice, share                                                        bool
	place                                                                  string
	every, grace, ext, esc                                                 int
}

func (s *Service) load(ctx context.Context, id string) (dbJourney, error) {
	var j dbJourney
	var pr, sh int
	err := s.DB.QueryRowContext(ctx, `SELECT id, group_id, subject, destination, practice, state, started_at, expires_at, checkin_every_min, next_checkin_at, grace_min, extensions, alert_id, escalated, closed_at, share_location, place_id FROM safety_journeys WHERE id = ?`, id).
		Scan(&j.id, &j.group, &j.subject, &j.dest, &pr, &j.state, &j.started, &j.expires, &j.every, &j.next, &j.grace, &j.ext, &j.alert, &j.esc, &j.closed, &sh, &j.place)
	if errors.Is(err, sql.ErrNoRows) {
		return dbJourney{}, ErrNotFound
	}
	j.practice, j.share = pr == 1, sh == 1
	return j, err
}

// view builds one journey for the actor, who is its subject or one of the people asked to watch.
func (s *Service) view(ctx context.Context, j dbJourney, me string) (Journey, error) {
	out := Journey{ID: j.id, SubjectID: j.subject, Destination: j.dest, Practice: j.practice, State: j.state, StartedAt: j.started, ExpiresAt: j.expires,
		CheckInEvery: j.every, NextCheckInAt: j.next, GraceMin: j.grace, Extensions: j.ext, ClosedAt: j.closed, Mine: j.subject == me, DetectsArrival: j.place != "" && j.subject == me, Watchers: []Watcher{}}
	_, out.Subject, _ = s.account(ctx, j.group, j.subject)
	rows, err := s.DB.QueryContext(ctx, `SELECT w.membership_id, m.display_name, w.state, w.requested_at, w.acknowledged_at FROM safety_journey_watchers w JOIN memberships m ON m.id = w.membership_id
		WHERE w.journey_id = ? ORDER BY m.display_name, w.membership_id`, j.id)
	if err != nil {
		return Journey{}, err
	}
	defer rows.Close()
	acked := 0
	for rows.Next() {
		var w Watcher
		if err := rows.Scan(&w.MembershipID, &w.Name, &w.State, &w.RequestedAt, &w.AcknowledgedAt); err != nil {
			return Journey{}, err
		}
		if w.State == WatcherAcknowledged {
			acked++
		}
		if out.Mine || w.MembershipID == me {
			out.Watchers = append(out.Watchers, w)
		}
	}
	out.ShareLocation = j.share
	watching := false
	for _, w := range out.Watchers {
		if w.MembershipID == me && w.State == WatcherAcknowledged {
			watching = true
		}
	}
	if j.share && j.state == JourneyActive && (out.Mine || watching) {
		if out.Position, err = s.read(ctx, "safety_journeys", j.id, j.group, "jpos"); err != nil {
			return Journey{}, err
		}
	}
	switch {
	case len(out.Watchers) == 0 && out.Mine:
		out.Watching = "nobody"
	case acked > 0:
		out.Watching = "watched"
	default:
		out.Watching = "waiting"
	}
	return out, rows.Err()
}

func (s *Service) journey(ctx context.Context, a records.Actor, id string) (Journey, error) {
	j, err := s.load(ctx, id)
	if err != nil || j.group != a.GroupID {
		return Journey{}, ErrNotFound
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Journey{}, err
	}
	if j.subject != me {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM safety_journey_watchers WHERE journey_id = ? AND membership_id = ?`, id, me).Scan(&n); err != nil {
			return Journey{}, err
		}
		if n == 0 {
			return Journey{}, ErrNotFound
		}
	}
	return s.view(ctx, j, me)
}

// Journeys lists my own journeys and those I was asked to watch: anything active, and what ended in the
// last day.
func (s *Service) Journeys(ctx context.Context, a records.Actor) ([]Journey, error) {
	if err := s.can(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM safety_journeys WHERE group_id = ? AND (subject = ? OR id IN (SELECT journey_id FROM safety_journey_watchers WHERE membership_id = ?))
		AND (state IN (?, ?) OR closed_at >= ?) ORDER BY started_at DESC, id DESC`, a.GroupID, me, me, JourneyActive, JourneyMissed, stamp(s.now().Add(-recentFor)))
	if err != nil {
		return nil, err
	}
	var idl []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idl = append(idl, id)
	}
	rows.Close()
	out := []Journey{}
	for _, id := range idl {
		j, err := s.load(ctx, id)
		if err != nil {
			return nil, err
		}
		v, err := s.view(ctx, j, me)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// WatchJourney is a watcher's explicit acknowledgement. Until someone does this, nothing says anyone is watching.
func (s *Service) WatchJourney(ctx context.Context, a records.Actor, id string) (Journey, error) {
	if err := s.can(ctx, a, "view"); err != nil {
		return Journey{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Journey{}, err
	}
	j, err := s.load(ctx, id)
	if err != nil || j.group != a.GroupID || (j.state != JourneyActive && j.state != JourneyMissed) {
		return Journey{}, ErrNotFound
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE safety_journey_watchers SET state = ?, acknowledged_at = ? WHERE journey_id = ? AND membership_id = ? AND state = ?`,
		WatcherAcknowledged, stamp(s.now()), id, me, WatcherRequested)
	if err != nil {
		return Journey{}, err
	}
	if n, _ := res.RowsAffected(); n > 0 && !j.practice {
		s.tellOne(ctx, a.GroupID, j.subject, id, notify.Normal)
	}
	return s.journey(ctx, a, id)
}

func (s *Service) mine(ctx context.Context, a records.Actor, id string) (dbJourney, string, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return dbJourney{}, "", err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return dbJourney{}, "", err
	}
	j, err := s.load(ctx, id)
	if err != nil || j.group != a.GroupID || j.subject != me {
		return dbJourney{}, "", ErrNotFound
	}
	return j, me, nil
}

// acked lists the people who acknowledged watching.
func (s *Service) acked(ctx context.Context, id string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT membership_id FROM safety_journey_watchers WHERE journey_id = ? AND state = ? ORDER BY membership_id`, id, WatcherAcknowledged)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) tellWatchers(ctx context.Context, j dbJourney, priority string) error {
	if j.practice {
		return nil
	}
	ws, err := s.acked(ctx, j.id)
	if err != nil {
		return err
	}
	for _, w := range ws {
		s.tellOne(ctx, j.group, w, j.id, priority)
	}
	return nil
}

// JourneyCheckIn moves the next check-in time on and says so to the people watching.
func (s *Service) JourneyCheckIn(ctx context.Context, a records.Actor, id string) (Journey, error) {
	j, _, err := s.mine(ctx, a, id)
	if err != nil {
		return Journey{}, err
	}
	if j.state != JourneyActive {
		return Journey{}, ErrNotFound
	}
	if j.every > 0 {
		if _, err := s.DB.ExecContext(ctx, `UPDATE safety_journeys SET next_checkin_at = ? WHERE id = ?`, stamp(s.now().Add(time.Duration(j.every)*time.Minute)), id); err != nil {
			return Journey{}, err
		}
	}
	return s.journey(ctx, a, id)
}

// ExtendJourney adds time, at most three times, and tells the people watching.
func (s *Service) ExtendJourney(ctx context.Context, a records.Actor, id string, minutes int) (Journey, error) {
	j, _, err := s.mine(ctx, a, id)
	if err != nil {
		return Journey{}, err
	}
	if j.state != JourneyActive {
		return Journey{}, ErrNotFound
	}
	if minutes < 5 || minutes > 120 || j.ext >= MaxExtensions {
		return Journey{}, ErrBad
	}
	exp, _ := time.Parse(time.RFC3339Nano, j.expires)
	if _, err := s.DB.ExecContext(ctx, `UPDATE safety_journeys SET expires_at = ?, extensions = extensions + 1 WHERE id = ?`, stamp(exp.Add(time.Duration(minutes)*time.Minute)), id); err != nil {
		return Journey{}, err
	}
	if err := s.tellWatchers(ctx, j, notify.Normal); err != nil {
		return Journey{}, err
	}
	return s.journey(ctx, a, id)
}

func (s *Service) closeJourney(ctx context.Context, a records.Actor, id, state string) (Journey, error) {
	j, _, err := s.mine(ctx, a, id)
	if err != nil {
		return Journey{}, err
	}
	if j.state != JourneyActive && !(state == JourneyArrived && j.state == JourneyMissed) {
		return Journey{}, ErrNotFound
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE safety_journeys SET state = ?, closed_at = ?, pos_sealed = NULL, pos_at = '' WHERE id = ?`, state, stamp(s.now()), id); err != nil {
		return Journey{}, err
	}
	prio := notify.Normal
	if j.state == JourneyMissed {
		prio = notify.Important
	}
	if state == JourneyArrived {
		if err := s.tellWatchers(ctx, j, prio); err != nil {
			return Journey{}, err
		}
		if j.state == JourneyMissed && j.alert != "" && !j.practice {
			// Whoever was warned that it was missed hears that it is resolved.
			rows, err := s.DB.QueryContext(ctx, `SELECT membership_id FROM safety_alert_recipients WHERE alert_id = ? AND state = 'sent'`, j.alert)
			if err != nil {
				return Journey{}, err
			}
			var warned []string
			for rows.Next() {
				var m string
				if err := rows.Scan(&m); err != nil {
					rows.Close()
					return Journey{}, err
				}
				warned = append(warned, m)
			}
			rows.Close()
			for _, m := range warned {
				s.tellOne(ctx, j.group, m, j.id, notify.Important)
			}
		}
	}
	return s.journey(ctx, a, id)
}

// ArriveJourney is the manual safe-arrival confirmation. It also resolves a journey already marked missed.
func (s *Service) ArriveJourney(ctx context.Context, a records.Actor, id string) (Journey, error) {
	return s.closeJourney(ctx, a, id, JourneyArrived)
}

// EndJourney stops it without saying anyone arrived.
func (s *Service) EndJourney(ctx context.Context, a records.Actor, id string) (Journey, error) {
	return s.closeJourney(ctx, a, id, JourneyEnded)
}

// sweepJourneys marks a journey missed when it ran past its time (or a check-in) plus its grace, warns the
// people who acknowledged watching (or, if nobody did, the person's first contacts), and escalates to the
// escalation contacts if nobody has acknowledged the warning after fifteen minutes. Practice sends nothing.
func (s *Service) sweepJourneys(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM safety_journeys WHERE state IN (?, ?)`, JourneyActive, JourneyMissed)
	if err != nil {
		return err
	}
	var idl []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		idl = append(idl, id)
	}
	rows.Close()
	now := s.now()
	for _, id := range idl {
		j, err := s.load(ctx, id)
		if err != nil {
			return err
		}
		grace := time.Duration(j.grace) * time.Minute
		exp, _ := time.Parse(time.RFC3339Nano, j.expires)
		due := exp
		if j.next != "" {
			if n, err := time.Parse(time.RFC3339Nano, j.next); err == nil && n.Before(due) {
				due = n
			}
		}
		if j.state == JourneyActive && !now.Before(due.Add(grace)) {
			who := []Contact{}
			ws, err := s.acked(ctx, id)
			if err != nil {
				return err
			}
			for _, w := range ws {
				if _, name, err := s.account(ctx, j.group, w); err == nil {
					who = append(who, Contact{MembershipID: w, Name: name, Role: RolePrimary})
				}
			}
			if len(who) == 0 {
				all, err := s.contactsOf(ctx, j.group, j.subject)
				if err != nil {
					return err
				}
				for _, c := range all {
					if c.Role == RolePrimary {
						who = append(who, c)
					}
				}
			}
			alert, err := s.raise(ctx, j.group, j.subject, AlertMissedArrival, j.id, j.practice, notify.Important, who)
			if err != nil {
				return err
			}
			if _, err := s.DB.ExecContext(ctx, `UPDATE safety_journeys SET state = ?, alert_id = ?, pos_sealed = NULL, pos_at = '' WHERE id = ?`, JourneyMissed, alert, id); err != nil {
				return err
			}
			continue
		}
		if j.state == JourneyMissed && j.esc == 0 && j.alert != "" && !now.Before(due.Add(grace).Add(escalateAfter)) {
			var acked int
			if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM safety_alert_recipients WHERE alert_id = ? AND acknowledged_at <> ''`, j.alert).Scan(&acked); err != nil {
				return err
			}
			if acked == 0 {
				all, err := s.contactsOf(ctx, j.group, j.subject)
				if err != nil {
					return err
				}
				who := []Contact{}
				for _, c := range all {
					if c.Role == RoleEscalation {
						who = append(who, c)
					}
				}
				if len(who) > 0 {
					if err := s.tell(ctx, j.group, j.alert, j.practice, notify.Urgent, who); err != nil {
						return err
					}
				}
			}
			if _, err := s.DB.ExecContext(ctx, `UPDATE safety_journeys SET escalated = 1 WHERE id = ?`, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// ShareJourneyPosition reports where I am on a journey I chose to share position on. Readings inside any of my
// private zones are dropped without saying so; the people watching see the newest one from outside.
func (s *Service) ShareJourneyPosition(ctx context.Context, a records.Actor, id string, current, lastKnown *Fix) (Journey, error) {
	j, _, err := s.mine(ctx, a, id)
	if err != nil {
		return Journey{}, err
	}
	if j.state != JourneyActive || !j.share {
		return Journey{}, ErrNotFound
	}
	if err := s.keep(ctx, "safety_journeys", id, a.GroupID, j.subject, "jpos", current, lastKnown); err != nil {
		return Journey{}, err
	}
	return s.journey(ctx, a, id)
}

// ArrivedAt ends the person's active journey to a place as arrived, as if they had confirmed it, and tells their watchers. A reading inside any
// private zone does nothing, so a destination inside a hidden zone is never announced and the person can still confirm by hand. It returns how many it ended.
func (s *Service) ArrivedAt(ctx context.Context, group, member, place string, lat, lng float64) (int, error) {
	if s.Zones != nil {
		if in, err := s.Zones.Inside(ctx, group, member, lat, lng); err != nil || in {
			return 0, err
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM safety_journeys WHERE group_id = ? AND subject = ? AND place_id = ? AND state = ?`, group, member, place, JourneyActive)
	if err != nil {
		return 0, err
	}
	var idl []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		idl = append(idl, id)
	}
	rows.Close()
	if len(idl) == 0 {
		return 0, nil
	}
	acc, _, err := s.account(ctx, group, member)
	if err != nil {
		return 0, nil
	}
	n := 0
	for _, id := range idl {
		if _, err := s.closeJourney(ctx, records.Actor{AccountID: acc, GroupID: group}, id, JourneyArrived); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
