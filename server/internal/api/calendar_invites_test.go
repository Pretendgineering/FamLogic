package api

import (
	"encoding/json"
	"testing"
)

func TestCalendarInvitesAPI(t *testing.T) {
	fx := newCalFx(t)
	h, g := fx.h, fx.g
	var cal Calendar
	_ = json.Unmarshal(do(h, "POST", g+"/calendars", fx.rt.Token, map[string]any{"name": "Robin", "changeId": "c1"}).Body.Bytes(), &cal)
	var e CalendarEvent
	rec := do(h, "POST", g+"/events", fx.rt.Token, map[string]any{"calendarId": cal.Id, "title": "Party", "start": "2026-12-28T15:00:00", "zone": "UTC", "changeId": "e1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	if rec.Code != 201 {
		t.Fatalf("event: %d", rec.Code)
	}
	invites := g + "/events/" + e.Id + "/invites"
	if rec := do(h, "GET", g+"/events/"+e.Id, fx.jt.Token, nil); rec.Code != 404 {
		t.Fatalf("before inviting: %d", rec.Code)
	}
	put := map[string]any{"invites": []map[string]any{{"member": fx.mem["Jules"], "required": true}}}
	if rec := do(h, "PUT", invites, fx.jt.Token, put); rec.Code != 404 {
		t.Fatalf("a stranger changed the list: %d", rec.Code)
	}
	rec = do(h, "PUT", invites, fx.rt.Token, put)
	var list CalendarInviteList
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Invites) != 1 || list.Invites[0].Response != "awaiting" || !list.Invites[0].Required {
		t.Fatalf("invite: %d %s", rec.Code, rec.Body.String())
	}
	var pending CalendarInvitationList
	rec = do(h, "GET", g+"/calendar/invitations", fx.jt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &pending)
	if rec.Code != 200 || len(pending.Invitations) != 1 || pending.Invitations[0].Title != "Party" {
		t.Fatalf("invitations: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/events/"+e.Id+"/rsvp", fx.jt.Token, map[string]any{"response": "attending", "guests": 1}); rec.Code != 204 {
		t.Fatalf("rsvp: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/events/"+e.Id+"/rsvp", fx.jt.Token, map[string]any{"response": "attending", "guests": 99}); rec.Code != 400 {
		t.Fatalf("too many guests: %d", rec.Code)
	}
	if rec := do(h, "PUT", g+"/events/"+e.Id+"/rsvp", fx.ct.Token, map[string]any{"response": "attending"}); rec.Code != 404 {
		t.Fatalf("uninvited answer: %d", rec.Code)
	}
	rec = do(h, "GET", invites, fx.rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || list.Invites[0].Response != "attending" || list.Invites[0].Guests != 1 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
}

func TestCalendarRemindersAPI(t *testing.T) {
	fx := newCalFx(t)
	h, g := fx.h, fx.g
	var cal Calendar
	_ = json.Unmarshal(do(h, "POST", g+"/calendars", fx.rt.Token, map[string]any{"name": "Robin", "changeId": "c1"}).Body.Bytes(), &cal)
	mk := func(rem []int, id string) (CalendarEvent, int) {
		var e CalendarEvent
		rec := do(h, "POST", g+"/events", fx.rt.Token, map[string]any{"calendarId": cal.Id, "title": "Walk", "start": "2026-12-28T10:00:00", "zone": "UTC", "reminders": rem, "changeId": id})
		_ = json.Unmarshal(rec.Body.Bytes(), &e)
		return e, rec.Code
	}
	e, code := mk([]int{60, 0}, "e1")
	if code != 201 || len(e.Reminders) != 2 {
		t.Fatalf("%d %+v", code, e.Reminders)
	}
	if _, code := mk([]int{5, 5}, "e2"); code != 400 {
		t.Fatalf("duplicate reminders: %d", code)
	}
	var plain CalendarEvent
	rec := do(h, "POST", g+"/events", fx.rt.Token, map[string]any{"calendarId": cal.Id, "title": "Plain", "start": "2026-12-28T10:00:00", "zone": "UTC", "changeId": "e3"})
	_ = json.Unmarshal(rec.Body.Bytes(), &plain)
	if rec.Code != 201 || plain.Reminders == nil || len(plain.Reminders) != 0 {
		t.Fatalf("no reminders is an empty list: %d %s", rec.Code, rec.Body.String())
	}
	edit := map[string]any{"scope": "series", "baseRevision": e.Revision, "changeId": "x1", "reminders": []int{15}}
	if rec := do(h, "PATCH", g+"/events/"+e.Id, fx.rt.Token, edit); rec.Code != 200 {
		t.Fatalf("edit: %d %s", rec.Code, rec.Body.String())
	}
	var got CalendarEvent
	_ = json.Unmarshal(do(h, "GET", g+"/events/"+e.Id, fx.rt.Token, nil).Body.Bytes(), &got)
	if len(got.Reminders) != 1 || got.Reminders[0] != 15 {
		t.Fatalf("%+v", got.Reminders)
	}
}
