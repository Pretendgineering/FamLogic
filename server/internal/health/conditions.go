package health

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

const typeCondition = "condition"

// Kinds of condition record.
const (
	KindCondition = "condition"
	KindAllergy   = "allergy"
)

const maxConditions = 500

// Condition is something the person keeps a note of about their own health: a condition or an
// allergy. Every word is what they typed. It is private to the person: it is not on the emergency
// card, a Care Card or a profile unless the person puts it there themselves, somewhere else.
type Condition struct {
	ID       string
	Revision int
	Kind     string
	Name     string
	Detail   string // for example the reaction to an allergy, as typed
	Since    string // a day, or empty
	EndedOn  string // a day, or empty; set once it no longer applies
}

// ConditionInput creates a condition.
type ConditionInput struct {
	Kind, Name, Detail, Since, EndedOn, ChangeID string
}

// ConditionEdit changes one; nil leaves a field and an empty day clears it.
type ConditionEdit struct {
	Name, Detail, Since, EndedOn *string
}

func (c *Condition) check() error {
	c.Name = strings.TrimSpace(c.Name)
	if c.Kind != KindCondition && c.Kind != KindAllergy {
		return fmt.Errorf("%w: a condition or an allergy", ErrBad)
	}
	if c.Name == "" || !text(c.Name, 80) {
		return fmt.Errorf("%w: name it, in up to 80 characters", ErrBad)
	}
	if !text(c.Detail, 500) {
		return fmt.Errorf("%w: a note is up to 500 characters", ErrBad)
	}
	if !day(c.Since) || !day(c.EndedOn) || (c.Since != "" && c.EndedOn != "" && c.EndedOn < c.Since) {
		return fmt.Errorf("%w: days look like 2026-12-31, and it ends after it begins", ErrBad)
	}
	return nil
}

func (c Condition) payload() map[string]any {
	return map[string]any{"type": typeCondition, "kind": c.Kind, "name": c.Name, "detail": c.Detail, "since": c.Since, "ended_on": c.EndedOn}
}

func conditionOf(r records.Record) Condition {
	return Condition{ID: r.ID, Revision: r.Revision, Kind: str(r.Payload, "kind"), Name: str(r.Payload, "name"), Detail: str(r.Payload, "detail"),
		Since: str(r.Payload, "since"), EndedOn: str(r.Payload, "ended_on")}
}

// AddCondition keeps a condition or allergy for the actor.
func (s *Service) AddCondition(ctx context.Context, a Actor, in ConditionInput) (Condition, error) {
	if err := s.may(ctx, a, "create_personal"); err != nil {
		return Condition{}, err
	}
	if in.ChangeID == "" {
		return Condition{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	c := Condition{Kind: in.Kind, Name: in.Name, Detail: in.Detail, Since: in.Since, EndedOn: in.EndedOn}
	if err := c.check(); err != nil {
		return Condition{}, err
	}
	have, err := s.ListConditions(ctx, a)
	if err != nil {
		return Condition{}, err
	}
	if len(have) >= maxConditions {
		return Condition{}, fmt.Errorf("%w: up to %d", ErrBad, maxConditions)
	}
	res, err := s.Records.Create(ctx, a, s.privately(records.CreateInput{Payload: c.payload(), ChangeID: in.ChangeID}))
	if err != nil {
		return Condition{}, err
	}
	return conditionOf(res.Record), nil
}

// ListConditions returns the actor's own, allergies first and then by name.
func (s *Service) ListConditions(ctx context.Context, a Actor) ([]Condition, error) {
	if err := s.may(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return nil, ErrNotFound
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	out := []Condition{}
	for _, r := range recs {
		if r.OwnerID == me && str(r.Payload, "type") == typeCondition {
			out = append(out, conditionOf(r))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind == KindAllergy
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// EditCondition changes one of the actor's own at a revision they have seen.
func (s *Service) EditCondition(ctx context.Context, a Actor, id string, base int, in ConditionEdit, changeID string) (Condition, error) {
	if err := s.may(ctx, a, "edit_own"); err != nil {
		return Condition{}, err
	}
	r, _, err := s.mineOf(ctx, a, id, typeCondition)
	if err != nil {
		return Condition{}, err
	}
	c := conditionOf(r)
	set := func(dst, src *string) {
		if src != nil {
			*dst = *src
		}
	}
	set(&c.Name, in.Name)
	set(&c.Detail, in.Detail)
	set(&c.Since, in.Since)
	set(&c.EndedOn, in.EndedOn)
	if err := c.check(); err != nil {
		return Condition{}, err
	}
	res, err := s.Records.Update(ctx, a, id, base, c.payload(), changeID)
	if err != nil {
		return Condition{}, err
	}
	return conditionOf(res.Record), nil
}

// RemoveCondition deletes one of the actor's own.
func (s *Service) RemoveCondition(ctx context.Context, a Actor, id string) error {
	if err := s.may(ctx, a, "delete_own"); err != nil {
		return err
	}
	if _, _, err := s.mineOf(ctx, a, id, typeCondition); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}
