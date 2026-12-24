// Package launcher holds the guardian rules behind FamLogic Launcher (spec 06AZ):
// which apps a managed device may open, when, for how long and under what
// conditions. The rule engine in this file is pure. It takes a policy and a
// snapshot of facts (the person's Timeline block, Wake Up Clock state and the
// state of their responsibilities) and says, for each app, whether it may be
// opened and why not. The Android client runs the same rules from the last
// snapshot, so a restriction still works offline (04D); the shared fixtures in
// contracts/fixtures/launcher keep the two in step.
package launcher

import (
	"strings"
	"time"
)

// Access levels for one app.
const (
	AccessAllowed  = "allowed"
	AccessBlocked  = "blocked"
	AccessApproval = "approval"
)

// Condition kinds.
const (
	CondTimelineBlock  = "timeline_block"
	CondWake           = "wake"
	CondResponsibility = "responsibility"
)

// Reason codes, in the order a screen explains them.
const (
	ReasonBlocked   = "blocked"
	ReasonApproval  = "needs_approval"
	ReasonBedtime   = "bedtime"
	ReasonSchool    = "school_hours"
	ReasonWindow    = "outside_allowed_times"
	ReasonCondition = "condition"
	ReasonAllowance = "allowance_used"
)

// Window is a span of the day on some weekdays (0 is Monday). An end before the
// start runs overnight.
type Window struct {
	Days  []int `json:"days"`
	Start int   `json:"start"`
	End   int   `json:"end"`
}

// Condition is one thing that must hold for an app to open.
type Condition struct {
	Kind string `json:"kind"`
	// Label is the Timeline block the person must be in (timeline_block); empty means any block.
	Label string `json:"label,omitempty"`
	// State is the Wake Up Clock state that unlocks (wake): up, nearly or stay.
	State string `json:"state,omitempty"`
	// RespKind and RespID name responsibilities (responsibility): routine, task, chore or checklist.
	// With no RespID every one of that kind due today must be done.
	RespKind string `json:"respKind,omitempty"`
	RespID   string `json:"respId,omitempty"`
}

// Conditions combine with all (every one holds) or any (at least one holds).
type Conditions struct {
	Mode  string      `json:"mode"`
	Items []Condition `json:"items"`
}

// AppRule is the guardian's rule for one app.
type AppRule struct {
	App    string `json:"app"`
	Label  string `json:"label,omitempty"`
	Access string `json:"access"`
	// Windows are the allowed times; none means any time.
	Windows []Window `json:"windows,omitempty"`
	// DailyMinutes limits this app for the day; 0 means no limit of its own.
	DailyMinutes int         `json:"dailyMinutes,omitempty"`
	Conditions   *Conditions `json:"conditions,omitempty"`
	// Place is where the app sits on the device, set by a grown-up: on Home, in the app list (the usual) or
	// hidden from it. It is how the app is shown, never whether it may be opened: access above decides that,
	// and an essential app is never hidden.
	Place string `json:"place,omitempty"`
}

// Places an app can be given on a managed device.
const (
	PlaceHome   = "home"
	PlaceDrawer = "drawer"
	PlaceHidden = "hidden"
)

// Bedtime blocks everything but essentials overnight, and can wind down first.
type Bedtime struct {
	Enabled bool `json:"enabled"`
	Start   int  `json:"start"`
	End     int  `json:"end"`
	// WindDownMinutes before Start the device dims and shows its calm page, without ending what is running.
	WindDownMinutes int `json:"windDownMinutes"`
}

// School blocks apps that are not listed during school hours.
type School struct {
	Enabled   bool     `json:"enabled"`
	Days      []int    `json:"days"`
	Start     int      `json:"start"`
	End       int      `json:"end"`
	AllowApps []string `json:"allowApps,omitempty"`
}

// Policy is everything a guardian set for one managed device.
type Policy struct {
	// Default is what an app with no rule gets: allowed or blocked.
	Default string `json:"default"`
	// Essentials are always available: the dialer, guardian contact and anything the child needs to meet a condition.
	Essentials []string  `json:"essentials,omitempty"`
	Apps       []AppRule `json:"apps"`
	Bedtime    Bedtime   `json:"bedtime"`
	School     School    `json:"school"`
	// DailyMinutes is the allowance across every app that is not essential; 0 means none.
	DailyMinutes int `json:"dailyMinutes,omitempty"`
	// Kinds are the guardian's rules for a kind of day (Day Profiles): a replacement bedtime, school
	// hours or daily allowance. They are kept for guardians and never sent to the device.
	Kinds []KindRule `json:"kinds,omitempty"`
	// Day is set by the server when today's rules above are a kind of day's, not the usual ones. It names
	// no kind. It says which date the rules are for and carries the usual rules, so a device that cannot
	// refresh after midnight goes back to them (ForDate).
	Day *DayRules `json:"day,omitempty"`
}

// KindRule replaces some of a policy for one kind of day. A nil part is left as the policy has it.
type KindRule struct {
	Kind         string   `json:"kind"`
	Bedtime      *Bedtime `json:"bedtime,omitempty"`
	School       *School  `json:"school,omitempty"`
	DailyMinutes *int     `json:"dailyMinutes,omitempty"`
}

// BaseRules are the parts of a policy a kind of day can replace.
type BaseRules struct {
	Bedtime      Bedtime `json:"bedtime"`
	School       School  `json:"school"`
	DailyMinutes int     `json:"dailyMinutes,omitempty"`
}

// DayRules say a policy's rules are for one local date and what they were before a kind of day changed them.
type DayRules struct {
	Date string    `json:"date"`
	Base BaseRules `json:"base"`
}

// ForDate is the policy to use on a local date (YYYY-MM-DD). Rules made for another date are replaced by
// the usual ones they carry, so a looser day never outlasts its date on a device that is offline.
func (p Policy) ForDate(date string) Policy {
	if p.Day == nil || p.Day.Date == date {
		return p
	}
	q := p
	q.Bedtime, q.School, q.DailyMinutes, q.Day = p.Day.Base.Bedtime, p.Day.Base.School, p.Day.Base.DailyMinutes, nil
	return q
}

// ForKind is the policy for a day of the given kind, for the given local date: the kind's rule replaces
// the usual ones, and the usual ones ride along in Day. An empty kind, or one the policy has no rule for,
// gives the usual policy. Kinds are never in the result.
func (p Policy) ForKind(kind, date string) Policy {
	q := p
	q.Kinds, q.Day = nil, nil
	for _, k := range p.Kinds {
		if k.Kind != kind || kind == "" {
			continue
		}
		q.Day = &DayRules{Date: date, Base: BaseRules{Bedtime: p.Bedtime, School: p.School, DailyMinutes: p.DailyMinutes}}
		if k.Bedtime != nil {
			q.Bedtime = *k.Bedtime
		}
		if k.School != nil {
			q.School = *k.School
		}
		if k.DailyMinutes != nil {
			q.DailyMinutes = *k.DailyMinutes
		}
		break
	}
	return q
}

// Resp is one responsibility on the person's day.
type Resp struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

// BlockFact is the Timeline block a person is in.
type BlockFact struct {
	Label string `json:"label"`
}

// Facts is the snapshot the conditions read. A nil pointer or missing list means
// the source is not set up or could not be read, which fails closed.
type Facts struct {
	// Block is the Timeline block the person is in now; nil when between blocks or no Timeline follows.
	Block         *BlockFact `json:"block,omitempty"`
	TimelineKnown bool       `json:"timelineKnown"`
	// Wake is the Wake Up Clock state (stay, nearly, up); empty when none is set.
	Wake string `json:"wake,omitempty"`
	// Resps lists today's responsibilities; nil when they could not be read.
	Resps      []Resp `json:"resps"`
	RespsKnown bool   `json:"respsKnown"`
}

// Grant is a guardian's decision that lasts: an approval of an app, a temporary
// access for some time, or extra minutes today.
type Grant struct {
	Kind    string `json:"kind"` // approval, temporary or extra_time
	App     string `json:"app,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
	Until   string `json:"until,omitempty"`
}

// Inputs is everything Decide needs besides the policy.
type Inputs struct {
	// Now is the instant; Loc the device's time zone.
	Now   time.Time
	Loc   *time.Location
	Facts Facts
	// Used are minutes used today: per app and in total across apps that are not essential.
	Used      map[string]int
	UsedTotal int
	Grants    []Grant
}

// Link points to an unfinished responsibility that would unlock the app.
type Link struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Reason says why an app is closed, in words a child can read.
type Reason struct {
	Code  string `json:"code"`
	Words string `json:"words"`
	Links []Link `json:"links,omitempty"`
}

// Decision is the answer for one app.
type Decision struct {
	App       string   `json:"app"`
	Allowed   bool     `json:"allowed"`
	Essential bool     `json:"essential,omitempty"`
	Reasons   []Reason `json:"reasons,omitempty"`
	// RemainingMinutes is what is left of the tightest allowance; nil when none applies.
	RemainingMinutes *int `json:"remainingMinutes,omitempty"`
}

// Global is the device-wide state a screen shows.
type Global struct {
	Bedtime  bool `json:"bedtime"`
	WindDown bool `json:"windDown"`
	School   bool `json:"school"`
}

func inSpan(min, start, end int) bool {
	if start < end {
		return min >= start && min < end
	}
	return min >= start || min < end
}

func hasDay(days []int, d int) bool {
	for _, x := range days {
		if x == d {
			return true
		}
	}
	return false
}

// InWindow says whether a weekday and minute fall in a window. An overnight
// window belongs to the weekday it began on, so the early hours of Tuesday
// belong to a Monday window.
func InWindow(w Window, day, min int) bool {
	if w.Start < w.End {
		return hasDay(w.Days, day) && min >= w.Start && min < w.End
	}
	if min >= w.Start {
		return hasDay(w.Days, day)
	}
	if min < w.End {
		return hasDay(w.Days, (day+6)%7)
	}
	return false
}

// localDate is the device's local date, YYYY-MM-DD.
func localDate(in Inputs) string {
	loc := in.Loc
	if loc == nil {
		loc = time.UTC
	}
	return in.Now.In(loc).Format("2006-01-02")
}

func clock(in Inputs) (day, min int) {
	loc := in.Loc
	if loc == nil {
		loc = time.UTC
	}
	l := in.Now.In(loc)
	return (int(l.Weekday()) + 6) % 7, l.Hour()*60 + l.Minute()
}

// GlobalState works out bedtime, wind-down and school hours at the instant.
func GlobalState(p Policy, in Inputs) Global {
	p = p.ForDate(localDate(in))
	day, min := clock(in)
	var g Global
	if p.Bedtime.Enabled {
		g.Bedtime = inSpan(min, p.Bedtime.Start, p.Bedtime.End)
		if !g.Bedtime && p.Bedtime.WindDownMinutes > 0 {
			from := ((p.Bedtime.Start-p.Bedtime.WindDownMinutes)%1440 + 1440) % 1440
			g.WindDown = inSpan(min, from, p.Bedtime.Start)
		}
	}
	if p.School.Enabled && hasDay(p.School.Days, day) {
		g.School = min >= p.School.Start && min < p.School.End
	}
	return g
}

// IsEssential is true for FamLogic itself, anything the guardian listed and the
// system pieces every device keeps reachable (emergency calls, the dialer).
func IsEssential(p Policy, app string) bool {
	if strings.HasPrefix(app, "org.famlogic.") || app == "emergency" || app == "dialer" {
		return true
	}
	for _, e := range p.Essentials {
		if e == app {
			return true
		}
	}
	return false
}

func (c Condition) holds(f Facts) (bool, []Link, string) {
	switch c.Kind {
	case CondTimelineBlock:
		if !f.TimelineKnown {
			return false, nil, "No Timeline is set for this person."
		}
		if f.Block == nil {
			return false, nil, "It is not in a planned block right now."
		}
		if c.Label != "" && !strings.EqualFold(strings.TrimSpace(c.Label), strings.TrimSpace(f.Block.Label)) {
			return false, nil, "It is not " + c.Label + " time."
		}
		return true, nil, ""
	case CondWake:
		if f.Wake == "" {
			return false, nil, "No Wake Up Clock is set for this person."
		}
		if f.Wake != c.State {
			if c.State == "up" {
				return false, nil, "It is not time to get up yet."
			}
			return false, nil, "The Wake Up Clock is not showing " + c.State + "."
		}
		return true, nil, ""
	case CondResponsibility:
		if !f.RespsKnown {
			return false, nil, "Today's list could not be checked."
		}
		var undone []Link
		found := false
		for _, r := range f.Resps {
			if r.Kind != c.RespKind || (c.RespID != "" && r.ID != c.RespID) {
				continue
			}
			found = true
			if !r.Done {
				undone = append(undone, Link{Kind: r.Kind, ID: r.ID, Title: r.Title})
			}
		}
		if c.RespID != "" && !found {
			return false, nil, "That job is not on today's list."
		}
		if len(undone) > 0 {
			return false, undone, "Today's " + c.RespKind + " is not finished."
		}
		return true, nil, ""
	}
	return false, nil, "A rule this version does not understand keeps this closed."
}

// Holds evaluates a set of conditions. It returns whether they hold, the
// unfinished responsibilities that would help, and one sentence for the child.
func (cs Conditions) Holds(f Facts) (bool, []Link, string) {
	if len(cs.Items) == 0 {
		return true, nil, ""
	}
	var links []Link
	var words []string
	for _, c := range cs.Items {
		ok, l, w := c.holds(f)
		if ok && cs.Mode == "any" {
			return true, nil, ""
		}
		if !ok {
			links = append(links, l...)
			words = append(words, w)
		}
	}
	if cs.Mode == "any" {
		return false, links, "None of these are true yet: " + strings.Join(words, " ")
	}
	if len(words) == 0 {
		return true, nil, ""
	}
	return false, links, strings.Join(words, " ")
}

func (p Policy) rule(app string) *AppRule {
	for i := range p.Apps {
		if p.Apps[i].App == app {
			return &p.Apps[i]
		}
	}
	return nil
}

func grantActive(g Grant, in Inputs) bool {
	if g.Until == "" {
		return true
	}
	t, err := time.Parse(time.RFC3339, g.Until)
	return err == nil && in.Now.Before(t)
}

// Decide says whether one app may be opened now. Essentials always may. A
// guardian's temporary access beats every other rule except an essential's
// freedom, because a guardian chose it. Otherwise every closed reason is listed,
// so the child sees all of what stands in the way, not just the first.
func Decide(p Policy, app string, in Inputs) Decision {
	p = p.ForDate(localDate(in))
	d := Decision{App: app}
	if IsEssential(p, app) {
		d.Allowed, d.Essential = true, true
		return d
	}
	for _, g := range in.Grants {
		if g.Kind == "temporary" && (g.App == "" || g.App == app) && grantActive(g, in) {
			d.Allowed = true
			return d
		}
	}
	day, min := clock(in)
	glob := GlobalState(p, in)
	rule := p.rule(app)
	var reasons []Reason
	access := p.Default
	if rule != nil {
		access = rule.Access
	}
	switch access {
	case AccessBlocked:
		reasons = append(reasons, Reason{Code: ReasonBlocked, Words: "A grown-up has turned this app off."})
	case AccessApproval:
		approved := false
		for _, g := range in.Grants {
			if g.Kind == "approval" && g.App == app && grantActive(g, in) {
				approved = true
			}
		}
		if !approved {
			reasons = append(reasons, Reason{Code: ReasonApproval, Words: "A grown-up needs to say yes to this app first. You can ask."})
		}
	}
	if glob.Bedtime {
		reasons = append(reasons, Reason{Code: ReasonBedtime, Words: "It is bedtime."})
	}
	if glob.School {
		allowed := false
		for _, a := range p.School.AllowApps {
			if a == app {
				allowed = true
			}
		}
		if !allowed {
			reasons = append(reasons, Reason{Code: ReasonSchool, Words: "This app is off during school hours."})
		}
	}
	if rule != nil && len(rule.Windows) > 0 {
		in2 := false
		for _, w := range rule.Windows {
			if InWindow(w, day, min) {
				in2 = true
			}
		}
		if !in2 {
			reasons = append(reasons, Reason{Code: ReasonWindow, Words: "This app is only for certain times of day."})
		}
	}
	if rule != nil && rule.Conditions != nil {
		if ok, links, words := rule.Conditions.Holds(in.Facts); !ok {
			reasons = append(reasons, Reason{Code: ReasonCondition, Words: words, Links: links})
		}
	}
	// Allowances: the tightest of this app's own and the whole device's.
	extra := 0
	for _, g := range in.Grants {
		if g.Kind == "extra_time" && grantActive(g, in) {
			extra += g.Minutes
		}
	}
	var remaining *int
	tighten := func(limit, used int) {
		left := limit + extra - used
		if left < 0 {
			left = 0
		}
		if remaining == nil || left < *remaining {
			remaining = &left
		}
	}
	if rule != nil && rule.DailyMinutes > 0 {
		tighten(rule.DailyMinutes, in.Used[app])
	}
	if p.DailyMinutes > 0 {
		tighten(p.DailyMinutes, in.UsedTotal)
	}
	if remaining != nil && *remaining == 0 {
		reasons = append(reasons, Reason{Code: ReasonAllowance, Words: "Today's time on this device is used up. You can ask for more."})
	}
	d.RemainingMinutes = remaining
	d.Reasons = reasons
	d.Allowed = len(reasons) == 0
	return d
}
