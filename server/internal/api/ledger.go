package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/ledger"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// LedgerService is the personal ledger the routes use.
type LedgerService interface {
	Accounts(ctx context.Context, a records.Actor) ([]ledger.Account, []ledger.CurrencyTotal, error)
	CreateAccount(ctx context.Context, a records.Actor, in ledger.AccountInput) (ledger.Account, error)
	UpdateAccount(ctx context.Context, a records.Actor, id, name string, archived bool, changeID string) (ledger.Account, error)
	Categories(ctx context.Context, a records.Actor) ([]ledger.Category, error)
	CreateCategory(ctx context.Context, a records.Actor, in ledger.CategoryInput) (ledger.Category, error)
	UpdateCategory(ctx context.Context, a records.Actor, id, name string, archived bool, changeID string) (ledger.Category, error)
	Transactions(ctx context.Context, a records.Actor, account, from, to string, limit int) ([]ledger.Transaction, error)
	AddTransaction(ctx context.Context, a records.Actor, in ledger.TxnInput) (ledger.Transaction, error)
	UpdateTransaction(ctx context.Context, a records.Actor, id string, in ledger.TxnInput) (ledger.Transaction, error)
	DeleteTransaction(ctx context.Context, a records.Actor, id string) error
	Transfer(ctx context.Context, a records.Actor, in ledger.TransferInput) ([]ledger.Transaction, error)
	Budgets(ctx context.Context, a records.Actor) ([]ledger.Budget, error)
	CreateBudget(ctx context.Context, a records.Actor, in ledger.BudgetInput) (ledger.Budget, error)
	UpdateBudget(ctx context.Context, a records.Actor, id string, in ledger.BudgetInput) (ledger.Budget, error)
	DeleteBudget(ctx context.Context, a records.Actor, id string) error
	BudgetReport(ctx context.Context, a records.Actor, id, onDay string) (ledger.Report, error)
	Goals(ctx context.Context, a records.Actor) ([]ledger.Goal, error)
	CreateGoal(ctx context.Context, a records.Actor, in ledger.GoalInput) (ledger.Goal, error)
	UpdateGoal(ctx context.Context, a records.Actor, id string, in ledger.GoalInput) (ledger.Goal, error)
	DeleteGoal(ctx context.Context, a records.Actor, id string) error
	Contribute(ctx context.Context, a records.Actor, goalID, date string, amount int64, note, changeID string) (ledger.Goal, error)
	Contributions(ctx context.Context, a records.Actor, goalID string) ([]ledger.Contribution, error)
	PreviewImport(ctx context.Context, a records.Actor, accountID, format, content string, mapping *ledger.CSVMapping) (ledger.Preview, error)
	Import(ctx context.Context, a records.Actor, in ledger.ImportInput) (int, error)
	Bills(ctx context.Context, a records.Actor) ([]ledger.Bill, error)
	CreateBill(ctx context.Context, a records.Actor, in ledger.BillInput) (ledger.Bill, error)
	UpdateBill(ctx context.Context, a records.Actor, id string, in ledger.BillInput) (ledger.Bill, error)
	DeleteBill(ctx context.Context, a records.Actor, id string) error
	Subscriptions(ctx context.Context, a records.Actor) ([]ledger.SubscriptionView, []ledger.SubscriptionTotal, error)
	CreateSubscription(ctx context.Context, a records.Actor, in ledger.SubscriptionInput) (ledger.SubscriptionView, error)
	UpdateSubscription(ctx context.Context, a records.Actor, id string, in ledger.SubscriptionInput) (ledger.SubscriptionView, error)
	DeleteSubscription(ctx context.Context, a records.Actor, id string) error
	Pays(ctx context.Context, a records.Actor) ([]ledger.Pay, error)
	CreatePay(ctx context.Context, a records.Actor, in ledger.PayInput) (ledger.Pay, error)
	UpdatePay(ctx context.Context, a records.Actor, id string, in ledger.PayInput) (ledger.Pay, error)
	DeletePay(ctx context.Context, a records.Actor, id string) error
	BillOccurrences(ctx context.Context, a records.Actor, from, to string) ([]ledger.BillOccurrence, error)
	Forecast(ctx context.Context, a records.Actor, days int, period string) (ledger.Forecast, error)
	AddPayment(ctx context.Context, a records.Actor, billID string, in ledger.PaymentInput) (ledger.BillOccurrence, error)
	DeletePayment(ctx context.Context, a records.Actor, billID, paymentID string) (ledger.BillOccurrence, error)
	MarkOccurrence(ctx context.Context, a records.Actor, billID, occ string, in ledger.MarkInput) (ledger.BillOccurrence, error)
}

func apiLedgerAccount(a ledger.Account) LedgerAccount {
	return LedgerAccount{Id: a.ID, Name: a.Name, Kind: LedgerAccountKind(a.Kind), Currency: a.Currency, Opening: a.Opening, Archived: a.Archived,
		Balance: a.Balance, Cleared: a.Cleared, Count: a.Count}
}

func apiLedgerCategory(c ledger.Category) LedgerCategory {
	return LedgerCategory{Id: c.ID, Name: c.Name, Flow: LedgerCategoryFlow(c.Flow), ParentId: optional(c.ParentID), Archived: c.Archived}
}

func apiLedgerTxn(t ledger.Transaction) LedgerTransaction {
	out := LedgerTransaction{Id: t.ID, AccountId: t.AccountID, Currency: t.Currency, Date: t.Date, Amount: t.Amount, Payee: optional(t.Payee),
		Note: optional(t.Note), CategoryId: optional(t.CategoryID), Status: LedgerTransactionStatus(t.Status), TransferId: optional(t.TransferID)}
	if len(t.Splits) > 0 {
		sp := make([]LedgerSplit, 0, len(t.Splits))
		for _, x := range t.Splits {
			sp = append(sp, LedgerSplit{CategoryId: x.CategoryID, Amount: x.Amount})
		}
		out.Splits = &sp
	}
	return out
}

func txnInput(r LedgerTransactionRequest) ledger.TxnInput {
	in := ledger.TxnInput{Date: r.Date, Amount: r.Amount, ChangeID: r.ChangeId}
	if r.AccountId != nil {
		in.AccountID = *r.AccountId
	}
	if r.Payee != nil {
		in.Payee = *r.Payee
	}
	if r.Note != nil {
		in.Note = *r.Note
	}
	if r.CategoryId != nil {
		in.CategoryID = *r.CategoryId
	}
	if r.Status != nil {
		in.Status = string(*r.Status)
	}
	if r.Splits != nil {
		for _, x := range *r.Splits {
			in.Splits = append(in.Splits, ledger.Split{CategoryID: x.CategoryId, Amount: x.Amount})
		}
	}
	if r.SplitEvenly != nil {
		in.SplitEvenly = *r.SplitEvenly
	}
	return in
}

func apiBudget(b ledger.Budget) LedgerBudget {
	lines := make([]LedgerBudgetLine, 0, len(b.Lines))
	for _, l := range b.Lines {
		lines = append(lines, LedgerBudgetLine{CategoryId: l.CategoryID, Limit: l.Limit})
	}
	return LedgerBudget{Id: b.ID, Name: b.Name, Currency: b.Currency, Period: LedgerBudgetPeriod(b.Period), Start: optional(b.Start), End: optional(b.End),
		Since: optional(b.Since), Rollover: b.Rollover, Lines: lines, Archived: b.Archived}
}

func budgetInput(r LedgerBudgetRequest) ledger.BudgetInput {
	in := ledger.BudgetInput{Name: r.Name, Currency: r.Currency, Period: string(r.Period), ChangeID: r.ChangeId}
	if r.Start != nil {
		in.Start = *r.Start
	}
	if r.End != nil {
		in.End = *r.End
	}
	if r.Since != nil {
		in.Since = *r.Since
	}
	in.Rollover = r.Rollover != nil && *r.Rollover
	in.Archived = r.Archived != nil && *r.Archived
	for _, l := range r.Lines {
		in.Lines = append(in.Lines, ledger.Line{CategoryID: l.CategoryId, Limit: l.Limit})
	}
	return in
}

func apiBill(b ledger.Bill) LedgerBill {
	ts := make([]LedgerBillTerms, 0, len(b.Terms))
	for _, t := range b.Terms {
		ts = append(ts, LedgerBillTerms{From: t.From, Start: t.Start, Rule: optional(t.Rule), Amount: t.Amount, Variable: t.Variable})
	}
	return LedgerBill{Id: b.ID, Name: b.Name, Payee: optional(b.Payee), Currency: b.Currency, AccountId: optional(b.AccountID), CategoryId: optional(b.CategoryID),
		Reference: optional(b.Reference), PortalUrl: optional(b.PortalURL), Notes: optional(b.Notes), Autopay: b.Autopay, GraceDays: b.GraceDays,
		DueSoonDays: b.DueSoonDays, Archived: b.Archived, Terms: ts, ChoreLead: &b.ChoreLead, ChoreAssignees: &b.ChoreAssignees}
}

func apiBillOccurrence(o ledger.BillOccurrence) LedgerBillOccurrence {
	ps := make([]LedgerBillPayment, 0, len(o.Payments))
	for _, p := range o.Payments {
		ps = append(ps, LedgerBillPayment{Id: p.ID, BillId: p.BillID, Occurrence: p.Occurrence, Date: p.Date, Amount: p.Amount,
			TransactionId: optional(p.TransactionID), Linked: p.Linked, Note: optional(p.Note)})
	}
	out := LedgerBillOccurrence{BillId: o.BillID, Name: o.Name, Payee: optional(o.Payee), Currency: o.Currency, Date: o.Date, Expected: o.Expected,
		Variable: o.Variable, Paid: o.Paid, Outstanding: o.Outstanding, Status: LedgerBillOccurrenceStatus(o.Status), Overdue: o.Overdue,
		Autopay: o.Autopay, Mark: optional(o.Mark), Payments: ps}
	if len(o.Matches) > 0 {
		m := o.Matches
		out.Matches = &m
	}
	return out
}

func billInput(in LedgerBillRequest) ledger.BillInput {
	b := ledger.BillInput{Name: in.Name, Amount: in.Amount, Start: in.Start, ChangeID: in.ChangeId}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	b.Payee, b.Currency, b.AccountID, b.CategoryID = str(in.Payee), str(in.Currency), str(in.AccountId), str(in.CategoryId)
	b.Reference, b.PortalURL, b.Notes, b.Rule, b.EffectiveFrom = str(in.Reference), str(in.PortalUrl), str(in.Notes), str(in.Rule), str(in.EffectiveFrom)
	b.Autopay = in.Autopay != nil && *in.Autopay
	b.Archived = in.Archived != nil && *in.Archived
	b.Variable = in.Variable != nil && *in.Variable
	if in.ChoreLead != nil {
		b.ChoreLead = *in.ChoreLead
	}
	if in.ChoreAssignees != nil {
		b.ChoreAssignees = *in.ChoreAssignees
	}
	if in.GraceDays != nil {
		b.GraceDays = *in.GraceDays
	}
	if in.DueSoonDays != nil {
		b.DueSoonDays = *in.DueSoonDays
	}
	return b
}

func subInput(in LedgerSubscriptionRequest) ledger.SubscriptionInput {
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	v := ledger.SubscriptionInput{Name: in.Name, Cycle: string(in.Cycle), Amount: in.Amount, Renews: in.Renews, ChangeID: in.ChangeId,
		Provider: str(in.Provider), Kind: str(in.Kind), Currency: str(in.Currency), TrialEnds: str(in.TrialEnds), CancelBy: str(in.CancelBy),
		CancelURL: str(in.CancelUrl), CancelNotes: str(in.CancelNotes), Notes: str(in.Notes), EffectiveFrom: str(in.EffectiveFrom)}
	if in.State != nil {
		v.State = string(*in.State)
	}
	if in.Review != nil {
		v.Review = string(*in.Review)
	}
	v.Reviewed = in.Reviewed != nil && *in.Reviewed
	return v
}

func apiSubscription(v ledger.SubscriptionView) LedgerSubscription {
	opt := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	out := LedgerSubscription{Id: v.ID, Name: v.Name, Currency: v.Currency, Cycle: LedgerSubscriptionCycle(v.Cycle), Amount: v.Amount, Renews: v.Renews,
		State: LedgerSubscriptionState(v.State), Review: LedgerSubscriptionReview(v.Review), NextRenewal: v.NextRenewal, Annual: v.Annual, Monthly: v.Monthly,
		Provider: opt(v.Provider), Kind: opt(v.Kind), TrialEnds: opt(v.TrialEnds), CancelBy: opt(v.CancelBy), CancelUrl: opt(v.CancelURL),
		CancelNotes: opt(v.CancelNotes), Notes: opt(v.Notes), LastReviewed: opt(v.LastReviewed),
		Prices: make([]LedgerPricePoint, 0, len(v.Prices)), Flags: make([]LedgerSubscriptionFlags, 0, len(v.Flags))}
	for _, p := range v.Prices {
		out.Prices = append(out.Prices, LedgerPricePoint{From: p.From, Amount: p.Amount})
	}
	for _, f := range v.Flags {
		out.Flags = append(out.Flags, LedgerSubscriptionFlags(f))
	}
	return out
}

func apiGoal(g ledger.Goal) LedgerGoal {
	out := LedgerGoal{Id: g.ID, Name: g.Name, Currency: g.Currency, Target: g.Target, Deadline: optional(g.Deadline), Archived: g.Archived, Saved: g.Saved,
		Remaining: g.Remaining, Permille: g.Permille, Reached: g.Reached}
	if len(g.Plan) > 0 {
		p := g.Plan
		out.Plan = &p
	}
	return out
}

func apiMapping(m *ledger.CSVMapping) *LedgerCsvMapping {
	if m == nil {
		return nil
	}
	out := &LedgerCsvMapping{Delimiter: optional(m.Delimiter), HasHeader: m.HasHeader, Date: m.Date, Amount: m.Amount, Debit: m.Debit, Credit: m.Credit, Payee: m.Payee, Note: m.Note}
	if m.DateOrder != "" {
		d := LedgerCsvMappingDateOrder(m.DateOrder)
		out.DateOrder = &d
	}
	if m.Decimal != "" {
		d := LedgerCsvMappingDecimal(m.Decimal)
		out.Decimal = &d
	}
	return out
}

func csvMapping(m *LedgerCsvMapping) *ledger.CSVMapping {
	if m == nil {
		return nil
	}
	out := &ledger.CSVMapping{HasHeader: m.HasHeader, Date: m.Date, Amount: m.Amount, Debit: m.Debit, Credit: m.Credit, Payee: m.Payee, Note: m.Note}
	if m.Delimiter != nil {
		out.Delimiter = *m.Delimiter
	}
	if m.DateOrder != nil {
		out.DateOrder = string(*m.DateOrder)
	}
	if m.Decimal != nil {
		out.Decimal = string(*m.Decimal)
	}
	return out
}

func ledgerRoutes(mux *http.ServeMux, id Identity, gs Groups, ls LedgerService, hs LedgerService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, ledger.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such entry")
		case errors.Is(err, ledger.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, ledger.ErrOff):
			writeError(w, http.StatusForbidden, err.Error())
		case errors.Is(err, ledger.ErrBad), errors.Is(err, records.ErrBadInput):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	decodeN := func(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool { return decodeN(w, r, v, 1<<20) }
	route := func(pattern string, write bool, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, write)
			if !ok {
				return
			}
			h(w, r, a)
		}))
	}
	base := "/v1/groups/{groupId}/ledger"
	route("GET "+base+"/accounts", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, totals, err := ls.Accounts(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := LedgerAccountList{Accounts: make([]LedgerAccount, 0, len(list)), Totals: make([]LedgerCurrencyTotal, 0, len(totals)),
			Currencies: make([]LedgerCurrency, 0, 40)}
		for _, x := range list {
			out.Accounts = append(out.Accounts, apiLedgerAccount(x))
		}
		for _, t := range totals {
			out.Totals = append(out.Totals, LedgerCurrencyTotal{Currency: t.Currency, Balance: t.Balance, Cleared: t.Cleared})
		}
		for _, c := range ledger.Currencies() {
			out.Currencies = append(out.Currencies, LedgerCurrency{Code: c.Code, Digits: c.Digits})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/accounts", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerAccountRequest
		if !decode(w, r, &in) {
			return
		}
		li := ledger.AccountInput{Name: in.Name, Kind: string(in.Kind), Currency: in.Currency, ChangeID: in.ChangeId}
		if in.Opening != nil {
			li.Opening = *in.Opening
		}
		ac, err := ls.CreateAccount(r.Context(), a, li)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiLedgerAccount(ac))
	})
	route("PUT "+base+"/accounts/{accountId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerAccountUpdate
		if !decode(w, r, &in) {
			return
		}
		ac, err := ls.UpdateAccount(r.Context(), a, r.PathValue("accountId"), in.Name, in.Archived != nil && *in.Archived, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiLedgerAccount(ac))
	})
	route("GET "+base+"/categories", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ls.Categories(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := LedgerCategoryList{Categories: make([]LedgerCategory, 0, len(list))}
		for _, c := range list {
			out.Categories = append(out.Categories, apiLedgerCategory(c))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/categories", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerCategoryRequest
		if !decode(w, r, &in) {
			return
		}
		li := ledger.CategoryInput{Name: in.Name, Flow: string(in.Flow), ChangeID: in.ChangeId}
		if in.ParentId != nil {
			li.ParentID = *in.ParentId
		}
		c, err := ls.CreateCategory(r.Context(), a, li)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiLedgerCategory(c))
	})
	route("PUT "+base+"/categories/{categoryId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerCategoryUpdate
		if !decode(w, r, &in) {
			return
		}
		c, err := ls.UpdateCategory(r.Context(), a, r.PathValue("categoryId"), in.Name, in.Archived != nil && *in.Archived, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiLedgerCategory(c))
	})
	txns := func(w http.ResponseWriter, status int, list []ledger.Transaction) {
		out := LedgerTransactionList{Transactions: make([]LedgerTransaction, 0, len(list))}
		for _, t := range list {
			out.Transactions = append(out.Transactions, apiLedgerTxn(t))
		}
		writeJSON(w, status, out)
	}
	route("GET "+base+"/transactions", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		q := r.URL.Query()
		limit := 0
		if v := q.Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				writeError(w, http.StatusBadRequest, "limit is a number")
				return
			}
			limit = n
		}
		list, err := ls.Transactions(r.Context(), a, q.Get("accountId"), q.Get("from"), q.Get("to"), limit)
		if err != nil {
			fail(w, err)
			return
		}
		txns(w, http.StatusOK, list)
	})
	route("POST "+base+"/transactions", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerTransactionRequest
		if !decode(w, r, &in) {
			return
		}
		t, err := ls.AddTransaction(r.Context(), a, txnInput(in))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiLedgerTxn(t))
	})
	route("PUT "+base+"/transactions/{transactionId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerTransactionRequest
		if !decode(w, r, &in) {
			return
		}
		t, err := ls.UpdateTransaction(r.Context(), a, r.PathValue("transactionId"), txnInput(in))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiLedgerTxn(t))
	})
	route("DELETE "+base+"/transactions/{transactionId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ls.DeleteTransaction(r.Context(), a, r.PathValue("transactionId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+base+"/transfers", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerTransferRequest
		if !decode(w, r, &in) {
			return
		}
		li := ledger.TransferInput{From: in.FromAccountId, To: in.ToAccountId, Date: in.Date, Amount: in.Amount, ChangeID: in.ChangeId}
		if in.Note != nil {
			li.Note = *in.Note
		}
		list, err := ls.Transfer(r.Context(), a, li)
		if err != nil {
			fail(w, err)
			return
		}
		txns(w, http.StatusCreated, list)
	})
	route("GET "+base+"/budgets", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ls.Budgets(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := LedgerBudgetList{Budgets: make([]LedgerBudget, 0, len(list))}
		for _, b := range list {
			out.Budgets = append(out.Budgets, apiBudget(b))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/budgets", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerBudgetRequest
		if !decode(w, r, &in) {
			return
		}
		b, err := ls.CreateBudget(r.Context(), a, budgetInput(in))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiBudget(b))
	})
	route("PUT "+base+"/budgets/{budgetId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerBudgetRequest
		if !decode(w, r, &in) {
			return
		}
		b, err := ls.UpdateBudget(r.Context(), a, r.PathValue("budgetId"), budgetInput(in))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiBudget(b))
	})
	route("DELETE "+base+"/budgets/{budgetId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ls.DeleteBudget(r.Context(), a, r.PathValue("budgetId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/budgets/{budgetId}/report", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		rep, err := ls.BudgetReport(r.Context(), a, r.PathValue("budgetId"), r.URL.Query().Get("day"))
		if err != nil {
			fail(w, err)
			return
		}
		out := LedgerBudgetReport{BudgetId: rep.BudgetID, Currency: rep.Currency, Start: rep.Start, End: rep.End, Lines: make([]LedgerReportLine, 0, len(rep.Lines)),
			Planned: LedgerFlows{Expense: rep.Planned.Expense, Income: rep.Planned.Income}, Actual: LedgerFlows{Expense: rep.Actual.Expense, Income: rep.Actual.Income},
			Unassigned: LedgerFlows{Expense: rep.Unplanned.Expense, Income: rep.Unplanned.Income}}
		for _, l := range rep.Lines {
			out.Lines = append(out.Lines, LedgerReportLine{CategoryId: l.CategoryID, Flow: LedgerReportLineFlow(l.Flow), Limit: l.Limit, Carry: l.Carry, Available: l.Available, Actual: l.Actual, Left: l.Left})
		}
		writeJSON(w, http.StatusOK, out)
	})
	goalInput := func(in LedgerGoalRequest) ledger.GoalInput {
		g := ledger.GoalInput{Name: in.Name, Target: in.Target, ChangeID: in.ChangeId}
		if in.Currency != nil {
			g.Currency = *in.Currency
		}
		if in.Deadline != nil {
			g.Deadline = *in.Deadline
		}
		g.Archived = in.Archived != nil && *in.Archived
		return g
	}
	route("GET "+base+"/goals", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ls.Goals(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := LedgerGoalList{Goals: make([]LedgerGoal, 0, len(list))}
		for _, g := range list {
			out.Goals = append(out.Goals, apiGoal(g))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/goals", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerGoalRequest
		if !decode(w, r, &in) {
			return
		}
		g, err := ls.CreateGoal(r.Context(), a, goalInput(in))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiGoal(g))
	})
	route("PUT "+base+"/goals/{goalId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerGoalRequest
		if !decode(w, r, &in) {
			return
		}
		g, err := ls.UpdateGoal(r.Context(), a, r.PathValue("goalId"), goalInput(in))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiGoal(g))
	})
	route("DELETE "+base+"/goals/{goalId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ls.DeleteGoal(r.Context(), a, r.PathValue("goalId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/goals/{goalId}/contributions", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ls.Contributions(r.Context(), a, r.PathValue("goalId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := LedgerContributionList{Contributions: make([]LedgerContribution, 0, len(list))}
		for _, c := range list {
			out.Contributions = append(out.Contributions, LedgerContribution{Id: c.ID, GoalId: c.GoalID, Date: c.Date, Amount: c.Amount, Note: optional(c.Note)})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/goals/{goalId}/contributions", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerContributionRequest
		if !decode(w, r, &in) {
			return
		}
		note := ""
		if in.Note != nil {
			note = *in.Note
		}
		g, err := ls.Contribute(r.Context(), a, r.PathValue("goalId"), in.Date, in.Amount, note, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiGoal(g))
	})
	route("POST "+base+"/imports/preview", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerImportPreviewRequest
		if !decodeN(w, r, &in, 2<<20) {
			return
		}
		pv, err := ls.PreviewImport(r.Context(), a, in.AccountId, string(in.Format), in.Content, csvMapping(in.Mapping))
		if err != nil {
			fail(w, err)
			return
		}
		out := LedgerImportPreview{Format: pv.Format, Currency: pv.Currency, Rows: make([]LedgerPreviewRow, 0, len(pv.Rows)), Warnings: append([]string{}, pv.Warnings...),
			Mapping: apiMapping(pv.Mapping), Problem: optional(pv.Problem)}
		if len(pv.Headers) > 0 {
			h := pv.Headers
			out.Headers = &h
		}
		for _, x := range pv.Rows {
			out.Rows = append(out.Rows, LedgerPreviewRow{Index: x.Index, Status: LedgerPreviewRowStatus(x.Status), MatchId: optional(x.MatchID), Date: x.Date, Amount: x.Amount,
				Payee: optional(x.Payee), Note: optional(x.Note), Fitid: optional(x.FITID)})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/imports", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerImportRequest
		if !decodeN(w, r, &in, 4<<20) {
			return
		}
		li := ledger.ImportInput{AccountID: in.AccountId, ChangeID: in.ChangeId}
		for _, x := range in.Rows {
			row := ledger.ImportRow{Row: ledger.Row{Date: x.Date, Amount: x.Amount}}
			if x.Payee != nil {
				row.Payee = *x.Payee
			}
			if x.Note != nil {
				row.Note = *x.Note
			}
			if x.Fitid != nil {
				row.FITID = *x.Fitid
			}
			if x.CategoryId != nil {
				row.CategoryID = *x.CategoryId
			}
			li.Rows = append(li.Rows, row)
		}
		n, err := ls.Import(r.Context(), a, li)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, LedgerImportResult{Added: n})
	})
	// billRoutes serves the bills at bills and the subscriptions under base. A person's own bills live at
	// <ledger>/bills; the family's are the collection itself at <household-bills>, as the contract says.
	billRoutes := func(base, bills string, ls LedgerService) {
		route("GET "+bills, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			list, err := ls.Bills(r.Context(), a)
			if err != nil {
				fail(w, err)
				return
			}
			out := LedgerBillList{Bills: make([]LedgerBill, 0, len(list))}
			for _, b := range list {
				out.Bills = append(out.Bills, apiBill(b))
			}
			writeJSON(w, http.StatusOK, out)
		})
		route("POST "+bills, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in LedgerBillRequest
			if !decode(w, r, &in) {
				return
			}
			b, err := ls.CreateBill(r.Context(), a, billInput(in))
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, apiBill(b))
		})
		route("GET "+bills+"/occurrences", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			list, err := ls.BillOccurrences(r.Context(), a, r.URL.Query().Get("from"), r.URL.Query().Get("to"))
			if err != nil {
				fail(w, err)
				return
			}
			out := LedgerBillOccurrenceList{Occurrences: make([]LedgerBillOccurrence, 0, len(list))}
			for _, o := range list {
				out.Occurrences = append(out.Occurrences, apiBillOccurrence(o))
			}
			writeJSON(w, http.StatusOK, out)
		})
		route("GET "+bills+"/forecast", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			days := 0
			if v := r.URL.Query().Get("days"); v != "" {
				n, err := strconv.Atoi(v)
				if err != nil {
					writeError(w, http.StatusBadRequest, "days is a number")
					return
				}
				days = n
			}
			f, err := ls.Forecast(r.Context(), a, days, r.URL.Query().Get("period"))
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, apiForecast(f))
		})
		route("PUT "+bills+"/{billId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in LedgerBillRequest
			if !decode(w, r, &in) {
				return
			}
			b, err := ls.UpdateBill(r.Context(), a, r.PathValue("billId"), billInput(in))
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, apiBill(b))
		})
		route("DELETE "+bills+"/{billId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			if err := ls.DeleteBill(r.Context(), a, r.PathValue("billId")); err != nil {
				fail(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
		route("POST "+bills+"/{billId}/payments", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in LedgerBillPaymentRequest
			if !decode(w, r, &in) {
				return
			}
			p := ledger.PaymentInput{Occurrence: in.Occurrence, Amount: in.Amount, Date: in.Date, ChangeID: in.ChangeId}
			if in.TransactionId != nil {
				p.TransactionID = *in.TransactionId
			}
			if in.Note != nil {
				p.Note = *in.Note
			}
			if in.NewEntry != nil {
				p.NewEntry = &ledger.NewEntry{AccountID: in.NewEntry.AccountId}
				if in.NewEntry.CategoryId != nil {
					p.NewEntry.CategoryID = *in.NewEntry.CategoryId
				}
			}
			o, err := ls.AddPayment(r.Context(), a, r.PathValue("billId"), p)
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, apiBillOccurrence(o))
		})
		route("DELETE "+bills+"/{billId}/payments/{paymentId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			o, err := ls.DeletePayment(r.Context(), a, r.PathValue("billId"), r.PathValue("paymentId"))
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, apiBillOccurrence(o))
		})
		route("PUT "+bills+"/{billId}/occurrences/{date}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in LedgerBillMarkRequest
			if !decode(w, r, &in) {
				return
			}
			m := ledger.MarkInput{ChangeID: in.ChangeId}
			if in.State != nil {
				m.State = string(*in.State)
			}
			if in.Expected != nil {
				m.Expected = *in.Expected
			}
			o, err := ls.MarkOccurrence(r.Context(), a, r.PathValue("billId"), r.PathValue("date"), m)
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, apiBillOccurrence(o))
		})

		route("GET "+base+"/subscriptions", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			list, totals, err := ls.Subscriptions(r.Context(), a)
			if err != nil {
				fail(w, err)
				return
			}
			out := LedgerSubscriptionList{Subscriptions: make([]LedgerSubscription, 0, len(list)), Totals: make([]LedgerSubscriptionTotal, 0, len(totals))}
			for _, v := range list {
				out.Subscriptions = append(out.Subscriptions, apiSubscription(v))
			}
			for _, t := range totals {
				out.Totals = append(out.Totals, LedgerSubscriptionTotal{Currency: t.Currency, Count: t.Count, Annual: t.Annual, Monthly: t.Monthly, Savings: t.Savings})
			}
			writeJSON(w, http.StatusOK, out)
		})
		route("POST "+base+"/subscriptions", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in LedgerSubscriptionRequest
			if !decode(w, r, &in) {
				return
			}
			v, err := ls.CreateSubscription(r.Context(), a, subInput(in))
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, apiSubscription(v))
		})
		route("PUT "+base+"/subscriptions/{subscriptionId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in LedgerSubscriptionRequest
			if !decode(w, r, &in) {
				return
			}
			v, err := ls.UpdateSubscription(r.Context(), a, r.PathValue("subscriptionId"), subInput(in))
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, apiSubscription(v))
		})
		route("DELETE "+base+"/subscriptions/{subscriptionId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			if err := ls.DeleteSubscription(r.Context(), a, r.PathValue("subscriptionId")); err != nil {
				fail(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	}
	// Pay schedules are private to a person's own ledger; the family's bills have none.
	route("GET "+base+"/pays", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ls.Pays(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := LedgerPayList{Pays: make([]LedgerPay, 0, len(list))}
		for _, p := range list {
			out.Pays = append(out.Pays, apiPay(p))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/pays", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerPayRequest
		if !decode(w, r, &in) {
			return
		}
		p, err := ls.CreatePay(r.Context(), a, payInput(in))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiPay(p))
	})
	route("PUT "+base+"/pays/{payId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in LedgerPayRequest
		if !decode(w, r, &in) {
			return
		}
		p, err := ls.UpdatePay(r.Context(), a, r.PathValue("payId"), payInput(in))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiPay(p))
	})
	route("DELETE "+base+"/pays/{payId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ls.DeletePay(r.Context(), a, r.PathValue("payId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	billRoutes(base, base+"/bills", ls)
	if hs != nil {
		hb := "/v1/groups/{groupId}/household-bills"
		billRoutes(hb, hb, hs)
	}
}

func apiForecast(f ledger.Forecast) LedgerForecast {
	out := LedgerForecast{From: f.From, To: f.To, Period: LedgerForecastPeriod(f.Period),
		Items: make([]LedgerForecastItem, 0, len(f.Items)), Currencies: make([]LedgerForecastCurrency, 0, len(f.Currencies)),
		Accounts: make([]LedgerForecastAccount, 0, len(f.Accounts)), Periods: make([]LedgerForecastWindow, 0, len(f.Periods))}
	for _, it := range f.Items {
		out.Items = append(out.Items, LedgerForecastItem{Date: it.Date, Kind: LedgerForecastItemKind(it.Kind), Name: it.Name, Currency: it.Currency,
			Amount: it.Amount, Estimated: it.Estimated, Overdue: it.Overdue, AccountId: optional(it.AccountID), BillId: optional(it.BillID),
			SubscriptionId: optional(it.SubscriptionID)})
	}
	for _, c := range f.Currencies {
		out.Currencies = append(out.Currencies, LedgerForecastCurrency{Currency: c.Currency, Obligations: c.Obligations, Estimated: c.Estimated,
			Known: c.Known, Available: c.Available, Left: c.Left, Short: c.Short, Income: &c.Income})
	}
	for _, a := range f.Accounts {
		out.Accounts = append(out.Accounts, LedgerForecastAccount{Id: a.ID, Name: a.Name, Currency: a.Currency, Balance: a.Balance,
			Lowest: a.Lowest, LowestOn: a.LowestOn, Ending: a.Ending, Short: a.Short})
	}
	for _, p := range f.Periods {
		out.Periods = append(out.Periods, LedgerForecastWindow{Currency: p.Currency, Start: p.Start, End: p.End, Obligations: p.Obligations, Count: p.Count})
	}
	inc := make([]LedgerForecastIncome, 0, len(f.Income))
	for _, in := range f.Income {
		inc = append(inc, LedgerForecastIncome{Date: in.Date, Name: in.Name, Currency: in.Currency, Amount: in.Amount, AccountId: optional(in.AccountID)})
	}
	out.Income = &inc
	return out
}

func apiPay(p ledger.Pay) LedgerPay {
	return LedgerPay{Id: p.ID, Name: p.Name, Currency: p.Currency, Amount: p.Amount, Start: p.Start, Rule: optional(p.Rule), AccountId: optional(p.AccountID)}
}

func payInput(in LedgerPayRequest) ledger.PayInput {
	out := ledger.PayInput{Name: in.Name, Amount: in.Amount, Start: in.Start, ChangeID: in.ChangeId}
	if in.Currency != nil {
		out.Currency = *in.Currency
	}
	if in.Rule != nil {
		out.Rule = *in.Rule
	}
	if in.AccountId != nil {
		out.AccountID = *in.AccountId
	}
	return out
}
