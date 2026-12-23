package calendar

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/polls"
)

// RSVP responses (06Q). Whether someone is required is separate from how they
// answered.
const (
	Awaiting     = "awaiting"
	Attending    = "attending"
	NotAttending = "not_attending"
	Maybe        = "maybe"
)

// MaxGuests bounds the extra guests one reply can bring (proposed).
const MaxGuests = 20

// Invite is one person's invitation and answer.
type Invite struct {
	MemberID    string
	Required    bool
	Response    string
	Guests      int
	RespondedAt time.Time
	// Dates holds answers to single dates of a repeating event, by occurrence
	// key. A date without one follows Response.
	Dates map[string]DateAnswer
}

// DateAnswer is a reply to one date of a repeating event.
type DateAnswer struct {
	Response string
	Guests   int
}

// InviteInput names one invitee and whether they are required.
type InviteInput struct {
	MemberID string
	Required bool
}

// Invitation is an invitation as its invitee sees it in a list.
type Invitation struct {
	EventID  string
	Title    string
	Start    string
	Zone     string
	AllDay   bool
	Required bool
	Response string
	// RSVPBy is when an answer is wanted by, if the organiser set one.
	RSVPBy time.Time
}

func validResponse(r string) bool {
	return r == Attending || r == NotAttending || r == Maybe || r == Awaiting
}

// Invite replaces the invitation list of an event: new people are invited with
// no answer yet, people left out are removed along with their answers, and
// kept people keep theirs. It needs the right to edit the event. Inviting
// someone lets them read the event, even from a private calendar, but does not
// give them the calendar or any right to change anything (06Q: invite, share,
// assign and notify stay separate).
func (s *Service) Invite(ctx context.Context, a Actor, eventID string, in []InviteInput) error {
	ev, err := s.GetEvent(ctx, a, eventID)
	if err != nil {
		return err
	}
	if err := s.eventCan(ctx, a, ev, "edit_items"); err != nil {
		return err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, i := range in {
		if i.MemberID == "" || i.MemberID == ev.Owner || seen[i.MemberID] {
			return fmt.Errorf("%w: invite each person once, other than the organiser", ErrBad)
		}
		seen[i.MemberID] = true
		var one int
		if err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, i.MemberID, a.GroupID).Scan(&one); err != nil {
			return fmt.Errorf("%w: that person is not in this group", ErrBad)
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.now().Format(time.RFC3339Nano)
	// Take the write lock first so two organisers editing the list take turns.
	if _, err := tx.ExecContext(ctx, `UPDATE calendar_invites SET invited_by = invited_by WHERE event_id = ?`, eventID); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT member_id FROM calendar_invites WHERE event_id = ?`, eventID)
	if err != nil {
		return err
	}
	var had []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			rows.Close()
			return err
		}
		had = append(had, m)
	}
	rows.Close()
	for _, m := range had {
		if !seen[m] {
			if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_invites WHERE event_id = ? AND member_id = ?`, eventID, m); err != nil {
				return err
			}
		}
	}
	for _, i := range in {
		req := 0
		if i.Required {
			req = 1
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO calendar_invites (event_id, member_id, occurrence, required, invited_by, invited_at) VALUES (?, ?, '', ?, ?, ?)
			ON CONFLICT (event_id, member_id, occurrence) DO UPDATE SET required = excluded.required`, eventID, i.MemberID, req, me, now); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.syncReaders(ctx, a.GroupID, ev)
}

// syncReaders makes an event's audience what its calendar gives it plus its
// invitees. An event with an audience of its own is only ever widened.
func (s *Service) syncReaders(ctx context.Context, group string, ev Event) error {
	if err := s.syncAudience(ctx, group, ev); err != nil {
		return err
	}
	return s.realignPolls(ctx, group, ev.ID)
}

// realignPolls makes the polls on an event follow the event's audience as it
// now stands, so a person who loses the event loses its polls.
func (s *Service) realignPolls(ctx context.Context, group, eventID string) error {
	if s.Polls == nil {
		return nil
	}
	r, err := s.Records.GetUnfiltered(ctx, group, eventID)
	if err != nil {
		return nil // the event is gone; nothing to follow
	}
	_, err = s.Polls.Realign(ctx, group, eventID, polls.HostInfo{Owner: r.OwnerID, Class: r.Class, Audience: r.Audience})
	return err
}

func (s *Service) syncAudience(ctx context.Context, group string, ev Event) error {
	if ev.Follows && ev.CalendarID != "" {
		if err := s.Records.AlignAudience(ctx, group, ev.CalendarID, []string{ev.ID}); err != nil {
			return err
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT member_id FROM calendar_invites WHERE event_id = ? AND occurrence = ''`, ev.ID)
	if err != nil {
		return err
	}
	var who []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			rows.Close()
			return err
		}
		who = append(who, m)
	}
	rows.Close()
	if len(who) == 0 {
		return nil
	}
	return s.Records.AddReaders(ctx, group, ev.ID, who)
}

// isInvited reports the actor's own invitation, if any.
func (s *Service) isInvited(ctx context.Context, eventID, member string) (bool, error) {
	var one int
	err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM calendar_invites WHERE event_id = ? AND member_id = ? AND occurrence = ''`, eventID, member).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

// Invites returns the RSVP list. The organiser, anyone who may edit the event
// and the invitees see it; someone who can merely see the event does not, so
// being able to see an event never reveals who was asked to it.
func (s *Service) Invites(ctx context.Context, a Actor, eventID string) ([]Invite, error) {
	ev, err := s.GetEvent(ctx, a, eventID)
	if err != nil {
		return nil, err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	if ok, err := s.isInvited(ctx, eventID, me); err != nil {
		return nil, err
	} else if !ok {
		if err := s.eventCan(ctx, a, ev, "edit_items"); err != nil {
			return nil, ErrNotAllowed
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT member_id, occurrence, required, response, guests, responded_at FROM calendar_invites WHERE event_id = ? ORDER BY invited_at, member_id, occurrence`, eventID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byMember := map[string]*Invite{}
	var order []string
	for rows.Next() {
		var m, occ, resp string
		var req, guests int
		var at sql.NullString
		if err := rows.Scan(&m, &occ, &req, &resp, &guests, &at); err != nil {
			return nil, err
		}
		inv := byMember[m]
		if inv == nil {
			inv = &Invite{MemberID: m, Dates: map[string]DateAnswer{}}
			byMember[m] = inv
			order = append(order, m)
		}
		if occ == "" {
			inv.Required, inv.Response, inv.Guests = req == 1, resp, guests
			if at.Valid {
				inv.RespondedAt, _ = time.Parse(time.RFC3339Nano, at.String)
			}
		} else {
			inv.Dates[occ] = DateAnswer{Response: resp, Guests: guests}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Invite, 0, len(order))
	for _, m := range order {
		out = append(out, *byMember[m])
	}
	return out, nil
}

// Respond records the actor's answer to their own invitation. With an
// occurrence key it answers that one date of a repeating event; without, the
// whole event. Only an invited person can answer, and only for themselves.
func (s *Service) Respond(ctx context.Context, a Actor, eventID, occurrence, response string, guests int) error {
	if !validResponse(response) || guests < 0 || guests > MaxGuests {
		return fmt.Errorf("%w: answer attending, not attending, maybe or awaiting, with up to %d guests", ErrBad, MaxGuests)
	}
	ev, err := s.GetEvent(ctx, a, eventID)
	if err != nil {
		return err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return err
	}
	if ok, err := s.isInvited(ctx, eventID, me); err != nil {
		return err
	} else if !ok {
		return ErrNotAllowed
	}
	if occurrence != "" && !ev.isOccurrence(occurrence) {
		return fmt.Errorf("%w: %s is not one of this event's dates", ErrBad, occurrence)
	}
	now := s.now().Format(time.RFC3339Nano)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO calendar_invites (event_id, member_id, occurrence, response, guests, responded_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (event_id, member_id, occurrence) DO UPDATE SET response = excluded.response, guests = excluded.guests, responded_at = excluded.responded_at`,
		eventID, me, occurrence, response, guests, now)
	return err
}

// Invitations lists the events the actor has been invited to and not yet
// answered, plus those they answered, soonest first is left to the client.
func (s *Service) Invitations(ctx context.Context, a Actor) ([]Invitation, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT event_id, required, response FROM calendar_invites WHERE member_id = ? AND occurrence = ''`, me)
	if err != nil {
		return nil, err
	}
	type row struct {
		id, resp string
		req      bool
	}
	var rs []row
	for rows.Next() {
		var r row
		var req int
		if err := rows.Scan(&r.id, &req, &r.resp); err != nil {
			rows.Close()
			return nil, err
		}
		r.req = req == 1
		rs = append(rs, r)
	}
	rows.Close()
	out := []Invitation{}
	for _, r := range rs {
		ev, err := s.GetEvent(ctx, a, r.id)
		if err != nil {
			continue // deleted, or no longer readable
		}
		by, _, _ := s.rsvpBy(ctx, ev.ID)
		out = append(out, Invitation{EventID: ev.ID, Title: ev.Title, Start: ev.Start, Zone: ev.Zone, AllDay: ev.AllDay, Required: r.req, Response: r.resp, RSVPBy: by})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out, nil
}
