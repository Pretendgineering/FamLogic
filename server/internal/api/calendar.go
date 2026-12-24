package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// CalendarService is the calendar service the routes use.
type CalendarService interface {
	CreateCalendar(ctx context.Context, a records.Actor, in calendar.CalendarInput) (calendar.Calendar, error)
	GetCalendar(ctx context.Context, a records.Actor, id string) (calendar.Calendar, error)
	ListCalendars(ctx context.Context, a records.Actor) ([]calendar.Calendar, error)
	EditCalendar(ctx context.Context, a records.Actor, id string, base int, name, color, icon, description *string, changeID string) (calendar.Calendar, error)
	DeleteCalendar(ctx context.Context, a records.Actor, id string) error
	CreateEvent(ctx context.Context, a records.Actor, in calendar.EventInput) (calendar.Event, error)
	GetEvent(ctx context.Context, a records.Actor, id string) (calendar.Event, error)
	DeleteEvent(ctx context.Context, a records.Actor, id string) error
	RestoreEvent(ctx context.Context, a records.Actor, id string) error
	Occurrences(ctx context.Context, a records.Actor, from, to time.Time) ([]calendar.Instance, error)
	EditOccurrence(ctx context.Context, a records.Actor, id string, base int, key string, o calendar.Override, changeID string) (calendar.Event, error)
	CancelOccurrence(ctx context.Context, a records.Actor, id string, base int, key, changeID string) (calendar.Event, error)
	ResetOccurrence(ctx context.Context, a records.Actor, id string, base int, key, changeID string) (calendar.Event, error)
	EditSeries(ctx context.Context, a records.Actor, id string, base int, p calendar.Patch, changeID string) (calendar.Event, error)
	PreviewSeries(ctx context.Context, a records.Actor, id string, p calendar.Patch) (calendar.Impact, error)
	EditFuture(ctx context.Context, a records.Actor, id string, base int, key string, p calendar.Patch, changeID string) (calendar.Event, calendar.Event, error)
	Sharing(ctx context.Context, a records.Actor, calendarID string) ([]records.ShareRule, error)
	SetSharing(ctx context.Context, a records.Actor, calendarID string, rules []records.ShareRule, changeID string) error
	Invite(ctx context.Context, a records.Actor, eventID string, in []calendar.InviteInput) error
	Invites(ctx context.Context, a records.Actor, eventID string) ([]calendar.Invite, error)
	Respond(ctx context.Context, a records.Actor, eventID, occurrence, response string, guests int) error
	Invitations(ctx context.Context, a records.Actor) ([]calendar.Invitation, error)
	RSVPBy(ctx context.Context, a records.Actor, eventID string) (time.Time, bool, error)
	SetRSVPBy(ctx context.Context, a records.Actor, eventID string, due time.Time) error
	LeaveBy(ctx context.Context, a records.Actor, eventID string) (calendar.LeaveBy, bool, error)
	Propose(ctx context.Context, a records.Actor, eventID, occurrence, start, end string, allDates bool) (calendar.Proposal, error)
	Proposals(ctx context.Context, a records.Actor, eventID string) ([]calendar.Proposal, error)
	VoteProposal(ctx context.Context, a records.Actor, proposalID, vote string) error
	WithdrawProposal(ctx context.Context, a records.Actor, proposalID string) error
	ApplyProposal(ctx context.Context, a records.Actor, proposalID string, base int, changeID string) (calendar.Event, error)
	SetLeaveBy(ctx context.Context, a records.Actor, eventID string, in *calendar.LeaveBy, savedTrip string) (calendar.LeaveBy, error)
	Hints(ctx context.Context, a records.Actor, from, to time.Time) ([]calendar.Hint, error)
	Rides(ctx context.Context, a records.Actor, eventID string) ([]calendar.Ride, []calendar.RideLogEntry, error)
	RidesWaiting(ctx context.Context, a records.Actor) ([]calendar.Ride, error)
	RideAct(ctx context.Context, a records.Actor, eventID, occurrence, leg, action, member string) (calendar.Ride, error)
	EventICS(ctx context.Context, a records.Actor, eventID string) (string, error)
	CalendarICS(ctx context.Context, a records.Actor, calendarID string) (string, error)
	CreateFeed(ctx context.Context, a records.Actor, name, calendarID string) (calendar.Feed, string, error)
	Feeds(ctx context.Context, a records.Actor) ([]calendar.Feed, error)
	Subscribe(ctx context.Context, a records.Actor, in calendar.SubscribeInput) (calendar.Calendar, calendar.SourceInfo, error)
	CreateGuestLink(ctx context.Context, a records.Actor, eventID string, in calendar.GuestInput) (calendar.GuestLink, string, error)
	GuestLinks(ctx context.Context, a records.Actor, eventID string) ([]calendar.GuestLink, error)
	HeldReminders(ctx context.Context, a records.Actor, eventID string) ([]string, error)
	RevokeGuestLink(ctx context.Context, a records.Actor, eventID, linkID string) error
	GuestView(ctx context.Context, token string) (calendar.GuestView, error)
	GuestRSVP(ctx context.Context, token, response string, extra int, answer string) error
	GuestICS(ctx context.Context, token string) (string, error)
	SourceOf(ctx context.Context, a records.Actor, calendarID string) (calendar.SourceInfo, error)
	RefreshSource(ctx context.Context, a records.Actor, calendarID string) (calendar.SourceInfo, error)
	RevokeFeed(ctx context.Context, a records.Actor, id string) error
	FeedICS(ctx context.Context, token string) (string, error)
	HiddenLayers(ctx context.Context, a records.Actor) ([]string, error)
	SetHiddenLayers(ctx context.Context, a records.Actor, hidden []string) error
}

func apiAudience(a policy.Audience) CalendarAudience {
	out := CalendarAudience{Kind: CalendarAudienceKind(a.Kind)}
	if len(a.IDs) > 0 {
		ids := a.IDs
		out.Ids = &ids
	}
	return out
}

func apiGuestLink(l calendar.GuestLink) GuestLink {
	return GuestLink{Id: l.ID, Label: l.Label, CreatedAt: l.CreatedAt, ExpiresAt: l.ExpiresAt, Expired: l.Expired, ShowNotes: l.ShowNotes, ShowPlace: l.ShowPlace,
		ExtraMax: l.ExtraMax, Ask: l.Ask, Response: l.Response, Extra: l.Extra, Answer: l.Answer, RespondedAt: l.RespondedAt, OpenedAt: l.OpenedAt}
}

func apiGuestPage(v calendar.GuestView) GuestPage {
	out := GuestPage{Title: v.Title, Start: v.Start, End: v.End, Zone: v.Zone, AllDay: v.AllDay, Recurring: v.Recurring, Ask: v.Ask, ExtraMax: v.ExtraMax,
		Response: v.Response, Extra: v.Extra, Answer: v.Answer, ExpiresAt: v.ExpiresAt}
	if v.Notes != "" {
		n := v.Notes
		out.Notes = &n
	}
	if v.Place != "" {
		p := v.Place
		out.Place = &p
	}
	return out
}

func apiSource(i calendar.SourceInfo) CalendarSource {
	out := CalendarSource{CalendarId: i.CalendarID, Host: i.Host, LastError: i.LastError, Events: i.Events, Skipped: i.Skipped, LastCheckedAt: i.LastCheckedAt, LastOkAt: i.LastOKAt}
	if i.URL != "" {
		u := i.URL
		out.Url = &u
	}
	return out
}

func apiCalendar(c calendar.Calendar) Calendar {
	return Calendar{Id: c.ID, Revision: c.Revision, Name: c.Name, Color: CalendarColor(c.Color), Icon: c.Icon, Description: c.Description, Source: c.Source,
		ReadOnly: c.ReadOnly, Owner: c.Owner, Private: c.Private, Audience: apiAudience(c.Audience), Can: nonNil(c.Can)}
}

func apiShareRules(in []records.ShareRule) []CalendarShareRule {
	out := make([]CalendarShareRule, 0, len(in))
	for _, r := range in {
		o := CalendarShareRule{Member: r.MemberID}
		if r.NoAccess {
			t := true
			o.NoAccess = &t
		}
		if r.Level != "" {
			l := CalendarShareRuleLevel(r.Level)
			o.Level = &l
		}
		if r.Custom != nil {
			c := make([]CalendarShareRuleCustom, 0, len(r.Custom))
			for _, a := range r.Custom {
				c = append(c, CalendarShareRuleCustom(a))
			}
			o.Custom = &c
		}
		out = append(out, o)
	}
	return out
}

func recordShareRules(in []CalendarShareRule) []records.ShareRule {
	out := make([]records.ShareRule, 0, len(in))
	for _, r := range in {
		o := records.ShareRule{MemberID: r.Member}
		if r.NoAccess != nil {
			o.NoAccess = *r.NoAccess
		}
		if r.Level != nil {
			o.Level = string(*r.Level)
		}
		if r.Custom != nil {
			o.Custom = []string{}
			for _, a := range *r.Custom {
				o.Custom = append(o.Custom, string(a))
			}
		}
		out = append(out, o)
	}
	return out
}

func apiEvent(e calendar.Event) CalendarEvent {
	ov := map[string]CalendarOverride{}
	for k, o := range e.Overrides {
		co := CalendarOverride{Cancelled: o.Cancelled}
		for dst, src := range map[**string]string{&co.Title: o.Title, &co.Notes: o.Notes, &co.Location: o.Location, &co.Start: o.Start, &co.End: o.End} {
			if src != "" {
				v := src
				*dst = &v
			}
		}
		ov[k] = co
	}
	return CalendarEvent{Id: e.ID, Revision: e.Revision, Uid: e.UID, CalendarId: e.CalendarID, Title: e.Title, Notes: e.Notes, Location: e.Location, Start: e.Start, End: e.End,
		Zone: e.Zone, AllDay: e.AllDay, Rule: e.Rule, ExDates: nonNil(e.ExDates), RDates: nonNil(e.RDates), Overrides: ov, SplitFrom: e.SplitFrom, Owner: e.Owner,
		Private: e.Private, Audience: apiAudience(e.Audience), Reminders: nonNilInts(e.Reminders), Category: catPtr(e.Category), OnlyKinds: kindsPtr(e.OnlyKinds), ExceptKinds: kindsPtr(e.ExceptKinds)}
}

func kindsPtr(k []string) *[]string {
	if len(k) == 0 {
		return nil
	}
	return &k
}

func catPtr(c string) *string {
	if c == "" {
		return nil
	}
	return &c
}

func nonNilInts(l []int) []int {
	if l == nil {
		return []int{}
	}
	return l
}

func apiInvites(in []calendar.Invite) CalendarInviteList {
	out := CalendarInviteList{Invites: make([]CalendarInvite, 0, len(in))}
	for _, i := range in {
		o := CalendarInvite{Member: i.MemberID, Required: i.Required, Response: CalendarInviteResponse(i.Response), Guests: i.Guests, Dates: map[string]CalendarDateAnswer{}}
		if !i.RespondedAt.IsZero() {
			t := i.RespondedAt
			o.RespondedAt = &t
		}
		for k, d := range i.Dates {
			o.Dates[k] = CalendarDateAnswer{Response: CalendarDateAnswerResponse(d.Response), Guests: d.Guests}
		}
		out.Invites = append(out.Invites, o)
	}
	return out
}

func apiFeed(f calendar.Feed) CalendarFeed {
	o := CalendarFeed{Id: f.ID, Name: f.Name, CalendarId: f.CalendarID, CreatedAt: f.CreatedAt}
	if !f.LastUsedAt.IsZero() {
		t := f.LastUsedAt
		o.LastUsedAt = &t
	}
	return o
}

func writeICS(w http.ResponseWriter, body, filename string, private bool) {
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	if private {
		w.Header().Set("Cache-Control", "private, max-age=300")
	} else {
		w.Header().Set("Cache-Control", "no-store")
	}
	if filename != "" {
		w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

func calendarRoutes(mux *http.ServeMux, id Identity, gs Groups, cs CalendarService, ag AgentAuth) {
	resolve := func(w http.ResponseWriter, r *http.Request, p identity.Principal, write bool) (records.Actor, bool) {
		sum, err := gs.Switch(r.Context(), p.AccountID, r.PathValue("groupId"))
		if errors.Is(err, groups.ErrNotFound) {
			writeError(w, http.StatusNotFound, "no such group")
			return records.Actor{}, false
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return records.Actor{}, false
		}
		if sum.Suspended || sum.DeletionState != "" {
			writeError(w, http.StatusForbidden, "you cannot use this group right now")
			return records.Actor{}, false
		}
		if write && sum.Archived {
			writeError(w, http.StatusConflict, "this group is archived and read-only")
			return records.Actor{}, false
		}
		return records.Actor{AccountID: p.AccountID, GroupID: sum.GroupID}, true
	}
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, calendar.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such calendar or event")
		case errors.Is(err, calendar.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.As(err, &res), errors.Is(err, calendar.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	audience := func(in *CalendarAudience) *policy.Audience {
		if in == nil {
			return nil
		}
		a := policy.Audience{Kind: string(in.Kind)}
		if in.Ids != nil {
			a.IDs = *in.Ids
		}
		return &a
	}
	route := func(pattern string, write bool, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, write)
			if !ok {
				return
			}
			h(w, r, a)
		}))
	}
	// readRoute is a read an agent credential may also make, when it was given calendar Read. The handler runs as the
	// credential's maker, so what comes back is what the maker may see and nothing more.
	readRoute := func(pattern string, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, agentOr(id, ag, "calendar", "view", func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, false)
			if !ok {
				return
			}
			h(w, r, a)
		}))
	}
	const g = "/v1/groups/{groupId}"

	readRoute("GET "+g+"/calendars", func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.ListCalendars(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := CalendarList{Calendars: make([]Calendar, 0, len(list))}
		for _, c := range list {
			out.Calendars = append(out.Calendars, apiCalendar(c))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g+"/calendars", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateCalendarRequest
		if !decode(w, r, &in) {
			return
		}
		c := calendar.CalendarInput{Name: in.Name, Audience: audience(in.Audience), ChangeID: in.ChangeId}
		if in.Color != nil {
			c.Color = string(*in.Color)
		}
		if in.Icon != nil {
			c.Icon = *in.Icon
		}
		if in.Description != nil {
			c.Description = *in.Description
		}
		out, err := cs.CreateCalendar(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiCalendar(out))
	})
	route("GET "+g+"/calendars/{calendarId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		c, err := cs.GetCalendar(r.Context(), a, r.PathValue("calendarId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiCalendar(c))
	})
	route("PATCH "+g+"/calendars/{calendarId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EditCalendarRequest
		if !decode(w, r, &in) {
			return
		}
		var color *string
		if in.Color != nil {
			c := string(*in.Color)
			color = &c
		}
		c, err := cs.EditCalendar(r.Context(), a, r.PathValue("calendarId"), in.BaseRevision, in.Name, color, in.Icon, in.Description, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiCalendar(c))
	})
	route("DELETE "+g+"/calendars/{calendarId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.DeleteCalendar(r.Context(), a, r.PathValue("calendarId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	readRoute("GET "+g+"/calendar/occurrences", func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		from, err1 := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
		to, err2 := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
		if err1 != nil || err2 != nil {
			writeError(w, http.StatusBadRequest, "from and to must look like 2026-12-25T00:00:00Z")
			return
		}
		list, err := cs.Occurrences(r.Context(), a, from, to)
		if err != nil {
			fail(w, err)
			return
		}
		out := CalendarOccurrences{Occurrences: make([]CalendarOccurrence, 0, len(list))}
		for _, i := range list {
			var derived *bool
			if i.Derived {
				t := true
				derived = &t
			}
			out.Occurrences = append(out.Occurrences, CalendarOccurrence{EventId: i.EventID, CalendarId: i.CalendarID, OccurrenceKey: i.OccurrenceKey, Title: i.Title, Notes: i.Notes,
				Location: i.Location, Zone: i.Zone, Start: i.Start, End: i.End, AllDay: i.AllDay, Recurring: i.Recurring, Moved: i.Moved, Derived: derived})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+g+"/calendars/{calendarId}/sharing", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		rules, err := cs.Sharing(r.Context(), a, r.PathValue("calendarId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, CalendarShareList{Rules: apiShareRules(rules)})
	})
	route("PUT "+g+"/calendars/{calendarId}/sharing", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CalendarSharing
		if !decode(w, r, &in) {
			return
		}
		id := r.PathValue("calendarId")
		if err := cs.SetSharing(r.Context(), a, id, recordShareRules(in.Rules), in.ChangeId); err != nil {
			fail(w, err)
			return
		}
		c, err := cs.GetCalendar(r.Context(), a, id)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiCalendar(c))
	})
	route("GET "+g+"/events/{eventId}/ics", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		out, err := cs.EventICS(r.Context(), a, r.PathValue("eventId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeICS(w, out, "event.ics", false)
	})
	route("GET "+g+"/calendars/{calendarId}/ics", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		out, err := cs.CalendarICS(r.Context(), a, r.PathValue("calendarId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeICS(w, out, "calendar.ics", false)
	})
	route("POST "+g+"/calendar/sources", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in FollowCalendarRequest
		if !decode(w, r, &in) {
			return
		}
		si := calendar.SubscribeInput{Name: in.Name, URL: in.Url, ChangeID: in.ChangeId}
		if in.Zone != nil {
			si.Zone = *in.Zone
		}
		if in.Color != nil {
			si.Color = string(*in.Color)
		}
		c, info, err := cs.Subscribe(r.Context(), a, si)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, FollowedCalendar{Calendar: apiCalendar(c), Source: apiSource(info)})
	})
	route("GET "+g+"/calendars/{calendarId}/source", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		info, err := cs.SourceOf(r.Context(), a, r.PathValue("calendarId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSource(info))
	})
	route("POST "+g+"/calendars/{calendarId}/source", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		info, err := cs.RefreshSource(r.Context(), a, r.PathValue("calendarId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiSource(info))
	})
	route("GET "+g+"/events/{eventId}/guests", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.GuestLinks(r.Context(), a, r.PathValue("eventId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := GuestLinkList{Links: make([]GuestLink, 0, len(list))}
		for _, l := range list {
			out.Links = append(out.Links, apiGuestLink(l))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g+"/events/{eventId}/guests", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateGuestLinkRequest
		if !decode(w, r, &in) {
			return
		}
		gi := calendar.GuestInput{Label: in.Label, Days: in.Days}
		if in.ShowNotes != nil {
			gi.ShowNotes = *in.ShowNotes
		}
		if in.ShowPlace != nil {
			gi.ShowPlace = *in.ShowPlace
		}
		if in.ExtraMax != nil {
			gi.ExtraMax = *in.ExtraMax
		}
		if in.Ask != nil {
			gi.Ask = *in.Ask
		}
		l, token, err := cs.CreateGuestLink(r.Context(), a, r.PathValue("eventId"), gi)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, GuestLinkCreated{Link: apiGuestLink(l), Path: "/#/guest/" + token})
	})
	route("DELETE "+g+"/events/{eventId}/guests/{linkId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.RevokeGuestLink(r.Context(), a, r.PathValue("eventId"), r.PathValue("linkId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// A guest's secret is their key, so these routes take no sign-in. Every
	// failure answers the same, and nothing is cached or passed on in a referrer.
	guestHeaders := func(w http.ResponseWriter) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
	}
	mux.HandleFunc("GET /v1/guest/{secret}", func(w http.ResponseWriter, r *http.Request) {
		guestHeaders(w)
		v, err := cs.GuestView(r.Context(), r.PathValue("secret"))
		if err != nil {
			writeError(w, http.StatusNotFound, "this invitation is not available")
			return
		}
		writeJSON(w, http.StatusOK, apiGuestPage(v))
	})
	mux.HandleFunc("PUT /v1/guest/{secret}/rsvp", func(w http.ResponseWriter, r *http.Request) {
		guestHeaders(w)
		var in GuestRsvpRequest
		if !decode(w, r, &in) {
			return
		}
		extra, answer := 0, ""
		if in.Extra != nil {
			extra = *in.Extra
		}
		if in.Answer != nil {
			answer = *in.Answer
		}
		err := cs.GuestRSVP(r.Context(), r.PathValue("secret"), string(in.Response), extra, answer)
		if errors.Is(err, calendar.ErrBad) {
			writeError(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), "that calendar item is not valid: "))
			return
		}
		if err != nil {
			writeError(w, http.StatusNotFound, "this invitation is not available")
			return
		}
		v, err := cs.GuestView(r.Context(), r.PathValue("secret"))
		if err != nil {
			writeError(w, http.StatusNotFound, "this invitation is not available")
			return
		}
		writeJSON(w, http.StatusOK, apiGuestPage(v))
	})
	mux.HandleFunc("GET /v1/guest/{secret}/ics", func(w http.ResponseWriter, r *http.Request) {
		guestHeaders(w)
		out, err := cs.GuestICS(r.Context(), r.PathValue("secret"))
		if err != nil {
			writeError(w, http.StatusNotFound, "this invitation is not available")
			return
		}
		writeICS(w, out, "event.ics", false)
	})
	route("GET "+g+"/calendar/feeds", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.Feeds(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := CalendarFeedList{Feeds: make([]CalendarFeed, 0, len(list))}
		for _, f := range list {
			out.Feeds = append(out.Feeds, apiFeed(f))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g+"/calendar/feeds", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateCalendarFeedRequest
		if !decode(w, r, &in) {
			return
		}
		cal := ""
		if in.CalendarId != nil {
			cal = *in.CalendarId
		}
		f, token, err := cs.CreateFeed(r.Context(), a, in.Name, cal)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, CalendarFeedCreated{Feed: apiFeed(f), Path: "/v1/feeds/calendar/" + token})
	})
	route("DELETE "+g+"/calendar/feeds/{feedId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.RevokeFeed(r.Context(), a, r.PathValue("feedId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// A feed's secret is its credential, so this route takes no sign-in. Every
	// failure answers the same, so a guess learns nothing.
	mux.HandleFunc("GET /v1/feeds/calendar/{secret}", func(w http.ResponseWriter, r *http.Request) {
		out, err := cs.FeedICS(r.Context(), r.PathValue("secret"))
		if err != nil {
			writeError(w, http.StatusNotFound, "no such feed")
			return
		}
		writeICS(w, out, "", true)
	})
	route("GET "+g+"/calendar/layers", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		h, err := cs.HiddenLayers(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, CalendarLayers{Hidden: nonNil(h)})
	})
	route("PUT "+g+"/calendar/layers", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CalendarLayers
		if !decode(w, r, &in) {
			return
		}
		if err := cs.SetHiddenLayers(r.Context(), a, in.Hidden); err != nil {
			fail(w, err)
			return
		}
		h, err := cs.HiddenLayers(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, CalendarLayers{Hidden: nonNil(h)})
	})

	route("POST "+g+"/events", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateCalendarEventRequest
		if !decode(w, r, &in) {
			return
		}
		e := calendar.EventInput{CalendarID: in.CalendarId, Title: in.Title, Start: in.Start, Zone: in.Zone, Audience: audience(in.Audience), ChangeID: in.ChangeId}
		for dst, src := range map[*string]*string{&e.Notes: in.Notes, &e.Location: in.Location, &e.End: in.End, &e.Rule: in.Rule, &e.Category: in.Category} {
			if src != nil {
				*dst = *src
			}
		}
		if in.ExDates != nil {
			e.ExDates = *in.ExDates
		}
		if in.RDates != nil {
			e.RDates = *in.RDates
		}
		if in.Reminders != nil {
			e.Reminders = *in.Reminders
		}
		if in.OnlyKinds != nil {
			e.OnlyKinds = *in.OnlyKinds
		}
		if in.ExceptKinds != nil {
			e.ExceptKinds = *in.ExceptKinds
		}
		out, err := cs.CreateEvent(r.Context(), a, e)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiEvent(out))
	})
	route("GET "+g+"/events/{eventId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		e, err := cs.GetEvent(r.Context(), a, r.PathValue("eventId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiEvent(e))
	})
	route("GET "+g+"/events/{eventId}/held-reminders", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		d, err := cs.HeldReminders(r.Context(), a, r.PathValue("eventId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Days []string `json:"days"`
		}{d})
	})
	patchOf := func(in EditCalendarEventRequest) calendar.Patch {
		return calendar.Patch{CalendarID: in.CalendarId, Title: in.Title, Notes: in.Notes, Location: in.Location, Category: in.Category, Start: in.Start, End: in.End, Zone: in.Zone, Rule: in.Rule, Reminders: in.Reminders, OnlyKinds: in.OnlyKinds, ExceptKinds: in.ExceptKinds}
	}
	route("PATCH "+g+"/events/{eventId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EditCalendarEventRequest
		if !decode(w, r, &in) {
			return
		}
		eid, ctx := r.PathValue("eventId"), r.Context()
		key := ""
		if in.OccurrenceKey != nil {
			key = *in.OccurrenceKey
		}
		var ev, nw calendar.Event
		var err error
		switch in.Scope {
		case Series:
			ev, err = cs.EditSeries(ctx, a, eid, in.BaseRevision, patchOf(in), in.ChangeId)
		case Following:
			if key == "" {
				writeError(w, http.StatusBadRequest, "name the occurrence to split from")
				return
			}
			ev, nw, err = cs.EditFuture(ctx, a, eid, in.BaseRevision, key, patchOf(in), in.ChangeId)
		case Occurrence:
			if key == "" {
				writeError(w, http.StatusBadRequest, "name the occurrence to change")
				return
			}
			switch {
			case in.Cancel != nil && *in.Cancel && in.Reset != nil && *in.Reset:
				writeError(w, http.StatusBadRequest, "send cancel or reset, not both")
				return
			case in.Cancel != nil && *in.Cancel:
				ev, err = cs.CancelOccurrence(ctx, a, eid, in.BaseRevision, key, in.ChangeId)
			case in.Reset != nil && *in.Reset:
				ev, err = cs.ResetOccurrence(ctx, a, eid, in.BaseRevision, key, in.ChangeId)
			default:
				o := calendar.Override{}
				for dst, src := range map[*string]*string{&o.Title: in.Title, &o.Notes: in.Notes, &o.Location: in.Location, &o.Start: in.Start, &o.End: in.End} {
					if src != nil {
						*dst = *src
					}
				}
				ev, err = cs.EditOccurrence(ctx, a, eid, in.BaseRevision, key, o, in.ChangeId)
			}
		default:
			writeError(w, http.StatusBadRequest, "scope is series, occurrence or following")
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		out := CalendarEventEdit{Event: apiEvent(ev)}
		if nw.ID != "" {
			n := apiEvent(nw)
			out.NewEvent = &n
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("DELETE "+g+"/events/{eventId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.DeleteEvent(r.Context(), a, r.PathValue("eventId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+g+"/events/{eventId}/invites", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.Invites(r.Context(), a, r.PathValue("eventId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiInvites(list))
	})
	route("PUT "+g+"/events/{eventId}/invites", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SetCalendarInvitesRequest
		if !decode(w, r, &in) {
			return
		}
		var req []calendar.InviteInput
		for _, i := range in.Invites {
			req = append(req, calendar.InviteInput{MemberID: i.Member, Required: i.Required != nil && *i.Required})
		}
		id := r.PathValue("eventId")
		if err := cs.Invite(r.Context(), a, id, req); err != nil {
			fail(w, err)
			return
		}
		list, err := cs.Invites(r.Context(), a, id)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiInvites(list))
	})
	route("PUT "+g+"/events/{eventId}/rsvp", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CalendarRsvpRequest
		if !decode(w, r, &in) {
			return
		}
		guests, occ := 0, ""
		if in.Guests != nil {
			guests = *in.Guests
		}
		if in.Occurrence != nil {
			occ = *in.Occurrence
		}
		if err := cs.Respond(r.Context(), a, r.PathValue("eventId"), occ, string(in.Response), guests); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	apiRide := func(r calendar.Ride) CalendarRide {
		return CalendarRide{EventId: r.EventID, Occurrence: r.Occurrence, Leg: CalendarRideLeg(r.Leg), Driver: r.Driver, Asked: r.Asked, AskedBy: r.AskedBy}
	}
	route("GET "+g+"/events/{eventId}/rides", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		rides, log, err := cs.Rides(r.Context(), a, r.PathValue("eventId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := CalendarRides{Rides: make([]CalendarRide, 0, len(rides)), Log: make([]CalendarRideLogEntry, 0, len(log))}
		for _, x := range rides {
			out.Rides = append(out.Rides, apiRide(x))
		}
		for _, e := range log {
			out.Log = append(out.Log, CalendarRideLogEntry{At: e.At, Actor: e.Actor, Occurrence: e.Occ, Leg: CalendarRideLogEntryLeg(e.Leg), Kind: CalendarRideLogEntryKind(e.Kind), From: e.From, To: e.To})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("PUT "+g+"/events/{eventId}/rides", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CalendarRideRequest
		if !decode(w, r, &in) {
			return
		}
		occ, member := "", ""
		if in.Occurrence != nil {
			occ = *in.Occurrence
		}
		if in.Member != nil {
			member = *in.Member
		}
		ride, err := cs.RideAct(r.Context(), a, r.PathValue("eventId"), occ, string(in.Leg), string(in.Action), member)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiRide(ride))
	})
	route("GET "+g+"/calendar/rides/waiting", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.RidesWaiting(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := CalendarRideList{Rides: make([]CalendarRide, 0, len(list))}
		for _, x := range list {
			out.Rides = append(out.Rides, apiRide(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+g+"/events/{eventId}/proposals", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.Proposals(r.Context(), a, r.PathValue("eventId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := CalendarProposalList{Proposals: []CalendarProposal{}}
		for _, p := range list {
			out.Proposals = append(out.Proposals, proposalOut(p))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g+"/events/{eventId}/proposals", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateCalendarProposalRequest
		if !decode(w, r, &in) {
			return
		}
		occ, end := "", ""
		if in.OccurrenceKey != nil {
			occ = *in.OccurrenceKey
		}
		if in.End != nil {
			end = *in.End
		}
		p, err := cs.Propose(r.Context(), a, r.PathValue("eventId"), occ, in.Start, end, in.AllDates != nil && *in.AllDates)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, proposalOut(p))
	})
	route("DELETE "+g+"/proposals/{proposalId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.WithdrawProposal(r.Context(), a, r.PathValue("proposalId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("PUT "+g+"/proposals/{proposalId}/vote", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in VoteCalendarProposalRequest
		if !decode(w, r, &in) {
			return
		}
		if err := cs.VoteProposal(r.Context(), a, r.PathValue("proposalId"), string(in.Vote)); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+g+"/proposals/{proposalId}/apply", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ApplyCalendarProposalRequest
		if !decode(w, r, &in) {
			return
		}
		ev, err := cs.ApplyProposal(r.Context(), a, r.PathValue("proposalId"), in.BaseRevision, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiEvent(ev))
	})
	route("GET "+g+"/events/{eventId}/leave-by", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		l, ok, err := cs.LeaveBy(r.Context(), a, r.PathValue("eventId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := CalendarLeaveBy{}
		if ok {
			out = leaveOut(l)
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("PUT "+g+"/events/{eventId}/leave-by", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SetCalendarLeaveByRequest
		if !decode(w, r, &in) {
			return
		}
		l := calendar.LeaveBy{PrepMinutes: calendar.DefaultPrepMinutes, BufferMinutes: calendar.DefaultBufferMinutes}
		if in.TravelMinutes != nil {
			l.TravelMinutes = *in.TravelMinutes
		}
		if in.PrepMinutes != nil {
			l.PrepMinutes = *in.PrepMinutes
		}
		if in.BufferMinutes != nil {
			l.BufferMinutes = *in.BufferMinutes
		}
		trip := ""
		if in.SavedTripId != nil {
			trip = *in.SavedTripId
		}
		got, err := cs.SetLeaveBy(r.Context(), a, r.PathValue("eventId"), &l, trip)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, leaveOut(got))
	})
	route("DELETE "+g+"/events/{eventId}/leave-by", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if _, err := cs.SetLeaveBy(r.Context(), a, r.PathValue("eventId"), nil, ""); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+g+"/events/{eventId}/rsvp-by", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		at, ok, err := cs.RSVPBy(r.Context(), a, r.PathValue("eventId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := CalendarRsvpBy{}
		if ok {
			out.DueAt = &at
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("PUT "+g+"/events/{eventId}/rsvp-by", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CalendarRsvpBy
		if !decode(w, r, &in) {
			return
		}
		var due time.Time
		if in.DueAt != nil {
			due = *in.DueAt
		}
		if err := cs.SetRSVPBy(r.Context(), a, r.PathValue("eventId"), due); err != nil {
			fail(w, err)
			return
		}
		out := CalendarRsvpBy{}
		if !due.IsZero() {
			out.DueAt = &due
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+g+"/calendar/hints", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		from, err1 := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
		to, err2 := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
		if err1 != nil || err2 != nil {
			writeError(w, http.StatusBadRequest, "from and to must look like 2026-12-25T00:00:00Z")
			return
		}
		list, err := cs.Hints(r.Context(), a, from, to)
		if err != nil {
			fail(w, err)
			return
		}
		out := CalendarHints{Hints: make([]CalendarHint, 0, len(list))}
		for _, x := range list {
			h := CalendarHint{Kind: CalendarHintKind(x.Kind), EventId: x.EventID, Occurrence: x.Occurrence, Title: x.Title, Start: x.Start}
			if x.Leg != "" {
				l := CalendarHintLeg(x.Leg)
				h.Leg = &l
			}
			if x.Member != "" {
				m := x.Member
				h.Member = &m
			}
			if x.OtherEvent != "" {
				o, st, rt := x.OtherEvent, x.OtherStart, x.OtherRoutine
				h.Other, h.OtherStart, h.OtherIsRoutine = &o, &st, &rt
			}
			out.Hints = append(out.Hints, h)
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+g+"/calendar/invitations", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.Invitations(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := CalendarInvitationList{Invitations: make([]CalendarInvitation, 0, len(list))}
		for _, i := range list {
			out.Invitations = append(out.Invitations, CalendarInvitation{EventId: i.EventID, Title: i.Title, Start: i.Start, Zone: i.Zone, AllDay: i.AllDay, Required: i.Required, Response: CalendarInvitationResponse(i.Response), RsvpBy: rsvpPtr(i.RSVPBy)})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g+"/events/{eventId}/restore", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.RestoreEvent(r.Context(), a, r.PathValue("eventId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+g+"/events/{eventId}/impact", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in EditCalendarEventRequest
		if !decode(w, r, &in) {
			return
		}
		im, err := cs.PreviewSeries(r.Context(), a, r.PathValue("eventId"), patchOf(in))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, CalendarImpact{Dropped: nonNil(im.Dropped)})
	})
}

func rsvpPtr(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func leaveOut(l calendar.LeaveBy) CalendarLeaveBy {
	t, p, b := l.TravelMinutes, l.PrepMinutes, l.BufferMinutes
	return CalendarLeaveBy{TravelMinutes: &t, PrepMinutes: &p, BufferMinutes: &b}
}

func proposalOut(p calendar.Proposal) CalendarProposal {
	out := CalendarProposal{Id: p.ID, EventId: p.EventID, Start: p.Start, ProposedBy: p.ProposedBy, CreatedAt: p.CreatedAt, YesCount: p.Yes, NoCount: p.No, MyClash: p.MyClash}
	if p.AllDates {
		t := true
		out.AllDates = &t
	}
	if p.Occurrence != "" {
		o := p.Occurrence
		out.OccurrenceKey = &o
	}
	if p.End != "" {
		e := p.End
		out.End = &e
	}
	if p.MyVote != "" {
		v := CalendarProposalMyVote(p.MyVote)
		out.MyVote = &v
	}
	if p.Votes != nil {
		vs := []CalendarProposalVote{}
		for _, v := range p.Votes {
			vs = append(vs, CalendarProposalVote{MemberId: v.MemberID, Vote: CalendarProposalVoteVote(v.Vote), Clash: v.Clash})
		}
		out.Votes = &vs
	}
	return out
}
