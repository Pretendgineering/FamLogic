package ledger

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// A pay schedule is a person's own note of money they expect: an amount, how often and the next day. It is
// private to that person's ledger, entered by hand, and used only in their own forecast. FamLogic never reads
// a bank, never guesses income, and the family's forecast never includes it. (S28, spec 06AV.)

const typePay = "pay"

// MaxPays is how many pay schedules one ledger keeps.
const MaxPays = 10

// payRules are the ways a pay schedule repeats.
var payRules = map[string]bool{"": true, "FREQ=WEEKLY": true, "FREQ=WEEKLY;INTERVAL=2": true, "FREQ=MONTHLY": true}

// Pay is one expected income.
type Pay struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Currency  string `json:"currency"`
	Amount    int64  `json:"amount"`
	Start     string `json:"start"`
	Rule      string `json:"rule,omitempty"`
	AccountID string `json:"accountId,omitempty"`
}

// PayInput makes or changes a pay schedule.
type PayInput struct {
	Name      string
	Currency  string
	Amount    int64
	Start     string
	Rule      string
	AccountID string
	ChangeID  string
}

func payOf(r records.Record) Pay {
	return Pay{ID: r.ID, Name: str(r.Payload, "name"), Currency: str(r.Payload, "currency"), Amount: num(r.Payload, "amount"),
		Start: str(r.Payload, "start"), Rule: str(r.Payload, "rule"), AccountID: str(r.Payload, "accountId")}
}

func (s *Service) loadPays(ctx context.Context, a records.Actor) ([]Pay, map[string]records.Record, error) {
	list, err := s.Records.List(ctx, a, s.family())
	if err != nil {
		return nil, nil, err
	}
	var out []Pay
	recs := map[string]records.Record{}
	for _, r := range list {
		if str(r.Payload, "type") == typePay {
			out = append(out, payOf(r))
			recs[r.ID] = r
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out, recs, nil
}

func (in *PayInput) check(sn snapshot) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 80 {
		return bad("a name of up to 80 characters")
	}
	if _, ok := Exponent(in.Currency); !ok {
		return bad("that currency is not supported")
	}
	if in.Amount <= 0 {
		return bad("an amount above zero")
	}
	if _, ok := day(in.Start); !ok {
		return bad("the next pay day is a date such as 2026-12-24")
	}
	if !payRules[in.Rule] {
		return bad("a pay schedule repeats every week, every two weeks or every month, or happens once")
	}
	if _, err := jobs.ParseRule(in.Rule); in.Rule != "" && err != nil {
		return bad("that repeat rule is not valid")
	}
	if in.AccountID != "" {
		ac, ok := sn.accounts[in.AccountID]
		if !ok || accountOf(ac).Currency != in.Currency {
			return bad("an account of yours in the same currency")
		}
	}
	return nil
}

func payPayload(in PayInput) map[string]any {
	return map[string]any{"type": typePay, "name": in.Name, "currency": in.Currency, "amount": in.Amount, "start": in.Start, "rule": in.Rule, "accountId": in.AccountID}
}

// Pays lists my pay schedules. The family's bills have none.
func (s *Service) Pays(ctx context.Context, a records.Actor) ([]Pay, error) {
	if err := s.member(ctx, a); err != nil {
		return nil, err
	}
	if s.Household {
		return []Pay{}, nil
	}
	list, _, err := s.loadPays(ctx, a)
	if list == nil {
		list = []Pay{}
	}
	return list, err
}

// CreatePay adds a pay schedule.
func (s *Service) CreatePay(ctx context.Context, a records.Actor, in PayInput) (Pay, error) {
	if err := s.writer(ctx, a); err != nil {
		return Pay{}, err
	}
	if s.Household {
		return Pay{}, bad("a pay schedule is private to one person's ledger")
	}
	if in.ChangeID == "" {
		return Pay{}, bad("missing change id")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return Pay{}, err
	}
	if err := in.check(sn); err != nil {
		return Pay{}, err
	}
	have, _, err := s.loadPays(ctx, a)
	if err != nil {
		return Pay{}, err
	}
	if len(have) >= MaxPays {
		return Pay{}, bad("up to %d pay schedules", MaxPays)
	}
	res, err := s.create(ctx, a, in.ChangeID, payPayload(in))
	if err != nil {
		return Pay{}, err
	}
	return payOf(res.Record), nil
}

// UpdatePay changes a pay schedule. Its currency stays.
func (s *Service) UpdatePay(ctx context.Context, a records.Actor, id string, in PayInput) (Pay, error) {
	if err := s.writer(ctx, a); err != nil {
		return Pay{}, err
	}
	if s.Household {
		return Pay{}, ErrNotFound
	}
	if in.ChangeID == "" {
		return Pay{}, bad("missing change id")
	}
	_, recs, err := s.loadPays(ctx, a)
	if err != nil {
		return Pay{}, err
	}
	r, ok := recs[id]
	if !ok {
		return Pay{}, ErrNotFound
	}
	in.Currency = payOf(r).Currency
	sn, err := s.load(ctx, a)
	if err != nil {
		return Pay{}, err
	}
	if err := in.check(sn); err != nil {
		return Pay{}, err
	}
	res, err := s.Records.Update(ctx, a, id, r.Revision, payPayload(in), in.ChangeID)
	if err != nil {
		return Pay{}, err
	}
	return payOf(res.Record), nil
}

// DeletePay removes a pay schedule.
func (s *Service) DeletePay(ctx context.Context, a records.Actor, id string) error {
	if s.Household {
		return ErrNotFound
	}
	return s.deleteTyped(ctx, a, id, typePay)
}

// payDays are the days a pay schedule falls in a window.
func (p Pay) payDays(lo, hi time.Time) ([]string, error) {
	start, err := jobs.ParseLocal(p.Start)
	if err != nil {
		return nil, err
	}
	sc := jobs.Schedule{Start: start, Zone: time.UTC}
	if p.Rule != "" {
		if sc.Rule, err = jobs.ParseRule(p.Rule); err != nil {
			return nil, err
		}
	}
	occ, err := sc.Occurrences(lo.AddDate(0, 0, -1), hi.AddDate(0, 0, 1), maxOccurrences)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, o := range occ {
		d := o.Key[:10]
		if dt, ok := day(d); ok && !dt.Before(lo) && !dt.After(hi) {
			out = append(out, d)
		}
	}
	return out, nil
}
