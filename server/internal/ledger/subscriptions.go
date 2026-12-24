package ledger

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Subscriptions are things that renew on their own and cost something each cycle. FamLogic only keeps track of
// them: a status such as "Plan to cancel" or "Cancelled" records what the person did or means to do and never
// contacts the provider. Costs are shown per month and per year; the yearly figure is exact (the cost of one
// cycle times the cycles in a year) and the monthly one is that divided by twelve and rounded to the nearest
// minor unit, so it is only ever a way of comparing, never a figure that is added up into money.
const (
	MaxSubscriptions = 200
	maxPriceHistory  = 60
)

// Billing cycles and how many of them make a year.
var cyclesPerYear = map[string]int64{"weekly": 52, "monthly": 12, "quarterly": 4, "yearly": 1}

// Review states and how often a review comes round.
const (
	SubKeep         = "keep"
	SubReviewLater  = "review_later"
	SubPlanToCancel = "plan_to_cancel"
	SubCancelled    = "cancelled"
)

var reviewMonths = map[string]int{"": 0, "none": 0, "monthly": 1, "quarterly": 3, "yearly": 12}

// PricePoint is the cost of one cycle from one day on.
type PricePoint struct {
	From   string `json:"from"`
	Amount int64  `json:"amount"`
}

// Subscription is one recurring service in one currency.
type Subscription struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Provider     string       `json:"provider,omitempty"`
	Kind         string       `json:"kind,omitempty"`
	Currency     string       `json:"currency"`
	Cycle        string       `json:"cycle"`
	Amount       int64        `json:"amount"`
	Renews       string       `json:"renews"`
	TrialEnds    string       `json:"trialEnds,omitempty"`
	CancelBy     string       `json:"cancelBy,omitempty"`
	CancelURL    string       `json:"cancelUrl,omitempty"`
	CancelNotes  string       `json:"cancelNotes,omitempty"`
	Notes        string       `json:"notes,omitempty"`
	State        string       `json:"state"`
	Review       string       `json:"review"`
	LastReviewed string       `json:"lastReviewed,omitempty"`
	Prices       []PricePoint `json:"prices"`
}

// SubscriptionView is a subscription with what follows from it: its costs, its next renewal and any flags.
type SubscriptionView struct {
	Subscription
	NextRenewal string   `json:"nextRenewal"`
	Annual      int64    `json:"annual"`
	Monthly     int64    `json:"monthly"`
	Flags       []string `json:"flags"`
}

// SubscriptionTotal is what the subscriptions still running cost in one currency. Nothing adds across currencies.
type SubscriptionTotal struct {
	Currency string `json:"currency"`
	Count    int    `json:"count"`
	Annual   int64  `json:"annual"`
	Monthly  int64  `json:"monthly"`
	// Savings is the yearly cost of those marked Plan to cancel.
	Savings int64 `json:"savings"`
}

// SubscriptionInput is what a person gives to add or change one.
type SubscriptionInput struct {
	Name        string
	Provider    string
	Kind        string
	Currency    string
	Cycle       string
	Amount      int64
	Renews      string
	TrialEnds   string
	CancelBy    string
	CancelURL   string
	CancelNotes string
	Notes       string
	State       string
	Review      string
	// Reviewed says the person looked it over today.
	Reviewed bool
	// EffectiveFrom is the day a new price starts when changing one; today when left out.
	EffectiveFrom string
	ChangeID      string
}

func (in *SubscriptionInput) check() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Provider = strings.TrimSpace(in.Provider)
	in.Kind = strings.TrimSpace(in.Kind)
	in.CancelURL = strings.TrimSpace(in.CancelURL)
	in.CancelNotes = strings.TrimSpace(in.CancelNotes)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.Name == "" || len(in.Name) > 80 || len(in.Provider) > 80 || len(in.Kind) > 40 || len(in.CancelNotes) > 1000 || len(in.Notes) > 1000 {
		return bad("a name of up to 80 characters, a provider of up to 80, a kind of up to 40 and notes of up to 1000")
	}
	if _, ok := Exponent(in.Currency); !ok {
		return bad("that currency is not supported")
	}
	if _, ok := cyclesPerYear[in.Cycle]; !ok {
		return bad("a cycle of weekly, monthly, quarterly or yearly")
	}
	if in.Amount <= 0 || in.Amount > MaxMinor/52 {
		return bad("a price above zero")
	}
	if _, ok := day(in.Renews); !ok {
		return bad("the renewal date is a day such as 2026-12-24")
	}
	for _, d := range []string{in.TrialEnds, in.CancelBy, in.EffectiveFrom} {
		if d != "" {
			if _, ok := day(d); !ok {
				return bad("dates are days such as 2026-12-24")
			}
		}
	}
	if in.CancelURL != "" {
		u, err := url.Parse(in.CancelURL)
		if err != nil || u.Scheme != "https" || u.Host == "" || len(in.CancelURL) > 500 {
			return bad("a cancellation link starts with https:// and is up to 500 characters")
		}
	}
	switch in.State {
	case "":
		in.State = SubKeep
	case SubKeep, SubReviewLater, SubPlanToCancel, SubCancelled:
	default:
		return bad("a status of keep, review later, plan to cancel or cancelled")
	}
	if _, ok := reviewMonths[in.Review]; !ok {
		return bad("a review of none, monthly, quarterly or yearly")
	}
	if in.Review == "" {
		in.Review = "none"
	}
	return nil
}

func subOf(r records.Record) Subscription {
	p := r.Payload
	sub := Subscription{ID: r.ID, Name: str(p, "name"), Provider: str(p, "provider"), Kind: str(p, "kind"), Currency: str(p, "currency"),
		Cycle: str(p, "cycle"), Amount: num(p, "amount"), Renews: str(p, "renews"), TrialEnds: str(p, "trialEnds"), CancelBy: str(p, "cancelBy"),
		CancelURL: str(p, "cancelUrl"), CancelNotes: str(p, "cancelNotes"), Notes: str(p, "notes"), State: str(p, "state"), Review: str(p, "review"),
		LastReviewed: str(p, "lastReviewed"), Prices: []PricePoint{}}
	if arr, ok := p["prices"].([]any); ok {
		for _, x := range arr {
			if m, ok := x.(map[string]any); ok {
				sub.Prices = append(sub.Prices, PricePoint{From: str(m, "from"), Amount: num(m, "amount")})
			}
		}
	}
	return sub
}

func pricesPayload(ps []PricePoint) []any {
	out := make([]any, 0, len(ps))
	for _, p := range ps {
		out = append(out, map[string]any{"from": p.From, "amount": p.Amount})
	}
	return out
}

// addMonths moves a day by whole months and keeps it on the same day of the month where there is one, else on the
// month's last day (the 31st becomes the 30th, or the 28th or 29th), counting from the anchor so it never drifts.
func addMonths(anchor time.Time, n int) time.Time {
	y, m, d := anchor.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if d > last {
		d = last
	}
	return time.Date(first.Year(), first.Month(), d, 0, 0, 0, 0, time.UTC)
}

// nextRenewal is the first renewal on or after today, counted forward from the date that was entered.
func nextRenewal(sub Subscription, today time.Time) string {
	anchor, ok := day(sub.Renews)
	if !ok || !anchor.Before(today) {
		return sub.Renews
	}
	if sub.Cycle == "weekly" {
		weeks := int(today.Sub(anchor).Hours()/24+6) / 7
		return fmtDay(anchor.AddDate(0, 0, 7*weeks))
	}
	step := map[string]int{"monthly": 1, "quarterly": 3, "yearly": 12}[sub.Cycle]
	k := 0
	if step > 0 {
		k = ((today.Year()-anchor.Year())*12 + int(today.Month()-anchor.Month())) / step * step
	}
	for n := k; ; n += step {
		if d := addMonths(anchor, n); !d.Before(today) {
			return fmtDay(d)
		}
	}
}

// annualOf is the exact yearly cost and the monthly one rounded to the nearest minor unit (halves up).
func annualOf(cycle string, amount int64) (annual, monthly int64) {
	annual = amount * cyclesPerYear[cycle]
	monthly = (annual + 6) / 12
	return annual, monthly
}

func within(d string, today time.Time, days int) bool {
	t, ok := day(d)
	return ok && !t.Before(today) && !t.After(today.AddDate(0, 0, days))
}

func reviewDue(sub Subscription, today time.Time) bool {
	m := reviewMonths[sub.Review]
	if m == 0 || sub.State == SubCancelled {
		return false
	}
	last, ok := day(sub.LastReviewed)
	if !ok {
		return true
	}
	return !addMonths(last, m).After(today)
}

func (s *Service) subViews(subs []Subscription) ([]SubscriptionView, []SubscriptionTotal) {
	return s.subViewsAt(subs, s.today())
}

func (s *Service) subViewsAt(subs []Subscription, today time.Time) ([]SubscriptionView, []SubscriptionTotal) {
	kinds := map[string]int{}
	for _, x := range subs {
		if x.State != SubCancelled && x.Kind != "" {
			kinds[strings.ToLower(x.Kind)+"|"+x.Currency]++
		}
	}
	totals := map[string]*SubscriptionTotal{}
	out := make([]SubscriptionView, 0, len(subs))
	for _, x := range subs {
		a, m := annualOf(x.Cycle, x.Amount)
		v := SubscriptionView{Subscription: x, NextRenewal: nextRenewal(x, today), Annual: a, Monthly: m, Flags: []string{}}
		if x.State != SubCancelled {
			if within(x.TrialEnds, today, 7) {
				v.Flags = append(v.Flags, "trial_ending")
			}
			if within(x.CancelBy, today, 14) {
				v.Flags = append(v.Flags, "cancel_soon")
			}
			if within(v.NextRenewal, today, 7) {
				v.Flags = append(v.Flags, "renews_soon")
			}
			if reviewDue(x, today) {
				v.Flags = append(v.Flags, "review_due")
			}
			if x.Kind != "" && kinds[strings.ToLower(x.Kind)+"|"+x.Currency] > 1 {
				v.Flags = append(v.Flags, "possible_overlap")
			}
			t := totals[x.Currency]
			if t == nil {
				t = &SubscriptionTotal{Currency: x.Currency}
				totals[x.Currency] = t
			}
			t.Count++
			t.Annual += a
			if x.State == SubPlanToCancel {
				t.Savings += a
			}
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ci, cj := out[i].State == SubCancelled, out[j].State == SubCancelled
		if ci != cj {
			return !ci
		}
		if out[i].NextRenewal != out[j].NextRenewal {
			return out[i].NextRenewal < out[j].NextRenewal
		}
		return out[i].ID < out[j].ID
	})
	list := make([]SubscriptionTotal, 0, len(totals))
	for _, t := range totals {
		t.Monthly = (t.Annual + 6) / 12
		list = append(list, *t)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Currency < list[j].Currency })
	return out, list
}

func (s *Service) loadSubs(ctx context.Context, a records.Actor) ([]Subscription, map[string]records.Record, error) {
	list, err := s.Records.List(ctx, a, s.family())
	if err != nil {
		return nil, nil, err
	}
	var subs []Subscription
	recs := map[string]records.Record{}
	for _, r := range list {
		if str(r.Payload, "type") == typeSubscription {
			subs = append(subs, subOf(r))
			recs[r.ID] = r
		}
	}
	return subs, recs, nil
}

// Subscriptions lists the actor's subscriptions with their costs and flags, and the totals per currency.
func (s *Service) Subscriptions(ctx context.Context, a records.Actor) ([]SubscriptionView, []SubscriptionTotal, error) {
	if err := s.member(ctx, a); err != nil {
		return nil, nil, err
	}
	subs, _, err := s.loadSubs(ctx, a)
	if err != nil {
		return nil, nil, err
	}
	v, t := s.subViews(subs)
	return v, t, nil
}

func (s *Service) subPayload(in SubscriptionInput, prices []PricePoint, last string) map[string]any {
	return map[string]any{"type": typeSubscription, "name": in.Name, "provider": in.Provider, "kind": in.Kind, "currency": in.Currency,
		"cycle": in.Cycle, "amount": in.Amount, "renews": in.Renews, "trialEnds": in.TrialEnds, "cancelBy": in.CancelBy, "cancelUrl": in.CancelURL,
		"cancelNotes": in.CancelNotes, "notes": in.Notes, "state": in.State, "review": in.Review, "lastReviewed": last, "prices": pricesPayload(prices)}
}

// CreateSubscription adds a subscription.
func (s *Service) CreateSubscription(ctx context.Context, a records.Actor, in SubscriptionInput) (SubscriptionView, error) {
	if err := s.writer(ctx, a); err != nil {
		return SubscriptionView{}, err
	}
	if in.ChangeID == "" {
		return SubscriptionView{}, bad("missing change id")
	}
	if err := in.check(); err != nil {
		return SubscriptionView{}, err
	}
	subs, _, err := s.loadSubs(ctx, a)
	if err != nil {
		return SubscriptionView{}, err
	}
	if len(subs) >= MaxSubscriptions {
		return SubscriptionView{}, bad("up to %d subscriptions", MaxSubscriptions)
	}
	today := fmtDay(s.today())
	last := ""
	if in.Reviewed {
		last = today
	}
	res, err := s.create(ctx, a, in.ChangeID, s.subPayload(in, []PricePoint{{From: today, Amount: in.Amount}}, last))
	if err != nil {
		return SubscriptionView{}, err
	}
	v, _ := s.subViews([]Subscription{subOf(res.Record)})
	return v[0], nil
}

// UpdateSubscription changes a subscription. A new price starts on EffectiveFrom and is added to its price history.
func (s *Service) UpdateSubscription(ctx context.Context, a records.Actor, id string, in SubscriptionInput) (SubscriptionView, error) {
	if err := s.writer(ctx, a); err != nil {
		return SubscriptionView{}, err
	}
	if in.ChangeID == "" {
		return SubscriptionView{}, bad("missing change id")
	}
	_, recs, err := s.loadSubs(ctx, a)
	if err != nil {
		return SubscriptionView{}, err
	}
	r, ok := recs[id]
	if !ok {
		return SubscriptionView{}, ErrNotFound
	}
	old := subOf(r)
	in.Currency = old.Currency
	if err := in.check(); err != nil {
		return SubscriptionView{}, err
	}
	prices := old.Prices
	if in.Amount != old.Amount {
		from := in.EffectiveFrom
		if from == "" {
			from = fmtDay(s.today())
		}
		prices = append(prices, PricePoint{From: from, Amount: in.Amount})
		sort.SliceStable(prices, func(i, j int) bool { return prices[i].From < prices[j].From })
		if len(prices) > maxPriceHistory {
			return SubscriptionView{}, bad("a subscription keeps up to %d price changes", maxPriceHistory)
		}
	}
	last := old.LastReviewed
	if in.Reviewed || in.State != old.State {
		last = fmtDay(s.today())
	}
	res, err := s.Records.Update(ctx, a, id, r.Revision, s.subPayload(in, prices, last), in.ChangeID)
	if err != nil {
		return SubscriptionView{}, err
	}
	v, _ := s.subViews([]Subscription{subOf(res.Record)})
	return v[0], nil
}

// DeleteSubscription moves a subscription to the recycle bin. Nothing outside FamLogic is cancelled.
func (s *Service) DeleteSubscription(ctx context.Context, a records.Actor, id string) error {
	return s.deleteTyped(ctx, a, id, typeSubscription)
}
