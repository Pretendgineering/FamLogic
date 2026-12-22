package maintenance

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Service history. A planned service has not happened yet; a done one has.
const (
	StatePlanned = "planned"
	StateDone    = "done"
)

// Cost kinds: an estimate is not an expense (06AE).
const (
	CostEstimate = "estimate"
	CostActual   = "actual"
)

// Entry is one line of an asset's service history. Cost is nil whenever the
// reader may not see costs, whether or not a cost exists.
type Entry struct {
	ID        string
	Asset     string
	Rule      string
	State     string
	Title     string
	On        string
	Meter     string
	Reading   float64
	HasMeter  bool
	Notes     string
	Cost      *Cost
	CreatedBy string
}

// Cost is the money side of a service.
type Cost struct {
	ID       string
	Service  string
	Cents    int64
	Currency string
	Kind     string
	Note     string
}

// CostInput is what a service cost.
type CostInput struct {
	Cents    int64
	Currency string
	Kind     string
	Note     string
}

// ServiceInput logs a service. Meter and Reading, when given, also add a meter
// reading, so there is one meter history for fuel and maintenance.
type ServiceInput struct {
	Asset, Rule, State, Title, On, Notes string
	Meter                                string
	Reading                              *float64
	Cost                                 *CostInput
	ChangeID                             string
}

func checkCost(c *CostInput) error {
	if c.Cents < 0 || c.Cents > 100_000_000_00 || len(c.Currency) != 3 || strings.ToUpper(c.Currency) != c.Currency ||
		(c.Kind != CostEstimate && c.Kind != CostActual) || !validText(c.Note, 300) {
		return fmt.Errorf("%w: a cost is an amount of zero or more, a three-letter currency such as USD, and estimate or actual", ErrBad)
	}
	return nil
}

func (s *Service) canCosts(ctx context.Context, a Actor, action string) (bool, error) {
	return s.Allow(ctx, a.AccountID, a.GroupID, CostsFamily, action)
}

// LogService adds a line of history. Costs need the cost permission: asking to
// record one without it is refused, never quietly dropped.
func (s *Service) LogService(ctx context.Context, a Actor, in ServiceInput) (Entry, error) {
	as, err := s.asset(ctx, a, in.Asset)
	if err != nil {
		return Entry{}, err
	}
	if in.State == "" {
		in.State = StateDone
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.On == "" {
		in.On = s.now().Format("2006-01-02")
	}
	if _, ok := day(in.On); !ok || in.Title == "" || !validText(in.Title, 120) || !validText(in.Notes, 2000) ||
		(in.State != StatePlanned && in.State != StateDone) {
		return Entry{}, fmt.Errorf("%w: give a title, a date such as 2026-12-22, and planned or done", ErrBad)
	}
	if in.Rule != "" {
		r, err := s.Records.Get(ctx, a, in.Rule)
		if err != nil || str(r.Payload, "type") != typeRule || str(r.Payload, "asset") != in.Asset {
			return Entry{}, fmt.Errorf("%w: that rule is not on this asset", ErrBad)
		}
	}
	if in.Reading != nil && !hasMeter(as, in.Meter) {
		return Entry{}, fmt.Errorf("%w: pick one of the asset's meters", ErrBad)
	}
	if in.Cost != nil {
		if err := checkCost(in.Cost); err != nil {
			return Entry{}, err
		}
		if ok, err := s.canCosts(ctx, a, "create_shared"); err != nil {
			return Entry{}, err
		} else if !ok {
			return Entry{}, ErrNotAllowed
		}
	}
	payload := map[string]any{"type": typeService, "asset": in.Asset, "rule": in.Rule, "state": in.State, "title": in.Title, "on": in.On, "notes": in.Notes}
	if in.Reading != nil && in.State == StateDone {
		rd, err := s.AddReading(ctx, a, ReadingInput{Asset: in.Asset, Meter: in.Meter, Value: *in.Reading, On: in.On, ChangeID: in.ChangeID + ":reading"})
		if err != nil {
			return Entry{}, err
		}
		payload["meter"], payload["reading"], payload["total"] = in.Meter, rd.Value, rd.Total
	}
	rec, err := s.create(ctx, a, Family, payload, in.ChangeID)
	if err != nil {
		return Entry{}, err
	}
	e := entryOf(rec)
	e.CreatedBy = rec.CreatedBy
	if in.Cost != nil {
		c, err := s.create(ctx, a, CostsFamily, map[string]any{"type": typeCost, "service": rec.ID, "cents": in.Cost.Cents,
			"currency": in.Cost.Currency, "kind": in.Cost.Kind, "note": in.Cost.Note}, in.ChangeID+":cost")
		if err != nil {
			return Entry{}, err
		}
		cc := costOf(c)
		e.Cost = &cc
	}
	return e, nil
}

func entryOf(r records.Record) Entry {
	e := Entry{ID: r.ID, Asset: str(r.Payload, "asset"), Rule: str(r.Payload, "rule"), State: str(r.Payload, "state"), Title: str(r.Payload, "title"),
		On: str(r.Payload, "on"), Meter: str(r.Payload, "meter"), Notes: str(r.Payload, "notes")}
	if e.Meter != "" {
		e.HasMeter, e.Reading = true, num(r.Payload, "reading")
	}
	return e
}

func costOf(r records.Record) Cost {
	return Cost{ID: r.ID, Service: str(r.Payload, "service"), Cents: int64(num(r.Payload, "cents")), Currency: str(r.Payload, "currency"),
		Kind: str(r.Payload, "kind"), Note: str(r.Payload, "note")}
}

// costsFor returns the costs the actor may see, by service id. Without the cost
// permission it is empty, so no total, chart or export can reveal an amount.
func (s *Service) costsFor(ctx context.Context, a Actor) (map[string]Cost, bool, error) {
	ok, err := s.canCosts(ctx, a, "view")
	if err != nil || !ok {
		return map[string]Cost{}, false, err
	}
	recs, err := s.Records.List(ctx, a, CostsFamily)
	if err != nil {
		return nil, false, err
	}
	out := map[string]Cost{}
	for _, r := range recs {
		if str(r.Payload, "type") == typeCost {
			c := costOf(r)
			out[c.Service] = c
		}
	}
	return out, true, nil
}

// History is the service history of one asset, newest first, with costs only
// for a reader who may see them.
func (s *Service) History(ctx context.Context, a Actor, asset string) ([]Entry, error) {
	if _, err := s.asset(ctx, a, asset); err != nil {
		return nil, err
	}
	rs, err := s.rows(ctx, a, typeService)
	if err != nil {
		return nil, err
	}
	costs, _, err := s.costsFor(ctx, a)
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	for _, r := range rs {
		if str(r.Payload, "asset") != asset {
			continue
		}
		e := entryOf(r)
		e.CreatedBy = r.CreatedBy
		if c, ok := costs[e.ID]; ok {
			cc := c
			e.Cost = &cc
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].On != out[j].On {
			return out[i].On > out[j].On
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// Spent is what the actual costs add up to, per currency, and whether the
// reader may see money at all. Estimates are never counted as spending.
type Spent struct {
	Visible    bool
	ByCurrency map[string]int64
}

// Spend totals the actual costs of the given services (or of every service when
// asset is empty). A reader without the cost permission gets Visible false and
// nothing else.
func (s *Service) Spend(ctx context.Context, a Actor, asset string) (Spent, error) {
	costs, ok, err := s.costsFor(ctx, a)
	if err != nil || !ok {
		return Spent{ByCurrency: map[string]int64{}}, err
	}
	rs, err := s.rows(ctx, a, typeService)
	if err != nil {
		return Spent{}, err
	}
	out := Spent{Visible: true, ByCurrency: map[string]int64{}}
	for _, r := range rs {
		if asset != "" && str(r.Payload, "asset") != asset {
			continue
		}
		if c, has := costs[r.ID]; has && c.Kind == CostActual {
			out.ByCurrency[c.Currency] += c.Cents
		}
	}
	return out, nil
}

// Due is the derived state of one rule: the one place due status is computed.
type Due struct {
	Rule       Rule
	Asset      string
	LastOn     string  // date of the last done service, empty if none yet
	DueOn      string  // by date, empty when the rule is by use only
	DueAtTotal float64 // by use: meter total at which it falls due, 0 if none
	Remaining  float64 // use left before due, negative when past
	Overdue    bool
	Creator    string // membership that made the rule
	Soon       bool   // inside the lead time
}

// DueFor computes the due state of every enabled rule on an asset the actor can
// read. See dueFromRecords for how a rule counts.
func (s *Service) DueFor(ctx context.Context, a Actor, asset string) ([]Due, error) {
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	return dueFromRecords(recs, asset, s.now().Format("2006-01-02")), nil
}

// Detail is one asset with everything shown beside it.
type Detail struct {
	Asset   Asset
	Rules   []Rule
	History []Entry
	Due     []Due
	Spend   Spent
}

// Detail gathers an asset, its rules, history, due status and spend. History and
// spend carry costs only for a reader who may see them.
func (s *Service) Detail(ctx context.Context, a Actor, id string) (Detail, error) {
	as, err := s.asset(ctx, a, id)
	if err != nil {
		return Detail{}, err
	}
	d := Detail{Asset: as}
	rr, err := s.rows(ctx, a, typeRule)
	if err != nil {
		return d, err
	}
	for _, r := range rr {
		if x := ruleOf(r); x.Asset == id {
			d.Rules = append(d.Rules, x)
		}
	}
	if d.History, err = s.History(ctx, a, id); err != nil {
		return d, err
	}
	if d.Due, err = s.DueFor(ctx, a, id); err != nil {
		return d, err
	}
	d.Spend, err = s.Spend(ctx, a, id)
	return d, err
}

// DueItem is one job that is due soon or overdue, with the asset it belongs to.
type DueItem struct {
	AssetID   string
	AssetName string
	Due       Due
	Unit      string // the meter's unit, for a job by use
}

// sortDue puts overdue jobs first, then by date, then by use left.
func sortDue(out []DueItem) {
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i].Due, out[j].Due
		if x.Overdue != y.Overdue {
			return x.Overdue
		}
		switch {
		case x.DueOn != "" && y.DueOn != "":
			return x.DueOn < y.DueOn
		case x.DueOn != "":
			return true // a dated job before one by use only
		case y.DueOn != "":
			return false
		}
		return x.Remaining < y.Remaining
	})
}

// DueAll lists what is due soon or overdue across every asset the actor can read,
// overdue first, then by date, then by use. It reads the same records as an
// asset's own detail, so nobody sees a job on an asset they cannot see.
func (s *Service) DueAll(ctx context.Context, a Actor) ([]DueItem, error) {
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	today := s.now().Format("2006-01-02")
	out := []DueItem{}
	for _, r := range recs {
		if str(r.Payload, "type") != typeAsset {
			continue
		}
		as := assetOf(r)
		if as.Archived {
			continue
		}
		for _, d := range dueFromRecords(recs, as.ID, today) {
			if !d.Overdue && !d.Soon {
				continue
			}
			it := DueItem{AssetID: as.ID, AssetName: as.Name, Due: d}
			for _, m := range as.Meters {
				if m.ID == d.Rule.Meter {
					it.Unit = m.Unit
				}
			}
			out = append(out, it)
		}
	}
	sortDue(out)
	return out, nil
}

// ScreenDue lists the jobs due soon or overdue on assets shared with the whole
// group, as a shared screen may show them: the asset, the job and when. Who made
// a rule, who is reminded and anything about cost stay off the wall. It runs with
// no account, so the caller must already have checked that the screen may show
// maintenance.
func (s *Service) ScreenDue(ctx context.Context, groupID string) ([]DueItem, error) {
	recs, err := s.Records.ListUnfiltered(ctx, groupID, Family)
	if err != nil {
		return nil, err
	}
	today := s.now().Format("2006-01-02")
	out := []DueItem{}
	for _, r := range recs {
		if str(r.Payload, "type") != typeAsset || r.Class == records.ClassPrivate || r.Audience.Kind != policy.AudienceEveryone {
			continue
		}
		as := assetOf(r)
		if as.Archived {
			continue
		}
		for _, d := range dueFromRecords(recs, as.ID, today) {
			if !d.Overdue && !d.Soon {
				continue
			}
			d.Creator, d.Rule.Assignees = "", nil
			it := DueItem{AssetID: as.ID, AssetName: as.Name, Due: d}
			for _, m := range as.Meters {
				if m.ID == d.Rule.Meter {
					it.Unit = m.Unit
				}
			}
			out = append(out, it)
		}
	}
	sortDue(out)
	return out, nil
}
