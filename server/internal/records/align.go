package records

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/pretendgineering/famlogic/server/internal/journal"
	"github.com/pretendgineering/famlogic/server/internal/policy"
)

// FollowAudience says how an item that follows its container (an event on a
// calendar) is stored: the container's audience plus the container's owner, so
// whoever owns a calendar always sees what others add to it. An item the
// container's owner made is private whenever the container is.
func FollowAudience(parentOwner, parentClass string, parent policy.Audience, childOwner string) (class string, aud policy.Audience) {
	switch {
	case parent.Kind == policy.AudienceEveryone:
		return ClassShared, parent
	case parent.Kind == policy.AudiencePrivate || parentClass == ClassPrivate:
		if childOwner == parentOwner {
			return ClassPrivate, policy.Audience{Kind: policy.AudiencePrivate}
		}
		return ClassShared, policy.Audience{Kind: policy.AudienceSelected, IDs: []string{parentOwner}}
	}
	ids := append(append([]string(nil), parent.IDs...), parentOwner)
	sort.Strings(ids)
	out := ids[:0]
	for i, id := range ids {
		if i == 0 || id != ids[i-1] {
			out = append(out, id)
		}
	}
	return ClassShared, policy.Audience{Kind: parent.Kind, IDs: out}
}

// AlignAudience makes the listed items follow the container's current audience
// (see FollowAudience). The caller has already checked that the person may
// change sharing; it is for server-side modules that keep items under a
// container, and never takes ids from a client. Items of another group or
// family are refused.
func (s *Service) AlignAudience(ctx context.Context, group, parentID string, children []string) error {
	return s.write(ctx, group, func(tx *sql.Tx) error {
		p, err := s.loadRow(ctx, tx, parentID)
		if err != nil || p.group != group {
			return ErrNotFound
		}
		var pa policy.Audience
		if err := json.Unmarshal([]byte(p.audience), &pa); err != nil {
			return err
		}
		for _, id := range children {
			c, err := s.loadRow(ctx, tx, id)
			if err != nil || c.group != group || c.family != p.family {
				return fmt.Errorf("%w: item is not in this group", ErrBadInput)
			}
			class, aud := FollowAudience(p.owner, p.class, pa, c.owner)
			if c.class == ClassSensitive {
				class = ClassSensitive
			}
			if class != c.class {
				if err := s.reclass(ctx, tx, c, class); err != nil {
					return err
				}
			}
			blob, _ := json.Marshal(aud)
			if _, err := tx.ExecContext(ctx, `UPDATE records SET class = ?, audience = ? WHERE id = ?`, class, string(blob), id); err != nil {
				return err
			}
			if _, err := journal.Append(ctx, tx, group, c.family+".shared", id, s.now()); err != nil {
				return err
			}
		}
		return nil
	})
}

// AlignTo makes items follow a container that is not a record of this service
// (a poll under a calendar event, say): the caller passes the container's
// current owner, class and audience, as for FollowAudience. Items of another
// group are refused. Like AlignAudience it is for server-side modules and never
// takes ids from a client.
func (s *Service) AlignTo(ctx context.Context, group string, parentOwner, parentClass string, parent policy.Audience, children []string) error {
	return s.write(ctx, group, func(tx *sql.Tx) error {
		for _, id := range children {
			c, err := s.loadRow(ctx, tx, id)
			if err != nil || c.group != group {
				return fmt.Errorf("%w: item is not in this group", ErrBadInput)
			}
			class, aud := FollowAudience(parentOwner, parentClass, parent, c.owner)
			if c.class == ClassSensitive {
				class = ClassSensitive
			}
			if class != c.class {
				if err := s.reclass(ctx, tx, c, class); err != nil {
					return err
				}
			}
			blob, _ := json.Marshal(aud)
			if _, err := tx.ExecContext(ctx, `UPDATE records SET class = ?, audience = ? WHERE id = ?`, class, string(blob), id); err != nil {
				return err
			}
			if _, err := journal.Append(ctx, tx, group, c.family+".shared", id, s.now()); err != nil {
				return err
			}
		}
		return nil
	})
}

// AddReaders lets the named members read a record, on top of whoever can
// already. A record only its owner could read becomes shared with them. The
// caller has already checked that the person may do this, as for AlignAudience.
// Members who are not eligible are ignored.
func (s *Service) AddReaders(ctx context.Context, group, id string, members []string) error {
	return s.write(ctx, group, func(tx *sql.Tx) error {
		c, err := s.loadRow(ctx, tx, id)
		if err != nil || c.group != group {
			return ErrNotFound
		}
		var cur policy.Audience
		if err := json.Unmarshal([]byte(c.audience), &cur); err != nil {
			return err
		}
		if cur.Kind == policy.AudienceEveryone {
			return nil
		}
		el, err := s.eligible(ctx, tx, group)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, e := range el {
			known[e] = true
		}
		ids := cur.Resolve(c.owner, el)
		if c.class == ClassPrivate {
			ids = nil
		}
		for _, m := range members {
			if known[m] && m != c.owner {
				ids = append(ids, m)
			}
		}
		sort.Strings(ids)
		out := ids[:0]
		for i, v := range ids {
			if v != c.owner && (i == 0 || v != ids[i-1]) {
				out = append(out, v)
			}
		}
		if len(out) == 0 {
			return nil
		}
		class := c.class
		if class == ClassPrivate {
			class = ClassShared
			if err := s.reclass(ctx, tx, c, class); err != nil {
				return err
			}
		}
		blob, _ := json.Marshal(policy.Audience{Kind: policy.AudienceSelected, IDs: out})
		if _, err := tx.ExecContext(ctx, `UPDATE records SET class = ?, audience = ? WHERE id = ?`, class, string(blob), id); err != nil {
			return err
		}
		_, err = journal.Append(ctx, tx, group, c.family+".shared", id, s.now())
		return err
	})
}

// ReplaceAudience sets who may read a record, for server-side modules that
// keep their own rule about it (a profile section hidden from its subject). The
// caller has already checked that the person may change sharing, and never
// takes the audience from a client unchecked. The owner always keeps access.
// A record that was private becomes shared.
func (s *Service) ReplaceAudience(ctx context.Context, group, id string, aud policy.Audience) error {
	return s.write(ctx, group, func(tx *sql.Tx) error {
		c, err := s.loadRow(ctx, tx, id)
		if err != nil || c.group != group || c.deleted.Valid {
			return ErrNotFound
		}
		el, err := s.eligible(ctx, tx, group)
		if err != nil {
			return err
		}
		known := map[string]bool{}
		for _, e := range el {
			known[e] = true
		}
		if err := aud.Validate(known); err != nil {
			return err
		}
		class := c.class
		if class == ClassPrivate {
			class = ClassShared
			if err := s.reclass(ctx, tx, c, class); err != nil {
				return err
			}
		}
		blob, _ := json.Marshal(aud)
		if _, err := tx.ExecContext(ctx, `UPDATE records SET class = ?, audience = ?, updated_at = ? WHERE id = ?`, class, string(blob), stamp(s.now()), id); err != nil {
			return err
		}
		_, err = journal.Append(ctx, tx, group, c.family+".shared", id, s.now())
		return err
	})
}
