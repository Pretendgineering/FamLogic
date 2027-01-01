package main

import (
	"fmt"
	"testing"
	"time"
)

// A friend of a made-up family: what they see, and that what's for "everyone" isn't for them.
// (What every route answers them is in testdata/access.)
func TestFriend(t *testing.T) {
	t.Parallel()
	f := newChatFamily(t)
	allModulesOn(t, f.e)
	e, s := f.e, f.e.app
	inv, err := s.store.CreateInvite("Fern", "", time.Hour, AccessFriend)
	if err != nil {
		t.Fatal(err)
	}
	m, fern, err := s.store.Join(inv.Code, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if m.access() != AccessFriend || presetOf(m) != PresetFriend || m.inFamily() || isAdult(m) {
		t.Fatalf("joined as %s, %s", m.access(), presetOf(m))
	}
	_, start := e.do("GET", "/api/members?since=-1", fern, nil)
	heard := func() map[string]int {
		_, got := e.do("GET", fmt.Sprintf("/api/members?since=%d", int64(start["cursor"].(float64))), fern, nil)
		n := map[string]int{}
		for _, ev := range got["events"].([]any) {
			n[ev.(map[string]any)["type"].(string)]++
		}
		return n
	}

	// Things for everyone: none of it reaches them.
	day := time.Now().Format("2006-01-02")
	e.do("POST", "/api/board", f.mom, map[string]any{"text": "Bins tonight", "notify": true})
	e.do("POST", "/api/chores", f.mom, map[string]any{"title": "Sweep", "who": []string{m.ID}, "every": "day"})
	e.do("POST", "/api/chat/family/messages", f.mom, map[string]any{"text": "Dinner"})
	e.do("POST", "/api/checkin", f.mom, map[string]any{"note": "here"})
	if got := heard(); got[EventBoard]+got[EventChore]+got[EventChat] > 0 || got[EventCheckIn] != 1 {
		t.Errorf("heard %v", got)
	}
	// An SOS does.
	e.do("POST", "/api/sos", f.mom, map[string]any{})
	if got := heard(); got[EventSOS] != 1 {
		t.Errorf("no SOS: %v", got)
	}

	// Chat: only what they're added to, and reading only.
	_, list := e.do("GET", "/api/chat", fern, nil)
	if len(list["conversations"].([]any)) != 0 {
		t.Errorf("chats: %v", list)
	}
	_, group := e.do("POST", "/api/chat/groups", f.mom, map[string]any{"name": "Trip", "members": []string{m.ID, f.dadID}})
	path := "/api/chat/" + group["id"].(string) + "/messages"
	e.do("POST", path, f.mom, map[string]any{"text": "Saturday?"})
	if st, got := e.status("GET", path, fern, nil); st != 200 || len(got["messages"].([]any)) != 1 || got["canPost"] != false {
		t.Errorf("their group: %d %v", st, got)
	}
	if st, _ := e.status("POST", path, fern, map[string]any{"text": "yes"}); st != 403 {
		t.Errorf("posted: %d", st)
	}
	if got := heard(); got[EventChat] != 1 {
		t.Errorf("their chat's alert: %v", got)
	}

	// The calendar, but not what's tagged for others.
	e.do("POST", "/api/events", f.mom, map[string]any{"title": "Picnic", "start": day + "T10:00", "end": day + "T11:00"})
	e.do("POST", "/api/events", f.mom, map[string]any{"title": "Doctor", "start": day + "T12:00", "end": day + "T13:00", "who": []string{f.momID, f.dadID}})
	_, cal := e.do("GET", "/api/events", fern, nil)
	titles := ""
	for _, ev := range cal["events"].([]any) {
		titles += ev.(map[string]any)["title"].(string) + " "
	}
	if titles != "Picnic " {
		t.Errorf("calendar: %q", titles)
	}

	// Where people are, not where they've been; and their own sharing is theirs to pause.
	if st, _ := e.status("GET", "/api/members/"+f.momID+"/trail", fern, nil); st != 403 {
		t.Errorf("Mom's trail: %d", st)
	}
	if st, _ := e.status("PATCH", "/api/me", fern, map[string]any{"paused": true}); st >= 300 {
		t.Errorf("pausing: %d", st)
	}

	// Their app is told the same.
	_, mine := e.do("GET", "/api/members", fern, nil)
	kid := mine["settings"].(map[string]any)["kid"].(map[string]any)
	mods, feats := kid["modules"].(map[string]any), kid["features"].(map[string]any)
	for id, l := range mods {
		if on := id == "thereabouts" || id == "chat" || id == "calendar"; on != (l != LevelOff) {
			t.Errorf("app told %s is %v", id, l)
		}
	}
	for id, on := range feats {
		if on != (id == "pause") {
			t.Errorf("app told %s is %v", id, on)
		}
	}

	// An admin lets them reply.
	if _, err := s.store.SetExceptions(m.ID, map[string]string{"chat/send": OverrideAllow}, false); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.status("POST", path, fern, map[string]any{"text": "yes"}); st != 200 {
		t.Errorf("allowed to reply, but %d", st)
	}
}

// A grown-up whose module was taken away stops getting its alerts.
func TestAlertsFollowExceptions(t *testing.T) {
	m := &Member{ID: "ash", Role: RoleParent, Exceptions: map[string]string{"chores/view": OverrideDeny}}
	m.syncPolicy()
	if hearsOf(m, EventChoreDone) || !hearsOf(m, EventBoard) || !hearsOf(m, EventSOS) || !hearsOf(m, EventCheckIn) {
		t.Error("wrong alerts")
	}
}
