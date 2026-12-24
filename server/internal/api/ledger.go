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

func ledgerRoutes(mux *http.ServeMux, id Identity, gs Groups, ls LedgerService) {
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
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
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
}
