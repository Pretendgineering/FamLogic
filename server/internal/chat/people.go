package chat

import (
	"context"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// joinNames reads a list of names as words: "A", "A and B", "A, B and C".
func joinNames(n []string) string {
	switch len(n) {
	case 0:
		return ""
	case 1:
		return n[0]
	}
	return strings.Join(n[:len(n)-1], ", ") + " and " + n[len(n)-1]
}

// AddPeople brings more people into a conversation. A group conversation takes them in with no earlier history,
// and a permanent notice says who joined and that they see only what is sent from then on. Inviting a third person
// to a one-to-one chat makes a separate group conversation of everyone and leaves the original private (06K). The
// family channel and anyone who left cannot be added this way. Sharing earlier messages needs every affected
// person's approval and is not built yet, so a new person never sees any.
func (s *Service) AddPeople(ctx context.Context, a records.Actor, convID string, with []string) (Conversation, error) {
	if err := s.need(ctx, a, "interact"); err != nil {
		return Conversation{}, err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return Conversation{}, err
	}
	c, err := s.conv(ctx, a.GroupID, convID)
	if err != nil {
		return Conversation{}, err
	}
	if c.Kind == KindChannel {
		return Conversation{}, ErrBad
	}
	if _, ok, err := s.participation(ctx, a.GroupID, c, me); err != nil {
		return Conversation{}, err
	} else if !ok || !s.stillIn(ctx, c, me) {
		return Conversation{}, ErrNotFound
	}
	if len(with) == 0 {
		return Conversation{}, ErrBad
	}
	current, err := s.people(ctx, c, a.GroupID)
	if err != nil {
		return Conversation{}, err
	}
	if c.Kind == KindDirect {
		ids := []string{}
		for _, p := range current {
			if p.MembershipID != me.id {
				ids = append(ids, p.MembershipID)
			}
		}
		return s.Start(ctx, a, StartInput{With: append(ids, with...)})
	}
	in := map[string]bool{}
	for _, p := range current {
		in[p.MembershipID] = true
	}
	added := []member{}
	seen := map[string]bool{}
	for _, id := range with {
		if seen[id] {
			continue
		}
		seen[id] = true
		o, err := s.member(ctx, a.GroupID, id)
		if err != nil || o.removed != "" || in[id] {
			return Conversation{}, ErrBad
		}
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM chat_participants WHERE conversation_id = ? AND membership_id = ?`, c.ID, id).Scan(&n); err != nil {
			return Conversation{}, err
		}
		if n > 0 {
			return Conversation{}, ErrBad // someone who left does not come back this way
		}
		if ok, err := s.can(ctx, o.account, a.GroupID, "view"); err != nil || !ok {
			return Conversation{}, ErrBad
		}
		if err := s.mayReach(ctx, a.GroupID, me, o); err != nil {
			return Conversation{}, err
		}
		// the new person must also be reachable by everyone already here who may only message approved contacts
		for _, p := range current {
			if p.MembershipID == me.id {
				continue
			}
			other, err := s.member(ctx, a.GroupID, p.MembershipID)
			if err != nil {
				return Conversation{}, err
			}
			if err := s.mayReach(ctx, a.GroupID, other, o); err != nil {
				return Conversation{}, ErrNotAllowed
			}
		}
		added = append(added, o)
	}
	if len(added) == 0 || len(current)+len(added) > MaxMulti {
		return Conversation{}, ErrBad
	}
	now := stamp(s.now())
	names := make([]string, 0, len(added))
	for _, o := range added {
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO chat_participants (conversation_id, membership_id, joined_at, history_from) VALUES (?, ?, ?, ?)`, c.ID, o.id, now, now); err != nil {
			return Conversation{}, err
		}
		names = append(names, o.name)
	}
	verb := "sees"
	if len(added) > 1 {
		verb = "see"
	}
	if _, err := s.put(ctx, a.GroupID, c.ID, "", MsgSystem, me.name+" added "+joinNames(names)+". They "+verb+" only messages sent from now on, none from before."); err != nil {
		return Conversation{}, err
	}
	return s.get(ctx, a, me, c.ID)
}

// Leave takes me out of a group conversation. A permanent notice says so, and what I could read until then stays
// as it was. A one-to-one chat and the family channel cannot be left.
func (s *Service) Leave(ctx context.Context, a records.Actor, convID string) error {
	me, err := s.me(ctx, a)
	if err != nil {
		return err
	}
	c, err := s.conv(ctx, a.GroupID, convID)
	if err != nil {
		return err
	}
	if c.Kind != KindMulti {
		return ErrBad
	}
	if _, ok, err := s.participation(ctx, a.GroupID, c, me); err != nil {
		return err
	} else if !ok || !s.stillIn(ctx, c, me) {
		return ErrNotFound
	}
	now := stamp(s.now())
	if _, err := s.DB.ExecContext(ctx, `UPDATE chat_participants SET left_at = ? WHERE conversation_id = ? AND membership_id = ?`, now, c.ID, me.id); err != nil {
		return err
	}
	if _, err = s.put(ctx, a.GroupID, c.ID, "", MsgSystem, me.name+" left. They see no messages sent from now on."); err != nil {
		return err
	}
	return s.leavePolls(ctx, a.GroupID, c.ID, me.id)
}

// RemovePerson takes someone out of a group conversation. Spec 06J gives no such power to Group Admins, since their
// role does not reach private conversations, so (Proposed) only the person who started the conversation may do
// it, never to themselves (they leave instead), and the conversation keeps at least two people. A notice says who
// was removed and by whom. The person sees nothing sent from then on, and polls stop being visible to them. It
// never touches Chat Supervision: a guardian reads a supervised child's conversations through supervision, not as a
// participant, so removing anyone does not end or hide it, and a child's supervision is not something this can
// remove.
func (s *Service) RemovePerson(ctx context.Context, a records.Actor, convID, who string) error {
	if err := s.need(ctx, a, "interact"); err != nil {
		return err
	}
	me, err := s.me(ctx, a)
	if err != nil {
		return err
	}
	c, err := s.conv(ctx, a.GroupID, convID)
	if err != nil {
		return err
	}
	if c.Kind != KindMulti {
		return ErrBad
	}
	if _, ok, err := s.participation(ctx, a.GroupID, c, me); err != nil {
		return err
	} else if !ok || !s.stillIn(ctx, c, me) {
		return ErrNotFound
	}
	var starter string
	if err := s.DB.QueryRowContext(ctx, `SELECT created_by FROM chat_conversations WHERE id = ?`, c.ID).Scan(&starter); err != nil {
		return err
	}
	if starter != me.id {
		return ErrNotAllowed
	}
	if who == me.id {
		return ErrBad
	}
	current, err := s.people(ctx, c, a.GroupID)
	if err != nil {
		return err
	}
	if len(current) <= 2 {
		return ErrBad
	}
	target, err := s.member(ctx, a.GroupID, who)
	if err != nil || target.removed != "" {
		return ErrBad
	}
	if !s.stillIn(ctx, c, target) {
		return ErrNotFound
	}
	now := stamp(s.now())
	if _, err := s.DB.ExecContext(ctx, `UPDATE chat_participants SET left_at = ? WHERE conversation_id = ? AND membership_id = ? AND left_at = ''`, now, c.ID, target.id); err != nil {
		return err
	}
	if _, err := s.put(ctx, a.GroupID, c.ID, "", MsgSystem, target.name+" was removed by "+me.name+". They see no messages sent from now on."); err != nil {
		return err
	}
	return s.leavePolls(ctx, a.GroupID, c.ID, target.id)
}
