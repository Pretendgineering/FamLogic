package meetings

import (
	"context"
	"fmt"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// MaxStars is the most one award in a meeting may give (Proposed).
const MaxStars = 10

// StarAwarder posts stars to the ledger. It is the rewards service's own manual
// adjustment, so the right to give stars, the reason, the audit entry and the
// "same change never applies twice" rule are the rewards area's, not this one's.
type StarAwarder interface {
	Award(ctx context.Context, a records.Actor, member string, amount int, reason, changeID string) (entryID string, err error)
}

// StarAward is one award made in a meeting.
type StarAward struct {
	Member   string `json:"member"` // membership id
	Amount   int    `json:"amount"`
	Reason   string `json:"reason"`
	ChangeID string `json:"-"`
}

func starsOf(v any) []StarAward {
	out := []StarAward{}
	for _, x := range anyList(v) {
		m, _ := x.(map[string]any)
		n, _ := m["amount"].(float64)
		out = append(out, StarAward{Member: str(m, "member"), Amount: int(n), Reason: str(m, "reason"), ChangeID: str(m, "change_id")})
	}
	return out
}

// AwardStars gives one member stars for something done in a meeting. A vote or a
// volunteered job never gives stars by itself: the person running the meeting
// must also hold the right to give stars. Each member can be given stars once in
// a meeting, and repeating the same request changes nothing.
func (s *Service) AwardStars(ctx context.Context, a records.Actor, id, member string, amount int, reason, changeID string) (Meeting, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return Meeting{}, err
	}
	if s.Stars == nil {
		return Meeting{}, fmt.Errorf("%w: stars are not available here", ErrState)
	}
	if changeID == "" || amount < 1 || amount > MaxStars || strings.TrimSpace(member) == "" {
		return Meeting{}, fmt.Errorf("%w: choose a member and 1 to %d stars", ErrBad, MaxStars)
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || !validText(reason, 200) {
		return Meeting{}, fmt.Errorf("%w: say what the stars are for, up to 200 characters", ErrBad)
	}
	for try := 0; try < 3; try++ {
		r, err := s.get(ctx, a, id)
		if err != nil {
			return Meeting{}, err
		}
		if !s.canRun(ctx, a, r) {
			return Meeting{}, ErrNotAllowed
		}
		if st := str(r.Payload, "state"); st != StateRunning && st != StateEnded {
			return Meeting{}, fmt.Errorf("%w: stars are given once the meeting has started", ErrState)
		}
		given := starsOf(r.Payload["stars"])
		for _, g := range given {
			if g.ChangeID == changeID {
				return s.meetingOf(ctx, a, r), nil // the same request again
			}
			if g.Member == member {
				return Meeting{}, fmt.Errorf("%w: they were already given stars in this meeting", ErrState)
			}
		}
		title := str(r.Payload, "title")
		if _, err := s.Stars.Award(ctx, a, member, amount, "Meeting: "+title+" — "+reason, "meeting:"+id+":"+changeID); err != nil {
			return Meeting{}, err
		}
		list := make([]any, 0, len(given)+1)
		for _, g := range given {
			list = append(list, map[string]any{"member": g.Member, "amount": g.Amount, "reason": g.Reason, "change_id": g.ChangeID})
		}
		list = append(list, map[string]any{"member": member, "amount": amount, "reason": reason, "change_id": changeID})
		res, err := s.Records.UpdateGranted(ctx, a, id, r.Revision, map[string]any{"stars": list}, changeID+":stars", "-")
		if err != nil {
			continue // the meeting changed meanwhile; the ledger entry is keyed, so trying again is safe
		}
		return s.meetingOf(ctx, a, res.Record), nil
	}
	return Meeting{}, fmt.Errorf("%w: the meeting kept changing; try again", ErrState)
}
