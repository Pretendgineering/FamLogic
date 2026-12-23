package calendar

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/notify"
)

// MaxOpenProposals bounds the open proposals on one event (proposed).
const MaxOpenProposals = 5

// Proposal is another date and time put forward for one date of an event. Times are
// wall-clock in the event's own zone, like the event itself.
type Proposal struct {
	ID         string
	EventID    string
	Occurrence string
	AllDates   bool // every date of a repeating event moves to the proposed time of day
	Start, End string
	ProposedBy string
	CreatedAt  time.Time
	Votes      []ProposalVote // only for those who may see the invitation list
	Yes, No    int
	MyVote     string // the asker's own answer: "yes", "no" or ""
	MyClash    bool   // the new time overlaps something on the asker's own calendar (never says what)
}

// ProposalVote is one invitee's answer. Clash says only that the new time overlaps
// something else on their calendar; what it is never leaves it.
type ProposalVote struct {
	MemberID string
	Vote     string
	Clash    bool
}

// clashes reports whether a timed event of the actor's own, other than this one,
// overlaps the window. It reads only what the actor can read and returns a yes or no.
func (s *Service) clashes(ctx context.Context, a Actor, ev Event, startL, endL string) (bool, error) {
	if ev.AllDay {
		return false, nil
	}
	zone, err := jobs.LoadZone(ev.Zone)
	if err != nil {
		return false, err
	}
	st, err := jobs.ParseLocal(startL)
	if err != nil {
		return false, err
	}
	en := st.Plus(ev.duration())
	if endL != "" {
		e, err := jobs.ParseLocal(endL)
		if err != nil {
			return false, err
		}
		en = e
	}
	from, to := st.In(zone), en.In(zone)
	insts, err := s.Occurrences(ctx, a, from.Add(-24*time.Hour), to.Add(24*time.Hour))
	if err != nil {
		return false, err
	}
	for _, in := range insts {
		if in.Derived || in.AllDay || in.EventID == ev.ID {
			continue
		}
		if in.Start.Before(to) && from.Before(in.End) {
			return true, nil
		}
	}
	return false, nil
}

// Propose puts forward another time for one date of an event. Whoever may edit the
// event can propose; nothing changes until someone applies it.
func (s *Service) Propose(ctx context.Context, a Actor, eventID, occurrence, start, end string, allDates bool) (Proposal, error) {
	ev, err := s.GetEvent(ctx, a, eventID)
	if err != nil {
		return Proposal{}, err
	}
	if err := s.eventCan(ctx, a, ev, "edit_items"); err != nil {
		return Proposal{}, err
	}
	if occurrence == "" {
		if strings.TrimSpace(ev.Rule) != "" || len(ev.RDates) > 0 {
			return Proposal{}, fmt.Errorf("%w: say which date of the repeating event to move", ErrBad)
		}
	} else if !ev.isOccurrence(occurrence) {
		return Proposal{}, fmt.Errorf("%w: %s is not one of this event's dates", ErrBad, occurrence)
	}
	allDay, err := checkTimes(start, end, ev.Zone, "", nil, nil)
	if err != nil {
		return Proposal{}, err
	}
	if allDay != ev.AllDay {
		return Proposal{}, fmt.Errorf("%w: keep the same kind of time as the event", ErrBad)
	}
	if allDates {
		if occurrence == "" || (strings.TrimSpace(ev.Rule) == "" && len(ev.RDates) == 0) || ev.AllDay || len(start) < 10 || len(occurrence) < 10 || start[:10] != occurrence[:10] {
			return Proposal{}, fmt.Errorf("%w: to change every date, name a date of a repeating event with a time, and keep that day (only the time of day changes)", ErrBad)
		}
	}
	var open int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM calendar_proposals WHERE event_id = ? AND status = 'open'`, eventID).Scan(&open); err != nil {
		return Proposal{}, err
	}
	if open >= MaxOpenProposals {
		return Proposal{}, fmt.Errorf("%w: an event can have up to %d open proposals; apply or withdraw one first", ErrBad, MaxOpenProposals)
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Proposal{}, err
	}
	now := s.now().UTC()
	p := Proposal{ID: ids.New("cpr", now), EventID: eventID, Occurrence: occurrence, AllDates: allDates, Start: start, End: end, ProposedBy: me, CreatedAt: now}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO calendar_proposals (id, event_id, occurrence, start_local, end_local, proposed_by, created_at, status, all_dates) VALUES (?, ?, ?, ?, ?, ?, ?, 'open', ?)`,
		p.ID, eventID, occurrence, start, end, me, now.Format(time.RFC3339Nano), boolInt(allDates))
	if err != nil {
		return p, err
	}
	s.tellInvitees(ctx, a.GroupID, ev, me, start)
	return p, nil
}

// tellInvitees lets everyone invited who has not said they are not coming know a new time
// was proposed. The proposal is already saved, so a delivery problem is not the proposer's.
func (s *Service) tellInvitees(ctx context.Context, group string, ev Event, proposer, start string) {
	if s.Notify == nil {
		return
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT m.account_id FROM calendar_invites i JOIN memberships m ON m.id = i.member_id AND m.group_id = ? AND m.removed_at IS NULL
		WHERE i.event_id = ? AND i.occurrence = '' AND i.response <> 'not_attending' AND i.member_id <> ?`, group, ev.ID, proposer)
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
	text := "New time proposed for " + ev.Title
	if l, err := jobs.ParseLocal(start); err == nil && !l.DateOnly() {
		if zone, err := jobs.LoadZone(ev.Zone); err == nil {
			text += ": " + l.In(zone).Format("Mon 2 Jan, 3:04 PM")
		}
	}
	for _, acc := range accounts {
		_, _, _ = s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: acc, Category: Family, RecordRef: ev.ID, Preview: text})
	}
}

// Proposals lists the open proposals on an event for someone who can read it. The
// asker always sees the tally and their own answer and clash; who answered what is
// shown only to those who can see the invitation list.
func (s *Service) Proposals(ctx context.Context, a Actor, eventID string) ([]Proposal, error) {
	ev, err := s.GetEvent(ctx, a, eventID)
	if err != nil {
		return nil, err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	seeAll := s.eventCan(ctx, a, ev, "edit_items") == nil || ev.Owner == me
	rows, err := s.DB.QueryContext(ctx, `SELECT id, occurrence, start_local, end_local, proposed_by, created_at, all_dates FROM calendar_proposals WHERE event_id = ? AND status = 'open' ORDER BY created_at, id`, eventID)
	if err != nil {
		return nil, err
	}
	var out []Proposal
	for rows.Next() {
		p := Proposal{EventID: eventID}
		var at string
		var all int
		if err := rows.Scan(&p.ID, &p.Occurrence, &p.Start, &p.End, &p.ProposedBy, &at, &all); err != nil {
			rows.Close()
			return nil, err
		}
		p.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
		p.AllDates = all == 1
		out = append(out, p)
	}
	rows.Close()
	for i := range out {
		vr, err := s.DB.QueryContext(ctx, `SELECT member_id, vote, clash FROM calendar_proposal_votes WHERE proposal_id = ? ORDER BY voted_at, member_id`, out[i].ID)
		if err != nil {
			return nil, err
		}
		for vr.Next() {
			var v ProposalVote
			var c int
			if err := vr.Scan(&v.MemberID, &v.Vote, &c); err != nil {
				vr.Close()
				return nil, err
			}
			v.Clash = c == 1
			if v.Vote == "yes" {
				out[i].Yes++
			} else {
				out[i].No++
			}
			if v.MemberID == me {
				out[i].MyVote, out[i].MyClash = v.Vote, v.Clash
			}
			if seeAll {
				out[i].Votes = append(out[i].Votes, v)
			}
		}
		vr.Close()
		if out[i].MyVote == "" {
			// Not answered yet: say whether it would clash for the asker, from their own calendar.
			out[i].MyClash, _ = s.clashes(ctx, a, ev, out[i].Start, out[i].End)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

// VoteProposal records an invitee's yes or no to a proposed time, along with
// whether it overlaps something on their own calendar.
func (s *Service) VoteProposal(ctx context.Context, a Actor, proposalID, vote string) error {
	if vote != "yes" && vote != "no" {
		return fmt.Errorf("%w: answer yes or no", ErrBad)
	}
	var eventID, start, end string
	err := s.DB.QueryRowContext(ctx, `SELECT event_id, start_local, end_local FROM calendar_proposals WHERE id = ? AND status = 'open'`, proposalID).Scan(&eventID, &start, &end)
	if err == sql.ErrNoRows {
		return ErrNotFound
	}
	if err != nil {
		return err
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
	clash, err := s.clashes(ctx, a, ev, start, end)
	if err != nil {
		return err
	}
	c := 0
	if clash {
		c = 1
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO calendar_proposal_votes (proposal_id, member_id, vote, clash, voted_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (proposal_id, member_id) DO UPDATE SET vote = excluded.vote, clash = excluded.clash, voted_at = excluded.voted_at`,
		proposalID, me, vote, c, s.now().UTC().Format(time.RFC3339Nano))
	return err
}

// WithdrawProposal closes a proposal without applying it. The person who made it, or
// anyone who may edit the event, can.
func (s *Service) WithdrawProposal(ctx context.Context, a Actor, proposalID string) error {
	eventID, by, err := s.openProposal(ctx, proposalID)
	if err != nil {
		return err
	}
	ev, err := s.GetEvent(ctx, a, eventID)
	if err != nil {
		return err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return err
	}
	if me != by {
		if err := s.eventCan(ctx, a, ev, "edit_items"); err != nil {
			return err
		}
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE calendar_proposals SET status = 'withdrawn' WHERE id = ? AND status = 'open'`, proposalID)
	return err
}

func (s *Service) openProposal(ctx context.Context, id string) (eventID, by string, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT event_id, proposed_by FROM calendar_proposals WHERE id = ? AND status = 'open'`, id).Scan(&eventID, &by)
	if err == sql.ErrNoRows {
		err = ErrNotFound
	}
	return
}

// ApplyProposal moves the date to the proposed time, as an edit by the person who
// applies it, and closes this proposal and the others for the same date.
func (s *Service) ApplyProposal(ctx context.Context, a Actor, proposalID string, base int, changeID string) (Event, error) {
	eventID, _, err := s.openProposal(ctx, proposalID)
	if err != nil {
		return Event{}, err
	}
	var occ, start, end string
	var all int
	if err := s.DB.QueryRowContext(ctx, `SELECT occurrence, start_local, end_local, all_dates FROM calendar_proposals WHERE id = ?`, proposalID).Scan(&occ, &start, &end, &all); err != nil {
		return Event{}, err
	}
	var out Event
	switch {
	case all == 1:
		// Every date moves to the proposed time of day: the series start keeps its day and takes the new time.
		cur, err := s.GetEvent(ctx, a, eventID)
		if err != nil {
			return Event{}, err
		}
		if len(start) < 16 {
			return Event{}, fmt.Errorf("%w: that proposal cannot be applied", ErrBad)
		}
		ns := cur.Start[:10] + start[10:]
		dur := cur.duration()
		if end != "" {
			if en, err := jobs.ParseLocal(end); err == nil {
				if st, err := jobs.ParseLocal(start); err == nil {
					dur = en.Minus(st)
				}
			}
		}
		nl, err := jobs.ParseLocal(ns)
		if err != nil {
			return Event{}, fmt.Errorf("%w: that proposal cannot be applied", ErrBad)
		}
		ne := nl.Plus(dur).String()
		out, err = s.EditSeries(ctx, a, eventID, base, Patch{Start: &ns, End: &ne}, changeID)
		if err != nil {
			return Event{}, err
		}
	case occ == "":
		out, err = s.EditSeries(ctx, a, eventID, base, Patch{Start: &start, End: ptrIf(end)}, changeID)
		if err != nil {
			return Event{}, err
		}
	default:
		out, err = s.EditOccurrence(ctx, a, eventID, base, occ, Override{Start: start, End: end}, changeID)
		if err != nil {
			return Event{}, err
		}
	}
	if all == 1 {
		_, err = s.DB.ExecContext(ctx, `UPDATE calendar_proposals SET status = CASE WHEN id = ? THEN 'applied' ELSE 'withdrawn' END WHERE (event_id = ? AND status = 'open' AND all_dates = 1) OR id = ?`, proposalID, eventID, proposalID)
		return out, err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE calendar_proposals SET status = CASE WHEN id = ? THEN 'applied' ELSE 'withdrawn' END WHERE event_id = ? AND occurrence = ? AND status = 'open'`, proposalID, eventID, occ)
	return out, err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func ptrIf(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
