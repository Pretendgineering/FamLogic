package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type snoozeFamily struct {
	*chatFamily
	t *testing.T
}

func newSnoozeFamily(t *testing.T) *snoozeFamily {
	f := &snoozeFamily{newChatFamily(t), t}
	f.modules(map[string]bool{"thereabouts": true, "todos": true, "chores": true})
	return f
}

func (f *snoozeFamily) modules(on map[string]bool) {
	f.t.Helper()
	f.e.cookie = f.owner
	if st, out := f.e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": on, "setupDone": true}); st != 200 {
		f.t.Fatalf("modules: %d %v", st, out)
	}
	f.e.cookie = nil
}

func (f *snoozeFamily) ok(method, path, token string, body any) map[string]any {
	f.t.Helper()
	st, out := f.e.status(method, path, token, body)
	if st >= 300 {
		f.t.Fatalf("%s %s: %d %v", method, path, st, out)
	}
	return out
}

// latest is the newest alert of a type someone has.
func (f *snoozeFamily) latest(member, typ string) Event {
	f.t.Helper()
	evs, _ := f.e.app.store.EventsFor(member, 0)
	for i := len(evs) - 1; i >= 0; i-- {
		if evs[i].Type == typ {
			return evs[i]
		}
	}
	f.t.Fatalf("no %s alert", typ)
	return Event{}
}

func (f *snoozeFamily) snooze(token string, e Event, until string) (int, map[string]any) {
	return f.e.status("POST", fmt.Sprintf("/api/alerts/%d/snooze", e.ID), token, map[string]string{"until": until})
}

// wake lets an hour pass and says what came back to member.
func (f *snoozeFamily) wake(member string) []Event {
	_, cursor := f.e.app.store.EventsFor(member, -1)
	f.e.app.wakeSnoozed(time.Now().Add(61 * time.Minute))
	evs, _ := f.e.app.store.EventsFor(member, cursor)
	return evs
}

func TestSnoozeBringsAnAlertBack(t *testing.T) {
	f := newSnoozeFamily(t)
	c := f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Feed the fish", "who": []string{f.teenID}})
	e := f.latest(f.teenID, EventChore)
	before := time.Now()
	st, out := f.snooze(f.teen, e, "hour")
	if at, _ := out["at"].(float64); st != 200 || int64(at) < before.Add(time.Hour).UnixMilli()-1 {
		t.Fatalf("%d %v", st, out)
	}
	f.snooze(f.teen, e, "hour") // on their other device too: still comes back once
	_, cursor := f.e.app.store.EventsFor(f.teenID, -1)
	f.e.app.wakeSnoozed(time.Now().Add(59 * time.Minute))
	if evs, _ := f.e.app.store.EventsFor(f.teenID, cursor); len(evs) != 0 {
		t.Fatalf("too soon: %v", evs)
	}
	// It survives a restart of the server.
	again, err := OpenStore(f.e.dataFile())
	if err != nil || len(again.d.Snoozed) != 1 {
		t.Fatalf("not kept: %v %v", again.d.Snoozed, err)
	}
	_, momBefore := f.e.app.store.EventsFor(f.momID, -1)
	got := f.wake(f.teenID)
	if len(got) != 1 || got[0].Title != "Feed the fish" || got[0].Note != c["id"] || got[0].ID <= e.ID || got[0].Time < before.UnixMilli() {
		t.Fatalf("came back as %+v", got)
	}
	if evs, _ := f.e.app.store.EventsFor(f.momID, momBefore); len(evs) != 0 {
		t.Fatalf("Mom heard it too: %v", evs)
	}
	if got := f.wake(f.teenID); len(got) != 0 {
		t.Fatalf("twice: %v", got)
	}
}

// Nobody can put off someone else's alert, and some can't be put off at all.
func TestSnoozeIsForYourOwnThingsToDo(t *testing.T) {
	f := newSnoozeFamily(t)
	f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Feed the fish", "who": []string{f.teenID}})
	e := f.latest(f.teenID, EventChore)
	if st, _ := f.snooze(f.dad, e, "hour"); st != 404 {
		t.Errorf("Dad put off Teen's alert: %d", st)
	}
	if st, _ := f.snooze("", e, "hour"); st != 401 {
		t.Errorf("signed out: %d", st)
	}
	if st, _ := f.snooze(f.teen, e, "next year"); st != 400 {
		t.Errorf("next year: %d", st)
	}
	f.ok("POST", "/api/sos", f.teen, map[string]any{})
	if st, _ := f.snooze(f.mom, f.latest(f.momID, EventSOS), "hour"); st != 404 {
		t.Errorf("an SOS: %d", st)
	}
	s := f.e.app.store
	s.ChoreEvents([]string{f.momID}, Event{Type: EventCheckinMissed, MemberID: f.kidID})
	if st, _ := f.snooze(f.mom, f.latest(f.momID, EventCheckinMissed), "hour"); st != 400 {
		t.Errorf("a missed check-in: %d", st)
	}
	if len(s.d.Snoozed) != 0 {
		t.Errorf("kept: %v", s.d.Snoozed)
	}
}

// Dealt with in the meantime, or its module switched off: it stays away.
func TestSnoozedAlertsThatAreDoneStayAway(t *testing.T) {
	f := newSnoozeFamily(t)
	s := f.e.app.store
	off := func(e Event, member, token, what string, deal func()) {
		t.Helper()
		if st, out := f.snooze(token, e, "hour"); st != 200 {
			t.Fatalf("%s: %d %v", what, st, out)
		}
		deal()
		if got := f.wake(member); len(got) != 0 {
			t.Errorf("%s: came back: %+v", what, got)
		}
	}
	chore := func(body map[string]any) (string, Event) {
		t.Helper()
		id := f.ok("POST", "/api/chores", f.mom, body)["id"].(string)
		return id, f.latest(f.teenID, EventChore)
	}
	id, e := chore(map[string]any{"title": "Once", "who": []string{f.teenID}})
	off(e, f.teenID, f.teen, "done", func() { f.ok("POST", "/api/chores/"+id+"/done", f.teen, nil) })
	id, e = chore(map[string]any{"title": "Daily", "who": []string{f.teenID}, "every": "day"})
	off(e, f.teenID, f.teen, "done today", func() { f.ok("POST", "/api/chores/"+id+"/done", f.teen, nil) })
	id, e = chore(map[string]any{"title": "Moved", "who": []string{f.teenID}})
	off(e, f.teenID, f.teen, "given to someone else", func() { f.ok("PATCH", "/api/chores/"+id, f.mom, map[string]any{"who": []string{f.dadID}}) })
	id, e = chore(map[string]any{"title": "Gone", "who": []string{f.teenID}})
	off(e, f.teenID, f.teen, "retired", func() { f.ok("DELETE", "/api/chores/"+id, f.mom, nil) })

	f.ok("POST", "/api/board", f.mom, map[string]any{"text": "Bring a plate on Friday"})
	e = f.latest(f.dadID, EventBoard)
	off(e, f.dadID, f.dad, "taken down", func() {
		s.mu.Lock()
		s.d.Board[len(s.d.Board)-1].Taken, s.d.Board[0].Taken = 1, 1
		s.mu.Unlock()
	})

	s.mu.Lock()
	s.d.RewardAsks = append(s.d.RewardAsks, RewardAsk{ID: "ask1", Status: "asked"})
	s.d.Barters = append(s.d.Barters, &Barter{ID: "trade1", Status: "offered"})
	s.mu.Unlock()
	s.ChoreEvents([]string{f.momID}, Event{Type: EventReward, Kind: "asked", Note: "ask1"})
	off(f.latest(f.momID, EventReward), f.momID, f.mom, "answered", func() { s.mu.Lock(); s.d.RewardAsks[0].Status = "declined"; s.mu.Unlock() })
	s.ChoreEvents([]string{f.teenID}, Event{Type: EventChore, Kind: "barter", Note: "trade1"})
	off(f.latest(f.teenID, EventChore), f.teenID, f.teen, "trade declined", func() { s.mu.Lock(); s.d.Barters[0].Status = "declined"; s.mu.Unlock() })

	_, e = chore(map[string]any{"title": "Still to do", "who": []string{f.teenID}})
	off(e, f.teenID, f.teen, "Chores off", func() { f.modules(map[string]bool{"chores": false}) })
	f.modules(map[string]bool{"chores": true})
	s.mu.Lock()
	s.d.Barters[0].Status = "offered"
	s.mu.Unlock()
	s.ChoreEvents([]string{f.teenID}, Event{Type: EventChore, Kind: "barter", Note: "trade1"})
	off(f.latest(f.teenID, EventChore), f.teenID, f.teen, "a trade, Chores off", func() { f.modules(map[string]bool{"chores": false}) })
	f.modules(map[string]bool{"chores": true})
	trades := 0
	evs, _ := s.EventsFor(f.teenID, 0)
	for _, e := range evs {
		if e.Kind == "barter" {
			trades++
		}
	}
	if trades != 2 { // the two sent above
		t.Errorf("%d trade alerts: one was sent while Chores was off", trades)
	}
	if got := f.wake(f.teenID); len(got) != 0 {
		t.Errorf("came back late, when Chores was on again: %v", got)
	}
}

// A reminder from a chore or to-do at a place knows whether that's done.
func TestSnoozedPlaceReminders(t *testing.T) {
	f := newSnoozeFamily(t)
	list := f.ok("POST", "/api/lists", f.mom, map[string]any{"title": "Errands", "kind": "todos"})["id"].(string)
	add := func(text string) string {
		items := f.ok("POST", "/api/lists/"+list+"/items", f.mom, map[string]any{"text": text, "fence": "Main Street"})["items"].([]any)
		for _, it := range items {
			if it.(map[string]any)["text"] == text {
				return it.(map[string]any)["id"].(string)
			}
		}
		t.Fatal("not added")
		return ""
	}
	arrive := func() Event {
		f.e.app.fenceTasks(f.momID, "p1", "Main Street", false)
		return f.latest(f.momID, EventReminder)
	}
	item := "/api/lists/" + list + "/items/"

	id := add("Dry cleaning")
	if st, _ := f.snooze(f.mom, arrive(), "hour"); st != 200 {
		t.Fatal(st)
	}
	// Edited, so it has a new id, but it's still to do.
	f.ok("PATCH", item+id, f.mom, map[string]any{"due": "2031-01-02"})
	if got := f.wake(f.momID); len(got) != 1 || got[0].Note != "Dry cleaning" {
		t.Errorf("still to do: %v", got)
	}

	id = add("Stamps")
	if st, _ := f.snooze(f.mom, arrive(), "hour"); st != 200 {
		t.Fatal(st)
	}
	f.ok("POST", item+id, f.mom, map[string]any{"done": true})
	if got := f.wake(f.momID); len(got) != 0 {
		t.Errorf("ticked off: %v", got)
	}

	c := f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Library books", "fence": "Main Street", "who": []string{f.momID}})["id"].(string)
	if st, _ := f.snooze(f.mom, arrive(), "hour"); st != 200 {
		t.Fatal(st)
	}
	f.ok("POST", "/api/chores/"+c+"/done", f.mom, nil)
	if got := f.wake(f.momID); len(got) != 0 {
		t.Errorf("chore done: %v", got)
	}

	// A plain reminder has nothing to check.
	f.e.app.store.SendReminder(f.momID, "p1", "Say hello", "", false)
	f.snooze(f.mom, f.latest(f.momID, EventReminder), "hour")
	if got := f.wake(f.momID); len(got) != 1 {
		t.Errorf("plain: %v", got)
	}
}

func TestSnoozeUntil(t *testing.T) {
	for _, c := range []struct{ now, want string }{
		{"2027-01-31 21:30", "2027-02-01 08:00"},
		{"2027-02-01 07:00", "2027-02-02 08:00"},
		{"2027-02-01 04:00", "2027-02-02 08:00"},
		{"2027-02-01 01:15", "2027-02-01 08:00"}, // up late: this morning
	} {
		now, _ := time.ParseInLocation("2006-01-02 15:04", c.now, time.Local)
		if at, ok := snoozeUntil("tomorrow", now); !ok || at.Format("2006-01-02 15:04") != c.want {
			t.Errorf("at %s: %s, want %s", c.now, at, c.want)
		}
	}
}

// The app offers the buttons for exactly the alerts the server lets you put off.
func TestTheAppSnoozesTheSameAlerts(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "android", "app", "src", "main", "java", "io", "github", "pretendgineering", "famlogic", "Snooze.kt"))
	if err != nil {
		t.Skip("only the server's here")
	}
	for _, e := range []Event{{Type: EventReminder}, {Type: EventAskParent}, {Type: EventPlacePrompt}, {Type: EventBoard},
		{Type: EventChore, Kind: "new"}, {Type: EventChore, Kind: "due"}, {Type: EventChore, Kind: "barter"}, {Type: EventReward, Kind: "asked"}} {
		if !snoozable(e) {
			t.Errorf("%s %s can't be put off", e.Type, e.Kind)
		}
		if !strings.Contains(string(b), `"`+e.Type+`"`) {
			t.Errorf("the app has no buttons on %s", e.Type)
		}
	}
	for _, e := range []Event{{Type: EventSOS}, {Type: EventChore, Kind: "done"}, {Type: EventReward, Kind: "approved"}, {Type: EventCheckinMissed}, {Type: "notice"}, {Type: EventChat}} {
		if snoozable(e) {
			t.Errorf("%s %s can be put off", e.Type, e.Kind)
		}
	}
}
