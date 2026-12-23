package feed

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Activity is the Feed's view of what other parts of FamLogic did: a new
// event, a new notice, a finished task. Nothing is stored for it. Each entry
// is built when someone looks, from the group's change journal and the source
// record, so the viewer sees exactly what they may open now, and an entry
// disappears the moment they lose access to its source.

// The kinds of activity shown. Which records produce them is fixed here; the
// choice of categories per person is a later task. Proposed.
const (
	ActivityEvent  = "event"  // a new calendar event
	ActivityNotice = "notice" // a new Bulletin Board notice
	ActivityTask   = "task"   // a task marked done
)

// Family names of the source modules, repeated here so the feed does not
// depend on them.
const (
	familyCalendar = "calendar"
	familyBoard    = "board"
	familyTasks    = "tasks"
)

// ActivityItem names a source record and what happened to it. The title is
// read from the source with the viewer's own permissions.
type ActivityItem struct {
	Seq      int64
	At       time.Time
	Kind     string
	RecordID string
	Title    string
	Actor    string // member id of whoever made the record
}

// ActivityPage is one page of activity and the cursor for the next, 0 when the
// journal is used up.
type ActivityPage struct {
	Items []ActivityItem
	Next  int64
}

// ActivityRetention is how long automated activity stays in the Feed: 90 days
// for everything shown today (spec 06N; its 30-day window for chore and routine
// completions and 7 days for location apply when those join). Only the Feed
// entry ages out; the source record is never touched. A group may choose another
// window (ActivityWindows); this is the default.
const ActivityRetention = 90 * 24 * time.Hour

// MaxActivityPage bounds a page.
const MaxActivityPage = 50

// Activity returns recent activity the viewer may see, newest first. before is
// the cursor from the previous page, 0 for the newest.
func (s *Service) Activity(ctx context.Context, a Actor, before int64, limit int) (ActivityPage, error) {
	if limit <= 0 || limit > MaxActivityPage {
		limit = 30
	}
	if ok, err := s.Records.Allowed(ctx, a, Family, "view"); err != nil || !ok {
		if err != nil {
			return ActivityPage{}, err
		}
		return ActivityPage{}, records.ErrNotAllowed
	}
	var page ActivityPage
	seen := map[string]bool{}
	cursor := before
	win, err := s.activityWindows(ctx, a.GroupID)
	if err != nil {
		return ActivityPage{}, err
	}
	now := s.now()
	cutoff := now.Add(-win.max)
	for round := 0; round < 10 && len(page.Items) < limit; round++ {
		changes, next, err := s.Records.ChangesBefore(ctx, a, cursor, limit*2)
		if err != nil {
			return ActivityPage{}, err
		}
		for _, c := range changes {
			cursor = c.Seq
			if c.At.Before(cutoff) {
				// The journal runs in time order, so everything further back is older still.
				page.Next = 0
				return page, nil
			}
			if seen[c.RecordID] {
				continue
			}
			it, ok, err := s.activityOf(ctx, a, c)
			if err != nil {
				return ActivityPage{}, err
			}
			if !ok || c.At.Before(now.Add(-win.of(it.Kind))) {
				continue
			}
			seen[c.RecordID] = true
			page.Items = append(page.Items, it)
			if len(page.Items) == limit {
				break
			}
		}
		if next == 0 && len(page.Items) < limit {
			page.Next = 0
			return page, nil
		}
		if len(page.Items) < limit {
			cursor = next
		}
	}
	page.Next = cursor
	return page, nil
}

// activityOf turns a journal change into an entry, or says it is not one.
func (s *Service) activityOf(ctx context.Context, a Actor, c records.Change) (ActivityItem, bool, error) {
	wantCreated := strings.HasSuffix(c.Kind, ".created")
	wantUpdated := strings.HasSuffix(c.Kind, ".updated")
	if !wantCreated && !wantUpdated {
		return ActivityItem{}, false, nil
	}
	r, err := s.Records.Get(ctx, a, c.RecordID)
	if errors.Is(err, records.ErrNotFound) {
		return ActivityItem{}, false, nil
	}
	if err != nil {
		return ActivityItem{}, false, err
	}
	str := func(k string) string { v, _ := r.Payload[k].(string); return v }
	it := ActivityItem{Seq: c.Seq, At: c.At, RecordID: r.ID, Actor: r.CreatedBy}
	switch {
	case wantCreated && r.Family == familyCalendar && str("kind") == "event":
		it.Kind, it.Title = ActivityEvent, str("title")
	case wantCreated && r.Family == familyBoard && str("kind") == "notice":
		it.Kind, it.Title = ActivityNotice, str("title")
		if it.Title == "" {
			it.Title = firstWords(str("text"), 80)
		}
	case wantUpdated && r.Family == familyTasks && str("status") == "done":
		it.Kind, it.Title = ActivityTask, str("title")
	default:
		return ActivityItem{}, false, nil
	}
	return it, true, nil
}

func firstWords(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return strings.TrimSpace(string(r[:n])) + "..."
}
