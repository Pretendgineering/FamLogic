package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Personal events: seen by who made them and who's tagged in them (admins too: no special view).
// standard account's. Everywhere: the list, by id, edits and deletes, the TV, Steward, its notes,
// and CalDAV (where each person has their own calendar beside the family's).
func TestPersonalEvents(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "calendar": true, "display": true}, "setupDone": true})
	_, ms := e.status("GET", "/api/admin/members", "", nil)
	circle := ms["circles"].([]any)[0].(map[string]any)["id"].(string)
	_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": "Living room", "circleId": circle, "access": "display"})
	e.cookie = nil
	_, joined := e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
	tv := joined["token"].(string)
	if _, err := e.app.store.SetKidSettings(f.teenID, "", map[string]string{"calendar": LevelAdd}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.app.store.SetAccess(f.momID, AccessAdmin, true); err != nil {
		t.Fatal(err)
	}
	add := func(tok, title string, who []string) string {
		st, b := e.status("POST", "/api/events", tok, map[string]any{"title": title, "start": "2026-12-10T10:00", "personal": true, "who": who})
		if st != 200 || b["personal"] != true {
			t.Fatalf("%s: %d %v", title, st, b)
		}
		return b["id"].(string)
	}
	dadDentist := add(f.dad, "Dad dentist", nil)
	teenParty := add(f.teen, "Teen party", nil)
	add(f.mom, "Mom spa", nil)
	recital := add(f.teen, "Teen recital", []string{f.momID})
	e.status("POST", "/api/events", f.mom, map[string]any{"title": "Family picnic", "start": "2026-12-10T12:00"})

	titles := func(tok string) string {
		_, b := e.status("GET", fmt.Sprintf("/api/events?from=%d&to=%d", time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local).UnixMilli(), time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local).UnixMilli()), tok, nil)
		var out []string
		for _, x := range b["events"].([]any) {
			out = append(out, x.(map[string]any)["title"].(string))
		}
		return strings.Join(out, ",")
	}
	for _, c := range []struct {
		who, tok string
		see      []string
		not      []string
	}{
		{"Dad", f.dad, []string{"Dad dentist", "Family picnic"}, []string{"Teen", "Mom spa"}},
		{"Mom (admin)", f.mom, []string{"Mom spa", "Teen recital", "Family picnic"}, []string{"Dad dentist", "Teen party"}},
		{"Teen", f.teen, []string{"Teen party", "Teen recital"}, []string{"Dad", "Mom"}},
		{"Kid", f.kid, []string{"Family picnic"}, []string{"Dad", "Mom", "Teen"}},
		{"the TV", tv, []string{"Family picnic"}, []string{"Dad", "Mom", "Teen"}},
	} {
		got := titles(c.tok)
		for _, s := range c.see {
			if !strings.Contains(got, s) {
				t.Errorf("%s should see %s: %s", c.who, s, got)
			}
		}
		for _, s := range c.not {
			if strings.Contains(got, s) {
				t.Errorf("%s shouldn't see %s: %s", c.who, s, got)
			}
		}
	}
	// Not by id either, nor changed or deleted.
	for _, try := range []struct{ m, p string }{{"GET", ""}, {"PATCH", ""}, {"DELETE", ""}} {
		var body any
		if try.m == "PATCH" {
			body = map[string]any{"title": "x"}
		}
		if st, _ := e.status(try.m, "/api/events/"+teenParty, f.mom, body); st != 404 {
			t.Errorf("Mom %s the teen's party: %d", try.m, st)
		}
	}
	// Shared with Mom: she may change it, but only the teen moves it to the family's calendar.
	if st, _ := e.status("PATCH", "/api/events/"+recital, f.mom, map[string]any{"where": "School hall"}); st != 200 {
		t.Fatalf("Mom edits the shared recital: %d", st)
	}
	if st, _ := e.status("PATCH", "/api/events/"+recital, f.mom, map[string]any{"personal": false}); st != 403 {
		t.Fatalf("Mom moved the teen's event to the family's: %d", st)
	}
	// An admin is a person like anyone else: another admin's personal events stay theirs too.
	e.app.store.SetAccess(f.dadID, AccessAdmin, true)
	if got := titles(f.dad); strings.Contains(got, "Mom spa") || strings.Contains(got, "Teen party") || !strings.Contains(got, "Dad dentist") {
		t.Fatalf("Dad as an admin: %s", got)
	}
	e.app.store.SetAccess(f.dadID, AccessParent, true)

	// Steward, for Mom: the teen's party isn't found, nor its note read.
	mom, _ := e.app.store.MemberByID(f.momID)
	if r, _ := e.app.runCall(mom, "edit_event", `{"find":"party","title":"x"}`); !strings.Contains(asJSON(r), "no event") {
		got := asJSON(r)
		t.Fatalf("Steward found the party: %s", got)
	}
	ev, _ := e.app.cal.event(teenParty, e.app.store.Members())
	if r := asJSON(stewardTool("read_note")(e.app, mom, map[string]any{"path": "Calendar/" + ev.File})); !strings.Contains(r, "personal event") {
		t.Fatalf("Steward read the party's note: %s", r)
	}
	if r, _ := e.app.runCall(mom, "add_event", `{"title":"Mom massage","start":"2026-12-11T09:00","personal":true}`); !strings.Contains(asJSON(r), `"personal":true`) {
		got := asJSON(r)
		t.Fatalf("Steward personal event: %s", got)
	}

	// CalDAV: Dad's family calendar has no personal events; his own has his dentist only.
	dad, _ := e.app.store.MemberByID(f.dadID)
	b := &davBackend{s: e.app}
	ctx := context.WithValue(context.Background(), davUserKey{}, dad)
	list := func(p string) string {
		objs, _ := b.ListCalendarObjects(ctx, p, nil)
		var out []string
		for _, o := range objs {
			s, _ := o.Data.Children[0].Props.Text("SUMMARY")
			out = append(out, s)
		}
		return strings.Join(out, ",")
	}
	if got := list(b.calPath(ctx)); strings.Contains(got, "dentist") || !strings.Contains(got, "picnic") {
		t.Fatalf("Dad's family calendar: %s", got)
	}
	if got := list(b.personalPath(ctx)); got != "Dad dentist" {
		t.Fatalf("Dad's own calendar: %s", got)
	}
	// His phone can't overwrite the teen's party by its UID; a new event in his own is personal.
	members := e.app.store.Members()
	party := ev
	party.Title = "Hijacked"
	if _, err := b.PutCalendarObject(ctx, b.calPath(ctx)+"x.ics", e.app.cal.toICS(party, members), nil); err == nil {
		t.Fatal("Dad's phone overwrote the teen's party")
	}
	if got, _ := e.app.cal.event(teenParty, members); got.Title != "Teen party" {
		t.Fatalf("changed: %s", got.Title)
	}
	if _, err := b.PutCalendarObject(ctx, b.personalPath(ctx)+"gym.ics", e.app.cal.toICS(CalEvent{UID: "gym@phone", Title: "Gym", Start: "2026-12-12T07:00"}, members), nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.app.cal.event("gym@phone", members); !got.Personal || got.By != f.dadID {
		t.Fatalf("gym: %+v", got)
	}
	_ = dadDentist

	// The evening wrap-up goes to everyone: only family events.
	e.status("POST", "/api/events", f.dad, map[string]any{"title": "Secret gift shopping", "start": "2026-12-15T10:00", "personal": true})
	e.status("POST", "/api/events", f.mom, map[string]any{"title": "Bin day", "start": "2026-12-15T07:00"})
	if got := e.app.wrapUpText(time.Date(2026, 12, 14, 20, 0, 0, 0, time.Local)); strings.Contains(got, "Secret") || !strings.Contains(got, "Bin day") {
		t.Fatalf("wrap-up: %s", got)
	}
}
