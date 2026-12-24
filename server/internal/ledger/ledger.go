// Package ledger is Budget's personal ledger (spec 06AU, S28 task 1): accounts, categories, and dated
// transactions in whole minor units of one currency each. Everything here is a private record: it is stored
// sealed and readable only by the person who made it. Nothing in this package reads Group Admin status, so an
// admin who is not the owner gets no amount, and no sign that a ledger exists, from any call.
//
// Money is never a float. An amount is a signed count of minor units (cents, pence, yen) and belongs to the
// currency of its account. Sums are only ever taken within one currency; the totals a person sees are one per
// currency and are never added together. A split must add up to its transaction exactly.
package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Family is the record family; Area is the permission area; Tool is the id in the Tools catalog.
const (
	Family = "ledger"
	// HouseholdFamily is the record family, and permission area, of the family's shared bills: only bills,
	// the payments noted against them and their per-date marks. It never holds an account or a transaction.
	HouseholdFamily = "householdbills"
	Area            = "ledger"
	Tool            = "ledger"
)

// Record types inside the family.
const (
	typeAccount      = "account"
	typeCategory     = "category"
	typeTransaction  = "transaction"
	typeBudget       = "budget"
	typeGoal         = "goal"
	typeContribution = "contribution"
	typeBill         = "bill"
	typeSubscription = "subscription"
	typePayment      = "billpay"
	typeMark         = "billmark"
)

// Account kinds.
var kinds = map[string]bool{"checking": true, "savings": true, "cash": true, "credit": true, "loan": true, "mortgage": true, "other": true}

// Transaction statuses.
const (
	Pending = "pending"
	Cleared = "cleared"
)

// Category flows.
const (
	Income  = "income"
	Expense = "expense"
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that entry is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	ErrOff        = errors.New("Budget is switched off for this group.")
)

// Account is one place money is kept or owed. Balance is the opening balance plus every transaction; Cleared
// leaves out the pending ones. Both are in the account's own currency.
type Account struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Currency string `json:"currency"`
	Opening  int64  `json:"opening"`
	Archived bool   `json:"archived"`
	Balance  int64  `json:"balance"`
	Cleared  int64  `json:"cleared"`
	Count    int    `json:"count"`
}

// Category groups transactions. A subcategory names its parent; nesting is one level deep.
type Category struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Flow     string `json:"flow"`
	ParentID string `json:"parentId,omitempty"`
	Archived bool   `json:"archived"`
}

// Split puts part of a transaction in a category.
type Split struct {
	CategoryID string `json:"categoryId"`
	Amount     int64  `json:"amount"`
}

// Transaction is one dated amount in one account. Money in is positive and money out negative. A transfer is
// two transactions, one in each account, that share a TransferID.
type Transaction struct {
	ID         string  `json:"id"`
	AccountID  string  `json:"accountId"`
	Currency   string  `json:"currency"`
	Date       string  `json:"date"`
	Amount     int64   `json:"amount"`
	Payee      string  `json:"payee,omitempty"`
	Note       string  `json:"note,omitempty"`
	CategoryID string  `json:"categoryId,omitempty"`
	Splits     []Split `json:"splits,omitempty"`
	Status     string  `json:"status"`
	TransferID string  `json:"transferId,omitempty"`
}

// CurrencyTotal is the sum of the open accounts in one currency. There is never a total across currencies.
type CurrencyTotal struct {
	Currency string `json:"currency"`
	Balance  int64  `json:"balance"`
	Cleared  int64  `json:"cleared"`
}

// Service is the personal ledger.
type Service struct {
	Records *records.Service
	Allow   records.Authorize
	// Enabled says whether the group has switched Budget on. Nil means yes.
	Enabled func(ctx context.Context, groupID, toolID string) (bool, error)
	Clock   func() time.Time
	// Household makes this the family's shared bills instead of a personal ledger: the records are sealed but
	// readable by whoever the area's view grant reaches, and only bills are kept.
	Household bool
	// DB and Notify serve the daily subscription reminders; without them there are none.
	DB     *sql.DB
	Notify Notifier
	// Tasks makes and closes the chores that bills ask for; without it there are none.
	Tasks TaskMaker
}

// family is the record family this service keeps.
func (s *Service) family() string {
	if s.Household {
		return HouseholdFamily
	}
	return Family
}

// create stores one record of this service's family: private to its owner for a personal ledger, sealed and
// shared with the group (read and written by the area's grants) for the family's bills.
func (s *Service) create(ctx context.Context, a records.Actor, changeID string, payload map[string]any) (records.Result, error) {
	in := records.CreateInput{Family: s.family(), Schema: 1, Class: records.ClassPrivate, ChangeID: changeID, Payload: payload}
	if s.Household {
		in.Class = records.ClassSensitive
		in.Audience = policy.Audience{Kind: policy.AudienceEveryone}
	}
	return s.Records.Create(ctx, a, in)
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

// member checks the actor belongs to the group. Reading needs nothing more, so a person keeps their own
// ledger readable, exportable and deletable after Budget is switched off.
func (s *Service) member(ctx context.Context, a records.Actor) error {
	if _, err := s.Records.MembershipOf(ctx, a); err != nil {
		return ErrNotFound
	}
	return nil
}

// writer is member plus the switch and the right to keep a personal ledger.
func (s *Service) writer(ctx context.Context, a records.Actor) error {
	if err := s.member(ctx, a); err != nil {
		return err
	}
	if s.Enabled != nil {
		on, err := s.Enabled(ctx, a.GroupID, Tool)
		if err != nil {
			return err
		}
		if !on {
			return ErrOff
		}
	}
	area, action := Area, "create_personal"
	if s.Household {
		area, action = HouseholdFamily, "create_shared"
	}
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, area, action)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotAllowed
	}
	return nil
}

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBad, fmt.Sprintf(format, args...))
}

func validDay(d string) bool {
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}

// num reads a whole number out of a stored payload, where JSON numbers come back as float64.
func num(p map[string]any, k string) int64 {
	switch v := p[k].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case int:
		return int64(v)
	}
	return 0
}

func str(p map[string]any, k string) string {
	s, _ := p[k].(string)
	return s
}

func flag(p map[string]any, k string) bool {
	b, _ := p[k].(bool)
	return b
}

// snapshot is everything the actor keeps in the ledger.
type snapshot struct {
	accounts   map[string]records.Record
	categories map[string]records.Record
	txns       []records.Record
	budgets    map[string]records.Record
	goals      map[string]records.Record
	gifts      []records.Record // contributions to goals
	bills      map[string]records.Record
	pays       []records.Record // payments toward a bill's occurrences
	marks      []records.Record // a bill occurrence's state and expected amount
}

func (s *Service) load(ctx context.Context, a records.Actor) (snapshot, error) {
	list, err := s.Records.List(ctx, a, s.family())
	if err != nil {
		return snapshot{}, err
	}
	sn := snapshot{accounts: map[string]records.Record{}, categories: map[string]records.Record{}, budgets: map[string]records.Record{}, goals: map[string]records.Record{}, bills: map[string]records.Record{}}
	for _, r := range list {
		switch str(r.Payload, "type") {
		case typeAccount:
			sn.accounts[r.ID] = r
		case typeCategory:
			sn.categories[r.ID] = r
		case typeTransaction:
			sn.txns = append(sn.txns, r)
		case typeBudget:
			sn.budgets[r.ID] = r
		case typeGoal:
			sn.goals[r.ID] = r
		case typeContribution:
			sn.gifts = append(sn.gifts, r)
		case typeBill:
			sn.bills[r.ID] = r
		case typePayment:
			sn.pays = append(sn.pays, r)
		case typeMark:
			sn.marks = append(sn.marks, r)
		}
	}
	return sn, nil
}

func accountOf(r records.Record) Account {
	return Account{ID: r.ID, Name: str(r.Payload, "name"), Kind: str(r.Payload, "kind"), Currency: str(r.Payload, "currency"),
		Opening: num(r.Payload, "opening"), Archived: flag(r.Payload, "archived")}
}

func categoryOf(r records.Record) Category {
	return Category{ID: r.ID, Name: str(r.Payload, "name"), Flow: str(r.Payload, "flow"), ParentID: str(r.Payload, "parentId"), Archived: flag(r.Payload, "archived")}
}

func txnOf(r records.Record, currency string) Transaction {
	t := Transaction{ID: r.ID, AccountID: str(r.Payload, "accountId"), Currency: currency, Date: str(r.Payload, "date"), Amount: num(r.Payload, "amount"),
		Payee: str(r.Payload, "payee"), Note: str(r.Payload, "note"), CategoryID: str(r.Payload, "categoryId"), Status: str(r.Payload, "status"),
		TransferID: str(r.Payload, "transferId")}
	if raw, ok := r.Payload["splits"].([]any); ok {
		for _, x := range raw {
			if m, ok := x.(map[string]any); ok {
				t.Splits = append(t.Splits, Split{CategoryID: str(m, "categoryId"), Amount: num(m, "amount")})
			}
		}
	}
	return t
}

func newest(a, b Transaction) bool {
	if a.Date != b.Date {
		return a.Date > b.Date
	}
	return a.ID > b.ID
}

// AccountInput makes an account.
type AccountInput struct {
	Name     string
	Kind     string
	Currency string
	Opening  int64
	ChangeID string
}

// CreateAccount adds an account to the actor's own ledger.
func (s *Service) CreateAccount(ctx context.Context, a records.Actor, in AccountInput) (Account, error) {
	if err := s.writer(ctx, a); err != nil {
		return Account{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 80 {
		return Account{}, bad("an account name of up to 80 characters")
	}
	if !kinds[in.Kind] {
		return Account{}, bad("choose checking, savings, cash, credit, loan, mortgage or other")
	}
	if _, ok := Exponent(in.Currency); !ok {
		return Account{}, bad("that currency is not supported")
	}
	if in.Opening > MaxMinor || in.Opening < -MaxMinor {
		return Account{}, bad("that opening balance is too large")
	}
	if in.ChangeID == "" {
		return Account{}, bad("missing change id")
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassPrivate, ChangeID: in.ChangeID,
		Payload: map[string]any{"type": typeAccount, "name": in.Name, "kind": in.Kind, "currency": in.Currency, "opening": in.Opening, "archived": false}})
	if err != nil {
		return Account{}, err
	}
	return accountOf(res.Record), nil
}

// UpdateAccount renames an account or archives it. Its currency and kind never change, because every
// transaction in it is in that currency.
func (s *Service) UpdateAccount(ctx context.Context, a records.Actor, id, name string, archived bool, changeID string) (Account, error) {
	if err := s.writer(ctx, a); err != nil {
		return Account{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 || changeID == "" {
		return Account{}, bad("an account name of up to 80 characters")
	}
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != s.family() || str(r.Payload, "type") != typeAccount {
		return Account{}, ErrNotFound
	}
	res, err := s.Records.Update(ctx, a, id, r.Revision, map[string]any{"name": name, "archived": archived}, changeID)
	if err != nil {
		return Account{}, err
	}
	return accountOf(res.Record), nil
}

// Accounts lists the actor's accounts with their balances, and one total for each currency in use.
func (s *Service) Accounts(ctx context.Context, a records.Actor) ([]Account, []CurrencyTotal, error) {
	if err := s.member(ctx, a); err != nil {
		return nil, nil, err
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return nil, nil, err
	}
	out := make([]Account, 0, len(sn.accounts))
	index := map[string]int{}
	for _, r := range sn.accounts {
		ac := accountOf(r)
		ac.Balance, ac.Cleared = ac.Opening, ac.Opening
		index[ac.ID] = len(out)
		out = append(out, ac)
	}
	for _, r := range sn.txns {
		i, ok := index[str(r.Payload, "accountId")]
		if !ok {
			continue
		}
		amt := num(r.Payload, "amount")
		out[i].Balance += amt
		if str(r.Payload, "status") == Cleared {
			out[i].Cleared += amt
		}
		out[i].Count++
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
	byCur := map[string]*CurrencyTotal{}
	for _, ac := range out {
		if ac.Archived {
			continue
		}
		t := byCur[ac.Currency]
		if t == nil {
			t = &CurrencyTotal{Currency: ac.Currency}
			byCur[ac.Currency] = t
		}
		t.Balance += ac.Balance
		t.Cleared += ac.Cleared
	}
	totals := make([]CurrencyTotal, 0, len(byCur))
	for _, t := range byCur {
		totals = append(totals, *t)
	}
	sort.Slice(totals, func(i, j int) bool { return totals[i].Currency < totals[j].Currency })
	return out, totals, nil
}

// CategoryInput makes a category.
type CategoryInput struct {
	Name     string
	Flow     string
	ParentID string
	ChangeID string
}

// CreateCategory adds a category or a subcategory.
func (s *Service) CreateCategory(ctx context.Context, a records.Actor, in CategoryInput) (Category, error) {
	if err := s.writer(ctx, a); err != nil {
		return Category{}, err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 60 {
		return Category{}, bad("a category name of up to 60 characters")
	}
	if in.Flow != Income && in.Flow != Expense {
		return Category{}, bad("a category is income or expense")
	}
	if in.ChangeID == "" {
		return Category{}, bad("missing change id")
	}
	if in.ParentID != "" {
		sn, err := s.load(ctx, a)
		if err != nil {
			return Category{}, err
		}
		p, ok := sn.categories[in.ParentID]
		if !ok {
			return Category{}, bad("the parent category does not exist")
		}
		if str(p.Payload, "parentId") != "" {
			return Category{}, bad("a subcategory cannot have subcategories")
		}
		if str(p.Payload, "flow") != in.Flow {
			return Category{}, bad("a subcategory is the same flow as its parent")
		}
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassPrivate, ChangeID: in.ChangeID,
		Payload: map[string]any{"type": typeCategory, "name": in.Name, "flow": in.Flow, "parentId": in.ParentID, "archived": false}})
	if err != nil {
		return Category{}, err
	}
	return categoryOf(res.Record), nil
}

// UpdateCategory renames a category or archives it. Transactions keep an archived category.
func (s *Service) UpdateCategory(ctx context.Context, a records.Actor, id, name string, archived bool, changeID string) (Category, error) {
	if err := s.writer(ctx, a); err != nil {
		return Category{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 60 || changeID == "" {
		return Category{}, bad("a category name of up to 60 characters")
	}
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != s.family() || str(r.Payload, "type") != typeCategory {
		return Category{}, ErrNotFound
	}
	res, err := s.Records.Update(ctx, a, id, r.Revision, map[string]any{"name": name, "archived": archived}, changeID)
	if err != nil {
		return Category{}, err
	}
	return categoryOf(res.Record), nil
}

// Categories lists the actor's categories, parents before their children.
func (s *Service) Categories(ctx context.Context, a records.Actor) ([]Category, error) {
	if err := s.member(ctx, a); err != nil {
		return nil, err
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return nil, err
	}
	out := make([]Category, 0, len(sn.categories))
	for _, r := range sn.categories {
		out = append(out, categoryOf(r))
	}
	sort.Slice(out, func(i, j int) bool {
		ki, kj := out[i].Flow+"|"+topName(out[i], sn), out[j].Flow+"|"+topName(out[j], sn)
		if ki != kj {
			return ki < kj
		}
		if (out[i].ParentID == "") != (out[j].ParentID == "") {
			return out[i].ParentID == ""
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func topName(c Category, sn snapshot) string {
	if c.ParentID != "" {
		if p, ok := sn.categories[c.ParentID]; ok {
			return str(p.Payload, "name") + "|" + c.ParentID
		}
	}
	return c.Name + "|" + c.ID
}

// TxnInput is a transaction to add or a full replacement of one. Set CategoryID, or Splits, or SplitEvenly (a
// list of categories to share the amount across), or none of them. Splits must add up to Amount exactly.
type TxnInput struct {
	AccountID   string
	Date        string
	Amount      int64
	Payee       string
	Note        string
	CategoryID  string
	Splits      []Split
	SplitEvenly []string
	Status      string
	ChangeID    string
}

// check validates the fields and works out the final splits, against the categories the actor keeps.
func (in *TxnInput) check(sn snapshot) ([]Split, error) {
	if !validDay(in.Date) {
		return nil, bad("the date is a day such as 2026-12-23")
	}
	if in.Amount == 0 || in.Amount > MaxMinor || in.Amount < -MaxMinor {
		return nil, bad("the amount is not zero and not larger than %d minor units", MaxMinor)
	}
	in.Payee, in.Note = strings.TrimSpace(in.Payee), strings.TrimSpace(in.Note)
	if len(in.Payee) > 120 || len(in.Note) > 500 {
		return nil, bad("a payee of up to 120 characters and a note of up to 500")
	}
	if in.Status == "" {
		in.Status = Cleared
	}
	if in.Status != Pending && in.Status != Cleared {
		return nil, bad("a transaction is pending or cleared")
	}
	given := 0
	for _, b := range []bool{in.CategoryID != "", len(in.Splits) > 0, len(in.SplitEvenly) > 0} {
		if b {
			given++
		}
	}
	if given > 1 {
		return nil, bad("choose one category, or splits, or an even split")
	}
	need := func(id string) error {
		if _, ok := sn.categories[id]; !ok {
			return bad("a category does not exist")
		}
		return nil
	}
	if in.CategoryID != "" {
		return nil, need(in.CategoryID)
	}
	splits := in.Splits
	if len(in.SplitEvenly) > 0 {
		if len(in.SplitEvenly) < 2 {
			return nil, bad("an even split needs at least two categories")
		}
		w := make([]int64, len(in.SplitEvenly))
		for i := range w {
			w[i] = 1
		}
		parts, err := Allocate(in.Amount, w)
		if err != nil {
			return nil, bad("the amount cannot be split")
		}
		for i, c := range in.SplitEvenly {
			splits = append(splits, Split{CategoryID: c, Amount: parts[i]})
		}
	}
	if len(splits) == 0 {
		return nil, nil
	}
	if len(splits) < 2 || len(splits) > 20 {
		return nil, bad("a split has two to twenty parts")
	}
	var sum int64
	for _, sp := range splits {
		if err := need(sp.CategoryID); err != nil {
			return nil, err
		}
		if sp.Amount == 0 || (sp.Amount > 0) != (in.Amount > 0) {
			return nil, bad("every part of a split is in the same direction as the amount and not zero")
		}
		sum += sp.Amount
	}
	if sum != in.Amount {
		return nil, bad("the parts of a split must add up to the amount exactly")
	}
	return splits, nil
}

func splitsPayload(sp []Split) []any {
	out := make([]any, 0, len(sp))
	for _, x := range sp {
		out = append(out, map[string]any{"categoryId": x.CategoryID, "amount": x.Amount})
	}
	return out
}

// AddTransaction records one transaction in one of the actor's open accounts.
func (s *Service) AddTransaction(ctx context.Context, a records.Actor, in TxnInput) (Transaction, error) {
	if err := s.writer(ctx, a); err != nil {
		return Transaction{}, err
	}
	if in.ChangeID == "" {
		return Transaction{}, bad("missing change id")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return Transaction{}, err
	}
	ac, ok := sn.accounts[in.AccountID]
	if !ok {
		return Transaction{}, ErrNotFound
	}
	if flag(ac.Payload, "archived") {
		return Transaction{}, bad("that account is archived")
	}
	splits, err := in.check(sn)
	if err != nil {
		return Transaction{}, err
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassPrivate, ChangeID: in.ChangeID,
		Payload: map[string]any{"type": typeTransaction, "accountId": in.AccountID, "date": in.Date, "amount": in.Amount, "payee": in.Payee,
			"note": in.Note, "categoryId": in.CategoryID, "splits": splitsPayload(splits), "status": in.Status, "transferId": ""}})
	if err != nil {
		return Transaction{}, err
	}
	return txnOf(res.Record, str(ac.Payload, "currency")), nil
}

// UpdateTransaction replaces the editable fields of a transaction. The account never changes, and a transfer is
// changed by deleting it and making it again.
func (s *Service) UpdateTransaction(ctx context.Context, a records.Actor, id string, in TxnInput) (Transaction, error) {
	if err := s.writer(ctx, a); err != nil {
		return Transaction{}, err
	}
	if in.ChangeID == "" {
		return Transaction{}, bad("missing change id")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return Transaction{}, err
	}
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != s.family() || str(r.Payload, "type") != typeTransaction {
		return Transaction{}, ErrNotFound
	}
	if str(r.Payload, "transferId") != "" {
		return Transaction{}, bad("a transfer is changed by deleting it and making it again")
	}
	ac, ok := sn.accounts[str(r.Payload, "accountId")]
	if !ok {
		return Transaction{}, ErrNotFound
	}
	splits, err := in.check(sn)
	if err != nil {
		return Transaction{}, err
	}
	res, err := s.Records.Update(ctx, a, id, r.Revision, map[string]any{"date": in.Date, "amount": in.Amount, "payee": in.Payee, "note": in.Note,
		"categoryId": in.CategoryID, "splits": splitsPayload(splits), "status": in.Status}, in.ChangeID)
	if err != nil {
		return Transaction{}, err
	}
	return txnOf(res.Record, str(ac.Payload, "currency")), nil
}

// DeleteTransaction moves a transaction to the recycle bin. Deleting one side of a transfer deletes both.
// It needs no switch: a person can always remove what is theirs.
func (s *Service) DeleteTransaction(ctx context.Context, a records.Actor, id string) error {
	if err := s.member(ctx, a); err != nil {
		return err
	}
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != s.family() || str(r.Payload, "type") != typeTransaction {
		return ErrNotFound
	}
	peers := []string{id}
	if tid := str(r.Payload, "transferId"); tid != "" {
		sn, err := s.load(ctx, a)
		if err != nil {
			return err
		}
		for _, o := range sn.txns {
			if o.ID != id && str(o.Payload, "transferId") == tid {
				peers = append(peers, o.ID)
			}
		}
	}
	for _, p := range peers {
		if err := s.Records.Delete(ctx, a, p); err != nil {
			return err
		}
	}
	return nil
}

// TransferInput moves a positive amount between two of the actor's accounts in the same currency.
type TransferInput struct {
	From, To string
	Date     string
	Amount   int64
	Note     string
	ChangeID string
}

// Transfer records money moving between two accounts as a pair of linked transactions. It never moves any
// real money; it only keeps the books. The two accounts must share a currency.
func (s *Service) Transfer(ctx context.Context, a records.Actor, in TransferInput) ([]Transaction, error) {
	if err := s.writer(ctx, a); err != nil {
		return nil, err
	}
	if in.ChangeID == "" {
		return nil, bad("missing change id")
	}
	if in.From == in.To {
		return nil, bad("a transfer is between two different accounts")
	}
	if !validDay(in.Date) {
		return nil, bad("the date is a day such as 2026-12-23")
	}
	if in.Amount <= 0 || in.Amount > MaxMinor {
		return nil, bad("a transfer amount is above zero")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len(in.Note) > 500 {
		return nil, bad("a note of up to 500 characters")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return nil, err
	}
	from, ok1 := sn.accounts[in.From]
	to, ok2 := sn.accounts[in.To]
	if !ok1 || !ok2 {
		return nil, ErrNotFound
	}
	if flag(from.Payload, "archived") || flag(to.Payload, "archived") {
		return nil, bad("an account in a transfer is archived")
	}
	cur := str(from.Payload, "currency")
	if cur != str(to.Payload, "currency") {
		return nil, bad("a transfer stays in one currency; the two accounts use different ones")
	}
	// The pair is tied together by the change id, so a retry returns the same two transactions.
	tid := "tr_" + in.ChangeID
	var out []Transaction
	for i, leg := range []struct {
		acct   string
		amount int64
	}{{in.From, -in.Amount}, {in.To, in.Amount}} {
		res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassPrivate,
			ChangeID: fmt.Sprintf("%s#%d", in.ChangeID, i),
			Payload: map[string]any{"type": typeTransaction, "accountId": leg.acct, "date": in.Date, "amount": leg.amount, "payee": "", "note": in.Note,
				"categoryId": "", "splits": []any{}, "status": Cleared, "transferId": tid}})
		if err != nil {
			return nil, err
		}
		out = append(out, txnOf(res.Record, cur))
	}
	return out, nil
}

// Transactions lists the actor's transactions, newest first. A zero account means all of them; from and to are
// optional days (inclusive). At most limit are returned (default and cap 500).
func (s *Service) Transactions(ctx context.Context, a records.Actor, account, from, to string, limit int) ([]Transaction, error) {
	if err := s.member(ctx, a); err != nil {
		return nil, err
	}
	if (from != "" && !validDay(from)) || (to != "" && !validDay(to)) {
		return nil, bad("from and to are days")
	}
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return nil, err
	}
	if account != "" {
		if _, ok := sn.accounts[account]; !ok {
			return nil, ErrNotFound
		}
	}
	out := []Transaction{}
	for _, r := range sn.txns {
		acct := str(r.Payload, "accountId")
		ac, ok := sn.accounts[acct]
		if !ok || (account != "" && acct != account) {
			continue
		}
		t := txnOf(r, str(ac.Payload, "currency"))
		if (from != "" && t.Date < from) || (to != "" && t.Date > to) {
			continue
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return newest(out[i], out[j]) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
