package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Ending a meeting: a default "Meeting from <date>" title; stars staged by whoever runs it; one
// Apply sends jobs, gives stars (from the TV too, and into the feed), keeps the vote's winner,
// and applying again does nothing more. Stars survive editing the meeting and read in the note;
// once given, only a parent takes them back.
func TestEndMeeting(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "meetings": true, "todos": true}, "setupDone": true})
	_, ms := e.status("GET", "/api/admin/members", "", nil)
	circle := ms["circles"].([]any)[0].(map[string]any)["id"].(string)
	_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": "Living room", "circleId": circle, "access": "display"})
	_, joined := e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
	tv := joined["token"].(string)

	in := map[string]any{"date": "2026-12-06", "slides": []map[string]any{
		{"title": "Jobs", "jobs": []map[string]string{{"text": "Rake leaves", "who": "Teen"}, {"text": "Wash the car"}}},
		{"title": "Saturday", "kind": "vote", "options": []string{"Park", "Pool"}},
		{"title": "Wins"},
	}}
	st, b := e.status("POST", "/api/meetings", f.mom, in)
	if st != 200 {
		t.Fatalf("create: %d %v", st, b)
	}
	m := b["meeting"].(map[string]any)
	if m["title"] != "Meeting from December 6, 2026" {
		t.Fatalf("default title: %v", m["title"])
	}
	id := m["id"].(string)
	// Stars: a child can't stage them; the TV and a parent can; 0 takes them back.
	if st, _ := e.status("POST", "/api/meetings/"+id+"/slides/2/stars", f.kid, map[string]any{"who": "Teen", "stars": 3}); st != 403 {
		t.Fatalf("a child staged stars: %d", st)
	}
	e.status("POST", "/api/meetings/"+id+"/slides/2/stars", tv, map[string]any{"who": "Teen", "stars": 3, "for": "the garden"})
	e.status("POST", "/api/meetings/"+id+"/slides/2/stars", f.mom, map[string]any{"who": "Kid", "stars": 2})
	e.status("POST", "/api/meetings/"+id+"/slides/2/stars", f.mom, map[string]any{"who": "Kid", "stars": 0})
	e.status("POST", "/api/meetings/"+id+"/slides/2/stars", f.mom, map[string]any{"who": "Kid", "stars": 1, "for": "tidying"})
	e.status("POST", "/api/meetings/"+id+"/slides/1/vote", f.teen, map[string]any{"option": 0})
	e.status("POST", "/api/meetings/"+id+"/slides/1/vote", f.kid, map[string]any{"option": 0})
	e.status("POST", "/api/meetings/"+id+"/slides/1/vote", f.dad, map[string]any{"option": 1})
	_, b = e.status("GET", "/api/meetings/"+id, f.mom, nil)
	p := b["pending"].(map[string]any)
	if len(p["jobs"].([]any)) != 1 || len(p["stars"].([]any)) != 2 || p["unassigned"].(float64) != 1 || p["votes"].([]any)[0].(map[string]any)["winner"] != "Park" {
		t.Fatalf("pending: %v", p)
	}
	// Editing the meeting keeps the stars staged during it.
	in["title"] = "Sunday meeting"
	if st, _ := e.status("PUT", "/api/meetings/"+id, f.mom, in); st != 200 {
		t.Fatal("save")
	}
	body, _ := os.ReadFile(filepath.Join(e.app.vault.dir, b["meeting"].(map[string]any)["file"].(string)))
	if !strings.Contains(string(body), "+ ⭐3 @Teen the garden") {
		t.Fatalf("stars in the note:\n%s", body)
	}
	teenBefore, kidBefore := memberByID(e.app, f.teenID).Stars, memberByID(e.app, f.kidID).Stars
	// Ended from the TV: jobs go, stars are given, the vote is kept.
	st, b = e.status("POST", "/api/meetings/"+id+"/end", tv, nil)
	if st != 200 || b["applied"].(map[string]any)["jobs"].(float64) != 1 || b["applied"].(map[string]any)["stars"].(float64) != 4 ||
		b["applied"].(map[string]any)["votes"].(float64) != 1 || b["meeting"].(map[string]any)["ended"] == nil {
		t.Fatalf("TV end: %d %v", st, b)
	}
	if memberByID(e.app, f.teenID).Stars != teenBefore+3 || memberByID(e.app, f.kidID).Stars != kidBefore+1 {
		t.Fatal("stars not given")
	}
	_, fd := e.status("GET", "/api/feed", f.mom, nil)
	if !strings.Contains(asJSON(fd), `"type":"stars"`) || !strings.Contains(asJSON(fd), "the garden") {
		t.Fatalf("stars not in the feed: %s", asJSON(fd))
	}
	// Given stars: the TV can't take them back; a parent can (2 of Teen's 3).
	if st, _ := e.status("POST", "/api/meetings/"+id+"/slides/2/stars", tv, map[string]any{"who": "Teen", "stars": 0}); st != 403 {
		t.Fatalf("the TV took given stars back: %d", st)
	}
	if st, _ := e.status("POST", "/api/meetings/"+id+"/slides/2/stars", f.mom, map[string]any{"who": "Teen", "stars": 1, "for": "the garden"}); st != 200 {
		t.Fatalf("parent change: %d", st)
	}
	if memberByID(e.app, f.teenID).Stars != teenBefore+1 {
		t.Fatalf("taken back: %d", memberByID(e.app, f.teenID).Stars-teenBefore)
	}
	_, fd = e.status("GET", "/api/feed", f.mom, nil)
	if !strings.Contains(asJSON(fd), `"level":-2`) {
		t.Fatalf("taking back not in the feed: %s", asJSON(fd))
	}
	teenBefore -= 2 // so the one star left given reads as +3 below, as before
	_, b = e.status("POST", "/api/meetings/"+id+"/end", f.mom, nil)
	a := b["applied"].(map[string]any)
	if a["stars"].(float64)+a["jobs"].(float64)+a["votes"].(float64) != 0 || memberByID(e.app, f.teenID).Stars != teenBefore+3 {
		t.Fatalf("applied twice: %v", a)
	}
	got := b["meeting"].(map[string]any)["slides"].([]any)[1].(map[string]any)["notes"].([]any)
	if len(got) != 1 || got[0] != "Decided: Park" {
		t.Fatalf("the vote's decision: %v", got)
	}
	// One "From family meetings" item for the rake job.
	n := 0
	for _, l := range e.app.lists.all(e.app.store.Members()) {
		if l.Title == "From family meetings" {
			for _, it := range l.Items {
				if it.Text == "Rake leaves" {
					n++
				}
			}
		}
	}
	if n != 1 {
		t.Fatalf("rake leaves on the list %d times", n)
	}
}

// Steward ends a meeting as the person asking: a child is refused, a parent applies it.
func TestStewardEndMeeting(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "meetings": true, "todos": true}, "setupDone": true})
	_, b := e.status("POST", "/api/meetings", f.mom, map[string]any{"slides": []map[string]any{{"title": "Jobs", "jobs": []map[string]string{{"text": "Sweep", "who": "Teen"}}}}})
	id := b["meeting"].(map[string]any)["id"].(string)
	kid, mom := memberByID(e.app, f.kidID), memberByID(e.app, f.momID)
	if r, _ := e.app.runCall(kid, "end_meeting", `{"id":"`+id+`"}`); !strings.Contains(asJSON(r), "error") {
		got := asJSON(r)
		t.Fatalf("a child ended it: %s", got)
	}
	if r, _ := e.app.runCall(mom, "end_meeting", `{"id":"`+id+`"}`); !strings.Contains(asJSON(r), `"jobs":1`) {
		got := asJSON(r)
		t.Fatalf("mom: %s", got)
	}
}
