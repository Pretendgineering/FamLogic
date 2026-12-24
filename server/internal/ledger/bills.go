package ledger

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Bills are things owed on a schedule. FamLogic only tracks them: nothing here pays anything or moves money. A bill
// has terms, each saying from which day an amount and a schedule apply, so changing the amount or the schedule
// leaves earlier months as they were. Every occurrence is named by its due date, and what was paid toward it is
// a list of payments, never one rolling "paid" flag. A scheduled or autopay bill stays unpaid until a payment is
// recorded, by linking a transaction, adding one, or noting it by hand.
const (
	MaxBills       = 200
	maxTerms       = 60
	maxWindowDays  = 400
	maxOccurrences = 2000
	defaultSoon    = 5
)

// Status of one occurrence.
const (
	StUpcoming  = "upcoming"
	StDueSoon   = "due_soon"
	StDueToday  = "due_today"
	StGrace     = "grace"
	StOverdue   = "overdue"
	StPartial   = "partial"
	StScheduled = "scheduled"
	StPaid      = "paid"
	StSkipped   = "skipped"
	StDisputed  = "disputed"
)

// Terms is the amount and schedule that apply from one day on. Amount 0 with Variable set means the amount is
// not known ahead and is set for each occurrence when it is known.
type Terms struct {
	From     string `json:"from"`
	Start    string `json:"start"`
	Rule     string `json:"rule,omitempty"`
	Amount   int64  `json:"amount"`
	Variable bool   `json:"variable"`
}

// Bill is one thing owed, in one currency.
type Bill struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Payee       string  `json:"payee,omitempty"`
	Currency    string  `json:"currency"`
	AccountID   string  `json:"accountId,omitempty"`
	CategoryID  string  `json:"categoryId,omitempty"`
	Reference   string  `json:"reference,omitempty"`
	PortalURL   string  `json:"portalUrl,omitempty"`
	Notes       string  `json:"notes,omitempty"`
	Autopay     bool    `json:"autopay"`
	GraceDays   int     `json:"graceDays"`
	DueSoonDays int     `json:"dueSoonDays"`
	Archived    bool    `json:"archived"`
	Terms       []Terms `json:"terms"`
	// ChoreLead is how many days before each due date a chore is made for it; 0 makes none. ChoreAssignees are
	// the members it is for (the family's bills only; a personal bill's chore is private to its owner).
	ChoreLead      int      `json:"choreLead"`
	ChoreAssignees []string `json:"choreAssignees,omitempty"`
}

// BillInput makes or changes a bill. Amount, Variable, Start and Rule are the terms; on a change that alters them
// the new terms apply from EffectiveFrom (today when empty) and earlier occurrences keep the old ones.
type BillInput struct {
	Name          string
	Payee         string
	Currency      string
	AccountID     string
	CategoryID    string
	Reference     string
	PortalURL     string
	Notes         string
	Autopay       bool
	GraceDays     int
	DueSoonDays   int
	Archived      bool
	Amount        int64
	Variable      bool
	Start         string
	Rule          string
	EffectiveFrom string
	ChangeID      string
	ChoreLead     int
	// ChoreAssignees is only for the family's bills.
	ChoreAssignees []string
}

// Payment is money recorded toward one occurrence. TransactionID links it to a ledger transaction; Linked is
// false when that transaction has since been deleted, and the payment still counts.
type Payment struct {
	ID            string `json:"id"`
	BillID        string `json:"billId"`
	Occurrence    string `json:"occurrence"`
	Date          string `json:"date"`
	Amount        int64  `json:"amount"`
	TransactionID string `json:"transactionId,omitempty"`
	Linked        bool   `json:"linked"`
	Note          string `json:"note,omitempty"`
}

// BillOccurrence is one due date of one bill with what has been paid and where that leaves it.
type BillOccurrence struct {
	BillID      string    `json:"billId"`
	Name        string    `json:"name"`
	Payee       string    `json:"payee,omitempty"`
	Currency    string    `json:"currency"`
	Date        string    `json:"date"`
	Expected    int64     `json:"expected"`
	Variable    bool      `json:"variable"`
	Paid        int64     `json:"paid"`
	Outstanding int64     `json:"outstanding"`
	Status      string    `json:"status"`
	Overdue     bool      `json:"overdue"`
	Autopay     bool      `json:"autopay"`
	Mark        string    `json:"mark,omitempty"`
	Payments    []Payment `json:"payments"`
	Matches     []string  `json:"matches,omitempty"`
}

func (in *BillInput) check(sn snapshot, existing string) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Payee = strings.TrimSpace(in.Payee)
	in.Reference = strings.TrimSpace(in.Reference)
	in.Notes = strings.TrimSpace(in.Notes)
	in.PortalURL = strings.TrimSpace(in.PortalURL)
	if in.Name == "" || len(in.Name) > 80 || len(in.Payee) > 80 || len(in.Reference) > 100 || len(in.Notes) > 1000 {
		return bad("a name of up to 80 characters, a payee of up to 80, a reference of up to 100 and notes of up to 1000")
	}
	if _, ok := Exponent(in.Currency); !ok {
		return bad("that currency is not supported")
	}
	if in.PortalURL != "" {
		u, err := url.Parse(in.PortalURL)
		if err != nil || u.Scheme != "https" || u.Host == "" || len(in.PortalURL) > 500 {
			return bad("a payment link starts with https:// and is up to 500 characters")
		}
	}
	if in.GraceDays < 0 || in.GraceDays > 60 {
		return bad("a grace period of 0 to 60 days")
	}
	if in.DueSoonDays == 0 {
		in.DueSoonDays = defaultSoon
	}
	if in.DueSoonDays < 1 || in.DueSoonDays > 60 {
		return bad("a due-soon window of 1 to 60 days")
	}
	if in.Amount < 0 || in.Amount > MaxMinor || (in.Amount == 0 && !in.Variable) {
		return bad("an amount above zero, or a variable amount that is set for each due date")
	}
	if _, ok := day(in.Start); !ok {
		return bad("the first due date is a day such as 2026-12-24")
	}
	if in.Rule != "" {
		if _, err := jobs.ParseRule(in.Rule); err != nil {
			return bad("that repeat rule is not valid")
		}
	}
	if in.AccountID != "" {
		ac, ok := sn.accounts[in.AccountID]
		if !ok || str(ac.Payload, "currency") != in.Currency {
			return bad("the payment account is one of yours in the same currency")
		}
	}
	if in.CategoryID != "" {
		c, ok := sn.categories[in.CategoryID]
		if !ok || str(c.Payload, "flow") != "expense" {
			return bad("the category is one of your expense categories")
		}
	}
	if in.EffectiveFrom != "" {
		if _, ok := day(in.EffectiveFrom); !ok {
			return bad("the day a change applies from is a date")
		}
	}
	switch in.ChoreLead {
	case 0, 1, 3, 7, 14:
	default:
		return bad("a chore made 1, 3, 7 or 14 days ahead, or none")
	}
	if len(in.ChoreAssignees) > 10 || (in.ChoreLead == 0 && len(in.ChoreAssignees) > 0) {
		return bad("up to 10 people for the chore, and only when it is switched on")
	}
	return nil
}

func termsOf(p map[string]any) []Terms {
	var out []Terms
	raw, _ := p["terms"].([]any)
	for _, x := range raw {
		m, ok := x.(map[string]any)
		if !ok {
			continue
		}
		out = append(out, Terms{From: str(m, "from"), Start: str(m, "start"), Rule: str(m, "rule"), Amount: num(m, "amount"), Variable: flag(m, "variable")})
	}
	return out
}

func termsPayload(ts []Terms) []any {
	out := make([]any, 0, len(ts))
	for _, t := range ts {
		out = append(out, map[string]any{"from": t.From, "start": t.Start, "rule": t.Rule, "amount": t.Amount, "variable": t.Variable})
	}
	return out
}

func billOf(r records.Record) Bill {
	b := Bill{ID: r.ID, Name: str(r.Payload, "name"), Payee: str(r.Payload, "payee"), Currency: str(r.Payload, "currency"),
		AccountID: str(r.Payload, "accountId"), CategoryID: str(r.Payload, "categoryId"), Reference: str(r.Payload, "reference"),
		PortalURL: str(r.Payload, "portalUrl"), Notes: str(r.Payload, "notes"), Autopay: flag(r.Payload, "autopay"),
		GraceDays: int(num(r.Payload, "graceDays")), DueSoonDays: int(num(r.Payload, "dueSoonDays")), Archived: flag(r.Payload, "archived"),
		Terms: termsOf(r.Payload), ChoreLead: int(num(r.Payload, "choreLead")), ChoreAssignees: strList(r.Payload, "choreAssignees")}
	if b.DueSoonDays == 0 {
		b.DueSoonDays = defaultSoon
	}
	return b
}

// CreateBill adds a bill.
func (s *Service) CreateBill(ctx context.Context, a records.Actor, in BillInput) (Bill, error) {
	if err := s.writer(ctx, a); err != nil {
		return Bill{}, err
	}
	if in.ChangeID == "" {
		return Bill{}, bad("missing change id")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return Bill{}, err
	}
	if err := in.check(sn, ""); err != nil {
		return Bill{}, err
	}
	if !s.Household && len(in.ChoreAssignees) > 0 {
		return Bill{}, bad("a personal bill's chore is private to you; naming people is for the family's bills")
	}
	if len(sn.bills) >= MaxBills {
		return Bill{}, bad("a ledger holds up to %d bills", MaxBills)
	}
	ts := []Terms{{From: in.Start, Start: in.Start, Rule: in.Rule, Amount: in.Amount, Variable: in.Variable}}
	res, err := s.create(ctx, a, in.ChangeID,
		map[string]any{"type": typeBill, "name": in.Name, "payee": in.Payee, "currency": in.Currency, "accountId": in.AccountID,
			"categoryId": in.CategoryID, "reference": in.Reference, "portalUrl": in.PortalURL, "notes": in.Notes, "autopay": in.Autopay,
			"graceDays": in.GraceDays, "dueSoonDays": in.DueSoonDays, "archived": false, "terms": termsPayload(ts),
			"choreLead": in.ChoreLead, "choreAssignees": anyList(in.ChoreAssignees)})
	if err != nil {
		return Bill{}, err
	}
	return billOf(res.Record), nil
}

// UpdateBill changes a bill. A change to the amount, the schedule or the first due date starts new terms on
// EffectiveFrom; the currency stays.
func (s *Service) UpdateBill(ctx context.Context, a records.Actor, id string, in BillInput) (Bill, error) {
	if err := s.writer(ctx, a); err != nil {
		return Bill{}, err
	}
	if in.ChangeID == "" {
		return Bill{}, bad("missing change id")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return Bill{}, err
	}
	r, ok := sn.bills[id]
	if !ok {
		return Bill{}, ErrNotFound
	}
	in.Currency = str(r.Payload, "currency")
	if err := in.check(sn, id); err != nil {
		return Bill{}, err
	}
	if !s.Household && len(in.ChoreAssignees) > 0 {
		return Bill{}, bad("a personal bill's chore is private to you; naming people is for the family's bills")
	}
	old := termsOf(r.Payload)
	next := Terms{From: in.EffectiveFrom, Start: in.Start, Rule: in.Rule, Amount: in.Amount, Variable: in.Variable}
	if next.From == "" {
		next.From = fmtDay(s.today())
	}
	ts := old
	if len(old) == 0 {
		next.From = in.Start
		ts = []Terms{next}
	} else if last := old[len(old)-1]; last.Start != next.Start || last.Rule != next.Rule || last.Amount != next.Amount || last.Variable != next.Variable {
		keep := make([]Terms, 0, len(old)+1)
		for _, t := range old {
			if t.From < next.From {
				keep = append(keep, t)
			}
		}
		if len(keep) == 0 {
			next.From = old[0].From
			if in.EffectiveFrom != "" && in.EffectiveFrom < next.From {
				next.From = in.EffectiveFrom
			}
		}
		ts = append(keep, next)
		if len(ts) > maxTerms {
			return Bill{}, bad("a bill keeps up to %d changes of amount or schedule", maxTerms)
		}
	}
	res, err := s.Records.Update(ctx, a, id, r.Revision, map[string]any{"name": in.Name, "payee": in.Payee, "accountId": in.AccountID,
		"categoryId": in.CategoryID, "reference": in.Reference, "portalUrl": in.PortalURL, "notes": in.Notes, "autopay": in.Autopay,
		"graceDays": in.GraceDays, "dueSoonDays": in.DueSoonDays, "archived": in.Archived, "terms": termsPayload(ts),
		"choreLead": in.ChoreLead, "choreAssignees": anyList(in.ChoreAssignees)}, in.ChangeID)
	if err != nil {
		return Bill{}, err
	}
	return billOf(res.Record), nil
}

// Bills lists the actor's bills.
func (s *Service) Bills(ctx context.Context, a records.Actor) ([]Bill, error) {
	if err := s.member(ctx, a); err != nil {
		return nil, err
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return nil, err
	}
	out := make([]Bill, 0, len(sn.bills))
	for _, r := range sn.bills {
		out = append(out, billOf(r))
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

// DeleteBill moves a bill with its payments and marks to the recycle bin. Transactions that payments pointed to stay.
func (s *Service) DeleteBill(ctx context.Context, a records.Actor, id string) error {
	if err := s.member(ctx, a); err != nil {
		return err
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return err
	}
	if _, ok := sn.bills[id]; !ok {
		return ErrNotFound
	}
	for _, list := range [][]records.Record{sn.pays, sn.marks} {
		for _, r := range list {
			if str(r.Payload, "billId") == id {
				if err := s.Records.Delete(ctx, a, r.ID); err != nil {
					return err
				}
			}
		}
	}
	return s.Records.Delete(ctx, a, id)
}

type dueDay struct {
	date     string
	amount   int64
	variable bool
}

// dueDays lists the due dates of a bill from lo to hi, each under the terms that apply on that day.
func (b Bill) dueDays(lo, hi time.Time) ([]dueDay, error) {
	var out []dueDay
	for i, t := range b.Terms {
		until := ""
		if i+1 < len(b.Terms) {
			until = b.Terms[i+1].From
		}
		start, err := jobs.ParseLocal(t.Start)
		if err != nil {
			return nil, err
		}
		sc := jobs.Schedule{Start: start, Zone: time.UTC}
		if t.Rule != "" {
			if sc.Rule, err = jobs.ParseRule(t.Rule); err != nil {
				return nil, err
			}
		}
		occ, err := sc.Occurrences(lo.AddDate(0, 0, -1), hi.AddDate(0, 0, 1), maxOccurrences)
		if err != nil {
			return nil, err
		}
		for _, o := range occ {
			d := o.Key[:10]
			dt, _ := day(d)
			if d < t.From || (until != "" && d >= until) || dt.Before(lo) || dt.After(hi) {
				continue
			}
			out = append(out, dueDay{date: d, amount: t.Amount, variable: t.Variable})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].date < out[j].date })
	return out, nil
}

func paymentOf(r records.Record, txns map[string]bool) Payment {
	p := Payment{ID: r.ID, BillID: str(r.Payload, "billId"), Occurrence: str(r.Payload, "occurrence"), Date: str(r.Payload, "date"),
		Amount: num(r.Payload, "amount"), TransactionID: str(r.Payload, "transactionId"), Note: str(r.Payload, "note")}
	p.Linked = p.TransactionID != "" && txns[p.TransactionID]
	return p
}

// statusOf says where one occurrence stands. Autopay and a scheduled payment never count as paid.
func statusOf(mark string, expected, paid int64, due, today time.Time, grace, soon int) (string, bool) {
	if mark == "skipped" {
		return StSkipped, false
	}
	if (expected > 0 && paid >= expected) || (expected == 0 && paid > 0) {
		return StPaid, false
	}
	late := today.After(due.AddDate(0, 0, grace))
	switch {
	case mark == StDisputed:
		return StDisputed, late
	case paid > 0:
		return StPartial, late
	case late:
		return StOverdue, true
	case mark == StScheduled:
		return StScheduled, false
	}
	left := int(due.Sub(today).Hours() / 24)
	switch {
	case left < 0:
		return StGrace, false
	case left == 0:
		return StDueToday, false
	case left <= soon:
		return StDueSoon, false
	}
	return StUpcoming, false
}

type markState struct {
	id       string
	rev      int
	state    string
	expected int64
}

func marksOf(sn snapshot) map[string]markState {
	out := map[string]markState{}
	for _, r := range sn.marks {
		out[str(r.Payload, "billId")+"|"+str(r.Payload, "occurrence")] = markState{id: r.ID, rev: r.Revision, state: str(r.Payload, "state"), expected: num(r.Payload, "expected")}
	}
	return out
}

func (s *Service) occurrencesFrom(sn snapshot, lo, hi time.Time, only string) ([]BillOccurrence, error) {
	today := s.today()
	txnIDs := map[string]bool{}
	linked := map[string]bool{}
	for _, t := range sn.txns {
		txnIDs[t.ID] = true
	}
	pays := map[string][]Payment{}
	for _, r := range sn.pays {
		p := paymentOf(r, txnIDs)
		pays[p.BillID+"|"+p.Occurrence] = append(pays[p.BillID+"|"+p.Occurrence], p)
		if p.TransactionID != "" {
			linked[p.TransactionID] = true
		}
	}
	marks := marksOf(sn)
	var out []BillOccurrence
	for _, r := range sn.bills {
		b := billOf(r)
		if b.Archived || (only != "" && b.ID != only) {
			continue
		}
		days, err := b.dueDays(lo, hi)
		if err != nil {
			return nil, err
		}
		for _, d := range days {
			k := b.ID + "|" + d.date
			m := marks[k]
			exp := d.amount
			if m.expected > 0 {
				exp = m.expected
			}
			ps := pays[k]
			sort.Slice(ps, func(i, j int) bool {
				if ps[i].Date != ps[j].Date {
					return ps[i].Date < ps[j].Date
				}
				return ps[i].ID < ps[j].ID
			})
			var paid int64
			for _, p := range ps {
				paid += p.Amount
			}
			due, _ := day(d.date)
			st, late := statusOf(m.state, exp, paid, due, today, b.GraceDays, b.DueSoonDays)
			o := BillOccurrence{BillID: b.ID, Name: b.Name, Payee: b.Payee, Currency: b.Currency, Date: d.date, Expected: exp, Variable: d.variable,
				Paid: paid, Status: st, Overdue: late, Autopay: b.Autopay, Mark: m.state, Payments: append([]Payment{}, ps...)}
			if exp > paid {
				o.Outstanding = exp - paid
			}
			if st != StPaid && st != StSkipped {
				o.Matches = s.matchesFor(sn, b, o, due, linked)
			}
			out = append(out, o)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].BillID < out[j].BillID
	})
	if len(out) > maxOccurrences {
		out = out[:maxOccurrences]
	}
	return out, nil
}

// matchesFor suggests unlinked expenses near the due date whose amount is exactly what is left or what was expected.
// A suggestion is only a suggestion: nothing is linked until the person chooses.
func (s *Service) matchesFor(sn snapshot, b Bill, o BillOccurrence, due time.Time, linked map[string]bool) []string {
	type cand struct {
		id   string
		dist int
	}
	var cs []cand
	for _, t := range sn.txns {
		if linked[t.ID] || str(t.Payload, "transferId") != "" {
			continue
		}
		amt := num(t.Payload, "amount")
		if amt >= 0 || (-amt != o.Outstanding && -amt != o.Expected) {
			continue
		}
		ac, ok := sn.accounts[str(t.Payload, "accountId")]
		if !ok || str(ac.Payload, "currency") != b.Currency {
			continue
		}
		td, ok := day(str(t.Payload, "date"))
		if !ok {
			continue
		}
		dist := int(td.Sub(due).Hours() / 24)
		if dist < -10 || dist > b.GraceDays+10 {
			continue
		}
		if dist < 0 {
			dist = -dist
		}
		cs = append(cs, cand{t.ID, dist})
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].dist != cs[j].dist {
			return cs[i].dist < cs[j].dist
		}
		return cs[i].id < cs[j].id
	})
	var out []string
	for i := 0; i < len(cs) && i < 3; i++ {
		out = append(out, cs[i].id)
	}
	return out
}

// BillOccurrences lists due dates from one day to another (by default 90 days back and 60 ahead), at most 400 days.
func (s *Service) BillOccurrences(ctx context.Context, a records.Actor, from, to string) ([]BillOccurrence, error) {
	if err := s.member(ctx, a); err != nil {
		return nil, err
	}
	today := s.today()
	lo, hi := today.AddDate(0, 0, -90), today.AddDate(0, 0, 60)
	var ok bool
	if from != "" {
		if lo, ok = day(from); !ok {
			return nil, bad("the first day is a date")
		}
	}
	if to != "" {
		if hi, ok = day(to); !ok {
			return nil, bad("the last day is a date")
		}
	}
	if hi.Before(lo) || hi.Sub(lo) > maxWindowDays*24*time.Hour {
		return nil, bad("a window of up to %d days", maxWindowDays)
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return nil, err
	}
	return s.occurrencesFrom(sn, lo, hi, "")
}

func (s *Service) one(ctx context.Context, a records.Actor, billID, occ string) (BillOccurrence, error) {
	sn, err := s.load(ctx, a)
	if err != nil {
		return BillOccurrence{}, err
	}
	d, ok := day(occ)
	if _, has := sn.bills[billID]; !has || !ok {
		return BillOccurrence{}, ErrNotFound
	}
	list, err := s.occurrencesFrom(sn, d, d, billID)
	if err != nil {
		return BillOccurrence{}, err
	}
	for _, o := range list {
		if o.Date == occ {
			return o, nil
		}
	}
	return BillOccurrence{}, ErrNotFound
}

// BillOccurrence returns one due date of one bill.
func (s *Service) BillOccurrence(ctx context.Context, a records.Actor, billID, occ string) (BillOccurrence, error) {
	if err := s.member(ctx, a); err != nil {
		return BillOccurrence{}, err
	}
	return s.one(ctx, a, billID, occ)
}

// NewEntry asks a payment to add the matching expense to the ledger.
type NewEntry struct {
	AccountID  string
	CategoryID string
}

// PaymentInput records money paid toward one occurrence: against an existing transaction, with a new ledger entry,
// or by hand with neither.
type PaymentInput struct {
	Occurrence    string
	Amount        int64
	Date          string
	TransactionID string
	NewEntry      *NewEntry
	Note          string
	ChangeID      string
}

// AddPayment records a payment. It never pays anything: it notes that money was paid.
func (s *Service) AddPayment(ctx context.Context, a records.Actor, billID string, in PaymentInput) (BillOccurrence, error) {
	if err := s.writer(ctx, a); err != nil {
		return BillOccurrence{}, err
	}
	if in.ChangeID == "" {
		return BillOccurrence{}, bad("missing change id")
	}
	in.Note = strings.TrimSpace(in.Note)
	if _, ok := day(in.Date); !ok {
		return BillOccurrence{}, bad("the payment date is a day such as 2026-12-24")
	}
	if in.Amount <= 0 || in.Amount > MaxMinor || len(in.Note) > 500 {
		return BillOccurrence{}, bad("an amount above zero and a note of up to 500 characters")
	}
	if in.TransactionID != "" && in.NewEntry != nil {
		return BillOccurrence{}, bad("link a transaction or add a new one, not both")
	}
	if s.Household && (in.TransactionID != "" || in.NewEntry != nil) {
		// Nobody's own accounts are reachable from the family's bills.
		return BillOccurrence{}, bad("a family bill is noted by hand; it cannot link or add an expense")
	}
	o, err := s.one(ctx, a, billID, in.Occurrence)
	if err != nil {
		return BillOccurrence{}, err
	}
	if o.Status == StSkipped {
		return BillOccurrence{}, bad("that due date is skipped; clear that first")
	}
	if o.Expected > 0 && in.Amount > o.Outstanding {
		return BillOccurrence{}, bad("that is more than what is left to pay")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return BillOccurrence{}, err
	}
	b := billOf(sn.bills[billID])
	txnID := ""
	switch {
	case in.TransactionID != "":
		t, ok := findTxn(sn, in.TransactionID)
		if !ok {
			return BillOccurrence{}, ErrNotFound
		}
		ac := sn.accounts[str(t.Payload, "accountId")]
		if str(ac.Payload, "currency") != b.Currency || num(t.Payload, "amount") >= 0 || str(t.Payload, "transferId") != "" {
			return BillOccurrence{}, bad("link an expense in the bill's currency")
		}
		if in.Amount > -num(t.Payload, "amount") {
			return BillOccurrence{}, bad("a payment cannot be more than the transaction it comes from")
		}
		for _, p := range sn.pays {
			if str(p.Payload, "transactionId") == in.TransactionID {
				return BillOccurrence{}, bad("that transaction already pays a bill")
			}
		}
		txnID = in.TransactionID
	case in.NewEntry != nil:
		payee := b.Payee
		if payee == "" {
			payee = b.Name
		}
		cat := in.NewEntry.CategoryID
		if cat == "" {
			cat = b.CategoryID
		}
		t, err := s.AddTransaction(ctx, a, TxnInput{AccountID: in.NewEntry.AccountID, Date: in.Date, Amount: -in.Amount, Payee: payee,
			Note: "Bill: " + b.Name, CategoryID: cat, ChangeID: in.ChangeID + "#entry"})
		if err != nil {
			return BillOccurrence{}, err
		}
		if t.Currency != b.Currency {
			_ = s.DeleteTransaction(ctx, a, t.ID)
			return BillOccurrence{}, bad("the account is in another currency than the bill")
		}
		txnID = t.ID
	}
	if _, err := s.create(ctx, a, in.ChangeID,
		map[string]any{"type": typePayment, "billId": billID, "occurrence": in.Occurrence, "date": in.Date, "amount": in.Amount,
			"transactionId": txnID, "note": in.Note}); err != nil {
		return BillOccurrence{}, err
	}
	s.settled(ctx, a, billID, in.Occurrence)
	return s.one(ctx, a, billID, in.Occurrence)
}

func findTxn(sn snapshot, id string) (records.Record, bool) {
	for _, t := range sn.txns {
		if t.ID == id {
			return t, true
		}
	}
	return records.Record{}, false
}

// DeletePayment removes a payment, as a correction. A transaction it pointed to stays in the ledger.
func (s *Service) DeletePayment(ctx context.Context, a records.Actor, billID, paymentID string) (BillOccurrence, error) {
	if err := s.writer(ctx, a); err != nil {
		return BillOccurrence{}, err
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return BillOccurrence{}, err
	}
	for _, p := range sn.pays {
		if p.ID == paymentID && str(p.Payload, "billId") == billID {
			occ := str(p.Payload, "occurrence")
			if err := s.Records.Delete(ctx, a, p.ID); err != nil {
				return BillOccurrence{}, err
			}
			return s.one(ctx, a, billID, occ)
		}
	}
	return BillOccurrence{}, ErrNotFound
}

// MarkInput sets what is known about one occurrence besides its payments: skipped, disputed or scheduled (a
// scheduled payment is not a paid one), and the amount when it differs from the bill's. Empty clears both.
type MarkInput struct {
	State    string
	Expected int64
	ChangeID string
}

// MarkOccurrence sets or clears an occurrence's state and expected amount.
func (s *Service) MarkOccurrence(ctx context.Context, a records.Actor, billID, occ string, in MarkInput) (BillOccurrence, error) {
	if err := s.writer(ctx, a); err != nil {
		return BillOccurrence{}, err
	}
	if in.ChangeID == "" {
		return BillOccurrence{}, bad("missing change id")
	}
	switch in.State {
	case "", StSkipped, StDisputed, StScheduled:
	default:
		return BillOccurrence{}, bad("a due date can be skipped, disputed or scheduled")
	}
	if in.Expected < 0 || in.Expected > MaxMinor {
		return BillOccurrence{}, bad("an amount of zero or more")
	}
	if _, err := s.one(ctx, a, billID, occ); err != nil {
		return BillOccurrence{}, err
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return BillOccurrence{}, err
	}
	m, had := marksOf(sn)[billID+"|"+occ]
	switch {
	case in.State == "" && in.Expected == 0:
		if had {
			if err := s.Records.Delete(ctx, a, m.id); err != nil {
				return BillOccurrence{}, err
			}
		}
	case had:
		if _, err := s.Records.Update(ctx, a, m.id, m.rev, map[string]any{"state": in.State, "expected": in.Expected}, in.ChangeID); err != nil {
			return BillOccurrence{}, err
		}
	default:
		if _, err := s.create(ctx, a, in.ChangeID,
			map[string]any{"type": typeMark, "billId": billID, "occurrence": occ, "state": in.State, "expected": in.Expected}); err != nil {
			return BillOccurrence{}, err
		}
	}
	s.settled(ctx, a, billID, occ)
	return s.one(ctx, a, billID, occ)
}

func strList(p map[string]any, k string) []string {
	var out []string
	if arr, ok := p[k].([]any); ok {
		for _, x := range arr {
			if v, ok := x.(string); ok && v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}

func anyList(l []string) []any {
	out := make([]any, 0, len(l))
	for _, v := range l {
		out = append(out, v)
	}
	return out
}
