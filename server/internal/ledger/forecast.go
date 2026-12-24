package ledger

import (
	"context"
	"sort"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Forecasts (S28, spec 06AV). A forecast looks ahead over what has already been recorded: the bills still to
// pay, the subscriptions about to renew, and what the cash accounts hold today. It does not guess income and
// it never moves money. Each currency stands alone: nothing adds or compares across currencies.
//
// Proposed choices: the window is today to 60 days ahead (up to 180); a bill that has no amount yet is
// estimated from the average of its last six settled due dates and marked as an estimate; a past-due bill
// counts as due today; a pay period is a week, a fortnight or a calendar month, since FamLogic keeps no pay
// schedule; available funds are the checking, savings and cash accounts that are not archived.

const (
	defaultForecastDays = 60
	maxForecastDays     = 180
	estimateHistory     = 6
)

// PeriodFortnight is the pay period of two weeks; week and month are the budget periods.
const PeriodFortnight = "fortnight"

// ForecastItem is one payment still to make inside the window.
type ForecastItem struct {
	Date           string `json:"date"`
	Kind           string `json:"kind"` // bill | subscription
	Name           string `json:"name"`
	Currency       string `json:"currency"`
	Amount         int64  `json:"amount"`
	Estimated      bool   `json:"estimated"`
	Overdue        bool   `json:"overdue"`
	AccountID      string `json:"accountId,omitempty"`
	BillID         string `json:"billId,omitempty"`
	SubscriptionID string `json:"subscriptionId,omitempty"`
}

// ForecastAccount is how one account's balance runs if every bill assigned to it is paid on its day.
type ForecastAccount struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Currency string `json:"currency"`
	Balance  int64  `json:"balance"`
	Lowest   int64  `json:"lowest"`
	LowestOn string `json:"lowestOn"`
	Ending   int64  `json:"ending"`
	Short    bool   `json:"short"`
}

// ForecastCurrency is what the window asks for in one currency against the cash on hand.
type ForecastCurrency struct {
	Currency    string `json:"currency"`
	Obligations int64  `json:"obligations"`
	Estimated   int64  `json:"estimated"`
	Known       bool   `json:"known"` // false when there are no cash accounts in this currency to compare with
	Available   int64  `json:"available"`
	Left        int64  `json:"left"`
	Short       bool   `json:"short"`
}

// ForecastPeriod is what falls due in one pay period in one currency.
type ForecastPeriod struct {
	Currency    string `json:"currency"`
	Start       string `json:"start"`
	End         string `json:"end"`
	Obligations int64  `json:"obligations"`
	Count       int    `json:"count"`
}

// Forecast is the look ahead.
type Forecast struct {
	From       string             `json:"from"`
	To         string             `json:"to"`
	Period     string             `json:"period"`
	Items      []ForecastItem     `json:"items"`
	Currencies []ForecastCurrency `json:"currencies"`
	Accounts   []ForecastAccount  `json:"accounts"`
	Periods    []ForecastPeriod   `json:"periods"`
}

// estimateOf averages the totals paid on a bill's last settled due dates. It reports false with no history.
func estimateOf(sn snapshot, billID string) (int64, bool) {
	byOcc := map[string]int64{}
	for _, r := range sn.pays {
		if str(r.Payload, "billId") == billID {
			byOcc[str(r.Payload, "occurrence")] += num(r.Payload, "amount")
		}
	}
	if len(byOcc) == 0 {
		return 0, false
	}
	keys := make([]string, 0, len(byOcc))
	for k := range byOcc {
		keys = append(keys, k)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(keys)))
	if len(keys) > estimateHistory {
		keys = keys[:estimateHistory]
	}
	var sum int64
	for _, k := range keys {
		sum += byOcc[k]
	}
	n := int64(len(keys))
	return (sum + n/2) / n, true
}

func periodStart(d time.Time, period string, anchor time.Time) time.Time {
	switch period {
	case PeriodMonth:
		return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC)
	case PeriodFortnight:
		n := int(d.Sub(anchor).Hours() / 24)
		n -= ((n % 14) + 14) % 14
		return anchor.AddDate(0, 0, n)
	default:
		back := (int(d.Weekday()) + 6) % 7 // Monday first
		return d.AddDate(0, 0, -back)
	}
}

func periodEnd(start time.Time, period string) time.Time {
	switch period {
	case PeriodMonth:
		return start.AddDate(0, 1, -1)
	case PeriodFortnight:
		return start.AddDate(0, 0, 13)
	default:
		return start.AddDate(0, 0, 6)
	}
}

// Forecast looks ahead from today over the bills and subscriptions this person may read. days is 0 for the
// default window. period is one of week, fortnight or month ("" means month).
func (s *Service) Forecast(ctx context.Context, a records.Actor, days int, period string) (Forecast, error) {
	if err := s.member(ctx, a); err != nil {
		return Forecast{}, err
	}
	if days == 0 {
		days = defaultForecastDays
	}
	if days < 7 || days > maxForecastDays {
		return Forecast{}, bad("a window of 7 to %d days", maxForecastDays)
	}
	if period == "" {
		period = PeriodMonth
	}
	if period != PeriodWeek && period != PeriodFortnight && period != PeriodMonth {
		return Forecast{}, bad("a pay period of a week, a fortnight or a month")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return Forecast{}, err
	}
	subs, _, err := s.loadSubs(ctx, a)
	if err != nil {
		return Forecast{}, err
	}
	today := s.today()
	hi := today.AddDate(0, 0, days)
	out := Forecast{From: fmtDay(today), To: fmtDay(hi), Period: period, Items: []ForecastItem{}, Currencies: []ForecastCurrency{}, Accounts: []ForecastAccount{}, Periods: []ForecastPeriod{}}

	occs, err := s.occurrencesFrom(sn, today.AddDate(0, 0, -90), hi, "")
	if err != nil {
		return Forecast{}, err
	}
	for _, o := range occs {
		if o.Status == StPaid || o.Status == StSkipped || o.Outstanding <= 0 && !o.Variable {
			continue
		}
		d, ok := day(o.Date)
		if !ok {
			continue
		}
		bill := billOf(sn.bills[o.BillID])
		if bill.Archived {
			continue
		}
		it := ForecastItem{Date: o.Date, Kind: "bill", Name: o.Name, Currency: o.Currency, Amount: o.Outstanding, AccountID: bill.AccountID, BillID: o.BillID}
		if d.Before(today) {
			it.Overdue, it.Date = true, fmtDay(today)
		}
		if o.Variable && o.Expected == 0 {
			est, _ := estimateOf(sn, o.BillID)
			it.Amount, it.Estimated = est-o.Paid, true
			if it.Amount < 0 {
				it.Amount = 0
			}
		}
		if it.Amount > 0 || it.Estimated {
			out.Items = append(out.Items, it)
		}
	}
	for _, sub := range subs {
		if sub.State == SubCancelled {
			continue
		}
		next, ok := day(nextRenewal(sub, today))
		if !ok {
			continue
		}
		step := map[string]int{"monthly": 1, "quarterly": 3, "yearly": 12}[sub.Cycle]
		for n := 0; !next.After(hi); n++ {
			out.Items = append(out.Items, ForecastItem{Date: fmtDay(next), Kind: "subscription", Name: sub.Name, Currency: sub.Currency, Amount: sub.Amount, SubscriptionID: sub.ID})
			if sub.Cycle == "weekly" {
				next = next.AddDate(0, 0, 7)
			} else if step > 0 {
				next = addMonths(next, step)
			} else {
				break
			}
			if n > 400 {
				break
			}
		}
	}
	sort.SliceStable(out.Items, func(i, j int) bool {
		x, y := out.Items[i], out.Items[j]
		if x.Date != y.Date {
			return x.Date < y.Date
		}
		if x.Currency != y.Currency {
			return x.Currency < y.Currency
		}
		return x.Name < y.Name
	})

	// Cash on hand and how each account runs.
	accts, _, err := s.Accounts(ctx, a)
	if err != nil {
		return Forecast{}, err
	}
	cash := map[string]int64{}
	hasCash := map[string]bool{}
	byID := map[string]*ForecastAccount{}
	for _, ac := range accts {
		if ac.Archived {
			continue
		}
		if ac.Kind == "checking" || ac.Kind == "savings" || ac.Kind == "cash" {
			cash[ac.Currency] += ac.Balance
			hasCash[ac.Currency] = true
		}
	}
	for _, ac := range accts {
		if ac.Archived {
			continue
		}
		for _, it := range out.Items {
			if it.AccountID == ac.ID && it.Currency == ac.Currency {
				fa := ForecastAccount{ID: ac.ID, Name: ac.Name, Currency: ac.Currency, Balance: ac.Balance, Lowest: ac.Balance, LowestOn: out.From, Ending: ac.Balance}
				byID[ac.ID] = &fa
				break
			}
		}
	}
	for _, it := range out.Items { // already in date order
		fa := byID[it.AccountID]
		if fa == nil || it.Currency != fa.Currency {
			continue
		}
		fa.Ending -= it.Amount
		if fa.Ending < fa.Lowest {
			fa.Lowest, fa.LowestOn = fa.Ending, it.Date
		}
	}
	for _, ac := range accts {
		if fa := byID[ac.ID]; fa != nil {
			fa.Short = fa.Lowest < 0
			out.Accounts = append(out.Accounts, *fa)
		}
	}

	// Totals per currency and per pay period.
	cur := map[string]*ForecastCurrency{}
	per := map[string]*ForecastPeriod{}
	anchor := periodStart(today, PeriodWeek, today) // fortnights count from this week's Monday
	for _, it := range out.Items {
		c := cur[it.Currency]
		if c == nil {
			c = &ForecastCurrency{Currency: it.Currency, Known: hasCash[it.Currency], Available: cash[it.Currency]}
			cur[it.Currency] = c
		}
		c.Obligations += it.Amount
		if it.Estimated {
			c.Estimated += it.Amount
		}
		d, _ := day(it.Date)
		st := periodStart(d, period, anchor)
		key := it.Currency + "|" + fmtDay(st)
		p := per[key]
		if p == nil {
			p = &ForecastPeriod{Currency: it.Currency, Start: fmtDay(st), End: fmtDay(periodEnd(st, period))}
			per[key] = p
		}
		p.Obligations += it.Amount
		p.Count++
	}
	for _, c := range cur {
		c.Left = c.Available - c.Obligations
		c.Short = c.Known && c.Left < 0
		out.Currencies = append(out.Currencies, *c)
	}
	sort.Slice(out.Currencies, func(i, j int) bool { return out.Currencies[i].Currency < out.Currencies[j].Currency })
	for _, p := range per {
		out.Periods = append(out.Periods, *p)
	}
	sort.Slice(out.Periods, func(i, j int) bool {
		if out.Periods[i].Start != out.Periods[j].Start {
			return out.Periods[i].Start < out.Periods[j].Start
		}
		return out.Periods[i].Currency < out.Periods[j].Currency
	})
	return out, nil
}
