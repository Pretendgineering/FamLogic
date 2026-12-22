package api

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/board"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/polls"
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
