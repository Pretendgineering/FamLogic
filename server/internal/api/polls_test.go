package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/board"
	"github.com/pretendgineering/famlogic/server/internal/feed"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/polls"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

func TestPollsAPI(t *testing.T) {
	fx := newCalFx(t)
	h := Handler(Deps{Version: "v", Identity: fx.ids, Groups: groups.NewService(fx.cal.DB, time.Now),
		Board: &board.Service{Records: fx.cal.Records}, Polls: &polls.Service{Records: fx.cal.Records, DB: fx.cal.DB}})
	g := fx.g
	if rec := do(h, "GET", g+"/polls?hostId=x", "", nil); rec.Code != 401 {
		t.Fatalf("%d", rec.Code)
	}
	// A host: a family board the adult makes and everyone can read.
	var b Board
	_ = json.Unmarshal(do(h, "POST", g+"/boards", fx.rt.Token, map[string]any{"name": "Kitchen", "audience": map[string]any{"kind": "everyone"}, "changeId": "b1"}).Body.Bytes(), &b)
	host := b.Id
	var p Poll
	rec := do(h, "POST", g+"/polls", fx.rt.Token, map[string]any{"hostId": host, "question": "Pizza or tacos?", "options": []string{"Pizza", "Tacos"}, "results": "always", "changeId": "p1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if rec.Code != 201 || len(p.Options) != 2 || p.Anonymous {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/polls", fx.rt.Token, map[string]any{"hostId": host, "question": "x", "options": []string{"only"}, "changeId": "p2"}); rec.Code != 400 {
		t.Fatalf("one option: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/polls", fx.ct.Token, map[string]any{"hostId": host, "question": "x", "options": []string{"a", "b"}, "changeId": "p3"}); rec.Code != 403 {
		t.Fatalf("a young child made a poll: %d", rec.Code)
	}
	// The child votes.
	rec = do(h, "PUT", g+"/polls/"+p.Id+"/vote", fx.ct.Token, map[string]any{"choices": []string{p.Options[1].Id}})
	var voted Poll
	_ = json.Unmarshal(rec.Body.Bytes(), &voted)
	if rec.Code != 200 || !voted.Voted || voted.VoterCount == nil || *voted.VoterCount != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PUT", g+"/polls/"+p.Id+"/vote", fx.ct.Token, map[string]any{"choices": []string{p.Options[0].Id, p.Options[1].Id}}); rec.Code != 400 {
		t.Fatalf("two choices: %d", rec.Code)
	}
	var list PollList
	rec = do(h, "GET", g+"/polls?hostId="+host, fx.ct.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Polls) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", g+"/polls", fx.ct.Token, nil); rec.Code != 400 {
		t.Fatalf("no host: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/polls/"+p.Id+"/close", fx.ct.Token, map[string]any{"changeId": "c0"}); rec.Code != 403 {
		t.Fatalf("a child closed it: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/polls/"+p.Id+"/close", fx.rt.Token, map[string]any{"changeId": "c1"}); rec.Code != 200 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "PUT", g+"/polls/"+p.Id+"/vote", fx.ct.Token, map[string]any{"choices": []string{p.Options[0].Id}}); rec.Code != 409 {
		t.Fatalf("voting after close: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/polls/"+p.Id, fx.ct.Token, nil); rec.Code == 204 {
		t.Fatal("a child deleted a poll")
	}
	if rec := do(h, "DELETE", g+"/polls/"+p.Id, fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
}

// A poll on a Feed post needs the same permission as posting there: an adult
// can make one, a younger child can vote but not make one.
func TestPollsOnFeedPost(t *testing.T) {
	fx := newCalFx(t)
	h := Handler(Deps{Version: "v", Identity: fx.ids, Groups: groups.NewService(fx.cal.DB, time.Now),
		Feed: &feed.Service{Records: fx.cal.Records}, Polls: &polls.Service{Records: fx.cal.Records, DB: fx.cal.DB}})
	g := fx.g
	var post FeedPost
	_ = json.Unmarshal(do(h, "POST", g+"/feed/posts", fx.rt.Token, map[string]any{"text": "Movie night?", "changeId": "fp1"}).Body.Bytes(), &post)
	var p Poll
	rec := do(h, "POST", g+"/polls", fx.rt.Token, map[string]any{"hostId": post.Id, "question": "Which movie?", "options": []string{"Cars", "Up"}, "changeId": "fpp1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if rec.Code != 201 || p.Id == "" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/polls", fx.ct.Token, map[string]any{"hostId": post.Id, "question": "x", "options": []string{"a", "b"}, "changeId": "fpp2"}); rec.Code != 403 {
		t.Fatalf("a young child made a poll on a post: %d", rec.Code)
	}
	if rec := do(h, "PUT", g+"/polls/"+p.Id+"/vote", fx.ct.Token, map[string]any{"choices": []string{p.Options[0].Id}}); rec.Code != 200 {
		t.Fatalf("the child could not vote: %d %s", rec.Code, rec.Body)
	}
	var list PollList
	_ = json.Unmarshal(do(h, "GET", g+"/polls?hostId="+post.Id, fx.ct.Token, nil).Body.Bytes(), &list)
	if len(list.Polls) != 1 {
		t.Fatalf("%d polls", len(list.Polls))
	}
}

type fakeDest struct{ calls int }

func (d *fakeDest) Send(_ context.Context, _ records.Actor, _ polls.Poll, w polls.Option, p polls.SendParams) (string, error) {
	d.calls++
	return "ml_" + w.Text + p.Day, nil
}

func TestSendingAPollResultAPI(t *testing.T) {
	fx := newCalFx(t)
	d := &fakeDest{}
	h := Handler(Deps{Version: "v", Identity: fx.ids, Groups: groups.NewService(fx.cal.DB, time.Now),
		Board: &board.Service{Records: fx.cal.Records}, Polls: &polls.Service{Records: fx.cal.Records, DB: fx.cal.DB, Destinations: map[string]polls.Destination{"meal": d}}})
	g := fx.g
	var b Board
	_ = json.Unmarshal(do(h, "POST", g+"/boards", fx.rt.Token, map[string]any{"name": "Kitchen", "audience": map[string]any{"kind": "everyone"}, "changeId": "b1"}).Body.Bytes(), &b)
	var p Poll
	rec := do(h, "POST", g+"/polls", fx.rt.Token, map[string]any{"hostId": b.Id, "question": "Dinner?", "options": []string{"Soup", "Stew"}, "changeId": "p1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if rec := do(h, "POST", g+"/polls/"+p.Id+"/send", fx.rt.Token, map[string]any{"destination": "meal", "day": "2026-12-25", "slot": "dinner"}); rec.Code != 400 {
		t.Fatalf("sending before it closed: %d", rec.Code)
	}
	do(h, "PUT", g+"/polls/"+p.Id+"/vote", fx.ct.Token, map[string]any{"choices": []string{p.Options[1].Id}})
	do(h, "POST", g+"/polls/"+p.Id+"/close", fx.rt.Token, map[string]any{"changeId": "c1"})
	var sent Poll
	rec = do(h, "POST", g+"/polls/"+p.Id+"/send", fx.rt.Token, map[string]any{"destination": "meal", "day": "2026-12-25", "slot": "dinner"})
	_ = json.Unmarshal(rec.Body.Bytes(), &sent)
	if rec.Code != 200 || len(sent.SentTo) != 1 || sent.SentTo[0] != "meal" || d.calls != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/polls/"+p.Id+"/send", fx.rt.Token, map[string]any{"destination": "meal"}); rec.Code != 409 {
		t.Fatalf("sent twice: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/polls/"+p.Id+"/send", fx.rt.Token, map[string]any{"destination": "calendar"}); rec.Code != 400 {
		t.Fatalf("a destination that is not set up: %d", rec.Code)
	}
}

// A poll on an event follows the event's audience: when the calendar is shared
// differently, a person who loses the event loses its polls.
func TestPollsFollowEventSharing(t *testing.T) {
	fx := newCalFx(t)
	ps := &polls.Service{Records: fx.cal.Records, DB: fx.cal.DB}
	fx.cal.Polls = ps
	h := Handler(Deps{Version: "v", Identity: fx.ids, Groups: groups.NewService(fx.cal.DB, time.Now), Calendar: fx.cal, Polls: ps})
	g := fx.g
	var cal Calendar
	_ = json.Unmarshal(do(h, "POST", g+"/calendars", fx.rt.Token, map[string]any{"name": "Family", "audience": map[string]any{"kind": "everyone"}, "changeId": "pc1"}).Body.Bytes(), &cal)
	var ev CalendarEvent
	rec := do(h, "POST", g+"/events", fx.rt.Token, map[string]any{"calendarId": cal.Id, "title": "Picnic", "start": "2026-12-24T12:00:00", "zone": "UTC", "changeId": "pe1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &ev)
	if rec.Code != 201 || ev.Id == "" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/polls", fx.rt.Token, map[string]any{"hostId": ev.Id, "question": "Where?", "options": []string{"Park", "Beach"}, "changeId": "pp1"}); rec.Code != 201 {
		t.Fatalf("an adult could not make a poll on an event: %d %s", rec.Code, rec.Body)
	}
	count := func(tok string) int {
		var list PollList
		_ = json.Unmarshal(do(h, "GET", g+"/polls?hostId="+ev.Id, tok, nil).Body.Bytes(), &list)
		return len(list.Polls)
	}
	if n := count(fx.ct.Token); n != 1 {
		t.Fatalf("the child should see the poll while the calendar is shared: %d", n)
	}
	rules := []map[string]any{{"member": "*", "level": "view"}, {"member": fx.mem["Casey"], "noAccess": true}}
	if rec := do(h, "PUT", g+"/calendars/"+cal.Id+"/sharing", fx.rt.Token, map[string]any{"rules": rules, "changeId": "ps1"}); rec.Code != 200 {
		t.Fatalf("sharing: %d %s", rec.Code, rec.Body)
	}
	if n := count(fx.ct.Token); n != 0 {
		t.Fatalf("a person who lost the calendar still reads its event's poll: %d", n)
	}
	if n := count(fx.rt.Token); n != 1 {
		t.Fatalf("the owner lost the poll: %d", n)
	}
}
