package calendar

import (
	"context"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
)

// SearchAdapter lets Universal Search find events. It reads only the events the
// actor's own calendar would show, through the same record rules (so a private
// calendar, an invitation and a selected-people calendar all behave as they do
// on the Calendar screen). A repeating event is one hit, not one per date.
type SearchAdapter struct{ S *Service }

var _ search.Adapter = SearchAdapter{}

func (SearchAdapter) Module() string  { return "calendar" }
func (SearchAdapter) Label() string   { return "Calendar" }
func (SearchAdapter) Kinds() []string { return []string{"event"} }

func (a SearchAdapter) Search(ctx context.Context, act records.Actor, q search.Query) ([]search.Hit, error) {
	recs, err := a.S.Records.List(ctx, act, Family)
	if err != nil {
		return nil, nil // not allowed in this group is not something to reveal
	}
	m := search.NewMatcher(q.Text)
	var out []search.Hit
	for _, r := range recs {
		if str(r.Payload, "kind") != kindEvent {
			continue
		}
		ev := eventOf(r)
		snip, ok := m.Match(ev.Title, ev.Notes, ev.Location)
		if !ok {
			continue
		}
		var when time.Time
		if l, err := jobs.ParseLocal(ev.Start); err == nil {
			if loc, err := time.LoadLocation(ev.Zone); err == nil {
				when = l.In(loc)
			} else {
				when = l.In(time.UTC)
			}
		}
		out = append(out, search.Hit{Kind: "event", ID: ev.ID, Title: ev.Title, Snippet: snip, When: when})
	}
	return out, nil
}
