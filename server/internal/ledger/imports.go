package ledger

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Statement formats.
const (
	FormatCSV = "csv"
	FormatOFX = "ofx"
	FormatQFX = "qfx"
)

// Row statuses in a preview.
const (
	RowNew       = "new"
	RowDuplicate = "duplicate" // the same transaction is already in the account
	RowPossible  = "possible"  // the same day and amount, but a different payee: the person decides
)

// PreviewRow is a statement row laid against what the account already holds. MatchID names the transaction a
// duplicate or possible duplicate was matched with.
type PreviewRow struct {
	Row
	Index   int    `json:"index"`
	Status  string `json:"status"`
	MatchID string `json:"matchId,omitempty"`
}

// Preview is what a file would add. Nothing is stored by asking for it.
type Preview struct {
	Format   string
	Currency string
	Rows     []PreviewRow
	Warnings []string
	Headers  []string
	Mapping  *CSVMapping
	// Problem is set, with no rows, when a CSV file cannot be read with the columns tried so far.
	Problem string
}

func norm(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

// classify lays rows against the account's existing transactions. Each existing transaction answers at most one
// row, so two identical coffees on one day are two real transactions and importing the file twice finds every one
// of them already there. Two bank ids that differ are two transactions, whatever else matches.
func classify(rows []Row, existing []Transaction, fitids map[string]string) []PreviewRow {
	used := map[string]bool{}
	out := make([]PreviewRow, len(rows))
	for i, r := range rows {
		out[i] = PreviewRow{Row: r, Index: i, Status: RowNew}
	}
	compatible := func(r Row, t Transaction) bool {
		have := fitids[t.ID]
		return r.FITID == "" || have == "" || r.FITID == have
	}
	// the bank's own id, when both sides have one
	seen := map[string]bool{}
	for i, r := range rows {
		if r.FITID == "" {
			continue
		}
		if seen[r.FITID] {
			out[i].Status = RowDuplicate
			continue
		}
		seen[r.FITID] = true
		for _, t := range existing {
			if !used[t.ID] && fitids[t.ID] == r.FITID && t.Amount == r.Amount {
				used[t.ID] = true
				out[i].Status, out[i].MatchID = RowDuplicate, t.ID
				break
			}
		}
	}
	// the same day, amount and payee
	for i, r := range rows {
		if out[i].Status != RowNew {
			continue
		}
		for _, t := range existing {
			if !used[t.ID] && t.Date == r.Date && t.Amount == r.Amount && norm(t.Payee) == norm(r.Payee) && compatible(r, t) {
				used[t.ID] = true
				out[i].Status, out[i].MatchID = RowDuplicate, t.ID
				break
			}
		}
	}
	// the same day and amount under another name
	for i, r := range rows {
		if out[i].Status != RowNew {
			continue
		}
		for _, t := range existing {
			if !used[t.ID] && t.Date == r.Date && t.Amount == r.Amount && compatible(r, t) {
				used[t.ID] = true
				out[i].Status, out[i].MatchID = RowPossible, t.ID
				break
			}
		}
	}
	return out
}

// PreviewImport reads a statement and says which rows are new. It stores nothing and never reaches outside.
func (s *Service) PreviewImport(ctx context.Context, a records.Actor, accountID, format, content string, mapping *CSVMapping) (Preview, error) {
	if err := s.writer(ctx, a); err != nil {
		return Preview{}, err
	}
	if len(content) > MaxImportBytes {
		return Preview{}, bad("a file is at most 1 MB; import a long statement in parts")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return Preview{}, err
	}
	ac, ok := sn.accounts[accountID]
	if !ok {
		return Preview{}, ErrNotFound
	}
	if flag(ac.Payload, "archived") {
		return Preview{}, bad("that account is archived")
	}
	cur := str(ac.Payload, "currency")
	digits, _ := Exponent(cur)
	var p Parsed
	switch format {
	case FormatCSV:
		p, err = ParseCSV(content, mapping, digits)
	case FormatOFX, FormatQFX:
		p, err = ParseOFX(content, digits)
		if err == nil && p.Currency != "" && p.Currency != cur {
			return Preview{}, bad("the statement is in %s but the account is in %s; an import never converts a currency", p.Currency, cur)
		}
	default:
		return Preview{}, bad("an import is a csv, ofx or qfx file")
	}
	pv := Preview{Format: format, Currency: cur, Warnings: p.Warnings, Headers: p.Headers, Mapping: p.Mapping}
	if err != nil {
		if format == FormatCSV && p.Mapping != nil && errors.Is(err, ErrBad) {
			pv.Problem = strings.TrimPrefix(err.Error(), ErrBad.Error()+": ")
			return pv, nil
		}
		return pv, err
	}
	var existing []Transaction
	fitids := map[string]string{}
	for _, r := range sn.txns {
		if str(r.Payload, "accountId") != accountID {
			continue
		}
		t := txnOf(r, cur)
		existing = append(existing, t)
		if f := str(r.Payload, "fitid"); f != "" {
			fitids[t.ID] = f
		}
	}
	pv.Rows = classify(p.Rows, existing, fitids)
	return pv, nil
}

// ImportRow is a row the person chose to add, with an optional category.
type ImportRow struct {
	Row
	CategoryID string
}

// ImportInput adds chosen rows to an account.
type ImportInput struct {
	AccountID string
	Rows      []ImportRow
	ChangeID  string
}

// Import adds the chosen rows to the account as cleared transactions. A retry with the same change id adds each
// row once. It never moves money and reaches nothing outside.
func (s *Service) Import(ctx context.Context, a records.Actor, in ImportInput) (int, error) {
	if err := s.writer(ctx, a); err != nil {
		return 0, err
	}
	if in.ChangeID == "" {
		return 0, bad("missing change id")
	}
	if len(in.Rows) == 0 || len(in.Rows) > MaxImportRows {
		return 0, bad("an import adds one to %d rows", MaxImportRows)
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return 0, err
	}
	ac, ok := sn.accounts[in.AccountID]
	if !ok {
		return 0, ErrNotFound
	}
	if flag(ac.Payload, "archived") {
		return 0, bad("that account is archived")
	}
	// check every row before storing any, so a bad row leaves nothing half added
	for i, r := range in.Rows {
		if _, ok := day(r.Date); !ok {
			return 0, bad("row %d has no valid date", i+1)
		}
		if r.Amount == 0 || r.Amount > MaxMinor || r.Amount < -MaxMinor {
			return 0, bad("row %d has no valid amount", i+1)
		}
		if len(r.Payee) > 120 || len(r.Note) > 500 || len(r.FITID) > 80 {
			return 0, bad("row %d has a payee, note or id that is too long", i+1)
		}
		if r.CategoryID != "" {
			if _, ok := sn.categories[r.CategoryID]; !ok {
				return 0, bad("row %d names a category that does not exist", i+1)
			}
		}
	}
	for i, r := range in.Rows {
		if _, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassPrivate, ChangeID: fmt.Sprintf("%s#%d", in.ChangeID, i),
			Payload: map[string]any{"type": typeTransaction, "accountId": in.AccountID, "date": r.Date, "amount": r.Amount, "payee": strings.TrimSpace(r.Payee),
				"note": strings.TrimSpace(r.Note), "categoryId": r.CategoryID, "splits": []any{}, "status": Cleared, "transferId": "", "fitid": r.FITID, "imported": true}}); err != nil {
			return i, err
		}
	}
	return len(in.Rows), nil
}
