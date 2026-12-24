package tasks

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Tabs are the four ways of looking at the same records, in order (06T).
var Tabs = []string{"tasks", "checklists", "chores", "routines"}

var tabKind = map[string]string{"tasks": KindSingle, "checklists": KindChecklist, "chores": KindChore, "routines": KindRoutine}

// List returns the tasks the actor may read for one tab, open ones first and
// then done ones, each newest first. An unknown tab is an error.
func (s *Service) List(ctx context.Context, a Actor, tab string) ([]Task, error) {
	kind, ok := tabKind[tab]
	if !ok {
		return nil, fmt.Errorf("%w: tab is tasks, checklists, chores or routines", ErrBad)
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	var open, done []Task
	for _, r := range recs {
		t := fromRecord(r)
		if t.Kind != kind {
			continue
		}
		if t.Status == StatusDone {
			done = append(done, t)
		} else {
			open = append(open, t)
		}
	}
	return append(open, done...), nil
}

// EditInput names only what changes; a nil field is left alone.
type EditInput struct {
	Title                  *string
	Notes                  *string
	Priority               *string
	Start, Due             *string
	Items                  *[]Item
	Reminders              *[]int
	OnlyKinds, ExceptKinds *[]string
	// PlaceID: nil leaves the place alone, an empty string takes the task off it.
	PlaceID *string
	// Recurrence: nil leaves it alone; a pointer to nil removes it.
	Recurrence **Recurrence
}

// Edit changes a task the actor may edit. A stale save is merged by the record
// store and any clash is kept for review there (DATA-02).
func (s *Service) Edit(ctx context.Context, a Actor, id string, base int, in EditInput, changeID string) (Task, error) {
	patch := map[string]any{}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if t == "" || !validText(t, 200) {
			return Task{}, fmt.Errorf("%w: give it a title of up to 200 characters", ErrBad)
		}
		patch["title"] = t
	}
	if in.Notes != nil {
		if !validText(*in.Notes, 20000) {
			return Task{}, fmt.Errorf("%w: notes are too long", ErrBad)
		}
		patch["notes"] = *in.Notes
	}
	if in.Priority != nil {
		if !priorities[*in.Priority] {
			return Task{}, fmt.Errorf("%w: priority is low, normal, high or urgent", ErrBad)
		}
		patch["priority"] = *in.Priority
	}
	if in.Start != nil {
		if !validTime(*in.Start) {
			return Task{}, fmt.Errorf("%w: the start must look like 2026-12-25T09:00:00Z", ErrBad)
		}
		patch["start"] = *in.Start
	}
	if in.Due != nil {
		if !validTime(*in.Due) {
			return Task{}, fmt.Errorf("%w: the due date must look like 2026-12-25T09:00:00Z", ErrBad)
		}
		patch["due"] = *in.Due
	}
	if in.Reminders != nil {
		if err := checkReminders(*in.Reminders); err != nil {
			return Task{}, err
		}
		patch["reminders"] = intsAny(*in.Reminders)
	}
	if in.PlaceID != nil {
		if err := s.checkPlace(ctx, a, *in.PlaceID); err != nil {
			return Task{}, err
		}
		patch["placeId"] = *in.PlaceID
	}
	if in.OnlyKinds != nil {
		patch["onlyKinds"] = toAny(*in.OnlyKinds)
	}
	if in.ExceptKinds != nil {
		patch["exceptKinds"] = toAny(*in.ExceptKinds)
	}
	if in.Items != nil {
		me, err := s.membership(ctx, a)
		if err != nil {
			return Task{}, err
		}
		cur, err := s.Get(ctx, a, id)
		if err != nil {
			return Task{}, err
		}
		before := map[string]Item{}
		for _, it := range cur.Items {
			before[it.ID] = it
		}
		if len(*in.Items) > 200 {
			return Task{}, fmt.Errorf("%w: a checklist holds up to 200 items", ErrBad)
		}
		var l []any
		seen := map[string]bool{}
		for _, it := range *in.Items {
			if strings.TrimSpace(it.Text) == "" || !validText(it.Text, 300) {
				return Task{}, fmt.Errorf("%w: every item needs text of up to 300 characters", ErrBad)
			}
			id := it.ID
			if id == "" {
				id = ids.New("ti", s.now())
			}
			if seen[id] {
				return Task{}, fmt.Errorf("%w: an item id is used twice", ErrBad)
			}
			seen[id] = true
			m := map[string]any{"id": id, "text": strings.TrimSpace(it.Text), "done": it.Done}
			if it.Done {
				if old, ok := before[id]; ok && old.Done && old.By != "" {
					m["by"], m["at"] = old.By, old.At
				} else {
					m["by"], m["at"] = me, s.now().UTC().Format(time.RFC3339)
				}
			}
			l = append(l, m)
		}
		patch["items"] = orEmpty(l)
	}
	if in.Recurrence != nil {
		if r := *in.Recurrence; r == nil {
			patch["recurrence"] = nil
		} else if strings.TrimSpace(r.Rule) == "" {
			return Task{}, fmt.Errorf("%w: a repeat needs a rule", ErrBad)
		} else {
			patch["recurrence"] = map[string]any{"rule": strings.TrimSpace(r.Rule)}
		}
	}
	if len(patch) == 0 {
		return Task{}, fmt.Errorf("%w: nothing to change", ErrBad)
	}
	res, err := s.Records.Update(ctx, a, id, base, patch, changeID)
	if err != nil {
		return Task{}, err
	}
	return fromRecord(res.Record), nil
}

// mayComplete says whether the actor may complete or reopen this task: the
// complete grant is needed, and when people are assigned only they, the owner
// or someone who may edit shared tasks can (06U).
func (s *Service) mayComplete(ctx context.Context, a Actor, t Task, me string) (bool, error) {
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, "complete"); err != nil || !ok {
		return false, err
	}
	if len(t.Assignees) == 0 || t.Owner == me {
		return true, nil
	}
	for _, x := range t.Assignees {
		if x == me {
			return true, nil
		}
	}
	return s.Allow(ctx, a.AccountID, a.GroupID, Family, "edit_shared")
}

// Complete marks a task done. Doing so needs only the complete grant and being
// an assignee; it never gives the right to create or edit tasks (QA-SINGLE).
func (s *Service) Complete(ctx context.Context, a Actor, id string, base int, changeID string) (Task, error) {
	return s.complete(ctx, a, id, base, changeID, "")
}

// complete refuses a task that is waiting on others unless an override reason
// came with it (see CompleteOverride).
func (s *Service) complete(ctx context.Context, a Actor, id string, base int, changeID, override string) (Task, error) {
	t, err := s.Get(ctx, a, id)
	if err != nil {
		return Task{}, err
	}
	w, err := s.Waiting(ctx, a, t)
	if err != nil {
		return Task{}, err
	}
	if w.Blocked && t.Status != StatusDone && override == "" {
		return Task{}, ErrBlocked
	}
	if w.Blocked && override != "" {
		return s.setStatus(ctx, a, id, base, changeID, StatusDone, "overridden", override)
	}
	return s.setStatus(ctx, a, id, base, changeID, StatusDone, "completed", "")
}

// Reopen makes a done task open again. History keeps the earlier completion.
func (s *Service) Reopen(ctx context.Context, a Actor, id string, base int, changeID string) (Task, error) {
	return s.setStatus(ctx, a, id, base, changeID, StatusOpen, "reopened", "")
}

func (s *Service) setStatus(ctx context.Context, a Actor, id string, base int, changeID, status, action, note string) (Task, error) {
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
	if t.Status == status {
		return t, nil
	}
	hist := make([]any, 0, len(t.History)+1)
	for _, e := range t.History {
		hist = append(hist, historyAny(e))
	}
	e := entry(s.now(), me, action)
	if v := records.Via(ctx); v != "" {
		e["via"] = v
	}
	if note != "" {
		e["note"] = note
	}
	hist = append(hist, e)
	patch := map[string]any{"status": status, "history": hist}
	if status == StatusDone {
		patch["completed_at"] = s.now().UTC().Format("2006-01-02T15:04:05Z07:00")
		patch["completed_by"] = me
	} else {
		patch["completed_at"] = ""
		patch["completed_by"] = ""
	}
	res, err := s.Records.UpdateStrict(ctx, a, id, base, patch, changeID, "complete")
	if err != nil {
		return Task{}, err
	}
	if s.Events != nil && status == StatusDone && !res.Replayed {
		s.Events.Emit(ctx, a.GroupID, "task.completed", id)
	}
	return fromRecord(res.Record), nil
}

// Assign sets who a task is for. It needs the assign grant, and the people must
// already be able to see the task: widening who sees it is a sharing change and
// is done on purpose elsewhere, never as a side effect of assigning.
func (s *Service) Assign(ctx context.Context, a Actor, id string, base int, assignees []string, changeID string) (Task, error) {
	t, err := s.Get(ctx, a, id)
	if err != nil {
		return Task{}, err
	}
	list, err := uniq(assignees)
	if err != nil {
		return Task{}, err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Task{}, err
	}
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, "assign"); err != nil || !ok {
		if err != nil {
			return Task{}, err
		}
		return Task{}, ErrNotAllowed
	}
	if err := s.canSee(ctx, a.GroupID, t, me, list); err != nil {
		return Task{}, err
	}
	hist := make([]any, 0, len(t.History)+1)
	for _, e := range t.History {
		hist = append(hist, historyAny(e))
	}
	hist = append(hist, entry(s.now(), me, "assigned"))
	res, err := s.Records.UpdateGranted(ctx, a, id, base, map[string]any{"assignees": toAny(list), "history": hist}, changeID, "assign")
	if err != nil {
		return Task{}, err
	}
	return fromRecord(res.Record), nil
}

// canSee checks every assignee is a current member who can already read t.
// CheckVisible says whether every listed membership is in the group and can see
// the task, so that someone it is handed to is never someone who cannot open it.
func (s *Service) CheckVisible(ctx context.Context, group string, t Task, me string, list []string) error {
	return s.canSee(ctx, group, t, me, list)
}

func (s *Service) canSee(ctx context.Context, group string, t Task, me string, list []string) error {
	for _, x := range list {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, x, group).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: %q is not a member of this group", ErrBad, x)
		}
		switch {
		case t.Private:
			if x != me {
				return fmt.Errorf("%w: this task is private, so it cannot be assigned to someone else", ErrBad)
			}
		case t.Audience.Kind == policy.AudienceSelected || t.Audience.Kind == policy.AudienceSelectAll:
			ok := x == t.Owner
			for _, id := range t.Audience.IDs {
				ok = ok || id == x
			}
			if !ok {
				return fmt.Errorf("%w: that person cannot see this task yet", ErrBad)
			}
		}
	}
	return nil
}

// Delete moves a task to the recycle bin and Restore brings it back, under the
// record store's own rules.
func (s *Service) Delete(ctx context.Context, a Actor, id string) error {
	if _, err := s.Get(ctx, a, id); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}

// Restore brings a deleted task back.
func (s *Service) Restore(ctx context.Context, a Actor, id string) error {
	return s.Records.Restore(ctx, a, id)
}

var _ = records.ClassShared

// ScreenChecklists lists the checklists a shared screen may show: open and done
// checklists shared with the whole group, as a title, a due date and items with
// their ticks. Owners, assignees, notes, history and who ticked what stay off the
// wall. It runs with no account, so the caller must already have checked that
// the screen may show tasks or shopping lists.
func (s *Service) ScreenChecklists(ctx context.Context, groupID string) ([]Task, error) {
	recs, err := s.Records.ListUnfiltered(ctx, groupID, Family)
	if err != nil {
		return nil, err
	}
	var open, done []Task
	for _, r := range recs {
		if r.Class == records.ClassPrivate || r.Audience.Kind != policy.AudienceEveryone {
			continue
		}
		t := fromRecord(r)
		if t.Kind != KindChecklist {
			continue
		}
		items := make([]Item, 0, len(t.Items))
		for _, i := range t.Items {
			items = append(items, Item{ID: i.ID, Text: i.Text, Done: i.Done})
		}
		t = Task{ID: t.ID, Revision: t.Revision, Kind: t.Kind, Title: t.Title, Priority: t.Priority, Status: t.Status, Due: t.Due,
			Items: items, Audience: t.Audience, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}
		if t.Status == StatusDone {
			done = append(done, t)
		} else {
			open = append(open, t)
		}
	}
	return append(open, done...), nil
}
