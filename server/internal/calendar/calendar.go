// Package calendar holds calendars (the layers a person turns on and off) and
// the events in them (spec Calendar, 06P and 06Q). Both are records in the
// common store, so audience, revisions, the recycle bin and the change feed
// all apply. The calendar says where an event belongs; the event's own
// audience says who sees it, so one appointment can be shared from a private
// calendar without sharing the rest (06P). Repeats are read with the S13
// recurrence engine, in the event's own named time zone.
package calendar

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/pretendgineering/famlogic/server/internal/safefetch"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/polls"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Family is the record family and the permission area.
const Family = "calendar"

// Record kinds, kept in the payload.
const (
	kindCalendar = "calendar"
	kindEvent    = "event"
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that calendar item is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Palette is the set of calendar colours (proposed). A calendar stores a
// name, never a colour value, so every client draws the same colour from its
// own theme and a dark theme can adjust it without changing the data.
var Palette = []string{"red", "orange", "yellow", "green", "teal", "blue", "indigo", "purple", "pink", "brown", "gray"}

var iconRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// Service stores and reads calendars and events.
type Service struct {
	DB      *sql.DB
	Records *records.Service
	Now     func() time.Time
	// Notify sends reminders; nil turns them off.
	Notify Notifier
	// Kind says a person's kind of day on a date (a membership id and a day); nil means reminders never wait for it.
	Kind func(ctx context.Context, group, subject, date string) (kind, setBy string, err error)
	// Zone is a person's home time zone; nil means UTC.
	Zone func(ctx context.Context, group, member string) string
	// Trips gives the minutes of one of the actor's saved trips, for leave-by
	// reminders. Nil turns "use a saved trip" off; typed minutes still work.
	Trips func(ctx context.Context, a Actor, id string) (int, error)
	// Routines reads when routines are due, for conflict hints; nil leaves that hint out.
	Routines RoutineSlots
	// Fetch reads outside calendars; nil turns subscribing off.
	Fetch *safefetch.Fetcher
	// Polls re-aligns the polls on an event when its audience changes; nil leaves them as they are.
	Polls PollRealigner
	// Dates supplies birthdays and other yearly dates; nil leaves that layer empty.
	Dates DateSource
	// Days supplies the layer of days with a kind set for a person; nil leaves that layer empty.
	Days DaySource
}

// PollRealigner is what the calendar needs from the polls service: after an
// event's audience changes, every poll on it follows.
type PollRealigner interface {
	Realign(ctx context.Context, group, hostID string, info polls.HostInfo) (int, error)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Actor is who is acting, in one group.
type Actor = records.Actor

// Calendar is a calendar as its reader sees it.
type Calendar struct {
	ID          string
	Revision    int
	Name        string
	Color       string
	Icon        string
	Description string
	// Source names the module that generates a read-only calendar (such as
	// birthdays); empty for a calendar people make.
	Source   string
	ReadOnly bool
	Owner    string
	Private  bool
	Audience policy.Audience
	// Can lists what the reader may do with this calendar under its sharing
	// rules (03F): view, add_items, check_off, edit_items, remove_items,
	// rename, change_sharing, delete_list. The server enforces each one.
	Can []string
}

// CalendarInput is a new calendar. Personal calendars are private by default:
// nil Audience means private.
type CalendarInput struct {
	Name, Color, Icon, Description string
	Audience                       *policy.Audience
	ChangeID                       string
}

func validText(s string, max int) bool {
	return utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}

func validColor(c string) bool {
	for _, p := range Palette {
		if p == c {
			return true
		}
	}
	return false
}

func (in CalendarInput) check() error {
	if n := strings.TrimSpace(in.Name); n == "" || !validText(n, 80) {
		return fmt.Errorf("%w: give the calendar a name of up to 80 characters", ErrBad)
	}
	if in.Color != "" && !validColor(in.Color) {
		return fmt.Errorf("%w: colour is one of %s", ErrBad, strings.Join(Palette, ", "))
	}
	if in.Icon != "" && !iconRe.MatchString(in.Icon) {
		return fmt.Errorf("%w: an icon name uses lower-case letters, digits and hyphens", ErrBad)
	}
	if !validText(in.Description, 2000) {
		return fmt.Errorf("%w: the description is too long", ErrBad)
	}
	return nil
}

// CreateCalendar makes a calendar, private unless an audience is named.
func (s *Service) CreateCalendar(ctx context.Context, a Actor, in CalendarInput) (Calendar, error) {
	if err := in.check(); err != nil {
		return Calendar{}, err
	}
	if in.ChangeID == "" {
		return Calendar{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	class, aud := classFor(in.Audience)
	color := in.Color
	if color == "" {
		color = "blue"
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: class, Audience: aud, ChangeID: in.ChangeID,
		Payload: map[string]any{"kind": kindCalendar, "name": strings.TrimSpace(in.Name), "color": color, "icon": in.Icon, "description": in.Description, "source": "", "readonly": false}})
	if err != nil {
		return Calendar{}, err
	}
	if rules := defaultRules(aud, res.Record.OwnerID); len(rules) > 0 {
		if err := s.Records.SetShares(ctx, a, res.Record.ID, rules, in.ChangeID+":share"); err != nil {
			return Calendar{}, err
		}
	}
	return s.GetCalendar(ctx, a, res.Record.ID)
}

// classFor maps an optional audience to a record class: nothing or private
// means private; anything else is shared with that audience.
func classFor(a *policy.Audience) (string, policy.Audience) {
	if a == nil || a.Kind == policy.AudiencePrivate || a.Kind == "" {
		return records.ClassPrivate, policy.Audience{Kind: policy.AudiencePrivate}
	}
	return records.ClassShared, *a
}

// EditCalendar changes a calendar's name, colour, icon or description. A nil
// field is left alone. A calendar a module generates cannot be edited.
func (s *Service) EditCalendar(ctx context.Context, a Actor, id string, base int, name, color, icon, description *string, changeID string) (Calendar, error) {
	cur, err := s.GetCalendar(ctx, a, id)
	if err != nil {
		return Calendar{}, err
	}
	if cur.ReadOnly {
		return Calendar{}, fmt.Errorf("%w: this calendar is generated and cannot be edited", ErrBad)
	}
	patch := map[string]any{}
	if name != nil {
		patch["name"] = strings.TrimSpace(*name)
	}
	if color != nil {
		patch["color"] = *color
	}
	if icon != nil {
		patch["icon"] = *icon
	}
	if description != nil {
		patch["description"] = *description
	}
	in := CalendarInput{Name: or(name, cur.Name), Color: or(color, cur.Color), Icon: or(icon, cur.Icon), Description: or(description, cur.Description)}
	if err := in.check(); err != nil {
		return Calendar{}, err
	}
	if err := s.calendarCan(ctx, a, id, "rename"); err != nil {
		return Calendar{}, err
	}
	if _, err := s.Records.Update(ctx, a, id, base, patch, changeID); err != nil {
		return Calendar{}, err
	}
	return s.GetCalendar(ctx, a, id)
}

func or(p *string, def string) string {
	if p != nil {
		return *p
	}
	return def
}

// GetCalendar returns one calendar the actor may read.
func (s *Service) GetCalendar(ctx context.Context, a Actor, id string) (Calendar, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return Calendar{}, err
	}
	if r.Family != Family || str(r.Payload, "kind") != kindCalendar {
		return Calendar{}, ErrNotFound
	}
	c := calendarOf(r)
	if err := s.fillCan(ctx, a, &c); err != nil {
		return Calendar{}, err
	}
	return c, nil
}

// ListCalendars returns the calendars the actor may read, oldest first.
func (s *Service) ListCalendars(ctx context.Context, a Actor) ([]Calendar, error) {
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	var out []Calendar
	for i := len(recs) - 1; i >= 0; i-- {
		if str(recs[i].Payload, "kind") == kindCalendar {
			c := calendarOf(recs[i])
			if err := s.fillCan(ctx, a, &c); err != nil {
				return nil, err
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// DeleteCalendar moves a calendar to the recycle bin. Events in it stay where
// they are and keep their own audience; they show with no calendar name.
func (s *Service) DeleteCalendar(ctx context.Context, a Actor, id string) error {
	if _, err := s.GetCalendar(ctx, a, id); err != nil {
		return err
	}
	if err := s.calendarCan(ctx, a, id, "delete_list"); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}

func calendarOf(r records.Record) Calendar {
	p := r.Payload
	c := Calendar{ID: r.ID, Revision: r.Revision, Name: str(p, "name"), Color: str(p, "color"), Icon: str(p, "icon"), Description: str(p, "description"),
		Source: str(p, "source"), Owner: r.OwnerID, Private: r.Class == records.ClassPrivate, Audience: r.Audience}
	c.ReadOnly, _ = p["readonly"].(bool)
	if c.Private {
		c.Audience = policy.Audience{Kind: policy.AudiencePrivate}
	}
	return c
}

// Override changes one occurrence of a repeating event. Empty fields keep the
// series value.
type Override struct {
	Cancelled bool
	Title     string
	Notes     string
	Location  string
	Start     string // a wall-clock time in the event's zone: the occurrence moved
	End       string
}

// Event is an event as its reader sees it.
type Event struct {
	ID         string
	Revision   int
	UID        string
	CalendarID string
	Title      string
	Notes      string
	Location   string
	Category   string
	// Start and End are wall-clock times in Zone ("2026-12-25T09:00:00"), or
	// dates for an all-day event. An all-day End is the day after the last day,
	// as in iCalendar; empty means one day. A timed End may be empty for a
	// moment in time.
	Start, End string
	Zone       string
	AllDay     bool
	Rule       string
	ExDates    []string
	RDates     []string
	Overrides  map[string]Override
	// SplitFrom is the event this series was split from by "this and
	// following".
	SplitFrom string
	Owner     string
	Private   bool
	Audience  policy.Audience
	// Reminders are how many minutes before it starts each reminder goes out.
	Reminders []int
	// OnlyKinds and ExceptKinds optionally hold a reminder back from a person whose kind of day does not fit (Proposed). Urgent and Safety notices never use them.
	OnlyKinds, ExceptKinds []string
	// Extra are properties a calendar app added that FamLogic has no field
	// for; they are kept and sent back.
	Extra []string
	// Follows is true while the event has no audience of its own and so
	// goes wherever its calendar's sharing goes.
	Follows bool
}

// EventInput is a new event. CalendarID is required: where an event belongs is
// chosen on purpose (06P). A nil Audience follows the calendar.
type EventInput struct {
	CalendarID string
	Title      string
	Notes      string
	Location   string
	// Category is an optional short label (up to 40 characters) other modules
	// can match on, for example to offer a packing checklist.
	Category               string
	Start, End             string
	Zone                   string
	Rule                   string
	ExDates                []string
	RDates                 []string
	Audience               *policy.Audience
	Reminders              []int
	OnlyKinds, ExceptKinds []string
	ChangeID               string
	// UID, Overrides and Extra come from a calendar app (CalDAV); people
	// making an event in FamLogic leave them empty.
	UID       string
	Overrides map[string]Override
	Extra     []string
}

func (in EventInput) check() (allDay bool, err error) {
	if err := checkReminders(in.Reminders); err != nil {
		return false, err
	}
	if t := strings.TrimSpace(in.Title); t == "" || !validText(t, 200) {
		return false, fmt.Errorf("%w: give the event a title of up to 200 characters", ErrBad)
	}
	if !validText(in.Notes, 20000) || !validText(in.Location, 300) || !validCategory(in.Category) {
		return false, fmt.Errorf("%w: the notes or place are too long", ErrBad)
	}
	if in.CalendarID == "" {
		return false, fmt.Errorf("%w: choose a calendar for it", ErrBad)
	}
	return checkTimes(in.Start, in.End, in.Zone, in.Rule, in.ExDates, in.RDates)
}

func checkTimes(start, end, zone, rule string, ex, rd []string) (bool, error) {
	if _, err := jobs.LoadZone(zone); err != nil || zone == "" {
		return false, fmt.Errorf("%w: choose a time zone by name, such as Europe/London", ErrBad)
	}
	s, err := jobs.ParseLocal(start)
	if err != nil {
		return false, fmt.Errorf("%w: start must look like 2026-12-25T09:00:00 or 2026-12-25", ErrBad)
	}
	if end != "" {
		e, err := jobs.ParseLocal(end)
		if err != nil || e.DateOnly() != s.DateOnly() {
			return false, fmt.Errorf("%w: the end must match the start (both dates, or both date and time)", ErrBad)
		}
		if e.Before(s) {
			return false, fmt.Errorf("%w: the event cannot end before it starts", ErrBad)
		}
	}
	if strings.TrimSpace(rule) != "" {
		if _, err := jobs.ParseRule(rule); err != nil {
			return false, fmt.Errorf("%w: %v", ErrBad, err)
		}
	}
	for _, x := range append(append([]string(nil), ex...), rd...) {
		if _, err := jobs.ParseLocal(x); err != nil {
			return false, fmt.Errorf("%w: %q is not a date or time", ErrBad, x)
		}
	}
	if len(ex)+len(rd) > 500 {
		return false, fmt.Errorf("%w: too many exceptions", ErrBad)
	}
	return s.DateOnly(), nil
}

// CreateEvent adds an event to a calendar the actor can read. Without an
// audience it follows the calendar; with one, it is shared as named, which may
// be wider than the calendar (sharing one appointment, 06P).
func (s *Service) CreateEvent(ctx context.Context, a Actor, in EventInput) (Event, error) {
	allDay, err := in.check()
	if err != nil {
		return Event{}, err
	}
	if in.ChangeID == "" {
		return Event{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	cal, err := s.GetCalendar(ctx, a, in.CalendarID)
	if err != nil {
		return Event{}, fmt.Errorf("%w: choose a calendar for it", ErrBad)
	}
	if cal.ReadOnly {
		return Event{}, fmt.Errorf("%w: this calendar is generated and cannot take events", ErrBad)
	}
	if err := s.calendarCan(ctx, a, in.CalendarID, "add_items"); err != nil {
		return Event{}, err
	}
	var class string
	var audience policy.Audience
	if in.Audience == nil {
		me, err := s.membership(ctx, a)
		if err != nil {
			return Event{}, err
		}
		class, audience = records.FollowAudience(cal.Owner, calClass(cal), cal.Audience, me)
	} else {
		class, audience = classFor(in.Audience)
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: class, Audience: audience, ChangeID: in.ChangeID,
		Payload: eventPayload(in, allDay, firstNonEmpty(in.UID, ids.New("uid", s.now())+"@famlogic"))})
	if err != nil {
		return Event{}, err
	}
	return eventOf(res.Record), nil
}

func eventPayload(in EventInput, allDay bool, uid string) map[string]any {
	return map[string]any{"kind": kindEvent, "uid": uid, "calendar": in.CalendarID, "title": strings.TrimSpace(in.Title), "notes": in.Notes, "location": in.Location,
		"category": strings.TrimSpace(in.Category), "start": in.Start, "end": in.End, "zone": in.Zone, "allday": allDay, "rule": strings.TrimSpace(in.Rule),
		"exdates": strList(in.ExDates), "rdates": strList(in.RDates), "overrides": overridesAny(in.Overrides), "follows": in.Audience == nil, "reminders": intsAny(in.Reminders), "extra": strList(in.Extra), "onlyKinds": strList(in.OnlyKinds), "exceptKinds": strList(in.ExceptKinds)}
}

func strList(in []string) []any {
	out := make([]any, 0, len(in))
	for _, x := range in {
		out = append(out, x)
	}
	return out
}

// GetEvent returns one event the actor may read.
func (s *Service) GetEvent(ctx context.Context, a Actor, id string) (Event, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return Event{}, err
	}
	if r.Family != Family || str(r.Payload, "kind") != kindEvent {
		return Event{}, ErrNotFound
	}
	return eventOf(r), nil
}

// DeleteEvent moves an event, with all its repeats, to the recycle bin.
func (s *Service) DeleteEvent(ctx context.Context, a Actor, id string) error {
	ev, err := s.GetEvent(ctx, a, id)
	if err != nil {
		return err
	}
	if err := s.eventCan(ctx, a, ev, "remove_items"); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}

// RestoreEvent brings a deleted event back.
func (s *Service) RestoreEvent(ctx context.Context, a Actor, id string) error {
	if err := s.Records.Restore(ctx, a, id); err != nil {
		return err
	}
	// Its calendar's sharing may have changed while it was in the bin.
	if ev, err := s.GetEvent(ctx, a, id); err == nil && ev.Follows && ev.CalendarID != "" {
		_ = s.syncReaders(ctx, a.GroupID, ev)
	}
	return nil
}

func eventOf(r records.Record) Event {
	p := r.Payload
	e := Event{ID: r.ID, Revision: r.Revision, UID: str(p, "uid"), CalendarID: str(p, "calendar"), Title: str(p, "title"), Notes: str(p, "notes"), Location: str(p, "location"), Category: str(p, "category"),
		Start: str(p, "start"), End: str(p, "end"), Zone: str(p, "zone"), Rule: str(p, "rule"), ExDates: strs(p, "exdates"), RDates: strs(p, "rdates"),
		SplitFrom: str(p, "split_from"), Owner: r.OwnerID, Private: r.Class == records.ClassPrivate, Audience: r.Audience, Overrides: map[string]Override{}}
	e.AllDay, _ = p["allday"].(bool)
	e.Follows, _ = p["follows"].(bool)
	e.Reminders = ints(p, "reminders")
	e.OnlyKinds, e.ExceptKinds = strs(p, "onlyKinds"), strs(p, "exceptKinds")
	e.Extra = strs(p, "extra")
	if e.Private {
		e.Audience = policy.Audience{Kind: policy.AudiencePrivate}
	}
	if m, ok := p["overrides"].(map[string]any); ok {
		for k, v := range m {
			if o, ok := v.(map[string]any); ok {
				c, _ := o["cancelled"].(bool)
				e.Overrides[k] = Override{Cancelled: c, Title: str(o, "title"), Notes: str(o, "notes"), Location: str(o, "location"), Start: str(o, "start"), End: str(o, "end")}
			}
		}
	}
	return e
}

func str(m map[string]any, k string) string { v, _ := m[k].(string); return v }

func ints(m map[string]any, k string) []int {
	var out []int
	if l, ok := m[k].([]any); ok {
		for _, x := range l {
			if f, ok := x.(float64); ok {
				out = append(out, int(f))
			}
		}
	}
	return out
}

func intsAny(in []int) []any {
	out := make([]any, 0, len(in))
	for _, x := range in {
		out = append(out, x)
	}
	return out
}

func strs(m map[string]any, k string) []string {
	var out []string
	if l, ok := m[k].([]any); ok {
		for _, x := range l {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

// MaxCategory is the longest event category label.
const MaxCategory = 40

func validCategory(c string) bool {
	c = strings.TrimSpace(c)
	return len([]rune(c)) <= MaxCategory && !strings.ContainsAny(c, "\r\n")
}
