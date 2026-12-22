package polls

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/policy"
)

// ErrAlreadySent is returned when a poll's result has already gone to that destination.
var ErrAlreadySent = errors.New("this poll's result has already been sent there")

// Notifier tells one person something. notify.Service satisfies it.
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// SendParams are the details a destination needs; each uses the ones it knows.
type SendParams struct {
	Day, Slot                    string // a meal slot: 2026-12-25, dinner
	CalendarID, Start, End, Zone string // a calendar event
}

// Destination takes a closed poll's winning option and makes something from
// it. It acts as the person who sent it, so the destination module's own
// permission checks decide whether they may.
type Destination interface {
	Send(ctx context.Context, a Actor, p Poll, winner Option, params SendParams) (ref string, err error)
}

// sentTo lists the destinations a poll's result has gone to.
func (s *Service) sentTo(ctx context.Context, pollID string) []string {
	rows, err := s.DB.QueryContext(ctx, `SELECT destination FROM poll_sent WHERE poll_id = ? ORDER BY destination`, pollID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var d string
		if rows.Scan(&d) == nil {
			out = append(out, d)
		}
	}
	return out
}

// winner is the option with the most votes, or an error when there is no clear one.
func winner(p Poll) (Option, error) {
	var best []Option
	top := -1
	for _, o := range p.Options {
		n := 0
		if o.Votes != nil {
			n = *o.Votes
		}
		switch {
		case n > top:
			top, best = n, []Option{o}
		case n == top:
			best = append(best, o)
		}
	}
	if top <= 0 || len(best) != 1 {
		return Option{}, fmt.Errorf("%w: there is no single winner, so choose which option to send", ErrBad)
	}
	return best[0], nil
}

// Send sends a closed poll's chosen option (the winner when none is named) to a
// destination. It happens once per destination.
func (s *Service) Send(ctx context.Context, a Actor, pollID, destination, optionID string, params SendParams) (Poll, error) {
	dest, ok := s.Destinations[destination]
	if !ok {
		return Poll{}, fmt.Errorf("%w: a poll's result cannot be sent there", ErrBad)
	}
	p, err := s.Get(ctx, a, pollID)
	if err != nil {
		return Poll{}, err
	}
	if !p.Closed {
		return Poll{}, fmt.Errorf("%w: send the result once the poll has closed", ErrBad)
	}
	var opt Option
	if optionID == "" {
		if opt, err = winner(p); err != nil {
			return Poll{}, err
		}
	} else {
		found := false
		for _, o := range p.Options {
			if o.ID == optionID {
				opt, found = o, true
			}
		}
		if !found {
			return Poll{}, fmt.Errorf("%w: that option is not on this poll", ErrBad)
		}
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return Poll{}, err
	}
	// Reserve first, so two people sending at once make one thing.
	res, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO poll_sent (poll_id, destination, option_id, ref, sent_by, sent_at) VALUES (?, ?, ?, '', ?, ?)`,
		pollID, destination, opt.ID, me, s.now().Format(time.RFC3339Nano))
	if err != nil {
		return Poll{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Poll{}, ErrAlreadySent
	}
	ref, err := dest.Send(ctx, a, p, opt, params)
	if err != nil {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM poll_sent WHERE poll_id = ? AND destination = ?`, pollID, destination)
		return Poll{}, err
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE poll_sent SET ref = ? WHERE poll_id = ? AND destination = ?`, ref, pollID, destination)
	return s.Get(ctx, a, pollID)
}

type person struct{ member, account string }

// audience is who a poll is for: its maker plus the people its audience names
// (everyone in the group, or the chosen people). A private poll is only its maker's.
func (s *Service) audience(ctx context.Context, group, owner string, aud policy.Audience) ([]person, error) {
	want := map[string]bool{owner: true}
	if aud.Kind == policy.AudienceEveryone {
		rows, err := s.DB.QueryContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND removed_at IS NULL`, group)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, err
			}
			want[id] = true
		}
		rows.Close()
	} else if aud.Kind != policy.AudiencePrivate {
		for _, id := range aud.IDs {
			want[id] = true
		}
	}
	var ids []string
	for id := range want {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []person
	for _, id := range ids {
		var acc string
		err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, id, group).Scan(&acc)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, person{id, acc})
	}
	return out, nil
}

// SweepClosed tells everyone a poll is for that it has closed, once. It is run
// on a timer; a poll that closed while the server was off is noticed at the
// next sweep. It returns how many notices were queued.
func (s *Service) SweepClosed(ctx context.Context) (int, error) {
	if s.Notify == nil {
		return 0, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM groups WHERE archived_at IS NULL`)
	if err != nil {
		return 0, err
	}
	var groups []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			rows.Close()
			return 0, err
		}
		groups = append(groups, g)
	}
	rows.Close()
	sent := 0
	for _, g := range groups {
		recs, err := s.Records.ListUnfiltered(ctx, g, Family)
		if err != nil {
			return sent, err
		}
		for _, r := range recs {
			if str(r.Payload, "kind") != "poll" || s.closedAt(r.Payload) == "" {
				continue
			}
			res, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO poll_closed_notices (poll_id, notified_at) VALUES (?, ?)`, r.ID, s.now().Format(time.RFC3339Nano))
			if err != nil {
				return sent, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				continue
			}
			who, err := s.audience(ctx, g, r.OwnerID, r.Audience)
			if err != nil {
				return sent, err
			}
			for _, m := range who {
				if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: g, AccountID: m.account, Category: Family, RecordRef: r.ID}); err != nil {
					_, _ = s.DB.ExecContext(ctx, `DELETE FROM poll_closed_notices WHERE poll_id = ?`, r.ID)
					return sent, err
				}
				sent++
			}
		}
	}
	return sent, nil
}

// Loop sweeps for closed polls until ctx ends.
func (s *Service) Loop(ctx context.Context, every time.Duration, report func(error)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if _, err := s.SweepClosed(ctx); err != nil && report != nil {
				report(err)
			}
		}
	}
}

// Realign makes every live poll on a host follow the host's current owner,
// class and audience. A host that changes who may see it (a calendar shared or
// unshared, a board's audience edited) calls this so its polls never keep the
// old audience: a person who lost access to the host loses the poll. It is for
// server-side callers, which pass what the host holds now; no client supplies
// the ids. It returns how many polls it re-aligned.
func (s *Service) Realign(ctx context.Context, group, hostID string, info HostInfo) (int, error) {
	recs, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return 0, err
	}
	var ids []string
	for _, r := range recs {
		if str(r.Payload, "kind") == "poll" && str(r.Payload, "host") == hostID {
			ids = append(ids, r.ID)
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	if err := s.Records.AlignTo(ctx, group, info.Owner, info.Class, info.Audience, ids); err != nil {
		return 0, err
	}
	return len(ids), nil
}
