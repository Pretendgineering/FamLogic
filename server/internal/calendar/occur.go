package calendar

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Instance is one showing of an event on the calendar: a single event, or one
// occurrence of a repeating one.
type Instance struct {
	EventID       string
	CalendarID    string
	OccurrenceKey string // the occurrence's wall-clock start in the series, before any move
	Title         string
	Notes         string
	Location      string
	Zone          string
	Start, End    time.Time
	AllDay        bool
	Recurring     bool
	Moved         bool // this occurrence was moved or edited on its own
	Derived       bool // computed from another source (birthdays); not an event, so nothing can change it here
	SubjectRef    string
}

// MaxWindow is the longest span Occurrences answers for.
const MaxWindow = 400 * 24 * time.Hour

const maxInstances = 5000

func (e Event) schedule() (jobs.Schedule, error) {
	loc, err := jobs.LoadZone(e.Zone)
	if err != nil {
		return jobs.Schedule{}, err
	}
	start, err := jobs.ParseLocal(e.Start)
	if err != nil {
		return jobs.Schedule{}, err
	}
	sc := jobs.Schedule{Start: start, Zone: loc}
	if strings.TrimSpace(e.Rule) != "" {
		if sc.Rule, err = jobs.ParseRule(e.Rule); err != nil {
			return sc, err
		}
	}
	for _, x := range e.ExDates {
		l, err := jobs.ParseLocal(x)
		if err != nil {
			return sc, err
		}
		sc.ExDates = append(sc.ExDates, l)
	}
	for _, x := range e.RDates {
		l, err := jobs.ParseLocal(x)
		if err != nil {
			return sc, err
		}
		sc.RDates = append(sc.RDates, l)
	}
	return sc, nil
}

// duration is how long the event lasts on the wall clock.
func (e Event) duration() time.Duration {
	s, _ := jobs.ParseLocal(e.Start)
	if e.End == "" {
		if e.AllDay {
			return 24 * time.Hour
		}
		return 0
	}
	en, _ := jobs.ParseLocal(e.End)
	return en.Minus(s)
}

// Occurrences lists what shows in [from, to): events the actor may read, with
// repeats expanded and single-occurrence edits applied.
func (s *Service) Occurrences(ctx context.Context, a Actor, from, to time.Time) ([]Instance, error) {
	if !from.Before(to) || to.Sub(from) > MaxWindow {
		return nil, fmt.Errorf("%w: ask for a window of up to %d days", ErrBad, int(MaxWindow.Hours()/24))
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	var out []Instance
	for _, r := range recs {
		if str(r.Payload, "kind") != kindEvent {
			continue
		}
		ev := eventOf(r)
		inst, err := ev.instances(from, to)
		if err != nil {
			continue // a stored event that no longer parses is left out, not shown wrongly
		}
		out = append(out, inst...)
		if len(out) > maxInstances {
			return nil, fmt.Errorf("%w: too many events in that window; ask for a shorter one", ErrBad)
		}
	}
	out = append(out, s.birthdayInstances(ctx, a, from, to)...)
	out = append(out, s.dayKindInstances(ctx, a, from, to)...)
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Start.Equal(out[j].Start) {
			return out[i].Start.Before(out[j].Start)
		}
		return out[i].EventID < out[j].EventID
	})
	return out, nil
}

// ScreenInstances lists what a shared screen may show in [from, to): events on
// the household's own shared calendar, never a private or selected-people
// event, and with notes and place removed so only the title and time reach a
// wall. It runs with no account, so the caller must already have checked that
// the screen may show the calendar. A window is at most 62 days.
func (s *Service) ScreenInstances(ctx context.Context, groupID string, from, to time.Time) ([]Instance, error) {
	if !from.Before(to) || to.Sub(from) > 62*24*time.Hour {
		return nil, fmt.Errorf("%w: ask for a window of up to 62 days", ErrBad)
	}
	recs, err := s.Records.ListUnfiltered(ctx, groupID, Family)
	if err != nil {
		return nil, err
	}
	var out []Instance
	for _, r := range recs {
		if str(r.Payload, "kind") != kindEvent || r.Class == records.ClassPrivate || r.Audience.Kind != policy.AudienceEveryone {
			continue
		}
		inst, err := eventOf(r).instances(from, to)
		if err != nil {
			continue
		}
		out = append(out, inst...)
		if len(out) > maxInstances {
			return nil, fmt.Errorf("%w: too many events in that window", ErrBad)
		}
	}
	for i := range out {
		out[i].Notes, out[i].Location = "", ""
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Start.Equal(out[j].Start) {
			return out[i].Start.Before(out[j].Start)
		}
		return out[i].EventID < out[j].EventID
	})
	return out, nil
}

func (e Event) instances(from, to time.Time) ([]Instance, error) {
	sc, err := e.schedule()
	if err != nil {
		return nil, err
	}
	d := e.duration()
	recurring := sc.Rule != nil || len(sc.RDates) > 0
	mk := func(key jobs.Local, o Override, moved bool) Instance {
		startL := key
		if o.Start != "" {
			startL, _ = jobs.ParseLocal(o.Start)
		}
		dur := d
		switch {
		case o.End != "":
			en, _ := jobs.ParseLocal(o.End)
			dur = en.Minus(startL)
		case o.Start != "":
			// a moved occurrence keeps its length
		}
		endL := startL.Plus(dur)
		in := Instance{EventID: e.ID, CalendarID: e.CalendarID, OccurrenceKey: key.String(), Title: e.Title, Notes: e.Notes, Location: e.Location, Zone: e.Zone,
			Start: startL.In(sc.Zone), End: endL.In(sc.Zone), AllDay: e.AllDay, Recurring: recurring, Moved: moved}
		if o.Title != "" {
			in.Title = o.Title
		}
		if o.Notes != "" {
			in.Notes = o.Notes
		}
		if o.Location != "" {
			in.Location = o.Location
		}
		return in
	}
	overlaps := func(i Instance) bool {
		if i.End.Equal(i.Start) {
			return !i.Start.Before(from) && i.Start.Before(to)
		}
		return i.Start.Before(to) && i.End.After(from)
	}
	var out []Instance
	// Occurrences that start before the window can still run into it.
	occ, err := sc.Occurrences(from.Add(-d-48*time.Hour), to, maxInstances)
	if err != nil {
		return nil, err
	}
	for _, o := range occ {
		ov, has := e.Overrides[o.Key]
		if has && (ov.Cancelled || ov.Start != "") {
			continue // handled below, where its moved position is known
		}
		if i := mk(o.Local, ov, has); overlaps(i) {
			out = append(out, i)
		}
	}
	for k, ov := range e.Overrides {
		if ov.Cancelled || ov.Start == "" {
			continue
		}
		key, err := jobs.ParseLocal(k)
		if err != nil {
			continue
		}
		if i := mk(key, ov, true); overlaps(i) {
			out = append(out, i)
		}
	}
	return out, nil
}

// isOccurrence reports whether key names a real occurrence of the event's
// series (cancelled or not).
func (e Event) isOccurrence(key string) bool {
	k, err := jobs.ParseLocal(key)
	if err != nil {
		return false
	}
	sc, err := e.schedule()
	if err != nil {
		return false
	}
	sc.ExDates = nil
	at := k.In(sc.Zone)
	occ, err := sc.Occurrences(at.Add(-72*time.Hour), at.Add(72*time.Hour), 0)
	if err != nil {
		return false
	}
	for _, o := range occ {
		if o.Key == key {
			return true
		}
	}
	return false
}

func overrideAny(o Override) map[string]any {
	m := map[string]any{}
	if o.Cancelled {
		m["cancelled"] = true
	}
	for k, v := range map[string]string{"title": o.Title, "notes": o.Notes, "location": o.Location, "start": o.Start, "end": o.End} {
		if v != "" {
			m[k] = v
		}
	}
	return m
}

func overridesAny(m map[string]Override) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = overrideAny(v)
	}
	return out
}

// EditOccurrence changes one occurrence of a repeating event: its title, notes
// or place, or where it falls, or cancels it. The series and every other
// occurrence are untouched, and the event keeps its identity and UID.
func (s *Service) EditOccurrence(ctx context.Context, a Actor, id string, base int, key string, o Override, changeID string) (Event, error) {
	ev, err := s.GetEvent(ctx, a, id)
	if err != nil {
		return Event{}, err
	}
	if err := s.eventCan(ctx, a, ev, "edit_items"); err != nil {
		return Event{}, err
	}
	if !ev.isOccurrence(key) {
		return Event{}, fmt.Errorf("%w: %s is not one of this event's dates", ErrBad, key)
	}
	if !validText(o.Title, 200) || !validText(o.Notes, 20000) || !validText(o.Location, 300) {
		return Event{}, fmt.Errorf("%w: the title, notes or place are too long", ErrBad)
	}
	if o.Start != "" || o.End != "" {
		start := o.Start
		if start == "" {
			start = key
		}
		if _, err := checkTimes(start, o.End, ev.Zone, "", nil, nil); err != nil {
			return Event{}, err
		}
		if k, _ := jobs.ParseLocal(key); k.DateOnly() != ev.AllDay {
			return Event{}, fmt.Errorf("%w: keep the same kind of time as the event", ErrBad)
		}
		if l, _ := jobs.ParseLocal(start); l.DateOnly() != ev.AllDay {
			return Event{}, fmt.Errorf("%w: keep the same kind of time as the event", ErrBad)
		}
	}
	ov := ev.Overrides
	ov[key] = o
	res, err := s.Records.Update(ctx, a, id, base, map[string]any{"overrides": overridesAny(ov)}, changeID)
	if err != nil {
		return Event{}, err
	}
	return eventOf(res.Record), nil
}

// CancelOccurrence removes one occurrence from the calendar and keeps a record
// that it was cancelled.
func (s *Service) CancelOccurrence(ctx context.Context, a Actor, id string, base int, key, changeID string) (Event, error) {
	ev, err := s.GetEvent(ctx, a, id)
	if err != nil {
		return Event{}, err
	}
	if err := s.eventCan(ctx, a, ev, "remove_items"); err != nil {
		return Event{}, err
	}
	return s.EditOccurrence(ctx, a, id, base, key, Override{Cancelled: true}, changeID)
}

// ResetOccurrence undoes a single-occurrence edit or cancellation.
func (s *Service) ResetOccurrence(ctx context.Context, a Actor, id string, base int, key, changeID string) (Event, error) {
	ev, err := s.GetEvent(ctx, a, id)
	if err != nil {
		return Event{}, err
	}
	if err := s.eventCan(ctx, a, ev, "edit_items"); err != nil {
		return Event{}, err
	}
	delete(ev.Overrides, key)
	res, err := s.Records.Update(ctx, a, id, base, map[string]any{"overrides": overridesAny(ev.Overrides)}, changeID)
	if err != nil {
		return Event{}, err
	}
	return eventOf(res.Record), nil
}

// Patch is a change to a whole series; a nil field is left alone.
type Patch struct {
	CalendarID, Title, Notes, Location *string
	Category                           *string
	Start, End, Zone, Rule             *string
	Reminders                          *[]int
	OnlyKinds, ExceptKinds             *[]string
}

func (p Patch) apply(e Event) Event {
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = *v
		}
	}
	set(&e.CalendarID, p.CalendarID)
	set(&e.Title, p.Title)
	set(&e.Notes, p.Notes)
	set(&e.Location, p.Location)
	set(&e.Category, p.Category)
	set(&e.Start, p.Start)
	set(&e.End, p.End)
	set(&e.Zone, p.Zone)
	set(&e.Rule, p.Rule)
	if p.Reminders != nil {
		e.Reminders = *p.Reminders
	}
	if p.OnlyKinds != nil {
		e.OnlyKinds = *p.OnlyKinds
	}
	if p.ExceptKinds != nil {
		e.ExceptKinds = *p.ExceptKinds
	}
	return e
}

// Impact says what an edit to the series would do to the single-occurrence
// edits already made, before it is applied (the preview the spec asks for).
type Impact struct {
	// Dropped lists occurrence keys with their own edit or cancellation that no
	// longer exist after the change, so those edits would be lost.
	Dropped []string
}

func (e Event) merged(p Patch) (Event, error) {
	n := p.apply(e)
	if n.Title = strings.TrimSpace(n.Title); n.Title == "" || !validText(n.Title, 200) || !validText(n.Notes, 20000) || !validText(n.Location, 300) || !validCategory(n.Category) {
		return e, fmt.Errorf("%w: give the event a title of up to 200 characters", ErrBad)
	}
	allDay, err := checkTimes(n.Start, n.End, n.Zone, n.Rule, n.ExDates, n.RDates)
	if err != nil {
		return e, err
	}
	if allDay != e.AllDay {
		return e, fmt.Errorf("%w: switch between all-day and timed by making a new event", ErrBad)
	}
	if err := checkReminders(n.Reminders); err != nil {
		return e, err
	}
	n.Rule = strings.TrimSpace(n.Rule)
	return n, nil
}

func (e Event) impact(n Event) Impact {
	var im Impact
	for k := range e.Overrides {
		if !n.isOccurrence(k) {
			im.Dropped = append(im.Dropped, k)
		}
	}
	sort.Strings(im.Dropped)
	return im
}

// PreviewSeries reports the impact of EditSeries without changing anything.
func (s *Service) PreviewSeries(ctx context.Context, a Actor, id string, p Patch) (Impact, error) {
	ev, err := s.GetEvent(ctx, a, id)
	if err != nil {
		return Impact{}, err
	}
	n, err := ev.merged(p)
	if err != nil {
		return Impact{}, err
	}
	return ev.impact(n), nil
}

// EditSeries changes the whole series. Single-occurrence edits that no longer
// match a date of the series are dropped; PreviewSeries names them first.
func (s *Service) EditSeries(ctx context.Context, a Actor, id string, base int, p Patch, changeID string) (Event, error) {
	ev, err := s.GetEvent(ctx, a, id)
	if err != nil {
		return Event{}, err
	}
	if err := s.eventCan(ctx, a, ev, "edit_items"); err != nil {
		return Event{}, err
	}
	n, err := ev.merged(p)
	if err != nil {
		return Event{}, err
	}
	if n.CalendarID != ev.CalendarID {
		if _, err := s.GetCalendar(ctx, a, n.CalendarID); err != nil {
			return Event{}, fmt.Errorf("%w: choose a calendar for it", ErrBad)
		}
		if err := s.calendarCan(ctx, a, n.CalendarID, "add_items"); err != nil {
			return Event{}, err
		}
	}
	kept := map[string]Override{}
	for k, v := range ev.Overrides {
		if n.isOccurrence(k) {
			kept[k] = v
		}
	}
	patch := map[string]any{"calendar": n.CalendarID, "title": n.Title, "notes": n.Notes, "location": n.Location, "category": strings.TrimSpace(n.Category), "start": n.Start, "end": n.End,
		"zone": n.Zone, "rule": n.Rule, "overrides": overridesAny(kept), "reminders": intsAny(n.Reminders), "onlyKinds": strList(n.OnlyKinds), "exceptKinds": strList(n.ExceptKinds)}
	res, err := s.Records.Update(ctx, a, id, base, patch, changeID)
	if err != nil {
		return Event{}, err
	}
	if n.CalendarID != ev.CalendarID && ev.Follows {
		// An event that follows its calendar follows the one it moved to.
		moved := ev
		moved.CalendarID = n.CalendarID
		if err := s.syncReaders(ctx, a.GroupID, moved); err != nil {
			return Event{}, err
		}
	}
	return eventOf(res.Record), nil
}

// EditFuture changes this occurrence and every later one ("this and
// following"). The series is split: the original ends just before the
// occurrence, and a new event, with its own UID, carries on from it with the
// change. Single-occurrence edits and exceptions from that date on move to the
// new event. It returns the shortened original and the new event.
func (s *Service) EditFuture(ctx context.Context, a Actor, id string, base int, key string, p Patch, changeID string) (Event, Event, error) {
	ev, err := s.GetEvent(ctx, a, id)
	if err != nil {
		return Event{}, Event{}, err
	}
	if err := s.eventCan(ctx, a, ev, "edit_items"); err != nil {
		return Event{}, Event{}, err
	}
	if strings.TrimSpace(ev.Rule) == "" {
		return Event{}, Event{}, fmt.Errorf("%w: this event does not repeat; edit the event itself", ErrBad)
	}
	if !ev.isOccurrence(key) {
		return Event{}, Event{}, fmt.Errorf("%w: %s is not one of this event's dates", ErrBad, key)
	}
	k, _ := jobs.ParseLocal(key)
	first, _ := jobs.ParseLocal(ev.Start)
	if !first.Before(k) {
		e, err := s.EditSeries(ctx, a, id, base, p, changeID)
		return e, Event{}, err
	}
	rule, err := jobs.ParseRule(ev.Rule)
	if err != nil {
		return Event{}, Event{}, fmt.Errorf("%w: %v", ErrBad, err)
	}
	// The new series starts at the chosen occurrence, unless the change gives it a new start.
	dur := ev.duration()
	nstart, nend := key, ""
	if ev.End != "" {
		nend = k.Plus(dur).String()
	}
	nev := ev
	nev.Start, nev.End = nstart, nend
	newRule := ev.Rule
	if rule.Count > 0 {
		// Occurrences are counted, so the new series gets what is left of the count.
		before := countBefore(ev, k)
		if rule.Count-before < 1 {
			return Event{}, Event{}, fmt.Errorf("%w: nothing is left of the series from there", ErrBad)
		}
		cp := *rule
		cp.Count = rule.Count - before
		newRule = cp.String()
	}
	nev.Rule = newRule
	n, err := nev.merged(p)
	if err != nil {
		return Event{}, Event{}, err
	}
	cal, err := s.GetCalendar(ctx, a, n.CalendarID)
	if err != nil {
		return Event{}, Event{}, fmt.Errorf("%w: choose a calendar for it", ErrBad)
	}
	if n.CalendarID != ev.CalendarID {
		if err := s.calendarCan(ctx, a, n.CalendarID, "add_items"); err != nil {
			return Event{}, Event{}, err
		}
	}
	moveOv, keepOv := map[string]Override{}, map[string]Override{}
	for ok, v := range ev.Overrides {
		if l, err := jobs.ParseLocal(ok); err == nil && !l.Before(k) && n.isOccurrence(ok) {
			moveOv[ok] = v
		} else if err == nil && l.Before(k) {
			keepOv[ok] = v
		}
	}
	split := func(l []string) (before, after []string) {
		for _, x := range l {
			if t, err := jobs.ParseLocal(x); err == nil && t.Before(k) {
				before = append(before, x)
			} else {
				after = append(after, x)
			}
		}
		return
	}
	exBefore, exAfter := split(ev.ExDates)
	rdBefore, rdAfter := split(ev.RDates)
	n.ExDates, n.RDates = exAfter, rdAfter

	class, aud := records.ClassShared, ev.Audience
	if ev.Private {
		class = records.ClassPrivate
	}
	if ev.Follows {
		me, err := s.membership(ctx, a)
		if err != nil {
			return Event{}, Event{}, err
		}
		class, aud = records.FollowAudience(cal.Owner, calClass(cal), cal.Audience, me)
	}
	payload := eventPayload(EventInput{CalendarID: n.CalendarID, Title: n.Title, Notes: n.Notes, Location: n.Location, Category: n.Category, Start: n.Start, End: n.End, Zone: n.Zone,
		Rule: n.Rule, ExDates: n.ExDates, RDates: n.RDates}, ev.AllDay, ev.UID[:strings.IndexByte(ev.UID+"@", '@')]+"-"+shortHash(changeID)+"@famlogic")
	payload["overrides"] = overridesAny(moveOv)
	payload["split_from"] = ev.ID
	payload["follows"] = ev.Follows
	payload["reminders"] = intsAny(n.Reminders)
	payload["onlyKinds"], payload["exceptKinds"] = strList(n.OnlyKinds), strList(n.ExceptKinds)
	created, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: class, Audience: aud, Payload: payload, ChangeID: changeID + ":split"})
	if err != nil {
		return Event{}, Event{}, err
	}
	res, err := s.Records.Update(ctx, a, id, base, map[string]any{
		"rule": rule.EndedBefore(k).String(), "overrides": overridesAny(keepOv), "exdates": strList(exBefore), "rdates": strList(rdBefore)}, changeID)
	if err != nil {
		return Event{}, Event{}, err
	}
	return eventOf(res.Record), eventOf(created.Record), nil
}

func shortHash(s string) string {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return fmt.Sprintf("%08x", h)
}

// countBefore counts the series' occurrences earlier than k (RRULE COUNT counts
// them before exceptions are removed).
func countBefore(e Event, k jobs.Local) int {
	sc, err := e.schedule()
	if err != nil {
		return 0
	}
	sc.ExDates, sc.RDates = nil, nil
	zone := sc.Zone
	occ, err := sc.Occurrences(sc.Start.In(zone).Add(-time.Hour), k.In(zone).Add(-time.Second), 100000)
	if err != nil {
		return 0
	}
	return len(occ)
}
