package api

import (
	"encoding/json"
	"github.com/pretendgineering/famlogic/server/internal/safefetch"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestCalendarFeedsAndDownloadsAPI(t *testing.T) {
	fx := newCalFx(t)
	h, g := fx.h, fx.g
	var cal Calendar
	_ = json.Unmarshal(do(h, "POST", g+"/calendars", fx.rt.Token, map[string]any{"name": "Robin", "changeId": "c1"}).Body.Bytes(), &cal)
	var e CalendarEvent
	_ = json.Unmarshal(do(h, "POST", g+"/events", fx.rt.Token, map[string]any{"calendarId": cal.Id, "title": "Dentist", "start": "2026-12-28T10:00:00", "zone": "UTC", "changeId": "e1"}).Body.Bytes(), &e)

	rec := do(h, "GET", g+"/events/"+e.Id+"/ics", fx.rt.Token, nil)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/calendar; charset=utf-8" || !strings.Contains(rec.Body.String(), "SUMMARY:Dentist") {
		t.Fatalf("download: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/events/"+e.Id+"/ics", fx.jt.Token, nil); rec.Code != 404 {
		t.Fatalf("someone else downloaded a private event: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/calendars/"+cal.Id+"/ics", fx.jt.Token, nil); rec.Code != 404 {
		t.Fatalf("someone else downloaded a private calendar: %d", rec.Code)
	}

	var made CalendarFeedCreated
	rec = do(h, "POST", g+"/calendar/feeds", fx.rt.Token, map[string]any{"name": "Phone"})
	_ = json.Unmarshal(rec.Body.Bytes(), &made)
	if rec.Code != 201 || !strings.HasPrefix(made.Path, "/v1/feeds/calendar/cf_") {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/calendar/feeds", fx.rt.Token, map[string]any{"name": ""}); rec.Code != 400 {
		t.Fatalf("unnamed feed: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/calendar/feeds", fx.jt.Token, map[string]any{"name": "x", "calendarId": cal.Id}); rec.Code != 404 {
		t.Fatalf("a feed of someone else's private calendar: %d", rec.Code)
	}
	// The secret is the credential: no sign-in, and it reads as Robin.
	rec = do(h, "GET", made.Path, "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "SUMMARY:Dentist") {
		t.Fatalf("fetch: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", "/v1/feeds/calendar/cf_wrong", "", nil); rec.Code != 404 {
		t.Fatalf("wrong secret: %d", rec.Code)
	}
	var list CalendarFeedList
	rec = do(h, "GET", g+"/calendar/feeds", fx.rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Feeds) != 1 || list.Feeds[0].LastUsedAt == nil || strings.Contains(rec.Body.String(), "cf_") {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", g+"/calendar/feeds/"+list.Feeds[0].Id, fx.jt.Token, nil); rec.Code != 404 {
		t.Fatalf("someone else revoked it: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/calendar/feeds/"+list.Feeds[0].Id, fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("revoke: %d", rec.Code)
	}
	if rec := do(h, "GET", made.Path, "", nil); rec.Code != 404 {
		t.Fatalf("a revoked feed still answers: %d", rec.Code)
	}
}

func TestFollowOutsideCalendarAPI(t *testing.T) {
	fx := newCalFx(t)
	h, g := fx.h, fx.g
	ics := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:o1@town\r\nSUMMARY:Market\r\nDTSTART;VALUE=DATE:20261230\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(ics)) }))
	defer srv.Close()
	fx.cal.Fetch = &safefetch.Fetcher{AllowPrivate: true}

	var made FollowedCalendar
	rec := do(h, "POST", g+"/calendar/sources", fx.rt.Token, map[string]any{"name": "Town", "url": srv.URL + "/t.ics", "changeId": "f1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &made)
	if rec.Code != 201 || !made.Calendar.ReadOnly || made.Calendar.Source != "ics" || made.Source.Events != 1 || made.Source.Url == nil {
		t.Fatalf("follow: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/calendar/sources", fx.rt.Token, map[string]any{"name": "Bad", "url": "file:///etc/passwd", "changeId": "f2"}); rec.Code != 400 {
		t.Fatalf("bad scheme: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/calendars/"+made.Calendar.Id+"/source", fx.jt.Token, nil); rec.Code != 404 {
		t.Fatalf("a stranger saw it: %d", rec.Code)
	}
	rec = do(h, "POST", g+"/calendars/"+made.Calendar.Id+"/source", fx.rt.Token, nil)
	if rec.Code != 200 {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", g+"/calendars/"+made.Calendar.Id, fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("unfollow: %d %s", rec.Code, rec.Body.String())
	}
}

func TestCalendarRidesAPI(t *testing.T) {
	fx := newCalFx(t)
	h, g := fx.h, fx.g
	var cal Calendar
	_ = json.Unmarshal(do(h, "POST", g+"/calendars", fx.rt.Token, map[string]any{"name": "Robin", "changeId": "c1"}).Body.Bytes(), &cal)
	var e CalendarEvent
	_ = json.Unmarshal(do(h, "POST", g+"/events", fx.rt.Token, map[string]any{"calendarId": cal.Id, "title": "Soccer", "start": "2026-12-28T16:00:00", "zone": "UTC", "changeId": "e1"}).Body.Bytes(), &e)
	do(h, "PUT", g+"/events/"+e.Id+"/invites", fx.rt.Token, map[string]any{"invites": []map[string]any{{"member": fx.mem["Jules"]}}})
	rides := g + "/events/" + e.Id + "/rides"
	if rec := do(h, "PUT", rides, fx.ct.Token, map[string]any{"leg": "pickup", "action": "offer"}); rec.Code != 404 {
		t.Fatalf("a stranger offered: %d", rec.Code)
	}
	var r CalendarRide
	rec := do(h, "PUT", rides, fx.jt.Token, map[string]any{"leg": "pickup", "action": "offer"})
	_ = json.Unmarshal(rec.Body.Bytes(), &r)
	if rec.Code != 200 || r.Driver != fx.mem["Jules"] {
		t.Fatalf("offer: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", rides, fx.rt.Token, map[string]any{"leg": "pickup", "action": "offer"}); rec.Code != 400 {
		t.Fatalf("second offer: %d", rec.Code)
	}
	if rec := do(h, "PUT", rides, fx.rt.Token, map[string]any{"leg": "dropoff", "action": "ask", "member": fx.mem["Jules"]}); rec.Code != 200 {
		t.Fatalf("ask: %d %s", rec.Code, rec.Body.String())
	}
	var w CalendarRideList
	rec = do(h, "GET", g+"/calendar/rides/waiting", fx.jt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &w)
	if rec.Code != 200 || len(w.Rides) != 1 || w.Rides[0].Leg != "dropoff" {
		t.Fatalf("waiting: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", rides, fx.jt.Token, map[string]any{"leg": "dropoff", "action": "accept"}); rec.Code != 200 {
		t.Fatalf("accept: %d", rec.Code)
	}
	var all CalendarRides
	rec = do(h, "GET", rides, fx.rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &all)
	if rec.Code != 200 || len(all.Rides) != 2 || len(all.Log) != 3 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", rides, "", nil); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
}

func TestCalendarHintsAPI(t *testing.T) {
	fx := newCalFx(t)
	h, g := fx.h, fx.g
	var cal Calendar
	_ = json.Unmarshal(do(h, "POST", g+"/calendars", fx.rt.Token, map[string]any{"name": "Robin", "changeId": "c1"}).Body.Bytes(), &cal)
	var e CalendarEvent
	_ = json.Unmarshal(do(h, "POST", g+"/events", fx.rt.Token, map[string]any{"calendarId": cal.Id, "title": "Soccer", "start": "2026-12-28T16:00:00", "zone": "UTC", "changeId": "e1"}).Body.Bytes(), &e)
	do(h, "PUT", g+"/events/"+e.Id+"/rides", fx.rt.Token, map[string]any{"leg": "pickup", "action": "offer"})
	var out CalendarHints
	rec := do(h, "GET", g+"/calendar/hints?from=2026-12-28T00:00:00Z&to=2026-12-29T00:00:00Z", fx.rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 200 || len(out.Hints) != 1 || out.Hints[0].Kind != "ride_open" || out.Hints[0].Leg == nil || *out.Hints[0].Leg != "dropoff" {
		t.Fatalf("hints: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/calendar/hints?from=2026-12-28T00:00:00Z", fx.rt.Token, nil); rec.Code != 400 {
		t.Fatalf("no end: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/calendar/hints?from=2026-01-01T00:00:00Z&to=2026-12-29T00:00:00Z", fx.rt.Token, nil); rec.Code != 400 {
		t.Fatalf("too long: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/calendar/hints?from=2026-12-28T00:00:00Z&to=2026-12-29T00:00:00Z", "", nil); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
}

func TestCalendarRsvpByAPI(t *testing.T) {
	fx := newCalFx(t)
	h, g := fx.h, fx.g
	var cal Calendar
	_ = json.Unmarshal(do(h, "POST", g+"/calendars", fx.rt.Token, map[string]any{"name": "Robin", "changeId": "c1"}).Body.Bytes(), &cal)
	var e CalendarEvent
	_ = json.Unmarshal(do(h, "POST", g+"/events", fx.rt.Token, map[string]any{"calendarId": cal.Id, "title": "Party", "start": "2099-12-28T15:00:00", "zone": "UTC", "changeId": "e1"}).Body.Bytes(), &e)
	do(h, "PUT", g+"/events/"+e.Id+"/invites", fx.rt.Token, map[string]any{"invites": []map[string]any{{"member": fx.mem["Jules"]}}})
	p := g + "/events/" + e.Id + "/rsvp-by"
	if rec := do(h, "PUT", p, fx.jt.Token, map[string]any{"dueAt": "2099-12-20T00:00:00Z"}); rec.Code != 403 {
		t.Fatalf("an invitee set it: %d", rec.Code)
	}
	if rec := do(h, "PUT", p, fx.rt.Token, map[string]any{"dueAt": "2099-12-30T00:00:00Z"}); rec.Code != 400 {
		t.Fatalf("after the event: %d", rec.Code)
	}
	if rec := do(h, "PUT", p, fx.rt.Token, map[string]any{"dueAt": "2099-12-20T00:00:00Z"}); rec.Code != 200 {
		t.Fatalf("set: %d %s", rec.Code, rec.Body.String())
	}
	var by CalendarRsvpBy
	rec := do(h, "GET", p, fx.jt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &by)
	if rec.Code != 200 || by.DueAt == nil {
		t.Fatalf("get: %d %s", rec.Code, rec.Body.String())
	}
	var inv CalendarInvitationList
	_ = json.Unmarshal(do(h, "GET", g+"/calendar/invitations", fx.jt.Token, nil).Body.Bytes(), &inv)
	if len(inv.Invitations) != 1 || inv.Invitations[0].RsvpBy == nil {
		t.Fatalf("invitation lacks the deadline: %+v", inv)
	}
	if rec := do(h, "PUT", p, fx.rt.Token, map[string]any{}); rec.Code != 200 {
		t.Fatalf("clear: %d", rec.Code)
	}
	if rec := do(h, "GET", p, "", nil); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
}

func TestCalendarLeaveByAPI(t *testing.T) {
	fx := newCalFx(t)
	h, g := fx.h, fx.g
	var cal Calendar
	_ = json.Unmarshal(do(h, "POST", g+"/calendars", fx.rt.Token, map[string]any{"name": "Robin", "changeId": "c1"}).Body.Bytes(), &cal)
	var e CalendarEvent
	_ = json.Unmarshal(do(h, "POST", g+"/events", fx.rt.Token, map[string]any{"calendarId": cal.Id, "title": "Dentist", "start": "2099-12-28T15:00:00", "zone": "UTC", "changeId": "e1"}).Body.Bytes(), &e)
	do(h, "PUT", g+"/events/"+e.Id+"/invites", fx.rt.Token, map[string]any{"invites": []map[string]any{{"member": fx.mem["Jules"]}}})
	p := g + "/events/" + e.Id + "/leave-by"
	if rec := do(h, "PUT", p, fx.jt.Token, map[string]any{"travelMinutes": 20}); rec.Code != 403 {
		t.Fatalf("an invitee set it: %d", rec.Code)
	}
	for _, bad := range []map[string]any{{}, {"travelMinutes": 0}, {"travelMinutes": 9999}, {"savedTripId": "nope"}} {
		if rec := do(h, "PUT", p, fx.rt.Token, bad); rec.Code != 400 {
			t.Fatalf("%v: %d %s", bad, rec.Code, rec.Body.String())
		}
	}
	var got CalendarLeaveBy
	rec := do(h, "PUT", p, fx.rt.Token, map[string]any{"travelMinutes": 20})
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != 200 || got.TravelMinutes == nil || *got.TravelMinutes != 20 || *got.PrepMinutes != 10 || *got.BufferMinutes != 5 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	got = CalendarLeaveBy{}
	rec = do(h, "GET", p, fx.jt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if rec.Code != 200 || got.TravelMinutes == nil || *got.TravelMinutes != 20 {
		t.Fatalf("an invitee should read it: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", p, fx.ct.Token, nil); rec.Code != 404 {
		t.Fatalf("someone who cannot read the event: %d", rec.Code)
	}
	if rec := do(h, "DELETE", p, fx.jt.Token, nil); rec.Code != 403 {
		t.Fatalf("an invitee cleared it: %d", rec.Code)
	}
	if rec := do(h, "DELETE", p, fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("clear: %d", rec.Code)
	}
	got = CalendarLeaveBy{}
	_ = json.Unmarshal(do(h, "GET", p, fx.rt.Token, nil).Body.Bytes(), &got)
	if got.TravelMinutes != nil {
		t.Fatal("still set")
	}
}

func TestCalendarProposalsAPI(t *testing.T) {
	fx := newCalFx(t)
	h, g := fx.h, fx.g
	var cal Calendar
	_ = json.Unmarshal(do(h, "POST", g+"/calendars", fx.rt.Token, map[string]any{"name": "Robin", "changeId": "c1"}).Body.Bytes(), &cal)
	var e CalendarEvent
	_ = json.Unmarshal(do(h, "POST", g+"/events", fx.rt.Token, map[string]any{"calendarId": cal.Id, "title": "Party", "start": "2099-12-28T15:00:00", "end": "2099-12-28T16:00:00", "zone": "UTC", "changeId": "e1"}).Body.Bytes(), &e)
	do(h, "PUT", g+"/events/"+e.Id+"/invites", fx.rt.Token, map[string]any{"invites": []map[string]any{{"member": fx.mem["Jules"]}}})
	p := g + "/events/" + e.Id + "/proposals"
	if rec := do(h, "POST", p, fx.jt.Token, map[string]any{"start": "2099-12-28T17:00:00"}); rec.Code != 403 {
		t.Fatalf("an invitee proposed: %d", rec.Code)
	}
	if rec := do(h, "POST", p, fx.rt.Token, map[string]any{"start": "soon"}); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	var pr CalendarProposal
	rec := do(h, "POST", p, fx.rt.Token, map[string]any{"start": "2099-12-28T17:00:00", "end": "2099-12-28T18:00:00"})
	_ = json.Unmarshal(rec.Body.Bytes(), &pr)
	if rec.Code != 201 || pr.Id == "" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/proposals/"+pr.Id+"/vote", fx.jt.Token, map[string]any{"vote": "yes"}); rec.Code != 204 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/proposals/"+pr.Id+"/vote", fx.ct.Token, map[string]any{"vote": "yes"}); rec.Code == 204 {
		t.Fatalf("someone not invited voted")
	}
	var list CalendarProposalList
	_ = json.Unmarshal(do(h, "GET", p, fx.rt.Token, nil).Body.Bytes(), &list)
	if len(list.Proposals) != 1 || list.Proposals[0].YesCount != 1 || list.Proposals[0].Votes == nil {
		t.Fatalf("%+v", list)
	}
	list = CalendarProposalList{}
	_ = json.Unmarshal(do(h, "GET", p, fx.jt.Token, nil).Body.Bytes(), &list)
	if len(list.Proposals) != 1 || list.Proposals[0].Votes != nil || list.Proposals[0].MyVote == nil {
		t.Fatalf("an invitee sees the tally and own answer only: %+v", list)
	}
	rec = do(h, "POST", g+"/proposals/"+pr.Id+"/apply", fx.rt.Token, map[string]any{"baseRevision": e.Revision, "changeId": "ap1"})
	var moved CalendarEvent
	_ = json.Unmarshal(rec.Body.Bytes(), &moved)
	if rec.Code != 200 || moved.Start != "2099-12-28T17:00:00" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", g+"/proposals/"+pr.Id, fx.rt.Token, nil); rec.Code != 404 {
		t.Fatalf("a closed proposal: %d", rec.Code)
	}
}
