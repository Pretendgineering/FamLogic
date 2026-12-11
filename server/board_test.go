package main

import (
	"net/http"
	"testing"
	"time"
)

// Bulletin Board: grown-ups post to the family or a group, each person it's for is told (not
// the poster), children and the TV only read, a group's post stays in the group, the TV shows
// the family's, posts come down and go back up, and the old sticky note becomes the first post.
func TestBulletinBoard(t *testing.T) {
	f := newDeleteFamily(t) // Mom, Dad (grown-ups), Kid, Teen (children), Gran (an admin)
	e := f.e
	// Made-up family: a group with Mom and the Kid only.
	e.cookie = f.owner
	_, g := e.do("POST", "/api/admin/circles", "", map[string]string{"name": "Swim team"})
	swim := g["id"].(string)
	for _, id := range []string{f.momID, f.kidID} {
		e.status("PUT", "/api/admin/circles/"+swim+"/members/"+id, "", nil)
	}
	// A family display, joined like the TV is.
	_, inv := e.do("POST", "/api/admin/invites", "", map[string]string{"name": "Kitchen TV", "access": "display"})
	e.cookie = nil
	_, tvOut := e.do("POST", "/api/join", "", map[string]string{"code": inv["code"].(string), "name": "Kitchen TV"})
	tv := tvOut["token"].(string)

	cursor := func(tok string) string {
		_, out := e.do("GET", "/api/members?since=0", tok, nil)
		return itoa(int64(out["cursor"].(float64)))
	}
	told := func(tok, since, text string) bool {
		_, out := e.do("GET", "/api/members?since="+since, tok, nil)
		for _, ev := range out["events"].([]any) {
			if m := ev.(map[string]any); m["type"] == EventBoard && m["note"] == text {
				return true
			}
		}
		return false
	}
	seen := func(tok, text string) bool {
		_, out := e.status("GET", "/api/board", tok, nil)
		for _, p := range out["posts"].([]any) {
			if p.(map[string]any)["text"] == text {
				return true
			}
		}
		return false
	}

	// The old sticky note is there before the board: it becomes the first post.
	if st, _ := e.status("PUT", "/api/fridge", f.dad, map[string]any{"text": "Pizza in the fridge"}); st != 200 {
		t.Fatalf("old note: %d", st)
	}
	if !seen(f.kid, "Pizza in the fridge") {
		t.Fatal("the note should be on the board")
	}

	// Children and the TV can't post; the answer says so.
	for _, tok := range []string{f.kid, f.teen, tv} {
		if st, _ := e.status("POST", "/api/board", tok, map[string]any{"text": "Hi"}); st != http.StatusForbidden {
			t.Fatalf("a child or the TV posting: %d", st)
		}
	}
	_, kidView := e.status("GET", "/api/board", f.kid, nil)
	if kidView["canPost"] != false || kidView["groups"] != nil {
		t.Fatalf("kid's board: %v", kidView)
	}

	// Mom posts to the family: everyone else is told, Mom isn't; the TV shows it.
	kc, mc, dc := cursor(f.kid), cursor(f.mom), cursor(f.dad)
	st, post := e.status("POST", "/api/board", f.mom, map[string]any{"text": "Dentist moved to Friday"})
	if st != http.StatusCreated || post["notify"] != true {
		t.Fatalf("post: %d %v", st, post)
	}
	if !told(f.kid, kc, "Dentist moved to Friday") || !told(f.dad, dc, "Dentist moved to Friday") || told(f.mom, mc, "Dentist moved to Friday") {
		t.Fatal("who was told about the family post")
	}
	if !seen(tv, "Dentist moved to Friday") {
		t.Fatal("the TV should show a family post")
	}

	// Dad isn't in the swim group, so he can't post to it (a group can be another family or
	// friends: being a grown-up here is no way in), nor read its board on its own.
	if st, _ := e.status("POST", "/api/board", f.dad, map[string]any{"text": "Not mine to say", "circle": swim}); st != http.StatusBadRequest {
		t.Fatalf("posting to a group you're not in: %d", st)
	}
	if st, _ := e.status("GET", "/api/board?board="+swim, f.dad, nil); st != http.StatusNotFound {
		t.Fatalf("a group board you're not in: %d", st)
	}
	_, dadBoard := e.status("GET", "/api/board", f.dad, nil)
	for _, g := range dadBoard["groups"].([]any) {
		if g.(map[string]any)["id"] == swim {
			t.Fatal("a group you're not in offered to post to")
		}
	}
	// Mom posts to the swim group (she's in it): the Kid sees it and is told; the Teen, the TV
	// and Gran's usual view don't.
	kc, tc := cursor(f.kid), cursor(f.teen)
	if st, _ := e.status("POST", "/api/board", f.mom, map[string]any{"text": "No practice tonight", "circle": swim}); st != http.StatusCreated {
		t.Fatalf("group post: %d", st)
	}
	// The swim group's own board (a tile set to it) has just that post; the family's has the dentist.
	_, swimBoard := e.status("GET", "/api/board?board="+swim, f.kid, nil)
	if ps := swimBoard["posts"].([]any); len(ps) != 1 || ps[0].(map[string]any)["text"] != "No practice tonight" || swimBoard["board"].(map[string]any)["id"] != swim {
		t.Fatalf("the swim board: %v", swimBoard)
	}
	_, famBoard := e.status("GET", "/api/board?board=family", f.kid, nil)
	for _, p := range famBoard["posts"].([]any) {
		if p.(map[string]any)["text"] == "No practice tonight" {
			t.Fatal("a group post on the family's board")
		}
	}
	if !seen(f.kid, "No practice tonight") || !seen(f.mom, "No practice tonight") || !told(f.kid, kc, "No practice tonight") {
		t.Fatal("the group should see and be told")
	}
	if seen(f.teen, "No practice tonight") || told(f.teen, tc, "No practice tonight") || seen(tv, "No practice tonight") {
		t.Fatal("outside the group: no post, no notification, not on the TV")
	}
	// The TV's own board page: the family post, not the group's.
	_, tvBoard := e.status("GET", "/api/display/board", tv, nil)
	onTV := ""
	if bl, ok := tvBoard["bulletin"].(map[string]any); ok {
		for _, p := range bl["posts"].([]any) {
			onTV += p.(map[string]any)["text"].(string) + "|"
		}
	}
	if onTV != "Dentist moved to Friday|Pizza in the fridge|" {
		t.Fatalf("the TV's board shows: %q", onTV)
	}
	if seen(f.dad, "No practice tonight") {
		t.Fatal("someone outside the group sees its post")
	}
	// A quiet post: nobody's told.
	kc = cursor(f.kid)
	e.status("POST", "/api/board", f.mom, map[string]any{"text": "Bake sale Saturday", "notify": false})
	if !seen(f.kid, "Bake sale Saturday") || told(f.kid, kc, "Bake sale Saturday") {
		t.Fatal("a quiet post is seen but not announced")
	}
	// A group that isn't there, an empty post and an overlong one are refused.
	for _, body := range []map[string]any{{"text": "x", "circle": "nope"}, {"text": "  "}, {"text": string(make([]byte, 501))}} {
		if st, _ := e.status("POST", "/api/board", f.mom, body); st != http.StatusBadRequest {
			t.Fatalf("bad post %v: %d", body, st)
		}
	}

	// Taking down: Dad can't take down Mom's post; the Kid can't; Gran needs Admin Mode.
	id := post["id"].(string)
	if st, _ := e.status("DELETE", "/api/board/"+id, f.dad, nil); st != http.StatusForbidden {
		t.Fatalf("Dad taking down Mom's post: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/board/"+id, f.kid, nil); st != http.StatusForbidden {
		t.Fatalf("Kid taking down a post: %d", st)
	}
	if st, got := e.status("DELETE", "/api/board/"+id, f.gran, nil); st != http.StatusForbidden || got["error"] == nil {
		t.Fatalf("Gran without Admin Mode: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/board/"+id+"?adminMode=1", f.gran, nil); st != 200 {
		t.Fatalf("Gran in Admin Mode: %d", st)
	}
	if seen(f.kid, "Dentist moved to Friday") {
		t.Fatal("a post taken down should be gone")
	}
	// Its poster sees it under taken down and can put it back; the Kid can't see that list.
	_, momView := e.status("GET", "/api/board", f.mom, nil)
	if len(momView["taken"].([]any)) != 1 {
		t.Fatalf("Mom's taken-down posts: %v", momView["taken"])
	}
	if _, kv := e.status("GET", "/api/board", f.kid, nil); len(kv["taken"].([]any)) != 0 {
		t.Fatal("the kid shouldn't see what was taken down")
	}
	if st, _ := e.status("POST", "/api/board/"+id+"/restore", f.mom, nil); st != 200 || !seen(f.kid, "Dentist moved to Friday") {
		t.Fatalf("restore: %d", st)
	}
	// A group post is "not found" to someone outside the group, even by id.
	_, mv := e.status("GET", "/api/board", f.mom, nil)
	groupID := ""
	for _, p := range mv["posts"].([]any) {
		if m := p.(map[string]any); m["text"] == "No practice tonight" {
			groupID = m["id"].(string)
		}
	}
	if st, _ := e.status("DELETE", "/api/board/"+groupID, f.teen, nil); st != http.StatusNotFound {
		t.Fatalf("outside the group, by id: %d", st)
	}

	// Older apps' sticky note: the newest family post.
	if _, n := e.status("GET", "/api/fridge", f.kid, nil); n["text"] != "Bake sale Saturday" {
		t.Fatalf("the old note shows the newest family post: %v", n)
	}
}

// Posts taken down over 30 days ago are dropped; newer ones stay.
func TestBoardKeepsTakenDown30Days(t *testing.T) {
	f := newDeleteFamily(t)
	s := f.e.app.store
	old := BoardPost{ID: "b1", Text: "old", By: f.momID, Time: 1, Taken: 1}
	recent := BoardPost{ID: "b2", Text: "recent", By: f.momID, Time: 2, Taken: time.Now().UnixMilli() - 1000}
	s.mu.Lock()
	s.d.Board = []BoardPost{old, recent}
	s.boardTidyLocked()
	got := len(s.d.Board)
	s.mu.Unlock()
	if got != 1 {
		t.Fatalf("kept %d", got)
	}
}
