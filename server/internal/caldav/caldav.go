// Package caldav is the CalDAV door: phone and desktop calendar apps (DAVx5,
// iPhone, Thunderbird) read and change a person's calendars here. It speaks
// only enough of WebDAV and CalDAV (RFC 4918, RFC 4791) for those apps, and
// everything a person can see or do through it is decided by the same calendar
// rules as in the app: this package holds no permission logic of its own.
//
// Layout:
//
//	/.well-known/caldav                      moves to /dav/
//	/dav/                                    the signed-in person's principal
//	/dav/<username>/                         the principal
//	/dav/<username>/calendars/               the calendars they can reach
//	/dav/<username>/calendars/<id>/          one calendar
//	/dav/<username>/calendars/<id>/<uid>.ics one event
//
// Sign-in is HTTP Basic with the username and an app password, never the main
// password.
package caldav

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Calendars is what this door needs from calendars.
type Calendars interface {
	DavCalendars(ctx context.Context, accountID string) ([]calendar.DavCalendar, error)
	DavCalendar(ctx context.Context, accountID, calendarID string) (calendar.DavCalendar, error)
	DavEvents(ctx context.Context, a records.Actor, calendarID string) ([]calendar.DavEvent, error)
	DavEvent(ctx context.Context, a records.Actor, calendarID, uid string) (calendar.DavEvent, error)
	DavPut(ctx context.Context, a records.Actor, calendarID, uid, body, ifMatch string, ifNoneMatch bool) (calendar.DavEvent, bool, error)
	DavDelete(ctx context.Context, a records.Actor, calendarID, uid, ifMatch string) error
	DavTag(ctx context.Context, a records.Actor, calendarID string) (string, error)
}

// Auth checks a username and app password.
type Auth interface {
	AuthenticateAppPassword(ctx context.Context, username, secret, scope string) (identity.Account, error)
}

// Handler serves /dav/ and /.well-known/caldav.
type Handler struct {
	Cal  Calendars
	Auth Auth
}

const (
	nsDAV    = "DAV:"
	nsCalDAV = "urn:ietf:params:xml:ns:caldav"
	nsCS     = "http://calendarserver.org/ns/"
	nsApple  = "http://apple.com/ns/ical/"

	maxBody = 1 << 20
)

// methods are the verbs this door answers. Each is registered with its own
// method so the door never clashes with the web app's catch-all route.
var methods = []string{"OPTIONS", "PROPFIND", "REPORT", "GET", "HEAD", "PUT", "DELETE"}

// Register adds the routes to a mux.
func (h *Handler) Register(mux *http.ServeMux) {
	toDav := func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/dav/", http.StatusMovedPermanently)
	}
	for _, m := range methods {
		mux.HandleFunc(m+" /dav/", h.serve)
		mux.HandleFunc(m+" /dav", toDav)
		mux.HandleFunc(m+" /.well-known/caldav", toDav)
	}
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Basic realm="FamLogic calendars", charset="UTF-8"`)
	http.Error(w, "sign in with your username and an app password", http.StatusUnauthorized)
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("DAV", "1, calendar-access")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodOptions {
		w.Header().Set("Allow", "OPTIONS, PROPFIND, REPORT, GET, HEAD, PUT, DELETE")
		w.WriteHeader(http.StatusOK)
		return
	}
	user, secret, ok := r.BasicAuth()
	if !ok {
		unauthorized(w)
		return
	}
	acct, err := h.Auth.AuthenticateAppPassword(r.Context(), user, secret, identity.ScopeCalendar)
	if err != nil {
		unauthorized(w)
		return
	}
	p := parsePath(r.URL.Path)
	if p.kind == kindNone {
		http.NotFound(w, r)
		return
	}
	// A person reaches only their own tree.
	if p.user != "" && !strings.EqualFold(p.user, acct.Username) {
		http.Error(w, "that is someone else's calendars", http.StatusForbidden)
		return
	}
	s := &session{h: h, w: w, r: r, acct: acct, p: p}
	switch r.Method {
	case "PROPFIND":
		s.propfind()
	case "REPORT":
		s.report()
	case http.MethodGet, http.MethodHead:
		s.get()
	case http.MethodPut:
		s.put()
	case http.MethodDelete:
		s.del()
	default:
		w.Header().Set("Allow", "OPTIONS, PROPFIND, REPORT, GET, HEAD, PUT, DELETE")
		http.Error(w, "not supported", http.StatusMethodNotAllowed)
	}
}

type kind int

const (
	kindNone kind = iota
	kindRoot
	kindPrincipal
	kindHome
	kindCalendar
	kindEvent
)

type path struct {
	kind     kind
	user     string
	calendar string
	uid      string
}

func parsePath(raw string) path {
	rest := strings.TrimPrefix(raw, "/dav")
	rest = strings.Trim(rest, "/")
	if rest == "" {
		return path{kind: kindRoot}
	}
	parts := strings.Split(rest, "/")
	for i, s := range parts {
		u, err := url.PathUnescape(s)
		if err != nil || u == "" || strings.ContainsAny(u, "\x00") {
			return path{}
		}
		parts[i] = u
	}
	switch {
	case len(parts) == 1:
		return path{kind: kindPrincipal, user: parts[0]}
	case len(parts) == 2 && parts[1] == "calendars":
		return path{kind: kindHome, user: parts[0]}
	case len(parts) == 3 && parts[1] == "calendars":
		return path{kind: kindCalendar, user: parts[0], calendar: parts[2]}
	case len(parts) == 4 && parts[1] == "calendars" && strings.HasSuffix(parts[3], ".ics"):
		return path{kind: kindEvent, user: parts[0], calendar: parts[2], uid: strings.TrimSuffix(parts[3], ".ics")}
	}
	return path{}
}

type session struct {
	h    *Handler
	w    http.ResponseWriter
	r    *http.Request
	acct identity.Account
	p    path
}

func (s *session) principalHref() string { return "/dav/" + url.PathEscape(s.acct.Username) + "/" }
func (s *session) homeHref() string      { return s.principalHref() + "calendars/" }
func (s *session) calHref(id string) string {
	return s.homeHref() + url.PathEscape(id) + "/"
}
func (s *session) eventHref(calID, uid string) string {
	return s.calHref(calID) + url.PathEscape(uid) + ".ics"
}

func (s *session) fail(err error) {
	switch {
	case errors.Is(err, calendar.ErrNotFound):
		http.NotFound(s.w, s.r)
	case errors.Is(err, calendar.ErrNotAllowed):
		http.Error(s.w, "you can't change that", http.StatusForbidden)
	case errors.Is(err, calendar.ErrPrecondition):
		http.Error(s.w, err.Error(), http.StatusPreconditionFailed)
	case errors.Is(err, calendar.ErrBad):
		http.Error(s.w, strings.TrimPrefix(err.Error(), "that calendar item is not valid: "), http.StatusBadRequest)
	default:
		http.Error(s.w, "something went wrong", http.StatusInternalServerError)
	}
}

// calendar finds the calendar named in the path among those the person reaches.
func (s *session) calendar() (calendar.DavCalendar, bool) {
	c, err := s.h.Cal.DavCalendar(s.r.Context(), s.acct.ID, s.p.calendar)
	if err != nil {
		s.fail(err)
		return calendar.DavCalendar{}, false
	}
	return c, true
}

func (s *session) get() {
	if s.p.kind != kindEvent {
		http.Error(s.w, "ask for an event file", http.StatusMethodNotAllowed)
		return
	}
	c, ok := s.calendar()
	if !ok {
		return
	}
	e, err := s.h.Cal.DavEvent(s.r.Context(), c.Actor, c.ID, s.p.uid)
	if err != nil {
		s.fail(err)
		return
	}
	s.w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	s.w.Header().Set("ETag", e.ETag())
	if s.r.Method == http.MethodHead {
		return
	}
	io.WriteString(s.w, e.ICS)
}

func ifMatch(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get("If-Match"))
}

func (s *session) put() {
	if s.p.kind != kindEvent {
		http.Error(s.w, "put an event file", http.StatusMethodNotAllowed)
		return
	}
	c, ok := s.calendar()
	if !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(s.r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		http.Error(s.w, "that event is too large", http.StatusRequestEntityTooLarge)
		return
	}
	im := ifMatch(s.r)
	if im == "*" {
		im = ""
	}
	e, created, err := s.h.Cal.DavPut(s.r.Context(), c.Actor, c.ID, s.p.uid, string(body), im, strings.TrimSpace(s.r.Header.Get("If-None-Match")) == "*")
	if err != nil {
		s.fail(err)
		return
	}
	s.w.Header().Set("ETag", e.ETag())
	if created {
		s.w.WriteHeader(http.StatusCreated)
		return
	}
	s.w.WriteHeader(http.StatusNoContent)
}

func (s *session) del() {
	if s.p.kind != kindEvent {
		http.Error(s.w, "remove calendars in FamLogic", http.StatusMethodNotAllowed)
		return
	}
	c, ok := s.calendar()
	if !ok {
		return
	}
	im := ifMatch(s.r)
	if im == "*" {
		im = ""
	}
	if err := s.h.Cal.DavDelete(s.r.Context(), c.Actor, c.ID, s.p.uid, im); err != nil {
		s.fail(err)
		return
	}
	s.w.WriteHeader(http.StatusNoContent)
}

// ---- PROPFIND and REPORT ----

type propName struct{ Space, Local string }

type propfindBody struct {
	XMLName xml.Name
	Prop    *struct {
		Items []struct {
			XMLName xml.Name
		} `xml:",any"`
	} `xml:"prop"`
}

type reportBody struct {
	XMLName xml.Name
	Prop    *struct {
		Items []struct {
			XMLName xml.Name
		} `xml:",any"`
	} `xml:"prop"`
	Hrefs []string `xml:"href"`
}

func requested(items []struct{ XMLName xml.Name }) []propName {
	var out []propName
	for _, i := range items {
		out = append(out, propName{i.XMLName.Space, i.XMLName.Local})
	}
	return out
}

// resource is one answer in a multistatus: where it is and what it has.
type resource struct {
	href  string
	props map[propName]string // inner XML, already escaped
}

func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func el(space, local, inner string) string {
	switch space {
	case nsDAV:
		return "<D:" + local + ">" + inner + "</D:" + local + ">"
	case nsCalDAV:
		return "<C:" + local + ">" + inner + "</C:" + local + ">"
	case nsCS:
		return "<CS:" + local + ">" + inner + "</CS:" + local + ">"
	case nsApple:
		return "<A:" + local + ">" + inner + "</A:" + local + ">"
	}
	return "<" + local + " xmlns=\"" + esc(space) + "\">" + inner + "</" + local + ">"
}

func empty(space, local string) string {
	switch space {
	case nsDAV:
		return "<D:" + local + "/>"
	case nsCalDAV:
		return "<C:" + local + "/>"
	}
	return "<" + local + " xmlns=\"" + esc(space) + "\"/>"
}

func (s *session) multistatus(all bool, want []propName, rs []resource) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:CS="http://calendarserver.org/ns/" xmlns:A="http://apple.com/ns/ical/">`)
	for _, r := range rs {
		b.WriteString("<D:response><D:href>" + esc(r.href) + "</D:href>")
		var found, missing []string
		if all {
			names := make([]propName, 0, len(r.props))
			for n := range r.props {
				names = append(names, n)
			}
			sort.Slice(names, func(i, j int) bool { return names[i].Space+names[i].Local < names[j].Space+names[j].Local })
			for _, n := range names {
				found = append(found, el(n.Space, n.Local, r.props[n]))
			}
		} else {
			for _, n := range want {
				if v, ok := r.props[n]; ok {
					found = append(found, el(n.Space, n.Local, v))
				} else {
					missing = append(missing, empty(n.Space, n.Local))
				}
			}
		}
		if len(found) > 0 {
			b.WriteString("<D:propstat><D:prop>" + strings.Join(found, "") + "</D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat>")
		}
		if len(missing) > 0 {
			b.WriteString("<D:propstat><D:prop>" + strings.Join(missing, "") + "</D:prop><D:status>HTTP/1.1 404 Not Found</D:status></D:propstat>")
		}
		b.WriteString("</D:response>")
	}
	b.WriteString("</D:multistatus>")
	s.w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	s.w.WriteHeader(http.StatusMultiStatus)
	io.WriteString(s.w, b.String())
}

func dav(l string) propName { return propName{nsDAV, l} }

func href(h string) string { return el(nsDAV, "href", esc(h)) }

func (s *session) principalRes() resource {
	return resource{href: s.principalHref(), props: map[propName]string{
		dav("resourcetype"):                     empty(nsDAV, "collection") + empty(nsDAV, "principal"),
		dav("displayname"):                      esc(s.acct.Username),
		dav("current-user-principal"):           href(s.principalHref()),
		dav("principal-URL"):                    href(s.principalHref()),
		{nsCalDAV, "calendar-home-set"}:         href(s.homeHref()),
		{nsCalDAV, "calendar-user-address-set"}: "",
	}}
}

func (s *session) homeRes() resource {
	return resource{href: s.homeHref(), props: map[propName]string{
		dav("resourcetype"):               empty(nsDAV, "collection"),
		dav("displayname"):                "Calendars",
		dav("current-user-principal"):     href(s.principalHref()),
		dav("current-user-privilege-set"): privileges(true, false, false, false),
	}}
}

func privileges(read, bind, write, unbind bool) string {
	var b strings.Builder
	add := func(n string) { b.WriteString("<D:privilege><D:" + n + "/></D:privilege>") }
	if read {
		add("read")
	}
	if bind {
		add("bind")
	}
	if write {
		add("write-content")
		add("write-properties")
	}
	if unbind {
		add("unbind")
	}
	return b.String()
}

var colors = map[string]string{"red": "#E5484D", "orange": "#F76B15", "yellow": "#F5C400", "green": "#30A46C", "teal": "#12A594", "blue": "#3E63DD",
	"indigo": "#6E56CF", "purple": "#8E4EC6", "pink": "#D6409F", "brown": "#A18072", "gray": "#8B8D98"}

func has(l []string, w string) bool {
	for _, x := range l {
		if x == w {
			return true
		}
	}
	return false
}

func (s *session) calendarRes(c calendar.DavCalendar, multiGroup bool) (resource, error) {
	tag, err := s.h.Cal.DavTag(s.r.Context(), c.Actor, c.ID)
	if err != nil {
		return resource{}, err
	}
	name := c.Name
	if multiGroup {
		name += " (" + c.GroupName + ")"
	}
	writable := !c.ReadOnly
	props := map[propName]string{
		dav("resourcetype"):                            empty(nsDAV, "collection") + empty(nsCalDAV, "calendar"),
		dav("displayname"):                             esc(name),
		dav("owner"):                                   href(s.principalHref()),
		dav("current-user-principal"):                  href(s.principalHref()),
		dav("current-user-privilege-set"):              privileges(true, writable && has(c.Can, "add_items"), writable && has(c.Can, "edit_items"), writable && has(c.Can, "remove_items")),
		dav("supported-report-set"):                    "<D:supported-report><D:report><C:calendar-multiget/></D:report></D:supported-report><D:supported-report><D:report><C:calendar-query/></D:report></D:supported-report>",
		{nsCalDAV, "supported-calendar-component-set"}: `<C:comp name="VEVENT"/>`,
		{nsCalDAV, "calendar-description"}:             esc(c.Description),
		{nsCS, "getctag"}:                              esc(tag),
		{nsApple, "calendar-color"}:                    esc(colors[c.Color]),
	}
	return resource{href: s.calHref(c.ID), props: props}, nil
}

func eventRes(s *session, e calendar.DavEvent, can bool, withData bool) resource {
	props := map[propName]string{
		dav("resourcetype"):               "",
		dav("getetag"):                    esc(e.ETag()),
		dav("getcontenttype"):             "text/calendar; charset=utf-8; component=vevent",
		dav("getcontentlength"):           fmt.Sprint(len(e.ICS)),
		dav("current-user-privilege-set"): privileges(true, false, can, can),
	}
	if withData {
		props[propName{nsCalDAV, "calendar-data"}] = esc(e.ICS)
	}
	return resource{href: s.eventHref(e.CalendarID, e.UID), props: props}
}

func (s *session) depth() int {
	if s.r.Header.Get("Depth") == "0" {
		return 0
	}
	return 1
}

func (s *session) readBody() ([]byte, bool) {
	b, err := io.ReadAll(io.LimitReader(s.r.Body, maxBody+1))
	if err != nil || len(b) > maxBody {
		http.Error(s.w, "that request is too large", http.StatusRequestEntityTooLarge)
		return nil, false
	}
	return b, true
}

func (s *session) propfind() {
	raw, ok := s.readBody()
	if !ok {
		return
	}
	all := true
	var want []propName
	if len(strings.TrimSpace(string(raw))) > 0 {
		var body propfindBody
		if err := xml.Unmarshal(raw, &body); err != nil {
			http.Error(s.w, "unreadable request", http.StatusBadRequest)
			return
		}
		if body.Prop != nil {
			all = false
			want = requested(body.Prop.Items)
		}
	}
	var out []resource
	switch s.p.kind {
	case kindRoot:
		root := resource{href: "/dav/", props: map[propName]string{
			dav("resourcetype"):           empty(nsDAV, "collection"),
			dav("current-user-principal"): href(s.principalHref()),
		}}
		out = append(out, root)
	case kindPrincipal:
		out = append(out, s.principalRes())
	case kindHome:
		out = append(out, s.homeRes())
		if s.depth() == 1 {
			cals, err := s.h.Cal.DavCalendars(s.r.Context(), s.acct.ID)
			if err != nil {
				s.fail(err)
				return
			}
			multi := multiGroup(cals)
			for _, c := range cals {
				r, err := s.calendarRes(c, multi)
				if err != nil {
					continue
				}
				out = append(out, r)
			}
		}
	case kindCalendar:
		c, ok := s.calendar()
		if !ok {
			return
		}
		cals, _ := s.h.Cal.DavCalendars(s.r.Context(), s.acct.ID)
		r, err := s.calendarRes(c, multiGroup(cals))
		if err != nil {
			s.fail(err)
			return
		}
		out = append(out, r)
		if s.depth() == 1 {
			evs, err := s.h.Cal.DavEvents(s.r.Context(), c.Actor, c.ID)
			if err != nil {
				s.fail(err)
				return
			}
			for _, e := range evs {
				out = append(out, eventRes(s, e, !c.ReadOnly && has(c.Can, "edit_items"), false))
			}
		}
	case kindEvent:
		c, ok := s.calendar()
		if !ok {
			return
		}
		e, err := s.h.Cal.DavEvent(s.r.Context(), c.Actor, c.ID, s.p.uid)
		if err != nil {
			s.fail(err)
			return
		}
		out = append(out, eventRes(s, e, !c.ReadOnly && has(c.Can, "edit_items"), false))
	}
	s.multistatus(all, want, out)
}

func multiGroup(cals []calendar.DavCalendar) bool {
	groups := map[string]bool{}
	for _, c := range cals {
		groups[c.Actor.GroupID] = true
	}
	return len(groups) > 1
}

func (s *session) report() {
	if s.p.kind != kindCalendar {
		http.Error(s.w, "ask a calendar", http.StatusBadRequest)
		return
	}
	raw, ok := s.readBody()
	if !ok {
		return
	}
	var body reportBody
	if err := xml.Unmarshal(raw, &body); err != nil {
		http.Error(s.w, "unreadable request", http.StatusBadRequest)
		return
	}
	var want []propName
	all := true
	if body.Prop != nil {
		all = false
		want = requested(body.Prop.Items)
	}
	c, ok := s.calendar()
	if !ok {
		return
	}
	evs, err := s.h.Cal.DavEvents(s.r.Context(), c.Actor, c.ID)
	if err != nil {
		s.fail(err)
		return
	}
	can := !c.ReadOnly && has(c.Can, "edit_items")
	var out []resource
	switch body.XMLName.Local {
	case "calendar-multiget":
		byHref := map[string]calendar.DavEvent{}
		for _, e := range evs {
			byHref[s.eventHref(c.ID, e.UID)] = e
		}
		for _, h := range body.Hrefs {
			h = normHref(h)
			if e, ok := byHref[h]; ok {
				out = append(out, eventRes(s, e, can, true))
			} else {
				out = append(out, resource{href: h, props: nil})
			}
		}
	case "calendar-query":
		// Every event is returned; apps filter by date themselves. That is more
		// than asked for but never more than the person may see.
		for _, e := range evs {
			out = append(out, eventRes(s, e, can, true))
		}
	default:
		http.Error(s.w, "that report is not supported", http.StatusForbidden)
		return
	}
	// A missing multiget href is answered as not found.
	var b []resource
	var missing []resource
	for _, r := range out {
		if r.props == nil {
			missing = append(missing, r)
			continue
		}
		b = append(b, r)
	}
	s.multistatusWithMissing(all, want, b, missing)
}

func normHref(h string) string {
	if u, err := url.Parse(strings.TrimSpace(h)); err == nil {
		return u.EscapedPath()
	}
	return h
}

func (s *session) multistatusWithMissing(all bool, want []propName, found, missing []resource) {
	if len(missing) == 0 {
		s.multistatus(all, want, found)
		return
	}
	var b strings.Builder
	rec := &bufferWriter{h: http.Header{}}
	s2 := *s
	s2.w = rec
	s2.multistatus(all, want, found)
	xmlText := rec.b.String()
	xmlText = strings.TrimSuffix(xmlText, "</D:multistatus>")
	b.WriteString(xmlText)
	for _, m := range missing {
		b.WriteString("<D:response><D:href>" + esc(m.href) + "</D:href><D:status>HTTP/1.1 404 Not Found</D:status></D:response>")
	}
	b.WriteString("</D:multistatus>")
	s.w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	s.w.WriteHeader(http.StatusMultiStatus)
	io.WriteString(s.w, b.String())
}

type bufferWriter struct {
	h http.Header
	b strings.Builder
}

func (w *bufferWriter) Header() http.Header         { return w.h }
func (w *bufferWriter) Write(p []byte) (int, error) { return w.b.Write(p) }
func (w *bufferWriter) WriteHeader(int)             {}
