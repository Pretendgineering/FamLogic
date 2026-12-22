package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func dav(h http.Handler, method, path, user, secret, body string, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if user != "" {
		r.SetBasicAuth(user, secret)
	}
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

const davBody = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:w1-phone\r\nSUMMARY:Swim\r\nDTSTART;TZID=Europe/London:20261230T170000\r\nDTEND;TZID=Europe/London:20261230T180000\r\nCATEGORIES:Sport\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func TestAppPasswordsAPI(t *testing.T) {
	fx := newCalFx(t)
	h := fx.h
	if rec := do(h, "POST", "/v1/app-passwords", "", map[string]string{"name": "x"}); rec.Code != 401 {
		t.Fatalf("%d", rec.Code)
	}
	var made AppPasswordCreated
	rec := do(h, "POST", "/v1/app-passwords", fx.rt.Token, map[string]string{"name": "Phone calendar"})
	_ = json.Unmarshal(rec.Body.Bytes(), &made)
	if rec.Code != 201 || !strings.HasPrefix(made.Secret, "ap_") || made.Username != "Robin" || made.DavPath != "/dav/" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/v1/app-passwords", fx.rt.Token, map[string]string{"name": " "}); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	var list AppPasswordList
	rec = do(h, "GET", "/v1/app-passwords", fx.rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.AppPasswords) != 1 || strings.Contains(rec.Body.String(), made.Secret) {
		t.Fatalf("%s", rec.Body)
	}
	if rec := do(h, "DELETE", "/v1/app-passwords/"+made.AppPassword.Id, fx.jt.Token, nil); rec.Code != 404 {
		t.Fatalf("someone else stopped it: %d", rec.Code)
	}
	if rec := do(h, "DELETE", "/v1/app-passwords/"+made.AppPassword.Id, fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
}

func TestCalDAVEndToEnd(t *testing.T) {
	fx := newCalFx(t)
	h, g := fx.h, fx.g
	var made AppPasswordCreated
	_ = json.Unmarshal(do(h, "POST", "/v1/app-passwords", fx.rt.Token, map[string]string{"name": "Phone"}).Body.Bytes(), &made)
	var other AppPasswordCreated
	_ = json.Unmarshal(do(h, "POST", "/v1/app-passwords", fx.jt.Token, map[string]string{"name": "Phone"}).Body.Bytes(), &other)
	var cal Calendar
	_ = json.Unmarshal(do(h, "POST", g+"/calendars", fx.rt.Token, map[string]any{"name": "Robin", "changeId": "c1"}).Body.Bytes(), &cal)

	// Sign-in: nothing without it, nothing with the main password or a wrong one.
	if rec := dav(h, "PROPFIND", "/dav/", "", "", "", nil); rec.Code != 401 || rec.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("%d", rec.Code)
	}
	for _, c := range [][2]string{{"Robin", pw}, {"Robin", made.Secret + "x"}, {"Jules", made.Secret}} {
		if rec := dav(h, "PROPFIND", "/dav/", c[0], c[1], "", nil); rec.Code != 401 {
			t.Fatalf("%v: %d", c, rec.Code)
		}
	}
	// An app password is not a way into the rest of the API.
	if rec := do(h, "GET", "/v1/me", made.Secret, nil); rec.Code != 401 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := dav(h, "GET", "/.well-known/caldav", "", "", "", nil); rec.Code != 301 || rec.Header().Get("Location") != "/dav/" {
		t.Fatalf("%d %s", rec.Code, rec.Header().Get("Location"))
	}
	rec := dav(h, "PROPFIND", "/dav/", "Robin", made.Secret, `<propfind xmlns="DAV:"><prop><current-user-principal/></prop></propfind>`, map[string]string{"Depth": "0"})
	if rec.Code != 207 || !strings.Contains(rec.Body.String(), "/dav/Robin/") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// Someone else's tree is not theirs.
	if rec := dav(h, "PROPFIND", "/dav/Jules/calendars/", "Robin", made.Secret, "", nil); rec.Code != 403 {
		t.Fatalf("%d", rec.Code)
	}
	// Discovery: the home lists the calendar, with its colour and rights.
	rec = dav(h, "PROPFIND", "/dav/Robin/calendars/", "Robin", made.Secret, `<propfind xmlns="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:CS="http://calendarserver.org/ns/"><prop><displayname/><resourcetype/><CS:getctag/><current-user-privilege-set/></prop></propfind>`, nil)
	body := rec.Body.String()
	if rec.Code != 207 || !strings.Contains(body, "/dav/Robin/calendars/"+cal.Id+"/") || !strings.Contains(body, "<D:displayname>Robin</D:displayname>") || !strings.Contains(body, "<C:calendar/>") || !strings.Contains(body, "getctag") {
		t.Fatalf("%d %s", rec.Code, body)
	}
	// Jules cannot see Robin's private calendar through his own tree.
	rec = dav(h, "PROPFIND", "/dav/Jules/calendars/", "Jules", other.Secret, "", nil)
	if strings.Contains(rec.Body.String(), cal.Id) {
		t.Fatalf("a private calendar was listed: %s", rec.Body)
	}
	if rec := dav(h, "GET", "/dav/Jules/calendars/"+cal.Id+"/w1-phone.ics", "Jules", other.Secret, "", nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := dav(h, "PUT", "/dav/Jules/calendars/"+cal.Id+"/w1-phone.ics", "Jules", other.Secret, davBody, nil); rec.Code != 404 {
		t.Fatalf("wrote into someone else's calendar: %d", rec.Code)
	}

	// Write, read back, list, change, delete.
	ev := "/dav/Robin/calendars/" + cal.Id + "/w1-phone.ics"
	rec = dav(h, "PUT", ev, "Robin", made.Secret, davBody, map[string]string{"If-None-Match": "*"})
	etag := rec.Header().Get("ETag")
	if rec.Code != 201 || etag == "" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := dav(h, "PUT", ev, "Robin", made.Secret, davBody, map[string]string{"If-None-Match": "*"}); rec.Code != 412 {
		t.Fatalf("%d", rec.Code)
	}
	rec = dav(h, "GET", ev, "Robin", made.Secret, "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "CATEGORIES:Sport") || rec.Header().Get("ETag") != etag || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/calendar") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// It is the same event the app shows.
	rec = do(h, "GET", g+"/calendar/occurrences?from=2026-12-29T00:00:00Z&to=2027-01-02T00:00:00Z", fx.rt.Token, nil)
	if !strings.Contains(rec.Body.String(), "Swim") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = dav(h, "REPORT", "/dav/Robin/calendars/"+cal.Id+"/", "Robin", made.Secret, `<C:calendar-multiget xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav"><D:prop><D:getetag/><C:calendar-data/></D:prop><D:href>`+ev+`</D:href><D:href>/dav/Robin/calendars/`+cal.Id+`/nope.ics</D:href></C:calendar-multiget>`, nil)
	if rec.Code != 207 || !strings.Contains(rec.Body.String(), "SUMMARY:Swim") || !strings.Contains(rec.Body.String(), "404 Not Found") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = dav(h, "PROPFIND", "/dav/Robin/calendars/"+cal.Id+"/", "Robin", made.Secret, `<propfind xmlns="DAV:"><prop><getetag/></prop></propfind>`, map[string]string{"Depth": "1"})
	if !strings.Contains(rec.Body.String(), "w1-phone.ics") || !strings.Contains(rec.Body.String(), "getetag") {
		t.Fatalf("%s", rec.Body)
	}
	if rec := dav(h, "PUT", ev, "Robin", made.Secret, strings.Replace(davBody, "Swim", "Swim club", 1), map[string]string{"If-Match": `"stale"`}); rec.Code != 412 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := dav(h, "PUT", ev, "Robin", made.Secret, strings.Replace(davBody, "Swim", "Swim club", 1), map[string]string{"If-Match": etag}); rec.Code != 204 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := dav(h, "PUT", ev, "Robin", made.Secret, "not a calendar", nil); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	// Stopping the app password stops the app at once.
	if rec := dav(h, "DELETE", ev, "Robin", made.Secret, "", nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := dav(h, "GET", ev, "Robin", made.Secret, "", nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
	do(h, "DELETE", "/v1/app-passwords/"+made.AppPassword.Id, fx.rt.Token, nil)
	if rec := dav(h, "PROPFIND", "/dav/", "Robin", made.Secret, "", nil); rec.Code != 401 {
		t.Fatalf("%d", rec.Code)
	}
}

func TestGuestPagesAPI(t *testing.T) {
	fx := newCalFx(t)
	h, g := fx.h, fx.g
	var cal Calendar
	_ = json.Unmarshal(do(h, "POST", g+"/calendars", fx.rt.Token, map[string]any{"name": "Robin", "changeId": "c1"}).Body.Bytes(), &cal)
	var e CalendarEvent
	_ = json.Unmarshal(do(h, "POST", g+"/events", fx.rt.Token, map[string]any{"calendarId": cal.Id, "title": "Garden party", "notes": "Gate code is private", "location": "the Lake hall",
		"start": "2027-06-12T14:00:00", "end": "2027-06-12T18:00:00", "zone": "Europe/London", "changeId": "e1"}).Body.Bytes(), &e)

	// Only someone who may change the event can make a link.
	if rec := do(h, "POST", g+"/events/"+e.Id+"/guests", fx.jt.Token, map[string]any{"label": "x", "days": 7}); rec.Code != 404 {
		t.Fatalf("a stranger made a link: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/events/"+e.Id+"/guests", fx.rt.Token, map[string]any{"label": "x", "days": 0}); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	var made GuestLinkCreated
	rec := do(h, "POST", g+"/events/"+e.Id+"/guests", fx.rt.Token, map[string]any{"label": "Aunt May", "days": 30, "showPlace": true, "extraMax": 2, "ask": "Any dietary needs?"})
	_ = json.Unmarshal(rec.Body.Bytes(), &made)
	if rec.Code != 201 || !strings.HasPrefix(made.Path, "/#/guest/gl_") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	secret := strings.TrimPrefix(made.Path, "/#/guest/")

	// The guest needs no sign-in, and sees only what was chosen.
	rec = do(h, "GET", "/v1/guest/"+secret, "", nil)
	var page GuestPage
	_ = json.Unmarshal(rec.Body.Bytes(), &page)
	if rec.Code != 200 || page.Title != "Garden party" || page.Place == nil || *page.Place != "the Lake hall" || page.Notes != nil || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "Gate code") || strings.Contains(rec.Body.String(), "Aunt May") || strings.Contains(rec.Body.String(), "Robin") {
		t.Fatalf("the page gave away more than it should: %s", rec.Body)
	}
	if rec := do(h, "PUT", "/v1/guest/"+secret+"/rsvp", "", map[string]any{"response": "attending", "extra": 5}); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	rec = do(h, "PUT", "/v1/guest/"+secret+"/rsvp", "", map[string]any{"response": "attending", "extra": 1, "answer": "No nuts"})
	_ = json.Unmarshal(rec.Body.Bytes(), &page)
	if rec.Code != 200 || page.Response != "attending" || page.Extra != 1 || page.Answer != "No nuts" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = do(h, "GET", "/v1/guest/"+secret+"/ics", "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "SUMMARY:Garden party") || !strings.Contains(rec.Body.String(), "LOCATION:the Lake hall") || strings.Contains(rec.Body.String(), "Gate code") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	// The organiser sees the answer; nobody else does.
	var list GuestLinkList
	rec = do(h, "GET", g+"/events/"+e.Id+"/guests", fx.rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Links) != 1 || list.Links[0].Response != "attending" || list.Links[0].Answer != "No nuts" || strings.Contains(rec.Body.String(), secret) {
		t.Fatalf("%s", rec.Body)
	}
	if rec := do(h, "GET", g+"/events/"+e.Id+"/guests", fx.jt.Token, nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
	// Made-up and stopped links all answer the same.
	if rec := do(h, "GET", "/v1/guest/gl_notreal", "", nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/events/"+e.Id+"/guests/"+made.Link.Id, fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
	for _, p := range []string{"", "/ics"} {
		if rec := do(h, "GET", "/v1/guest/"+secret+p, "", nil); rec.Code != 404 {
			t.Fatalf("a stopped link still works: %d", rec.Code)
		}
	}
	if rec := do(h, "PUT", "/v1/guest/"+secret+"/rsvp", "", map[string]any{"response": "attending"}); rec.Code != 404 {
		t.Fatalf("a stopped link still takes answers: %d", rec.Code)
	}
}
