package tasks

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

func itemsAny(items []Item) []any {
	out := make([]any, 0, len(items))
	for _, it := range items {
		m := map[string]any{"id": it.ID, "text": it.Text, "done": it.Done}
		if it.Done {
			m["by"], m["at"] = it.By, it.At
			if it.Via != "" {
				m["via"] = it.Via
			}
		}
		out = append(out, m)
	}
	return out
}

// SetItem ticks or unticks one checklist item. Anyone who may complete the
// task may tick it; the item records who did and when (06V shared progress).
func (s *Service) SetItem(ctx context.Context, a Actor, id string, base int, itemID string, done bool, changeID string) (Task, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Task{}, err
	}
	t, err := s.Get(ctx, a, id)
	if err != nil {
		return Task{}, err
	}
	if ok, err := s.mayComplete(ctx, a, t, me); err != nil {
		return Task{}, err
	} else if !ok {
		return Task{}, ErrNotAllowed
	}
	items := append([]Item(nil), t.Items...)
	found := false
	for i := range items {
		if items[i].ID != itemID {
			continue
		}
		found = true
		if items[i].Done == done {
			return t, nil
		}
		items[i].Done = done
		if done {
			items[i].By, items[i].At = me, s.now().UTC().Format(time.RFC3339)
			items[i].Via = records.Via(ctx)
		} else {
			items[i].By, items[i].At, items[i].Via = "", "", ""
		}
	}
	if !found {
		return Task{}, fmt.Errorf("%w: no such item", ErrBad)
	}
	res, err := s.Records.UpdateStrict(ctx, a, id, base, map[string]any{"items": itemsAny(items)}, changeID, "complete")
	if err != nil {
		return Task{}, err
	}
	return fromRecord(res.Record), nil
}

// UncheckAll clears every tick so a list can be used again. It is an edit.
func (s *Service) UncheckAll(ctx context.Context, a Actor, id string, base int, changeID string) (Task, error) {
	t, err := s.Get(ctx, a, id)
	if err != nil {
		return Task{}, err
	}
	items := append([]Item(nil), t.Items...)
	for i := range items {
		items[i].Done, items[i].By, items[i].At = false, "", ""
	}
	res, err := s.Records.Update(ctx, a, id, base, map[string]any{"items": itemsAny(items)}, changeID)
	if err != nil {
		return Task{}, err
	}
	return fromRecord(res.Record), nil
}

// Plan says what converting a task to another kind would do, before anything
// is changed (06T).
type Plan struct {
	From, To string
	// Changes are the effects that lose nothing; Loses are what would be removed.
	Changes, Loses []string
	// NeedsConfirmation is true when something would be removed.
	NeedsConfirmation bool
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// PlanConvert works out the effect of converting to the given kind. A repeat
// or new items may come with the request when the target needs them.
func (s *Service) PlanConvert(ctx context.Context, a Actor, id, to string, repeat *Recurrence, addItems []string) (Plan, Task, error) {
	t, err := s.Get(ctx, a, id)
	if err != nil {
		return Plan{}, Task{}, err
	}
	p := Plan{From: t.Kind, To: to}
	if to != KindSingle && to != KindChecklist && to != KindChore && to != KindRoutine {
		return p, t, fmt.Errorf("%w: convert to single, checklist, chore or routine", ErrBad)
	}
	if to == t.Kind {
		return p, t, fmt.Errorf("%w: it already is a %s", ErrBad, to)
	}
	rule := ""
	if repeat != nil {
		rule = strings.TrimSpace(repeat.Rule)
	}
	hasRepeat := t.Recurrence != nil || rule != ""
	nItems := len(t.Items) + len(addItems)
	wantRepeat := to == KindChore || to == KindRoutine
	wantItems := to == KindChecklist || to == KindRoutine
	if wantRepeat && !hasRepeat {
		return p, t, fmt.Errorf("%w: a %s repeats, so choose how often", ErrBad, to)
	}
	if wantItems && nItems == 0 {
		return p, t, fmt.Errorf("%w: a %s needs at least one item", ErrBad, to)
	}
	switch {
	case wantRepeat && t.Recurrence == nil:
		p.Changes = append(p.Changes, "It will repeat.")
	case !wantRepeat && t.Recurrence != nil:
		p.Loses = append(p.Loses, "It will stop repeating.")
	}
	switch {
	case wantItems && len(addItems) > 0:
		p.Changes = append(p.Changes, plural(len(addItems), "item", "items")+" will be added.")
	case !wantItems && len(t.Items) > 0:
		p.Loses = append(p.Loses, plural(len(t.Items), "item", "items")+" will be removed.")
	}
	p.Changes = append(p.Changes, "Who it is for, who can see it, its notes, due date, history and links stay as they are.")
	p.NeedsConfirmation = len(p.Loses) > 0
	return p, t, nil
}

// Convert changes a task's kind by changing what it holds, so identity, owner,
// assignments, sharing, history and links stay. If something would be removed
// it needs confirmed to be true; otherwise nothing changes and the plan comes
// back for the person to review.
func (s *Service) Convert(ctx context.Context, a Actor, id string, base int, to string, repeat *Recurrence, addItems []string, confirmed bool, changeID string) (Plan, Task, bool, error) {
	p, t, err := s.PlanConvert(ctx, a, id, to, repeat, addItems)
	if err != nil {
		return p, t, false, err
	}
	if p.NeedsConfirmation && !confirmed {
		return p, t, false, nil
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return p, t, false, err
	}
	patch := map[string]any{}
	items := append([]Item(nil), t.Items...)
	for _, x := range addItems {
		if strings.TrimSpace(x) == "" || !validText(x, 300) {
			return p, t, false, fmt.Errorf("%w: every item needs text of up to 300 characters", ErrBad)
		}
		items = append(items, Item{ID: newItemID(s), Text: strings.TrimSpace(x)})
	}
	switch to {
	case KindSingle:
		patch["items"], patch["recurrence"] = []any{}, nil
	case KindChecklist:
		patch["items"], patch["recurrence"] = itemsAny(items), nil
	case KindChore:
		patch["items"] = []any{}
		patch["recurrence"] = recurrenceAny(t.Recurrence, repeat)
	case KindRoutine:
		patch["items"] = itemsAny(items)
		patch["recurrence"] = recurrenceAny(t.Recurrence, repeat)
	}
	hist := make([]any, 0, len(t.History)+1)
	for _, e := range t.History {
		hist = append(hist, historyAny(e))
	}
	e := entry(s.now(), me, "converted")
	e["note"] = t.Kind + " to " + to
	patch["history"] = append(hist, e)
	res, err := s.Records.Update(ctx, a, id, base, patch, changeID)
	if err != nil {
		return p, t, false, err
	}
	return p, fromRecord(res.Record), true, nil
}

func recurrenceAny(cur, given *Recurrence) any {
	if given != nil && strings.TrimSpace(given.Rule) != "" {
		return map[string]any{"rule": strings.TrimSpace(given.Rule)}
	}
	return map[string]any{"rule": cur.Rule}
}

// Versions lists a task's saved versions, newest first.
func (s *Service) Versions(ctx context.Context, a Actor, id string) ([]Version, error) {
	if _, err := s.Get(ctx, a, id); err != nil {
		return nil, err
	}
	vs, err := s.Records.Versions(ctx, a, id)
	if err != nil {
		return nil, err
	}
	out := make([]Version, 0, len(vs))
	for _, v := range vs {
		out = append(out, Version{Revision: v.Revision, ChangedBy: v.ChangedBy, ChangedAt: v.ChangedAt})
	}
	return out, nil
}

// Version is one saved version of a task.
type Version struct {
	Revision  int
	ChangedBy string
	ChangedAt time.Time
}

// RestoreVersion puts an earlier version's contents back as a new revision. The
// completion state and the history stay as they are now, so a restore never
// erases a completion or lets it be awarded twice; the restore itself is added
// to the history (06T).
func (s *Service) RestoreVersion(ctx context.Context, a Actor, id string, revision int, changeID string) (Task, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Task{}, err
	}
	t, err := s.Get(ctx, a, id)
	if err != nil {
		return Task{}, err
	}
	hist := make([]any, 0, len(t.History)+1)
	for _, e := range t.History {
		hist = append(hist, historyAny(e))
	}
	e := entry(s.now(), me, "restored")
	e["note"] = fmt.Sprintf("version %d", revision)
	res, err := s.Records.RestoreVersionKeeping(ctx, a, id, revision, changeID, []string{"history", "status", "completed_at", "completed_by"}, map[string]any{"history": append(hist, e)})
	if err != nil {
		return Task{}, err
	}
	return fromRecord(res.Record), nil
}
