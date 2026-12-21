package tasks

import (
	"context"
	"fmt"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Blocker is a prerequisite the viewer may see.
type Blocker struct {
	ID, Title, Status string
}

// Waiting says what a task is waiting on, for one viewer. A prerequisite the
// viewer cannot read is counted but never named, so a blocked reason cannot
// reveal it (IDEA-108).
type Waiting struct {
	Blocked bool
	Visible []Blocker
	Hidden  int
}

// graph is every live task's status and prerequisites, unfiltered, for
// integrity checks only.
type graph struct {
	status map[string]string
	prereq map[string][]string
}

func (s *Service) graph(ctx context.Context, group string) (graph, error) {
	all, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return graph{}, err
	}
	g := graph{status: map[string]string{}, prereq: map[string][]string{}}
	for _, r := range all {
		t := fromRecord(r)
		g.status[t.ID] = t.Status
		g.prereq[t.ID] = t.Prerequisites
	}
	return g, nil
}

// reaches reports whether from can reach target by following prerequisites.
func (g graph) reaches(from, target string) bool {
	seen := map[string]bool{}
	var walk func(string) bool
	walk = func(n string) bool {
		if n == target {
			return true
		}
		if seen[n] {
			return false
		}
		seen[n] = true
		for _, p := range g.prereq[n] {
			if walk(p) {
				return true
			}
		}
		return false
	}
	return walk(from)
}

// waiting works out what t is waiting on for the viewer. A deleted prerequisite
// no longer blocks; restoring it blocks again.
func (s *Service) waiting(ctx context.Context, a Actor, g graph, t Task) Waiting {
	var w Waiting
	for _, id := range t.Prerequisites {
		st, live := g.status[id]
		if !live || st == StatusDone {
			continue
		}
		w.Blocked = true
		p, err := s.Get(ctx, a, id)
		if err != nil {
			w.Hidden++
			continue
		}
		w.Visible = append(w.Visible, Blocker{ID: p.ID, Title: p.Title, Status: p.Status})
	}
	return w
}

// Waiting reports what a task is waiting on, as the actor may see it.
func (s *Service) Waiting(ctx context.Context, a Actor, t Task) (Waiting, error) {
	g, err := s.graph(ctx, a.GroupID)
	if err != nil {
		return Waiting{}, err
	}
	return s.waiting(ctx, a, g, t), nil
}

// WaitingAll is Waiting for several tasks with one read of the graph.
func (s *Service) WaitingAll(ctx context.Context, a Actor, list []Task) (map[string]Waiting, error) {
	g, err := s.graph(ctx, a.GroupID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Waiting, len(list))
	for _, t := range list {
		out[t.ID] = s.waiting(ctx, a, g, t)
	}
	return out, nil
}

// SetPrerequisites replaces what a task waits on. Each prerequisite must be a
// task the actor can see, never the task itself, and never one that would make
// a loop, even a loop through tasks the actor cannot see. Editing it needs the
// ordinary edit grant.
func (s *Service) SetPrerequisites(ctx context.Context, a Actor, id string, base int, prereqs []string, changeID string) (Task, error) {
	t, err := s.Get(ctx, a, id)
	if err != nil {
		return Task{}, err
	}
	list, err := uniq(prereqs)
	if err != nil {
		return Task{}, err
	}
	g, err := s.graph(ctx, a.GroupID)
	if err != nil {
		return Task{}, err
	}
	if len(list) > 50 {
		return Task{}, fmt.Errorf("%w: a task can wait on up to 50 others", ErrBad)
	}
	for _, p := range list {
		if p == t.ID {
			return Task{}, fmt.Errorf("%w: a task cannot wait on itself", ErrBad)
		}
		if _, err := s.Get(ctx, a, p); err != nil {
			return Task{}, fmt.Errorf("%w: choose a task you can see", ErrBad)
		}
		if g.reaches(p, t.ID) {
			return Task{}, fmt.Errorf("%w: that would make a loop, so one of them could never start", ErrBad)
		}
	}
	res, err := s.Records.Update(ctx, a, id, base, map[string]any{"prerequisites": toAny(list)}, changeID)
	if err != nil {
		return Task{}, err
	}
	return fromRecord(res.Record), nil
}

// ErrBlocked means a task is waiting on others and was not overridden.
var ErrBlocked = fmt.Errorf("%w: this task is waiting on others", ErrBad)

// CompleteOverride completes a task that is still waiting on others. It needs
// the edit_shared grant, is written into the history as an override, and never
// marks any prerequisite done.
func (s *Service) CompleteOverride(ctx context.Context, a Actor, id string, base int, changeID, reason string) (Task, error) {
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, "edit_shared"); err != nil {
		return Task{}, err
	} else if !ok {
		return Task{}, ErrNotAllowed
	}
	if strings.TrimSpace(reason) == "" {
		return Task{}, fmt.Errorf("%w: say why you are overriding", ErrBad)
	}
	return s.complete(ctx, a, id, base, changeID, strings.TrimSpace(reason))
}

var _ = records.ErrNotFound
