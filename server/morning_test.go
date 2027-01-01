package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func newMorningFamily(t *testing.T) *snoozeFamily {
	f := newSnoozeFamily(t)
	f.modules(map[string]bool{"todos": true, "chores": true, "calendar": true, "meals": true})
	return f
}

// todayAt is a time today.
func todayAt(clock string) time.Time { return morningTime(clock, time.Now()) }

func (f *snoozeFamily) says(token string) string {
	return f.ok("GET", "/api/morning", token, nil)["today"].(string)
}

func (f *snoozeFamily) textFor(id string, now time.Time) string {
	m, _ := f.e.app.store.MemberByID(id)
	return f.e.app.morningText(m, now)
}

func (f *snoozeFamily) mornings(id string) (out []string) {
	evs, _ := f.e.app.store.EventsFor(id, 0)
	for _, e := range evs {
		if e.Type == EventMorning {
			out = append(out, e.Note)
		}
	}
	return out
}

// Everyone's has their own day in it, and nothing they couldn't see or that's someone else's.
func TestMorningSaysYourOwnDay(t *testing.T) {
	f := newMorningFamily(t)
	day := func(n int) string { return time.Now().AddDate(0, 0, n).Format(dayLayout) }
	if s := f.says(f.mom); s != "" {
		t.Errorf("an empty day: %q", s)
	}
	event := func(token, title, start string, more map[string]any) {
		if more == nil {
			more = map[string]any{}
		}
		more["title"], more["start"] = title, start
		f.ok("POST", "/api/events", token, more)
	}
	event(f.mom, "Swimming", day(0)+"T16:00", nil)
	event(f.mom, "Breakfast club", day(0)+"T06:00", nil) // over by the time it's sent
	event(f.mom, "Holiday", day(0), map[string]any{"allDay": true})
	event(f.mom, "Yesterday", day(-1), map[string]any{"allDay": true})
	event(f.mom, "Tomorrow", day(1)+"T09:00", nil)
	event(f.mom, "Dentist", day(0)+"T10:00", map[string]any{"who": []string{f.teenID}})
	event(f.dad, "Surprise party", day(0)+"T12:00", map[string]any{"personal": true})
	chore := func(title, due string, who ...string) string {
		return f.ok("POST", "/api/chores", f.mom, map[string]any{"title": title, "due": due, "who": who})["id"].(string)
	}
	chore("Bins", day(-1), f.teenID)
	chore("Dishes", day(0))
	chore("Feed the cat", day(0), f.kidID)
	chore("Mow", day(1), f.teenID)
	done := chore("Hoover", day(0), f.teenID)
	f.ok("POST", "/api/chores/"+done+"/done", f.teen, nil)
	list := func(token, title string, who []string, items ...map[string]any) {
		id := f.ok("POST", "/api/lists", token, map[string]any{"title": title, "kind": "list", "who": who})["id"].(string)
		for _, it := range items {
			f.ok("POST", "/api/lists/"+id+"/items", token, it)
		}
	}
	list(f.mom, "House", nil, map[string]any{"text": "Post the letter", "due": day(0)}, map[string]any{"text": "Milk"},
		map[string]any{"text": "Dad's form", "due": day(0), "who": f.dadID}, map[string]any{"text": "Later", "due": day(2)})
	list(f.dad, "Dad's", []string{f.dadID}, map[string]any{"text": "Buy a present", "due": day(-2)})
	list(f.mom, "Mom's", []string{f.momID}, map[string]any{"text": "Talk to Teen", "due": day(0), "who": f.teenID}) // a list Teen can't see
	f.ok("PUT", "/api/meals/"+isoWeek(time.Now()), f.mom, map[string]any{"date": day(0), "meal": "Dinner", "dish": "Tacos"})

	seven := todayAt("07:00")
	for _, c := range []struct{ who, id, want string }{
		{"Mom", f.momID, "Calendar: Holiday, 4:00pm Swimming\nChores: Dishes\nTo do: Post the letter\nDinner: Tacos"},
		{"Dad", f.dadID, "Calendar: Holiday, 12:00pm Surprise party, 4:00pm Swimming\nChores: Dishes\nTo do: Post the letter, Dad's form, Buy a present (overdue)\nDinner: Tacos"},
		{"Teen", f.teenID, "Calendar: Holiday, 10:00am Dentist, 4:00pm Swimming\nChores: Bins (overdue), Dishes\nTo do: Post the letter\nDinner: Tacos"},
	} {
		if got := f.textFor(c.id, seven); sortedItems(got) != sortedItems(c.want) {
			t.Errorf("%s:\n%s\nwant\n%s", c.who, got, c.want)
		}
	}
	// A younger child isn't told about chores for "everyone" that they can't see.
	if got := f.textFor(f.kidID, seven); !strings.Contains(got, "Feed the cat") || strings.Contains(got, "Dishes") || strings.Contains(got, "Dentist") || strings.Contains(got, "party") {
		t.Errorf("Kid: %s", got)
	}
	// A calendar I've hidden stays out, and so do things I may not see and modules that are off.
	f.ok("PUT", "/api/me/calendars", f.mom, map[string]any{"id": "family", "shown": false})
	if got := f.textFor(f.momID, seven); strings.Contains(got, "Calendar") {
		t.Errorf("hidden calendar: %s", got)
	}
	s := f.e.app.store
	s.mu.Lock()
	s.d.Members[f.teenID].Overrides = map[string]string{"calendar/view": "deny", "chores/view": "deny", "todos/view": "deny", "meals/view": "deny"}
	s.mu.Unlock()
	if got := f.textFor(f.teenID, seven); got != "" {
		t.Errorf("Teen may see none of it: %s", got)
	}
	for _, id := range []string{"chores", "todos", "meals", "calendar"} {
		f.modules(map[string]bool{id: false})
	}
	if got := f.textFor(f.dadID, seven); got != "" {
		t.Errorf("all off: %s", got)
	}
}

// sortedItems: the order within a line is the notes', which doesn't matter here (the calendar's does).
func sortedItems(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if label, items, _ := strings.Cut(l, ": "); label != "Calendar" {
			parts := strings.Split(items, ", ")
			slices.Sort(parts)
			lines[i] = label + ": " + strings.Join(parts, ", ")
		}
	}
	return strings.Join(lines, "\n")
}

// It comes once, at the time each person chose, and only to them.
func TestMorningComesOnceAtYourTime(t *testing.T) {
	f := newMorningFamily(t)
	f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Dishes"})
	a, s := f.e.app, f.e.app.store
	yesterday := todayAt("12:00").AddDate(0, 0, -1)
	_ = s.setMorning(f.momID, "07:30", yesterday)
	_ = s.setMorning(f.teenID, "09:00", yesterday)
	_ = s.setMorning(f.kidID, "07:30", yesterday) // nothing for them today
	tomorrow := func(clock string) time.Time { return todayAt(clock).AddDate(0, 0, 1) }
	for _, c := range []struct {
		clock     string
		mom, teen int
	}{{"07:29", 0, 0}, {"07:30", 1, 0}, {"07:31", 1, 0}, {"09:05", 1, 1}, {"09:30", 1, 1}, {"23:00", 1, 1}} {
		a.sendMornings(tomorrow(c.clock))
		if m, n := len(f.mornings(f.momID)), len(f.mornings(f.teenID)); m != c.mom || n != c.teen {
			t.Errorf("by %s: Mom %d, Teen %d", c.clock, m, n)
		}
	}
	if len(f.mornings(f.kidID)) != 0 || len(f.mornings(f.dadID)) != 0 {
		t.Error("sent to someone with nothing today, or who hasn't asked")
	}
	a.sendMornings(tomorrow("07:30").AddDate(0, 0, 1))
	if n := len(f.mornings(f.momID)); n != 2 {
		t.Errorf("the day after: %d", n)
	}
	// The server was off at the time, for too long: not sent in the afternoon.
	a.sendMornings(tomorrow("14:00").AddDate(0, 0, 2))
	if n := len(f.mornings(f.momID)); n != 2 {
		t.Errorf("hours late: %d", n)
	}
	// Nobody else's: it isn't in the family feed.
	for _, e := range s.Timeline(f.dadID, 0, tomorrow("23:59").AddDate(0, 0, 9).UnixMilli()) {
		if e.Type == EventMorning {
			t.Error("it's in the feed")
		}
	}
}

func TestMorningTimeIsYours(t *testing.T) {
	f := newMorningFamily(t)
	f.ok("POST", "/api/chores", f.mom, map[string]any{"title": "Dishes"})
	if out := f.ok("GET", "/api/morning", f.teen, nil); out["time"] != "" {
		t.Errorf("on before they chose: %v", out)
	}
	if out := f.ok("PUT", "/api/morning", f.teen, map[string]any{"time": "06:45"}); out["time"] != "06:45" || out["today"] != "Chores: Dishes" {
		t.Errorf("%v", out)
	}
	if out := f.ok("GET", "/api/morning", f.mom, nil); out["time"] != "" {
		t.Errorf("Mom has Teen's time: %v", out)
	}
	for _, bad := range []string{"7", "25:00", "07:30pm"} {
		if st, _ := f.e.status("PUT", "/api/morning", f.teen, map[string]any{"time": bad}); st != 400 {
			t.Errorf("%q: %d", bad, st)
		}
	}
	// Choosing a time that's gone today doesn't send one now; switching it off stops it.
	s := f.e.app.store
	_ = s.setMorning(f.teenID, "07:00", todayAt("07:20"))
	f.e.app.sendMornings(todayAt("07:21"))
	_ = s.setMorning(f.teenID, "", todayAt("07:22"))
	f.e.app.sendMornings(todayAt("07:00").AddDate(0, 0, 1))
	if n := len(f.mornings(f.teenID)); n != 0 {
		t.Errorf("%d sent", n)
	}
	// The console's admin password isn't a person.
	f.e.cookie = f.owner
	if st, _ := f.e.status("GET", "/api/morning", "", nil); st != 403 {
		t.Errorf("admin password: %d", st)
	}
}
