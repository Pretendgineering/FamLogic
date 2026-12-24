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

// SOS responses.
const (
	ResponseSeen    = "seen"
	ResponseOnMyWay = "on_my_way"

	SOSActive   = "active"
	SOSResolved = "resolved"

	// ResendAfter is the least time between two sends of the same SOS: pressing again re-sends, but a
	// held button does not flood.
	ResendAfter = time.Minute
)

// SOSRecipient is one contact an SOS went to, with sent and answered kept apart.
type SOSRecipient struct {
	MembershipID string `json:"membershipId"`
	Name         string `json:"name"`
	State        string `json:"state"`
	SentAt       string `json:"sentAt"`
	Response     string `json:"response"`
	EtaMin       int    `json:"etaMin"`
	AnsweredAt   string `json:"answeredAt"`
	// SharingDistance is true when this contact chose to let the sender see roughly how far away they are.
	SharingDistance bool `json:"sharingDistance,omitempty"`
	// DistanceM is how far away they are, rounded to 100 metres, and only ever set for the person who sent the
	// SOS, while it is active, for 90 minutes after the answer, and until they are within 150 metres.
	DistanceM int `json:"distanceM,omitempty"`
	// Close is true once they are within 150 metres; the distance is then no longer shown.
	Close bool `json:"close,omitempty"`
}

// SOS is an emergency alert as the person who raised it, or a contact, sees it.
type SOS struct {
	ID         string         `json:"id"`
	Subject    string         `json:"subject"`
	SubjectID  string         `json:"subjectId"`
	Note       string         `json:"note"`
	Practice   bool           `json:"practice"`
	State      string         `json:"state"`
	At         string         `json:"at"`
	LastSentAt string         `json:"lastSentAt"`
	ResolvedAt string         `json:"resolvedAt"`
	Recipients []SOSRecipient `json:"recipients"`
	// Position is where the person last was outside their private zones, only for them and the contacts who were sent it.
	Position *Position `json:"position,omitempty"`
}

// StartSOS raises an SOS and tells my contacts at once, urgently, whatever their quiet hours say. It is
// the call a phone makes after its own short cancel countdown, so it sends straight away and a retry
// returns the SOS already active rather than a second one. Pressing again while it is active re-sends to
// anyone who has not answered. A practice SOS is recorded and sent to nobody. No position is attached.
func (s *Service) StartSOS(ctx context.Context, a records.Actor, note string, practice bool) (SOS, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return SOS{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return SOS{}, err
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxNote {
		return SOS{}, ErrBad
	}
	now := s.now()
	var id string
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM safety_sos WHERE subject = ? AND group_id = ? AND state = 'active' AND practice = ?`, me, a.GroupID, b(practice)).Scan(&id)
	switch {
	case err == nil:
		var last string
		_ = s.DB.QueryRowContext(ctx, `SELECT last_sent_at FROM safety_sos WHERE id = ?`, id).Scan(&last)
		if now.Sub(parse(last)) >= ResendAfter {
			if err := s.sendSOS(ctx, a.GroupID, id, me, practice, true); err != nil {
				return SOS{}, err
			}
		}
		return s.sos(ctx, a.GroupID, id, me)
	case !errors.Is(err, sql.ErrNoRows):
		return SOS{}, err
	}
	id = ids.New("sfs", now)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO safety_sos (id, group_id, subject, note, practice, state, created_at, last_sent_at) VALUES (?, ?, ?, ?, ?, 'active', ?, ?)`,
		id, a.GroupID, me, note, b(practice), stamp(now), stamp(now)); err != nil {
		return SOS{}, err
	}
	if err := s.sendSOS(ctx, a.GroupID, id, me, practice, false); err != nil {
		return SOS{}, err
	}
	return s.sos(ctx, a.GroupID, id, me)
}

// sendSOS tells every contact, primary and escalation alike: in an emergency nobody waits their turn. On a
// re-send it tells only the ones who have not answered.
func (s *Service) sendSOS(ctx context.Context, group, id, subject string, practice, resend bool) error {
	contacts, err := s.contactsOf(ctx, group, subject)
	if err != nil {
		return err
	}
	now := s.now()
	for _, c := range contacts {
		var response string
		have := s.DB.QueryRowContext(ctx, `SELECT response FROM safety_sos_recipients WHERE sos_id = ? AND membership_id = ?`, id, c.MembershipID).Scan(&response)
		if resend && have == nil && response != "" {
			continue
		}
		state, at := Simulated, stamp(now)
		if !practice {
			state = Sent
			acc, _, err := s.account(ctx, group, c.MembershipID)
			if err != nil || s.Notify == nil {
				state, at = Failed, ""
			} else if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: acc, Category: "sos", RecordRef: id, Priority: notify.Urgent}); err != nil {
				state, at = Failed, ""
			}
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO safety_sos_recipients (sos_id, membership_id, state, sent_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (sos_id, membership_id) DO UPDATE SET state = excluded.state, sent_at = excluded.sent_at`, id, c.MembershipID, state, at); err != nil {
			return err
		}
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE safety_sos SET last_sent_at = ? WHERE id = ?`, stamp(now), id)
	return err
}

// ResolveSOS ends my own SOS: I am OK. Contacts who were told are told it ended.
func (s *Service) ResolveSOS(ctx context.Context, a records.Actor, id string) (SOS, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return SOS{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return SOS{}, err
	}
	var practice int
	if err := s.DB.QueryRowContext(ctx, `SELECT practice FROM safety_sos WHERE id = ? AND subject = ? AND group_id = ? AND state = 'active'`, id, me, a.GroupID).Scan(&practice); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SOS{}, ErrNotFound
		}
		return SOS{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE safety_sos SET state = 'resolved', resolved_at = ?, pos_sealed = NULL, pos_at = '' WHERE id = ?`, stamp(s.now()), id); err != nil {
		return SOS{}, err
	}
	if practice == 0 && s.Notify != nil {
		rows, err := s.DB.QueryContext(ctx, `SELECT membership_id FROM safety_sos_recipients WHERE sos_id = ? AND state = 'sent'`, id)
		if err == nil {
			var who []string
			for rows.Next() {
				var m string
				if rows.Scan(&m) == nil {
					who = append(who, m)
				}
			}
			rows.Close()
			for _, m := range who {
				if acc, _, err := s.account(ctx, a.GroupID, m); err == nil {
					_, _, _ = s.Notify.Notify(ctx, notify.Notice{GroupID: a.GroupID, AccountID: acc, Category: "sos", RecordRef: id, Priority: notify.Important})
				}
			}
		}
	}
	return s.sos(ctx, a.GroupID, id, me)
}

// RespondSOS records how a contact answered: they have seen it, or they are on their way with their own
// estimate in minutes. Opening a notice is not this. The person who raised it sees who answered.
func (s *Service) RespondSOS(ctx context.Context, a records.Actor, id, response string, etaMin int) (SOS, error) {
	return s.RespondSOSWith(ctx, a, id, response, etaMin, false)
}

// RespondSOSWith is RespondSOS plus the choice to let the sender see roughly how far away the contact is.
// The choice only means anything for "on my way", and it is off unless the contact ticks it.
func (s *Service) RespondSOSWith(ctx context.Context, a records.Actor, id, response string, etaMin int, shareDistance bool) (SOS, error) {
	if err := s.can(ctx, a, "interact"); err != nil {
		return SOS{}, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return SOS{}, err
	}
	if (response != ResponseSeen && response != ResponseOnMyWay) || etaMin < 0 || etaMin > maxETA || (response == ResponseOnMyWay && etaMin == 0) {
		return SOS{}, ErrBad
	}
	if response == ResponseSeen {
		etaMin = 0
		shareDistance = false
	}
	share := 0
	if shareDistance {
		share = 1
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE safety_sos_recipients SET response = ?, eta_min = ?, answered_at = ?, share_distance = ? WHERE sos_id = ? AND membership_id = ?
		AND sos_id IN (SELECT id FROM safety_sos WHERE group_id = ? AND state = 'active')`, response, etaMin, stamp(s.now()), share, id, me, a.GroupID)
	if err != nil {
		return SOS{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return SOS{}, ErrNotFound
	}
	return s.sos(ctx, a.GroupID, id, me)
}

func (s *Service) sos(ctx context.Context, group, id, viewer string) (SOS, error) {
	var x SOS
	var p int
	err := s.DB.QueryRowContext(ctx, `SELECT x.id, m.display_name, x.subject, x.note, x.practice, x.state, x.created_at, x.last_sent_at, x.resolved_at FROM safety_sos x JOIN memberships m ON m.id = x.subject WHERE x.id = ? AND x.group_id = ?`, id, group).
		Scan(&x.ID, &x.Subject, &x.SubjectID, &x.Note, &p, &x.State, &x.At, &x.LastSentAt, &x.ResolvedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return SOS{}, ErrNotFound
	}
	if err != nil {
		return SOS{}, err
	}
	x.Practice = p == 1
	rows, err := s.DB.QueryContext(ctx, `SELECT r.membership_id, m.display_name, r.state, r.sent_at, r.response, r.eta_min, r.answered_at, r.share_distance FROM safety_sos_recipients r JOIN memberships m ON m.id = r.membership_id WHERE r.sos_id = ? ORDER BY m.display_name, r.membership_id`, id)
	if err != nil {
		return SOS{}, err
	}
	defer rows.Close()
	x.Recipients = []SOSRecipient{}
	involved := x.SubjectID == viewer
	for rows.Next() {
		var r SOSRecipient
		var sd int
		if err := rows.Scan(&r.MembershipID, &r.Name, &r.State, &r.SentAt, &r.Response, &r.EtaMin, &r.AnsweredAt, &sd); err != nil {
			return SOS{}, err
		}
		if r.MembershipID == viewer {
			involved = true
		}
		r.SharingDistance = sd == 1
		if x.SubjectID == viewer || r.MembershipID == viewer {
			x.Recipients = append(x.Recipients, r)
		}
	}
	if !involved {
		return SOS{}, ErrNotFound
	}
	if err := rows.Err(); err != nil {
		return SOS{}, err
	}
	if x.State == "active" && !x.Practice {
		if x.Position, err = s.read(ctx, "safety_sos", id, group, "sospos"); err != nil {
			return SOS{}, err
		}
		if x.SubjectID == viewer && x.Position != nil {
			s.addDistances(ctx, group, &x)
		}
	}
	return x, nil
}

// SOSList lists my SOS alerts and the ones sent to me, newest first, active ones included.
func (s *Service) SOSList(ctx context.Context, a records.Actor) ([]SOS, error) {
	if err := s.can(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT x.id FROM safety_sos x WHERE x.group_id = ? AND (x.subject = ? OR x.id IN (SELECT sos_id FROM safety_sos_recipients WHERE membership_id = ?))
		ORDER BY x.created_at DESC, x.id DESC LIMIT 30`, a.GroupID, me, me)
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
	out := []SOS{}
	for _, id := range list {
		x, err := s.sos(ctx, a.GroupID, id, me)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}
