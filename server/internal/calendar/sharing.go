package calendar

import (
	"context"
	"fmt"
	"sort"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// DefaultLevel is what a person gets when a calendar is shared with them
// without a level being named (proposed): they can read it and add to it, and
// the owner or a manager can raise or lower it. The group's own permissions
// still apply on top, so a role that cannot create calendar items cannot use
// this to add them (03C, 03G).
const DefaultLevel = policy.LevelContribute

// ShareRule is one person's (or everyone's) level on one calendar.
type ShareRule = records.ShareRule

// AllMembers is the rule that stands for everyone the calendar reaches.
const AllMembers = records.AllMembers

func calClass(c Calendar) string {
	if c.Private {
		return records.ClassPrivate
	}
	return records.ClassShared
}

// defaultRules turns an audience named at creation into sharing rules.
func defaultRules(aud policy.Audience, owner string) []ShareRule {
	switch aud.Kind {
	case policy.AudienceEveryone:
		return []ShareRule{{MemberID: AllMembers, Level: DefaultLevel}}
	case policy.AudienceSelected, policy.AudienceSelectAll:
		var out []ShareRule
		for _, id := range aud.IDs {
			if id != owner {
				out = append(out, ShareRule{MemberID: id, Level: DefaultLevel})
			}
		}
		return out
	}
	return nil
}

// calendarCan checks one sharing action on a calendar. The owner may do
// everything; others get what the calendar's rules give them.
func (s *Service) calendarCan(ctx context.Context, a Actor, calendarID, action string) error {
	acts, err := s.Records.ItemActions(ctx, a, calendarID, policy.AllListActions())
	if err != nil {
		return err
	}
	if !acts[action] {
		return ErrNotAllowed
	}
	return nil
}

// eventCan checks that the actor may change an event. A person may change
// their own events (the group's own-item permission decides that); anyone else
// needs the matching level on the event's calendar, so a view-only member
// cannot edit events even where the group allows editing shared items.
func (s *Service) eventCan(ctx context.Context, a Actor, ev Event, action string) error {
	me, err := s.membership(ctx, a)
	if err != nil {
		return err
	}
	if ev.Owner == me {
		return nil
	}
	if ev.CalendarID == "" {
		return ErrNotAllowed
	}
	if err := s.calendarCan(ctx, a, ev.CalendarID, action); err != nil {
		return ErrNotAllowed
	}
	return nil
}

func (s *Service) fillCan(ctx context.Context, a Actor, c *Calendar) error {
	acts, err := s.Records.ItemActions(ctx, a, c.ID, policy.AllListActions())
	if err != nil {
		return err
	}
	c.Can = c.Can[:0]
	for act := range acts {
		c.Can = append(c.Can, act)
	}
	sort.Strings(c.Can)
	return nil
}

// Sharing returns who a calendar is shared with and at what level. Only its
// owner and people who may change its sharing can see this.
func (s *Service) Sharing(ctx context.Context, a Actor, calendarID string) ([]ShareRule, error) {
	if _, err := s.GetCalendar(ctx, a, calendarID); err != nil {
		return nil, err
	}
	return s.Records.Shares(ctx, a, calendarID)
}

// SetSharing replaces a calendar's sharing. Events that follow the calendar
// move with it; events shared on their own keep their own audience.
func (s *Service) SetSharing(ctx context.Context, a Actor, calendarID string, rules []ShareRule, changeID string) error {
	cal, err := s.GetCalendar(ctx, a, calendarID)
	if err != nil {
		return err
	}
	if cal.ReadOnly {
		// A generated calendar cannot be changed by anyone. An outside one can be
		// shown to others, but only to look at: what the file says is not theirs
		// to edit.
		if cal.Source != SourceName {
			return ErrNotAllowed
		}
		for _, r := range rules {
			if !r.NoAccess && r.Level != "view" {
				return fmt.Errorf("%w: an outside calendar can only be shared to view", ErrBad)
			}
		}
	}
	if err := s.Records.SetShares(ctx, a, calendarID, rules, changeID); err != nil {
		return err
	}
	all, err := s.Records.ListUnfiltered(ctx, a.GroupID, Family)
	if err != nil {
		return err
	}
	for _, r := range all {
		if str(r.Payload, "kind") == kindEvent && str(r.Payload, "calendar") == calendarID {
			if f, _ := r.Payload["follows"].(bool); f {
				if err := s.syncReaders(ctx, a.GroupID, eventOf(r)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
