package health

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

const typeIllness = "illness"

const (
	maxIllnesses = 200
	maxLogLines  = 200
)

// IllnessLine is one dated note in an episode, as typed.
type IllnessLine struct {
	On   string
	Text string
}

// Illness is an episode the person keeps a log of: what it was called, when it began and ended,
// and short dated notes. Every word is theirs; nothing is worked out or suggested. It is private
// to them. They may print a summary of the episodes they choose, for a doctor or a school.
type Illness struct {
	ID       string
	Revision int
	Title    string
	Started  string
	Ended    string
	Log      []IllnessLine
	// By is the carer who added it. Empty when the person made it.
	By string
}

// IllnessInput creates one.
type IllnessInput struct {
	Title, Started, Ended, ChangeID string
	Log                             []IllnessLine
}

// IllnessEdit changes one; nil leaves a field and an empty day clears it.
type IllnessEdit struct {
	Title, Started, Ended *string
	Log                   *[]IllnessLine
}

func (i *Illness) check() error {
	i.Title = strings.TrimSpace(i.Title)
	if i.Title == "" || !text(i.Title, 100) {
		return fmt.Errorf("%w: name it, in up to 100 characters", ErrBad)
	}
	if i.Started == "" || !day(i.Started) || !day(i.Ended) || (i.Ended != "" && i.Ended < i.Started) {
		return fmt.Errorf("%w: it needs the day it began, and days look like 2026-12-31", ErrBad)
	}
	if len(i.Log) > maxLogLines {
		return fmt.Errorf("%w: up to %d notes", ErrBad, maxLogLines)
	}
	for k := range i.Log {
		i.Log[k].Text = strings.TrimSpace(i.Log[k].Text)
		if i.Log[k].Text == "" || !text(i.Log[k].Text, 500) || i.Log[k].On == "" || !day(i.Log[k].On) {
			return fmt.Errorf("%w: each note has a day and up to 500 characters", ErrBad)
		}
	}
	sort.SliceStable(i.Log, func(a, b int) bool { return i.Log[a].On < i.Log[b].On })
	return nil
}

func (i Illness) payload() map[string]any {
	log := make([]any, 0, len(i.Log))
	for _, l := range i.Log {
		log = append(log, map[string]any{"on": l.On, "text": l.Text})
	}
	return map[string]any{"type": typeIllness, "title": i.Title, "started": i.Started, "ended": i.Ended, "log": log}
}

func illnessOf(r records.Record) Illness {
	out := Illness{ID: r.ID, Revision: r.Revision, Title: str(r.Payload, "title"), Started: str(r.Payload, "started"), Ended: str(r.Payload, "ended"), Log: []IllnessLine{}}
	if l, ok := r.Payload["log"].([]any); ok {
		for _, v := range l {
			if m, ok := v.(map[string]any); ok {
				out.Log = append(out.Log, IllnessLine{On: str(m, "on"), Text: str(m, "text")})
			}
		}
	}
	return out
}

// AddIllness keeps an episode for the actor.
func (s *Service) AddIllness(ctx context.Context, a Actor, in IllnessInput) (Illness, error) {
	if err := s.may(ctx, a, "create_personal"); err != nil {
		return Illness{}, err
	}
	if in.ChangeID == "" {
		return Illness{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	il := Illness{Title: in.Title, Started: in.Started, Ended: in.Ended, Log: in.Log}
	if err := il.check(); err != nil {
		return Illness{}, err
	}
	have, err := s.ListIllnesses(ctx, a)
	if err != nil {
		return Illness{}, err
	}
	if len(have) >= maxIllnesses {
		return Illness{}, fmt.Errorf("%w: up to %d", ErrBad, maxIllnesses)
	}
	res, err := s.Records.Create(ctx, a, s.privately(records.CreateInput{Payload: il.payload(), ChangeID: in.ChangeID}))
	if err != nil {
		return Illness{}, err
	}
	return illnessOf(res.Record), nil
}

// ListIllnesses returns the actor's own, the newest first.
func (s *Service) ListIllnesses(ctx context.Context, a Actor) ([]Illness, error) {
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
	out := []Illness{}
	for _, r := range recs {
		if r.OwnerID == me && str(r.Payload, "type") == typeIllness {
			out = append(out, illnessOf(r))
		}
	}
	_, ills, err := s.careNotes(ctx, a.GroupID, me)
	if err != nil {
		return nil, err
	}
	out = append(out, ills...)
	sortIllnesses(out)
	return out, nil
}

// sortIllnesses puts the newest episode first.
func sortIllnesses(out []Illness) {
	sort.SliceStable(out, func(i, j int) bool { return out[i].Started > out[j].Started })
}

// EditIllness changes one of the actor's own at a revision they have seen.
func (s *Service) EditIllness(ctx context.Context, a Actor, id string, base int, in IllnessEdit, changeID string) (Illness, error) {
	if err := s.may(ctx, a, "edit_own"); err != nil {
		return Illness{}, err
	}
	r, _, err := s.mineOf(ctx, a, id, typeIllness)
	if err != nil {
		return Illness{}, err
	}
	il := illnessOf(r)
	if in.Title != nil {
		il.Title = *in.Title
	}
	if in.Started != nil {
		il.Started = *in.Started
	}
	if in.Ended != nil {
		il.Ended = *in.Ended
	}
	if in.Log != nil {
		il.Log = *in.Log
	}
	if err := il.check(); err != nil {
		return Illness{}, err
	}
	res, err := s.Records.Update(ctx, a, id, base, il.payload(), changeID)
	if err != nil {
		return Illness{}, err
	}
	return illnessOf(res.Record), nil
}

// RemoveIllness deletes one of the actor's own.
func (s *Service) RemoveIllness(ctx context.Context, a Actor, id string) error {
	if err := s.may(ctx, a, "delete_own"); err != nil {
		return err
	}
	if strings.HasPrefix(id, noteIDPrefix) {
		return s.removeNoteOf(ctx, a, id, "illness")
	}
	if _, _, err := s.mineOf(ctx, a, id, typeIllness); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}
