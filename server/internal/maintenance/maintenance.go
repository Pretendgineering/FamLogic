// Package maintenance keeps everything a group looks after: homes, vehicles,
// appliances and other assets, their service rules, service history and meter
// readings. Spec 06AE to 06AH.
//
// Every asset, rule, service and reading is a record in family "maintenance".
// Costs are separate records in family "maintenance_costs", which is its own
// permission area, so removing cost access hides every amount while the
// service history stays (QA-MAINT). Due status is derived in one place (Due)
// from the rules, the latest service of each rule and the meter readings; no
// copy of it is stored.
package maintenance

import (
	"context"
	"errors"
	"fmt"
	"github.com/pretendgineering/famlogic/server/internal/season"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Record families (also the permission areas).
const (
	Family      = "maintenance"
	CostsFamily = "maintenance_costs"
)

const (
	typeAsset   = "asset"
	typeRule    = "rule"
	typeService = "service"
	typeReading = "reading"
	typeCost    = "cost"
)

// Asset kinds (06AE).
var assetKinds = map[string]bool{"home": true, "vehicle": true, "appliance": true, "other": true}

// Meter units. A reading keeps the unit it was recorded in (06AG).
var meterUnits = map[string]bool{"km": true, "mi": true, "h": true}

// Errors, safe to show.
var (
	ErrBad        = errors.New("that is not valid")
	ErrConflict   = errors.New("that conflicts with what is already recorded")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Authorize reports whether an account may take an action in an area.
type Authorize = records.Authorize

// Actor is who is acting, in one group.
type Actor = records.Actor

// Service stores and reads maintenance records.
type Service struct {
	Records *records.Service
	Allow   Authorize
	Now     func() time.Time
	// Files keeps uploaded documents; nil leaves file documents off (links still work).
	Files Attacher
	// Events puts collection days on the calendar; nil leaves them off.
	Events EventMaker
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func validText(s string, max int) bool {
	return utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}

func str(p map[string]any, k string) string { v, _ := p[k].(string); return v }

func num(p map[string]any, k string) float64 {
	switch v := p[k].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

func boolean(p map[string]any, k string) bool { v, _ := p[k].(bool); return v }

func day(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

// Meter is one counter on an asset: distance or engine hours.
type Meter struct {
	ID   string
	Name string
	Unit string
}

// Field is a custom detail on an asset. It is data, never a credential (06AH).
type Field struct{ Label, Value string }

// Asset is a thing the group looks after.
type Asset struct {
	ID        string
	Revision  int
	Kind      string
	Name      string
	Location  string
	Parent    string
	Fields    []Field
	Meters    []Meter
	Archived  bool
	UpdatedAt time.Time
}

// AssetInput is a new asset.
type AssetInput struct {
	Kind, Name, Location, Parent string
	Fields                       []Field
	Meters                       []Meter
	ChangeID                     string
}

func (in *AssetInput) check() error {
	in.Name = strings.TrimSpace(in.Name)
	switch {
	case !assetKinds[in.Kind]:
		return fmt.Errorf("%w: a kind is home, vehicle, appliance or other", ErrBad)
	case in.Name == "" || !validText(in.Name, 120):
		return fmt.Errorf("%w: give a name of up to 120 characters", ErrBad)
	case !validText(in.Location, 120):
		return fmt.Errorf("%w: a location is up to 120 characters", ErrBad)
	case len(in.Fields) > 40 || len(in.Meters) > 6:
		return fmt.Errorf("%w: up to 40 details and 6 meters", ErrBad)
	}
	for _, f := range in.Fields {
		if strings.TrimSpace(f.Label) == "" || !validText(f.Label, 60) || !validText(f.Value, 500) {
			return fmt.Errorf("%w: every detail needs a label and a value of up to 500 characters", ErrBad)
		}
	}
	for _, m := range in.Meters {
		if strings.TrimSpace(m.Name) == "" || !validText(m.Name, 40) || !meterUnits[m.Unit] {
			return fmt.Errorf("%w: a meter needs a name and a unit of km, mi or h", ErrBad)
		}
	}
	return nil
}

func fieldsOut(fs []Field) []any {
	out := make([]any, 0, len(fs))
	for _, f := range fs {
		out = append(out, map[string]any{"label": strings.TrimSpace(f.Label), "value": f.Value})
	}
	return out
}

func metersOut(ms []Meter) []any {
	out := make([]any, 0, len(ms))
	seen := map[string]bool{}
	for _, m := range ms {
		id := m.ID
		if id == "" || seen[id] {
			id = ids.New("mtr", time.Now())
		}
		seen[id] = true
		out = append(out, map[string]any{"id": id, "name": strings.TrimSpace(m.Name), "unit": m.Unit})
	}
	return out
}

func assetOf(r records.Record) Asset {
	a := Asset{ID: r.ID, Revision: r.Revision, Kind: str(r.Payload, "kind"), Name: str(r.Payload, "name"), Location: str(r.Payload, "location"),
		Parent: str(r.Payload, "parent"), Archived: boolean(r.Payload, "archived"), UpdatedAt: r.UpdatedAt, Fields: []Field{}, Meters: []Meter{}}
	for _, x := range anyList(r.Payload["fields"]) {
		m, _ := x.(map[string]any)
		a.Fields = append(a.Fields, Field{Label: str(m, "label"), Value: str(m, "value")})
	}
	for _, x := range anyList(r.Payload["meters"]) {
		m, _ := x.(map[string]any)
		a.Meters = append(a.Meters, Meter{ID: str(m, "id"), Name: str(m, "name"), Unit: str(m, "unit")})
	}
	return a
}

func anyList(v any) []any { l, _ := v.([]any); return l }

func (s *Service) create(ctx context.Context, a Actor, family string, payload map[string]any, changeID string) (records.Record, error) {
	if changeID == "" {
		return records.Record{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: family, Schema: 1, Class: records.ClassShared,
		Audience: policy.Audience{Kind: policy.AudienceEveryone}, Payload: payload, ChangeID: changeID})
	return res.Record, err
}

// CreateAsset adds an asset. A parent, when given, must be an asset in the group.
func (s *Service) CreateAsset(ctx context.Context, a Actor, in AssetInput) (Asset, error) {
	if err := in.check(); err != nil {
		return Asset{}, err
	}
	if in.Parent != "" {
		if p, err := s.asset(ctx, a, in.Parent); err != nil || p.Archived {
			return Asset{}, fmt.Errorf("%w: that parent is not an asset here", ErrBad)
		}
	}
	r, err := s.create(ctx, a, Family, map[string]any{"type": typeAsset, "kind": in.Kind, "name": in.Name, "location": in.Location,
		"parent": in.Parent, "fields": fieldsOut(in.Fields), "meters": metersOut(in.Meters), "archived": false}, in.ChangeID)
	if err != nil {
		return Asset{}, err
	}
	return assetOf(r), nil
}

func (s *Service) asset(ctx context.Context, a Actor, id string) (Asset, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return Asset{}, err
	}
	if r.Family != Family || str(r.Payload, "type") != typeAsset {
		return Asset{}, ErrNotFound
	}
	return assetOf(r), nil
}

// AssetEdit changes an asset. Nil leaves a value as it is. Renaming or moving
// never touches the history, which refers to the asset by id (QA-ASSET).
type AssetEdit struct {
	Name, Location, Parent *string
	Fields                 *[]Field
	AddMeters              []Meter
	Archived               *bool
}

// EditAsset applies a change at a revision the caller has seen.
func (s *Service) EditAsset(ctx context.Context, a Actor, id string, base int, in AssetEdit, changeID string) (Asset, error) {
	cur, err := s.asset(ctx, a, id)
	if err != nil {
		return Asset{}, err
	}
	patch := map[string]any{}
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || !validText(n, 120) {
			return Asset{}, fmt.Errorf("%w: give a name of up to 120 characters", ErrBad)
		}
		patch["name"] = n
	}
	if in.Location != nil {
		if !validText(*in.Location, 120) {
			return Asset{}, fmt.Errorf("%w: a location is up to 120 characters", ErrBad)
		}
		patch["location"] = *in.Location
	}
	if in.Parent != nil {
		if *in.Parent == id {
			return Asset{}, fmt.Errorf("%w: an asset cannot sit inside itself", ErrBad)
		}
		if *in.Parent != "" {
			p, err := s.asset(ctx, a, *in.Parent)
			if err != nil || p.Archived || p.Parent == id {
				return Asset{}, fmt.Errorf("%w: that parent is not an asset here", ErrBad)
			}
		}
		patch["parent"] = *in.Parent
	}
	if in.Fields != nil {
		chk := AssetInput{Kind: cur.Kind, Name: cur.Name, Fields: *in.Fields}
		if err := chk.check(); err != nil {
			return Asset{}, err
		}
		patch["fields"] = fieldsOut(*in.Fields)
	}
	if len(in.AddMeters) > 0 {
		all := append(append([]Meter{}, cur.Meters...), in.AddMeters...)
		chk := AssetInput{Kind: cur.Kind, Name: cur.Name, Meters: all}
		if err := chk.check(); err != nil {
			return Asset{}, err
		}
		patch["meters"] = metersOut(all)
	}
	if in.Archived != nil {
		patch["archived"] = *in.Archived
	}
	res, err := s.Records.Update(ctx, a, id, base, patch, changeID)
	if err != nil {
		return Asset{}, err
	}
	return assetOf(res.Record), nil
}

// Assets lists the assets the actor may read, by kind then name.
func (s *Service) Assets(ctx context.Context, a Actor) ([]Asset, error) {
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	out := []Asset{}
	for _, r := range recs {
		if str(r.Payload, "type") == typeAsset {
			out = append(out, assetOf(r))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		if x, y := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name); x != y {
			return x < y
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// Rule is a planned interval: how often a job comes round, by days, by meter
// distance or hours, or both (whichever comes first). It is a plan, not a
// finished service (06AE).
type Rule struct {
	ID         string
	Revision   int
	Asset      string
	Title      string
	EveryDays  int
	Meter      string  // meter id, when the rule is by use
	EveryMeter float64 // use between services, in the meter's unit
	LeadDays   int     // how early to remind
	LeadMeter  float64
	Enabled    bool
	Assignees  []string // memberships a reminder task goes to
	// EffectiveFrom and EffectiveUntil (dates, either may be empty) bound when the
	// rule counts and reminds. A schedule change ends the old rule and starts a new
	// one, so past services and reminders are never rewritten.
	EffectiveFrom  string
	EffectiveUntil string
	Replaces       string // the rule this one took over from
	// SeasonFrom and SeasonTo (month-days such as 10-01, both or neither) keep the
	// job to part of the year, the same range seasonal chores use. Out of season
	// the job is quiet: it is not called soon or overdue and makes no reminder, and
	// one that falls due out of season is due on the first day of the next season.
	SeasonFrom, SeasonTo string
	UpdatedAt            time.Time
}

// RuleInput is a new rule.
type RuleInput struct {
	Asset, Title string
	Source       string // set by a feature that planned the rule, so it is planned only once
	EveryDays    int
	Meter        string
	EveryMeter   float64
	LeadDays     int
	LeadMeter    float64
	Assignees    []string
	SeasonFrom   string // with SeasonTo, a yearly range such as 10-01 to 11-30; empty means all year
	SeasonTo     string
	ChangeID     string
}

func (in *RuleInput) check(asset Asset) error {
	in.Title = strings.TrimSpace(in.Title)
	switch {
	case in.Title == "" || !validText(in.Title, 120):
		return fmt.Errorf("%w: give the job a title of up to 120 characters", ErrBad)
	case in.EveryDays < 0 || in.EveryDays > 3660 || in.EveryMeter < 0 || in.LeadDays < 0 || in.LeadDays > 365 || in.LeadMeter < 0:
		return fmt.Errorf("%w: intervals and lead times cannot be negative or absurdly large", ErrBad)
	case in.EveryDays == 0 && in.EveryMeter == 0:
		return fmt.Errorf("%w: set how often by days, by distance or hours, or both", ErrBad)
	case in.EveryMeter > 0 && !hasMeter(asset, in.Meter):
		return fmt.Errorf("%w: pick one of the asset's meters", ErrBad)
	case len(in.Assignees) > 20:
		return fmt.Errorf("%w: too many people", ErrBad)
	case !season.Check(in.SeasonFrom, in.SeasonTo):
		return fmt.Errorf("%w: give both ends of the season as month-day, such as 10-01 and 11-30", ErrBad)
	}
	return nil
}

func hasMeter(a Asset, id string) bool {
	for _, m := range a.Meters {
		if m.ID == id {
			return true
		}
	}
	return false
}

func strList(v any) []string {
	out := []string{}
	for _, x := range anyList(v) {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func ruleOf(r records.Record) Rule {
	return Rule{ID: r.ID, Revision: r.Revision, Asset: str(r.Payload, "asset"), Title: str(r.Payload, "title"), EveryDays: int(num(r.Payload, "every_days")),
		Meter: str(r.Payload, "meter"), EveryMeter: num(r.Payload, "every_meter"), LeadDays: int(num(r.Payload, "lead_days")),
		LeadMeter: num(r.Payload, "lead_meter"), Enabled: boolean(r.Payload, "enabled"), Assignees: strList(r.Payload["assignees"]),
		EffectiveFrom: str(r.Payload, "effective_from"), EffectiveUntil: str(r.Payload, "effective_until"), Replaces: str(r.Payload, "replaces"),
		SeasonFrom: str(r.Payload, "season_from"), SeasonTo: str(r.Payload, "season_to"), UpdatedAt: r.UpdatedAt}
}

// SetRule adds a service rule to an asset.
func (s *Service) SetRule(ctx context.Context, a Actor, in RuleInput) (Rule, error) {
	as, err := s.asset(ctx, a, in.Asset)
	if err != nil {
		return Rule{}, err
	}
	if err := in.check(as); err != nil {
		return Rule{}, err
	}
	if in.EveryMeter > 0 && in.LeadMeter == 0 {
		in.LeadMeter = in.EveryMeter / 20 // Proposed: remind at the last 5 percent
	}
	if in.EveryDays > 0 && in.LeadDays == 0 {
		in.LeadDays = 7 // Proposed
	}
	r, err := s.create(ctx, a, Family, map[string]any{"type": typeRule, "asset": in.Asset, "title": in.Title, "every_days": in.EveryDays,
		"meter": in.Meter, "every_meter": in.EveryMeter, "lead_days": in.LeadDays, "lead_meter": in.LeadMeter, "enabled": true,
		"assignees": append([]string{}, in.Assignees...), "source": in.Source, "season_from": in.SeasonFrom, "season_to": in.SeasonTo}, in.ChangeID)
	if err != nil {
		return Rule{}, err
	}
	return ruleOf(r), nil
}

// EnableRule switches a rule on or off. Off stops new reminders and keeps every
// record; it never cancels work already made (06AF).
func (s *Service) EnableRule(ctx context.Context, a Actor, id string, base int, on bool, changeID string) (Rule, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "type") != typeRule {
		return Rule{}, ErrNotFound
	}
	res, err := s.Records.Update(ctx, a, id, base, map[string]any{"enabled": on}, changeID)
	if err != nil {
		return Rule{}, err
	}
	return ruleOf(res.Record), nil
}

// RuleChange is a new schedule for an existing rule, from a date.
type RuleChange struct {
	EveryDays     int
	EveryMeter    float64
	LeadDays      int
	LeadMeter     float64
	EffectiveFrom string // a date, today or later
	// Season changes the yearly range from the new schedule on; nil keeps the old rule's.
	Season   *[2]string
	ChangeID string
}

// ReplaceRule changes a rule's schedule from a date, prospectively (06AF). The old
// rule keeps counting and reminding until the day before; a new rule takes over on
// the date and counts from it, as its own series. Past services stay with the old
// rule, and reminder tasks already made are never touched or cancelled: whether to
// cancel one is the person's call in Tasks. A feature's "planned once" marker moves
// to the new rule, so ticking the feature again never makes a second series.
func (s *Service) ReplaceRule(ctx context.Context, a Actor, id string, base int, in RuleChange) (Rule, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "type") != typeRule {
		return Rule{}, ErrNotFound
	}
	old := ruleOf(r)
	as, err := s.asset(ctx, a, old.Asset)
	if err != nil {
		return Rule{}, err
	}
	from, ok := day(in.EffectiveFrom)
	if !ok {
		return Rule{}, fmt.Errorf("%w: give the date the new schedule starts", ErrBad)
	}
	if today, _ := day(s.now().Format("2006-01-02")); from.Before(today) {
		return Rule{}, fmt.Errorf("%w: a schedule change starts today or later; it never rewrites the past", ErrBad)
	}
	switch {
	case !old.Enabled || old.EffectiveUntil != "":
		return Rule{}, fmt.Errorf("%w: this schedule has already ended or is switched off", ErrConflict)
	case old.EffectiveFrom != "" && in.EffectiveFrom <= old.EffectiveFrom:
		return Rule{}, fmt.Errorf("%w: the change must start after the schedule it replaces does", ErrBad)
	}
	meter := old.Meter
	if in.EveryMeter > 0 && in.LeadMeter == 0 {
		in.LeadMeter = in.EveryMeter / 20
	}
	if in.EveryDays > 0 && in.LeadDays == 0 {
		in.LeadDays = 7
	}
	seasonFrom, seasonTo := old.SeasonFrom, old.SeasonTo
	if in.Season != nil {
		seasonFrom, seasonTo = in.Season[0], in.Season[1]
	}
	check := RuleInput{Title: old.Title, EveryDays: in.EveryDays, Meter: meter, EveryMeter: in.EveryMeter, LeadDays: in.LeadDays, LeadMeter: in.LeadMeter, Assignees: old.Assignees, SeasonFrom: seasonFrom, SeasonTo: seasonTo}
	if err := check.check(as); err != nil {
		return Rule{}, err
	}
	// A rule by use counts from the meter as it stands now (Proposed), not from the first reading ever.
	baseline := 0.0
	if in.EveryMeter > 0 {
		if rds, err := s.readingsOf(ctx, a, old.Asset, meter); err == nil && len(rds) > 0 {
			baseline = rds[len(rds)-1].Total
		}
	}
	// The new rule is made first: a retry with the same change id finds it and finishes the job.
	nr, err := s.create(ctx, a, Family, map[string]any{"type": typeRule, "asset": old.Asset, "title": old.Title, "every_days": in.EveryDays,
		"meter": meter, "every_meter": in.EveryMeter, "lead_days": in.LeadDays, "lead_meter": in.LeadMeter, "enabled": true,
		"assignees": append([]string{}, old.Assignees...), "source": str(r.Payload, "source"), "effective_from": in.EffectiveFrom, "replaces": old.ID, "baseline_total": baseline, "season_from": seasonFrom, "season_to": seasonTo}, in.ChangeID)
	if err != nil {
		return Rule{}, err
	}
	until := from.AddDate(0, 0, -1).Format("2006-01-02")
	if _, err := s.Records.Update(ctx, a, id, base, map[string]any{"effective_until": until, "source": ""}, in.ChangeID+":end"); err != nil {
		return Rule{}, err
	}
	return ruleOf(nr), nil
}

// Reading is one meter reading. Total is use so far, which only grows: a
// baseline reading (a replaced meter, a correction) restarts the displayed
// value without inventing distance (06AG).
type Reading struct {
	ID       string
	Asset    string
	Meter    string
	Value    float64
	Total    float64
	Baseline bool
	On       string
	Note     string
}

func readingOf(r records.Record) Reading {
	return Reading{ID: r.ID, Asset: str(r.Payload, "asset"), Meter: str(r.Payload, "meter"), Value: num(r.Payload, "value"), Total: num(r.Payload, "total"),
		Baseline: boolean(r.Payload, "baseline"), On: str(r.Payload, "on"), Note: str(r.Payload, "note")}
}

// ReadingInput records a reading.
type ReadingInput struct {
	Asset, Meter string
	Value        float64
	Baseline     bool
	On, Note     string
	ChangeID     string
}

func (s *Service) rows(ctx context.Context, a Actor, typ string) ([]records.Record, error) {
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	var out []records.Record
	for _, r := range recs {
		if str(r.Payload, "type") == typ {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *Service) readingsOf(ctx context.Context, a Actor, asset, meter string) ([]Reading, error) {
	rs, err := s.rows(ctx, a, typeReading)
	if err != nil {
		return nil, err
	}
	var out []Reading
	for _, r := range rs {
		if x := readingOf(r); x.Asset == asset && x.Meter == meter {
			out = append(out, x)
		}
	}
	sortReadings(out)
	return out, nil
}

// AddReading records a reading. A value lower than the last one is refused
// unless it is marked as a baseline, so a decrease is never read as negative use.
func (s *Service) AddReading(ctx context.Context, a Actor, in ReadingInput) (Reading, error) {
	as, err := s.asset(ctx, a, in.Asset)
	if err != nil {
		return Reading{}, err
	}
	if !hasMeter(as, in.Meter) || in.Value < 0 || !validText(in.Note, 300) {
		return Reading{}, fmt.Errorf("%w: pick one of the asset's meters and a value of zero or more", ErrBad)
	}
	if in.On == "" {
		in.On = s.now().Format("2006-01-02")
	}
	if _, ok := day(in.On); !ok {
		return Reading{}, fmt.Errorf("%w: a date looks like 2026-12-22", ErrBad)
	}
	prev, err := s.readingsOf(ctx, a, in.Asset, in.Meter)
	if err != nil {
		return Reading{}, err
	}
	total := in.Value
	if n := len(prev); n > 0 {
		last := prev[n-1]
		switch {
		case in.Baseline:
			total = last.Total
		case in.Value < last.Value:
			return Reading{}, fmt.Errorf("%w: that is lower than the last reading (%v); if the meter was replaced or corrected, record it as a new baseline", ErrBad, last.Value)
		default:
			total = last.Total + (in.Value - last.Value)
		}
	}
	r, err := s.create(ctx, a, Family, map[string]any{"type": typeReading, "asset": in.Asset, "meter": in.Meter, "value": in.Value, "total": total,
		"baseline": in.Baseline, "on": in.On, "note": in.Note}, in.ChangeID)
	if err != nil {
		return Reading{}, err
	}
	return readingOf(r), nil
}

func sortReadings(out []Reading) {
	sort.Slice(out, func(i, j int) bool {
		if out[i].On != out[j].On {
			return out[i].On < out[j].On
		}
		if out[i].Total != out[j].Total {
			return out[i].Total < out[j].Total
		}
		if out[i].Baseline != out[j].Baseline { // a baseline restarts the display after what it replaces
			return !out[i].Baseline
		}
		return out[i].ID < out[j].ID
	})
}
