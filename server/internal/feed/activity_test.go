package feed

import (
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

func (f *fx) make(t *testing.T, a records.Actor, family string, class string, aud policy.Audience, payload map[string]any, id string) records.Record {
	t.Helper()
	res, err := f.rs.Create(t.Context(), a, records.CreateInput{Family: family, Schema: 1, Class: class, Audience: aud, Payload: payload, ChangeID: id})
	if err != nil {
		t.Fatalf("%s: %v", family, err)
	}
	return res.Record
}

func TestActivityShowsWhatTheViewerMaySee(t *testing.T) {
	f, ctx := newFx(t)
	every := policy.Audience{Kind: policy.AudienceEveryone}
	f.make(t, f.jules, "calendar", records.ClassShared, every, map[string]any{"kind": "event", "title": "Swim meet"}, "e1")
	f.make(t, f.jules, "calendar", records.ClassShared, every, map[string]any{"kind": "calendar", "name": "Family"}, "c1") // a calendar is not activity
	f.make(t, f.jules, "board", records.ClassShared, every, map[string]any{"kind": "notice", "title": "", "text": "Water off Friday morning"}, "n1")
	secret := f.make(t, f.jules, "calendar", records.ClassPrivate, policy.Audience{}, map[string]any{"kind": "event", "title": "Surprise"}, "e2")
	f.make(t, f.jules, "feed", records.ClassShared, every, map[string]any{"text": "a post is not activity"}, "p1")

	page, err := f.c.Activity(ctx, f.robin, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, it := range page.Items {
		titles = append(titles, it.Kind+":"+it.Title)
		if it.RecordID == secret.ID {
			t.Fatal("a private event showed in someone else's activity")
		}
	}
	if len(titles) != 2 || titles[0] != "notice:Water off Friday morning" || titles[1] != "event:Swim meet" {
		t.Fatalf("%v", titles)
	}
	if page.Next != 0 {
		t.Fatalf("cursor %d", page.Next)
	}
	// The maker sees their own private event.
	mine, _ := f.c.Activity(ctx, f.jules, 0, 0)
	if len(mine.Items) != 3 {
		t.Fatalf("%d", len(mine.Items))
	}
}

func TestActivityDropsEntriesWhenTheSourceIsRemoved(t *testing.T) {
	f, ctx := newFx(t)
	every := policy.Audience{Kind: policy.AudienceEveryone}
	ev := f.make(t, f.jules, "calendar", records.ClassShared, every, map[string]any{"kind": "event", "title": "Picnic"}, "e1")
	if p, _ := f.c.Activity(ctx, f.robin, 0, 0); len(p.Items) != 1 {
		t.Fatal("not shown")
	}
	if err := f.rs.Delete(ctx, f.jules, ev.ID); err != nil {
		t.Fatal(err)
	}
	if p, _ := f.c.Activity(ctx, f.robin, 0, 0); len(p.Items) != 0 {
		t.Fatalf("%+v", p.Items)
	}
}

func TestActivityPagesNewestFirstAndOncePerRecord(t *testing.T) {
	f, ctx := newFx(t)
	every := policy.Audience{Kind: policy.AudienceEveryone}
	var last records.Record
	for i, id := range []string{"t1", "t2", "t3"} {
		last = f.make(t, f.jules, "tasks", records.ClassShared, every, map[string]any{"title": "Task " + id, "status": "open"}, id)
		_ = i
	}
	// Mark the last two done; the second one twice.
	for _, round := range []string{"a", "b"} {
		if _, err := f.rs.Update(ctx, f.jules, last.ID, last.Revision, map[string]any{"status": "done", "note": round}, "u"+round); err != nil {
			t.Fatal(err)
		}
		cur, _ := f.rs.Get(ctx, f.jules, last.ID)
		last = cur
	}
	page, err := f.c.Activity(ctx, f.robin, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Kind != ActivityTask || page.Items[0].Title != "Task t3" {
		t.Fatalf("%+v", page.Items)
	}
}

func TestActivityAgesOutAfterRetentionButTheSourceStays(t *testing.T) {
	f, ctx := newFx(t)
	every := policy.Audience{Kind: policy.AudienceEveryone}
	old := f.make(t, f.jules, "calendar", records.ClassShared, every, map[string]any{"kind": "event", "title": "Old picnic"}, "e1")
	*f.now = f.now.Add(60 * 24 * time.Hour)
	f.make(t, f.jules, "calendar", records.ClassShared, every, map[string]any{"kind": "event", "title": "Recent swim"}, "e2")
	*f.now = f.now.Add(40 * 24 * time.Hour) // the picnic is now 100 days old, the swim 40
	page, err := f.c.Activity(ctx, f.robin, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Title != "Recent swim" || page.Next != 0 {
		t.Fatalf("%+v", page)
	}
	// The source record is untouched.
	if _, err := f.rs.Get(ctx, f.robin, old.ID); err != nil {
		t.Fatalf("the source event went with its feed entry: %v", err)
	}
}

// A group may choose how far back Activity reaches. Only a Group Admin changes it, only listed
// windows are accepted, and a shorter window hides entries without touching their records; going
// back to a longer one shows them again.
func TestActivityWindowIsPerGroupAndOnlyHides(t *testing.T) {
	f, ctx := newFx(t)
	every := policy.Audience{Kind: policy.AudienceEveryone}
	ev := f.make(t, f.jules, "calendar", records.ClassShared, every, map[string]any{"kind": "event", "title": "Picnic"}, "w1")
	*f.now = f.now.Add(20 * 24 * time.Hour)
	if s, err := f.c.Settings(ctx, f.robin); err != nil || s.ActivityDays != 90 || s.CanChange {
		t.Fatalf("default: %+v %v", s, err)
	}
	if _, err := f.c.SetActivityDays(ctx, f.robin, 30); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an adult changed it: %v", err)
	}
	if _, err := f.c.SetActivityDays(ctx, f.jules, 45); !errors.Is(err, ErrBad) {
		t.Fatalf("an unlisted window: %v", err)
	}
	if s, err := f.c.SetActivityDays(ctx, f.jules, 7); err != nil || s.ActivityDays != 7 || !s.CanChange {
		t.Fatalf("set: %+v %v", s, err)
	}
	if page, _ := f.c.Activity(ctx, f.robin, 0, 0); len(page.Items) != 0 {
		t.Fatalf("a 20-day-old entry showed in a 7-day window: %+v", page)
	}
	if _, err := f.rs.Get(ctx, f.robin, ev.ID); err != nil {
		t.Fatalf("shortening the window touched the record: %v", err)
	}
	if _, err := f.c.SetActivityDays(ctx, f.jules, 365); err != nil {
		t.Fatal(err)
	}
	if page, _ := f.c.Activity(ctx, f.robin, 0, 0); len(page.Items) != 1 {
		t.Fatalf("the entry did not come back: %+v", page)
	}
}

// A group may give one kind of Activity its own window. The others follow the group's window, only a Group Admin
// changes it, 0 puts a kind back on the group's window, and nothing here touches a record.
func TestActivityWindowByKind(t *testing.T) {
	f, ctx := newFx(t)
	every := policy.Audience{Kind: policy.AudienceEveryone}
	ev := f.make(t, f.jules, "calendar", records.ClassShared, every, map[string]any{"kind": "event", "title": "Picnic"}, "k1")
	f.make(t, f.jules, "board", records.ClassShared, every, map[string]any{"kind": "notice", "title": "Water off"}, "k2")
	*f.now = f.now.Add(20 * 24 * time.Hour)

	if _, err := f.c.SetKindDays(ctx, f.robin, map[string]int{"notice": 7}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an adult changed it: %v", err)
	}
	if _, err := f.c.SetKindDays(ctx, f.jules, map[string]int{"chore": 7}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unknown kind: %v", err)
	}
	if _, err := f.c.SetKindDays(ctx, f.jules, map[string]int{"notice": 45}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unlisted window: %v", err)
	}
	s, err := f.c.SetKindDays(ctx, f.jules, map[string]int{"notice": 7})
	if err != nil || s.ActivityDays != 90 || s.KindDays["notice"] != 7 || !s.CanChange {
		t.Fatalf("%+v %v", s, err)
	}
	page, _ := f.c.Activity(ctx, f.robin, 0, 0)
	if len(page.Items) != 1 || page.Items[0].Kind != ActivityEvent {
		t.Fatalf("a 20-day-old notice showed in a 7-day window, or the event went: %+v", page.Items)
	}
	// A longer window for one kind reaches past the group's.
	if _, err := f.c.SetActivityDays(ctx, f.jules, 7); err != nil {
		t.Fatal(err)
	}
	if page, _ := f.c.Activity(ctx, f.robin, 0, 0); len(page.Items) != 0 {
		t.Fatalf("%+v", page.Items)
	}
	if s, err := f.c.SetKindDays(ctx, f.jules, map[string]int{"event": 30}); err != nil || s.ActivityDays != 7 || s.KindDays["event"] != 30 || s.KindDays["notice"] != 0 {
		t.Fatalf("setting replaces the list: %+v %v", s, err)
	}
	if page, _ := f.c.Activity(ctx, f.robin, 0, 0); len(page.Items) != 1 || page.Items[0].Kind != ActivityEvent {
		t.Fatalf("the event did not use its own 30-day window: %+v", page.Items)
	}
	// 0 clears it, and the record was never touched.
	if _, err := f.c.SetKindDays(ctx, f.jules, map[string]int{"event": 0}); err != nil {
		t.Fatal(err)
	}
	if page, _ := f.c.Activity(ctx, f.robin, 0, 0); len(page.Items) != 0 {
		t.Fatalf("%+v", page.Items)
	}
	if _, err := f.rs.Get(ctx, f.robin, ev.ID); err != nil {
		t.Fatalf("the record went: %v", err)
	}
	if got, _ := f.c.Settings(ctx, f.robin); len(got.KindDays) != 0 {
		t.Fatalf("%+v", got)
	}
}
