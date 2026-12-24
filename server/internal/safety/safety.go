// Package safety is check-ins and arrival windows (spec 06I): "I'm safe" and "I've arrived", a
// planned window in which someone is expected to check in, a grace period, and escalation to
// further contacts when nobody answers. Practice mode records what would have happened and sends
// nothing: a practice alert never reaches the outbox. Sent and acknowledged are kept apart, and
// nothing here says a notice was delivered or that help is coming. FamLogic never contacts
// emergency services, and this package has no way to.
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

// Area is the capability area for safety.
const Area = "safety"

// Kinds, roles and states.
const (
	KindSafe    = "safe"
	KindArrived = "arrived"

	RolePrimary    = "primary"
	RoleEscalation = "escalation"

	AlertCheckIn       = "checkin"
	AlertMissedArrival = "missed_arrival"

	Sent      = "sent"
	Simulated = "simulated"
	Failed    = "failed"

	DayWaiting   = "waiting"
	DayNudged    = "nudged"
	DayArrived   = "arrived"
	DayMissed    = "missed"
	DayEscalated = "escalated"

	MaxContacts = 10
	maxNote     = 200
	maxLabel    = 80
	maxPlans    = 20
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that safety setting is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Notifier hands a notice to the outbox. Handing over is not delivery.
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// Service keeps safety records.
type Service struct {
	DB     *sql.DB
	Allow  records.Authorize
	Notify Notifier
	Seal   records.Sealer // the emergency card, an SOS position and a journey position are sealed
	Zones  Zones          // private zones: nil means none
	// Nearby lets the sender of an SOS see roughly how far away a contact who said "on my way" is. Nil shows no distance.
	Nearby Nearby
	// PlaceName says whether a person may see a saved place, and its name; a Safe Journey can only head for one they can. Nil accepts none.
	PlaceName func(ctx context.Context, a records.Actor, place string) (string, bool)
	Clock     func() time.Time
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
func b(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (s *Service) member(ctx context.Context, a records.Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (s *Service) can(ctx context.Context, a records.Actor, action string) error {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotAllowed
	}
	return nil
}

func (s *Service) account(ctx context.Context, group, member string) (string, string, error) {
	var acc, name string
	err := s.DB.QueryRowContext(ctx, `SELECT account_id, display_name FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, member, group).Scan(&acc, &name)
	return acc, name, err
}

// Contact is one person I chose to tell.
type Contact struct {
	MembershipID string `json:"membershipId"`
	Name         string `json:"name"`
	Role         string `json:"role"`
}

// ContactInput names a contact and when they hear.
type ContactInput struct {
	MembershipID string
	Role         string
}

// Contacts lists the people I chose to tell, so I can see exactly who a check-in or alert will use.
func (s *Service) Contacts(ctx context.Context, a records.Actor) ([]Contact, error) {
	if err := s.can(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	return s.contactsOf(ctx, a.GroupID, me)
}

func (s *Service) contactsOf(ctx context.Context, group, member string) ([]Contact, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.contact_id, m.display_name, c.role FROM safety_contacts c JOIN memberships m ON m.id = c.contact_id
		WHERE c.membership_id = ? AND m.group_id = ? AND m.removed_at IS NULL ORDER BY c.role, m.display_name, c.contact_id`, member, group)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contact{}
	for rows.Next() {
		var c Contact
		if err := rows.Scan(&c.MembershipID, &c.Name, &c.Role); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetContacts replaces my contacts. Each must be another active member of this group.
func (s *Service) SetContacts(ctx context.Context, a records.Actor, in []ContactInput) ([]Contact, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	if len(in) > MaxContacts {
		return nil, ErrBad
	}
	seen := map[string]bool{}
	for _, c := range in {
		if c.MembershipID == me || seen[c.MembershipID] || (c.Role != RolePrimary && c.Role != RoleEscalation) {
			return nil, ErrBad
		}
		seen[c.MembershipID] = true
		if _, _, err := s.account(ctx, a.GroupID, c.MembershipID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, ErrBad
			}
			return nil, err
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM safety_contacts WHERE membership_id = ?`, me); err != nil {
		return nil, err
	}
	for _, c := range in {
		if _, err := tx.ExecContext(ctx, `INSERT INTO safety_contacts (membership_id, contact_id, role) VALUES (?, ?, ?)`, me, c.MembershipID, c.Role); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.contactsOf(ctx, a.GroupID, me)
}

// RecipientView is one person an alert went to, with sent and acknowledged kept apart.
type RecipientView struct {
	MembershipID   string `json:"membershipId"`
	Name           string `json:"name"`
	Role           string `json:"role"`
	State          string `json:"state"`
	SentAt         string `json:"sentAt"`
	AcknowledgedAt string `json:"acknowledgedAt"`
}

// Alert is a safety alert about one person.
type Alert struct {
	ID         string          `json:"id"`
	Subject    string          `json:"subject"`
	SubjectID  string          `json:"subjectId"`
	Kind       string          `json:"kind"`
	Ref        string          `json:"ref"`
	Practice   bool            `json:"practice"`
	At         string          `json:"at"`
	Recipients []RecipientView `json:"recipients"`
}

// raise makes an alert and tells the people given. A practice alert records who would have been
// told and hands nothing to the outbox.
func (s *Service) raise(ctx context.Context, group, subject, kind, ref string, practice bool, priority string, who []Contact) (string, error) {
	now := s.now()
	id := ids.New("sfa", now)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO safety_alerts (id, group_id, subject, kind, ref, practice, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, group, subject, kind, ref, b(practice), stamp(now)); err != nil {
		return "", err
	}
	return id, s.tell(ctx, group, id, practice, priority, who)
}

func (s *Service) tell(ctx context.Context, group, alertID string, practice bool, priority string, who []Contact) error {
	now := s.now()
	for _, c := range who {
		state, at := Simulated, stamp(now)
		if !practice {
			acc, _, err := s.account(ctx, group, c.MembershipID)
			state = Sent
			if err != nil || s.Notify == nil {
				state, at = Failed, ""
			} else if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: acc, Category: "safety", RecordRef: alertID, Priority: priority}); err != nil {
				state, at = Failed, ""
			}
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO safety_alert_recipients (alert_id, membership_id, role, state, sent_at) VALUES (?, ?, ?, ?, ?)`,
			alertID, c.MembershipID, c.Role, state, at); err != nil {
			return err
		}
	}
	return nil
}

// CheckInInput is "I'm safe" or "I've arrived".
type CheckInInput struct {
	Kind     string
	Note     string
	Practice bool
}

// CheckIn is a recorded check-in and the alert it made.
type CheckIn struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Note     string `json:"note"`
	Practice bool   `json:"practice"`
	At       string `json:"at"`
	AlertID  string `json:"alertId"`
}

// CheckIn records a check-in and tells my primary contacts. With no contacts it is still recorded, and
// the answer says nobody was told, so nobody is led to think someone knows.
func (s *Service) CheckIn(ctx context.Context, a records.Actor, in CheckInInput) (CheckIn, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return CheckIn{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return CheckIn{}, err
	}
	note := strings.TrimSpace(in.Note)
	if (in.Kind != KindSafe && in.Kind != KindArrived) || utf8.RuneCountInString(note) > maxNote {
		return CheckIn{}, ErrBad
	}
	now := s.now()
	c := CheckIn{ID: ids.New("sfc", now), Kind: in.Kind, Note: note, Practice: in.Practice, At: stamp(now)}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO safety_checkins (id, group_id, membership_id, kind, note, practice, at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.ID, a.GroupID, me, c.Kind, c.Note, b(c.Practice), c.At); err != nil {
		return CheckIn{}, err
	}
	all, err := s.contactsOf(ctx, a.GroupID, me)
	if err != nil {
		return CheckIn{}, err
	}
	var primary []Contact
	for _, x := range all {
		if x.Role == RolePrimary {
			primary = append(primary, x)
		}
	}
	if len(primary) > 0 {
		if c.AlertID, err = s.raise(ctx, a.GroupID, me, AlertCheckIn, c.ID, c.Practice, notify.Normal, primary); err != nil {
			return CheckIn{}, err
		}
	}
	return c, nil
}

// Acknowledge records that I, a recipient, explicitly saw an alert. Opening a notice is not this.
func (s *Service) Acknowledge(ctx context.Context, a records.Actor, alertID string) error {
	if err := s.can(ctx, a, "interact"); err != nil {
		return err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE safety_alert_recipients SET acknowledged_at = ? WHERE alert_id = ? AND membership_id = ? AND acknowledged_at = ''
		AND alert_id IN (SELECT id FROM safety_alerts WHERE group_id = ?)`, stamp(s.now()), alertID, me, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var have int
		_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM safety_alert_recipients r JOIN safety_alerts x ON x.id = r.alert_id WHERE r.alert_id = ? AND r.membership_id = ? AND x.group_id = ?`, alertID, me, a.GroupID).Scan(&have)
		if have == 0 {
			return ErrNotFound
		}
	}
	return nil
}

// Alerts lists alerts about me, with each recipient's sent and acknowledged state, and alerts sent to
// me, with only my own row. The newest come first.
func (s *Service) Alerts(ctx context.Context, a records.Actor) ([]Alert, error) {
	if err := s.can(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT x.id, m.display_name, x.subject, x.kind, x.ref, x.practice, x.created_at FROM safety_alerts x JOIN memberships m ON m.id = x.subject
		WHERE x.group_id = ? AND (x.subject = ? OR x.id IN (SELECT alert_id FROM safety_alert_recipients WHERE membership_id = ?)) ORDER BY x.created_at DESC, x.id DESC LIMIT 100`, a.GroupID, me, me)
	if err != nil {
		return nil, err
	}
	var out []Alert
	for rows.Next() {
		var x Alert
		var p int
		if err := rows.Scan(&x.ID, &x.Subject, &x.SubjectID, &x.Kind, &x.Ref, &p, &x.At); err != nil {
			rows.Close()
			return nil, err
		}
		x.Practice = p == 1
		out = append(out, x)
	}
	rows.Close()
	for i := range out {
		out[i].Recipients = []RecipientView{}
		rr, err := s.DB.QueryContext(ctx, `SELECT r.membership_id, m.display_name, r.role, r.state, r.sent_at, r.acknowledged_at FROM safety_alert_recipients r JOIN memberships m ON m.id = r.membership_id
			WHERE r.alert_id = ? ORDER BY r.role, m.display_name, r.membership_id`, out[i].ID)
		if err != nil {
			return nil, err
		}
		for rr.Next() {
			var v RecipientView
			if err := rr.Scan(&v.MembershipID, &v.Name, &v.Role, &v.State, &v.SentAt, &v.AcknowledgedAt); err != nil {
				rr.Close()
				return nil, err
			}
			if out[i].SubjectID == me || v.MembershipID == me {
				out[i].Recipients = append(out[i].Recipients, v)
			}
		}
		rr.Close()
	}
	if out == nil {
		out = []Alert{}
	}
	return out, nil
}
