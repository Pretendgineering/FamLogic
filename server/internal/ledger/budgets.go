package ledger

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Budget periods.
const (
	PeriodMonth  = "month"
	PeriodWeek   = "week"
	PeriodCustom = "custom"
)

const (
	maxLines   = 100
	maxPeriods = 600 // the most periods a rollover walks through
)

// Line is the amount planned for one category in a budget's period: a limit for an expense category, the income
// expected for an income category. A line for a parent category counts its subcategories too.
type Line struct {
	CategoryID string `json:"categoryId"`
	Limit      int64  `json:"limit"`
}

// Budget plans a period in one currency. A month or week budget repeats; a custom one is one fixed range. With
// Rollover, whatever an expense line leaves unspent in a period is added to the same line in the next; being
// over does not carry (Proposed). Since is the first period that counts toward the carry.
type Budget struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Currency string `json:"currency"`
	Period   string `json:"period"`
	Start    string `json:"start,omitempty"`
	End      string `json:"end,omitempty"`
	Since    string `json:"since,omitempty"`
	Rollover bool   `json:"rollover"`
	Lines    []Line `json:"lines"`
	Archived bool   `json:"archived"`
}

// BudgetInput makes or replaces a budget.
type BudgetInput struct {
	Name     string
	Currency string
	Period   string
	Start    string
	End      string
	Since    string
	Rollover bool
	Lines    []Line
	Archived bool
	ChangeID string
}

func budgetOf(r records.Record) Budget {
	b := Budget{ID: r.ID, Name: str(r.Payload, "name"), Currency: str(r.Payload, "currency"), Period: str(r.Payload, "period"), Start: str(r.Payload, "start"),
		End: str(r.Payload, "end"), Since: str(r.Payload, "since"), Rollover: flag(r.Payload, "rollover"), Archived: flag(r.Payload, "archived"), Lines: []Line{}}
	if raw, ok := r.Payload["lines"].([]any); ok {
		for _, x := range raw {
			if m, ok := x.(map[string]any); ok {
				b.Lines = append(b.Lines, Line{CategoryID: str(m, "categoryId"), Limit: num(m, "limit")})
			}
		}
	}
	return b
}

func day(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

func fmtDay(t time.Time) string { return t.Format("2006-01-02") }

// periodOf is the period that holds d: its first and last day.
func periodOf(b Budget, d time.Time) (time.Time, time.Time) {
	switch b.Period {
	case PeriodWeek:
		off := (int(d.Weekday()) + 6) % 7 // Monday first
		s := d.AddDate(0, 0, -off)
		return s, s.AddDate(0, 0, 6)
	case PeriodCustom:
		s, _ := day(b.Start)
		e, _ := day(b.End)
		return s, e
	}
	s := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
	return s, s.AddDate(0, 1, -1)
}

func nextPeriodStart(b Budget, end time.Time) time.Time { return end.AddDate(0, 0, 1) }

func (in *BudgetInput) check(sn snapshot, now time.Time) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 80 {
		return bad("a budget name of up to 80 characters")
	}
	if _, ok := Exponent(in.Currency); !ok {
		return bad("that currency is not supported")
	}
	switch in.Period {
	case PeriodMonth, PeriodWeek:
		in.Start, in.End = "", ""
	case PeriodCustom:
		s, ok1 := day(in.Start)
		e, ok2 := day(in.End)
		if !ok1 || !ok2 || e.Before(s) || e.Sub(s) > 400*24*time.Hour {
			return bad("a custom period has a first and a last day, up to 400 days apart")
		}
		in.Since, in.Rollover = "", false
	default:
		return bad("a budget runs by the month, by the week or over a custom range")
	}
	if in.Since != "" {
		if _, ok := day(in.Since); !ok {
			return bad("since is a day")
		}
	}
	if in.Rollover && in.Since == "" {
		in.Since = fmtDay(now)
	}
	if !in.Rollover {
		in.Since = ""
	}
	if in.Since != "" {
		since, _ := day(in.Since)
		n := 0
		probe := Budget{Period: in.Period}
		for cur := since; cur.Before(now) && n <= maxPeriods/5; n++ {
			_, e := periodOf(probe, cur)
			cur = nextPeriodStart(probe, e)
		}
		if n > maxPeriods/5 {
			return bad("a rollover can start at most %d periods back", maxPeriods/5)
		}
	}
	if len(in.Lines) == 0 || len(in.Lines) > maxLines {
		return bad("a budget has one to %d lines", maxLines)
	}
	seen := map[string]bool{}
	for _, l := range in.Lines {
		c, ok := sn.categories[l.CategoryID]
		if !ok {
			return bad("a line names a category that does not exist")
		}
		if seen[l.CategoryID] {
			return bad("a category has one line")
		}
		seen[l.CategoryID] = true
		if l.Limit <= 0 || l.Limit > MaxMinor {
			return bad("every line has an amount above zero")
		}
		if p := str(c.Payload, "parentId"); p != "" && seen[p] {
			return bad("a subcategory has no line of its own when its parent has one")
		}
	}
	for _, l := range in.Lines {
		if p := str(sn.categories[l.CategoryID].Payload, "parentId"); p != "" && seen[p] {
			return bad("a subcategory has no line of its own when its parent has one")
		}
	}
	return nil
}

func linesPayload(ls []Line) []any {
	out := make([]any, 0, len(ls))
	for _, l := range ls {
		out = append(out, map[string]any{"categoryId": l.CategoryID, "limit": l.Limit})
	}
	return out
}

// CreateBudget makes a budget.
func (s *Service) CreateBudget(ctx context.Context, a records.Actor, in BudgetInput) (Budget, error) {
	if err := s.writer(ctx, a); err != nil {
		return Budget{}, err
	}
	if in.ChangeID == "" {
		return Budget{}, bad("missing change id")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return Budget{}, err
	}
	if err := in.check(sn, s.today()); err != nil {
		return Budget{}, err
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassPrivate, ChangeID: in.ChangeID,
		Payload: map[string]any{"type": typeBudget, "name": in.Name, "currency": in.Currency, "period": in.Period, "start": in.Start, "end": in.End,
			"since": in.Since, "rollover": in.Rollover, "lines": linesPayload(in.Lines), "archived": false}})
	if err != nil {
		return Budget{}, err
	}
	return budgetOf(res.Record), nil
}

// UpdateBudget replaces a budget's settings and lines.
func (s *Service) UpdateBudget(ctx context.Context, a records.Actor, id string, in BudgetInput) (Budget, error) {
	if err := s.writer(ctx, a); err != nil {
		return Budget{}, err
	}
	if in.ChangeID == "" {
		return Budget{}, bad("missing change id")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return Budget{}, err
	}
	r, ok := sn.budgets[id]
	if !ok {
		return Budget{}, ErrNotFound
	}
	if err := in.check(sn, s.today()); err != nil {
		return Budget{}, err
	}
	// Keep the rollover's starting day when it was already running, so the carry is not reset by an edit.
	if old := str(r.Payload, "since"); old != "" && in.Rollover && in.Period == str(r.Payload, "period") && in.Currency == str(r.Payload, "currency") {
		in.Since = old
	}
	res, err := s.Records.Update(ctx, a, id, r.Revision, map[string]any{"name": in.Name, "currency": in.Currency, "period": in.Period, "start": in.Start,
		"end": in.End, "since": in.Since, "rollover": in.Rollover, "lines": linesPayload(in.Lines), "archived": in.Archived}, in.ChangeID)
	if err != nil {
		return Budget{}, err
	}
	return budgetOf(res.Record), nil
}

// Budgets lists the actor's budgets.
func (s *Service) Budgets(ctx context.Context, a records.Actor) ([]Budget, error) {
	if err := s.member(ctx, a); err != nil {
		return nil, err
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return nil, err
	}
	out := make([]Budget, 0, len(sn.budgets))
	for _, r := range sn.budgets {
		out = append(out, budgetOf(r))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Archived != out[j].Archived {
			return !out[i].Archived
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// DeleteBudget moves a budget to the recycle bin. It needs no switch, so a person can always remove their own.
func (s *Service) DeleteBudget(ctx context.Context, a records.Actor, id string) error {
	return s.deleteTyped(ctx, a, id, typeBudget)
}

func (s *Service) deleteTyped(ctx context.Context, a records.Actor, id, typ string) error {
	if err := s.member(ctx, a); err != nil {
		return err
	}
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != s.family() || str(r.Payload, "type") != typ {
		return ErrNotFound
	}
	return s.Records.Delete(ctx, a, id)
}

func (s *Service) today() time.Time {
	n := s.now().UTC()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

// ReportLine is one line of a period's report. Carry is what the earlier periods left unspent (rollover);
// Available is Limit plus Carry; Left is Available minus Actual, and goes negative when a line is over.
type ReportLine struct {
	CategoryID string `json:"categoryId"`
	Flow       string `json:"flow"`
	Limit      int64  `json:"limit"`
	Carry      int64  `json:"carry"`
	Available  int64  `json:"available"`
	Actual     int64  `json:"actual"`
	Left       int64  `json:"left"`
}

// Report is a budget laid against what really happened in one period, in the budget's currency. Amounts are
// positive: money spent for an expense line, money received for an income one. Unassigned is what the period
// holds that no line covers.
type Report struct {
	BudgetID  string       `json:"budgetId"`
	Currency  string       `json:"currency"`
	Start     string       `json:"start"`
	End       string       `json:"end"`
	Lines     []ReportLine `json:"lines"`
	Planned   Flows        `json:"planned"`
	Actual    Flows        `json:"actual"`
	Unplanned Flows        `json:"unassigned"`
}

// Flows are an expense figure and an income figure.
type Flows struct {
	Expense int64 `json:"expense"`
	Income  int64 `json:"income"`
}

// BudgetReport works a budget out for the period that holds the given day (today when empty).
func (s *Service) BudgetReport(ctx context.Context, a records.Actor, id, onDay string) (Report, error) {
	if err := s.member(ctx, a); err != nil {
		return Report{}, err
	}
	d := s.today()
	if onDay != "" {
		x, ok := day(onDay)
		if !ok {
			return Report{}, bad("the day is a date such as 2026-12-24")
		}
		d = x
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return Report{}, err
	}
	r, ok := sn.budgets[id]
	if !ok {
		return Report{}, ErrNotFound
	}
	b := budgetOf(r)
	return report(b, sn, d)
}

// entry is one amount in one category on one day.
type entry struct {
	day      string
	category string
	amount   int64
}

// entries are the budget currency's non-transfer transactions broken out by category (a split counts in each of
// its categories). An amount with no category has an empty category.
func entries(b Budget, sn snapshot) []entry {
	cur := map[string]bool{}
	for id, r := range sn.accounts {
		if str(r.Payload, "currency") == b.Currency {
			cur[id] = true
		}
	}
	var out []entry
	for _, r := range sn.txns {
		if !cur[str(r.Payload, "accountId")] || str(r.Payload, "transferId") != "" {
			continue
		}
		t := txnOf(r, b.Currency)
		if len(t.Splits) > 0 {
			for _, sp := range t.Splits {
				out = append(out, entry{t.Date, sp.CategoryID, sp.Amount})
			}
			continue
		}
		out = append(out, entry{t.Date, t.CategoryID, t.Amount})
	}
	return out
}

func report(b Budget, sn snapshot, d time.Time) (Report, error) {
	ents := entries(b, sn)
	lineOf := map[string]int{}
	for i, l := range b.Lines {
		lineOf[l.CategoryID] = i
	}
	// which line takes a category: its own, else its parent's
	take := func(cat string) int {
		if cat == "" {
			return -1
		}
		if i, ok := lineOf[cat]; ok {
			return i
		}
		if c, ok := sn.categories[cat]; ok {
			if i, ok := lineOf[str(c.Payload, "parentId")]; ok && str(c.Payload, "parentId") != "" {
				return i
			}
		}
		return -1
	}
	flowOf := func(i int) string { return str(sn.categories[b.Lines[i].CategoryID].Payload, "flow") }
	// totals inside [from, to] for each line, plus what no line covers
	within := func(from, to time.Time) (actual []int64, unExp, unInc int64) {
		actual = make([]int64, len(b.Lines))
		f, t := fmtDay(from), fmtDay(to)
		for _, e := range ents {
			if e.day < f || e.day > t {
				continue
			}
			if i := take(e.category); i >= 0 {
				if flowOf(i) == Expense {
					actual[i] -= e.amount
				} else {
					actual[i] += e.amount
				}
			} else if e.amount < 0 {
				unExp -= e.amount
			} else {
				unInc += e.amount
			}
		}
		return
	}
	start, end := periodOf(b, d)
	carry := make([]int64, len(b.Lines))
	if b.Rollover && b.Since != "" {
		since, _ := day(b.Since)
		cur, _ := periodOf(b, since)
		for n := 0; cur.Before(start); n++ {
			if n > maxPeriods {
				return Report{}, bad("a rollover runs for at most %d periods", maxPeriods)
			}
			_, e := periodOf(b, cur)
			actual, _, _ := within(cur, e)
			for i, l := range b.Lines {
				if flowOf(i) != Expense {
					continue
				}
				if left := l.Limit + carry[i] - actual[i]; left > 0 {
					carry[i] = left
				} else {
					carry[i] = 0
				}
			}
			cur = nextPeriodStart(b, e)
		}
	}
	actual, unExp, unInc := within(start, end)
	rep := Report{BudgetID: b.ID, Currency: b.Currency, Start: fmtDay(start), End: fmtDay(end), Lines: make([]ReportLine, 0, len(b.Lines)),
		Unplanned: Flows{Expense: unExp, Income: unInc}}
	for i, l := range b.Lines {
		fl := flowOf(i)
		avail := l.Limit + carry[i]
		rep.Lines = append(rep.Lines, ReportLine{CategoryID: l.CategoryID, Flow: fl, Limit: l.Limit, Carry: carry[i], Available: avail, Actual: actual[i], Left: avail - actual[i]})
		if fl == Expense {
			rep.Planned.Expense += avail
			rep.Actual.Expense += actual[i]
		} else {
			rep.Planned.Income += avail
			rep.Actual.Income += actual[i]
		}
	}
	return rep, nil
}
