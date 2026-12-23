package tasks

import (
	"context"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
)

// SearchAdapter lets Universal Search find tasks, checklists, chores and
// routines. It reads only what the actor's own task lists would show, through
// the same record rules.
type SearchAdapter struct{ S *Service }

var _ search.Adapter = SearchAdapter{}

func (SearchAdapter) Module() string { return "tasks" }
func (SearchAdapter) Label() string  { return "Tasks" }
func (SearchAdapter) Kinds() []string {
	return []string{KindSingle, KindChecklist, KindChore, KindRoutine}
}

// Search matches the title, notes and checklist lines. A done task is found
// too, flagged by its Kind only; the client shows its state from the record.
func (a SearchAdapter) Search(ctx context.Context, act records.Actor, q search.Query) ([]search.Hit, error) {
	recs, err := a.S.Records.List(ctx, act, Family)
	if err != nil {
		return nil, nil // not allowed in this group is not an error the person should see
	}
	m := search.NewMatcher(q.Text)
	var out []search.Hit
	for _, r := range recs {
		t := fromRecord(r)
		fields := []string{t.Title, t.Notes}
		for _, it := range t.Items {
			fields = append(fields, it.Text)
		}
		snip, ok := m.Match(fields...)
		if !ok {
			continue
		}
		when := t.UpdatedAt
		if d, err := time.Parse(time.RFC3339, t.Due); err == nil {
			when = d
		}
		out = append(out, search.Hit{Kind: t.Kind, ID: t.ID, Title: t.Title, Snippet: snip, When: when})
	}
	return out, nil
}
