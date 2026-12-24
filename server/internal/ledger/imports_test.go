package ledger

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestAmountsAreReadExactly(t *testing.T) {
	ok := []struct {
		in      string
		digits  int
		decimal string
		want    int64
	}{
		{"12.34", 2, "", 1234}, {"-12.34", 2, "", -1234}, {"(12.34)", 2, "", -1234}, {"12.34-", 2, "", -1234}, {"\u221212.34", 2, "", -1234},
		{"1,234.56", 2, "", 123456}, {"1.234,56", 2, "", 123456}, {"1 234,56", 2, "", 123456}, {"12,5", 2, "", 1250}, {"12,50", 2, "", 1250},
		{"1,234", 2, "", 123400}, {"1.234", 2, "", 123400}, {"$1,000.00", 2, "", 100000}, {"19.99", 2, "", 1999}, {"0.07", 2, "", 7}, {"1500", 0, "", 1500},
		{"1,234", 3, "", 1234}, {"1.234,5", 3, "", 1234500}, {"12,5", 2, ",", 1250}, {"1.234", 2, ",", 123400}, {"1,234", 2, ".", 123400}, {"+3", 2, "", 300},
	}
	for _, c := range ok {
		got, err := ParseAmount(c.in, c.digits, c.decimal)
		if err != nil || got != c.want {
			t.Errorf("ParseAmount(%q, %d, %q) = %d, %v; want %d", c.in, c.digits, c.decimal, got, err, c.want)
		}
	}
	for _, in := range []string{"", " ", "abc", "1.2.3,4", "1,2,3", "12.34.5", "--1", "12 USD", "99999999999999999", "1e5"} {
		if v, err := ParseAmount(in, 2, ""); err == nil {
			t.Errorf("ParseAmount(%q) accepted and gave %d", in, v)
		}
	}
	if v, err := ParseAmount("1.5", 0, ""); err == nil {
		t.Errorf("a half yen was accepted: %d", v)
	}
}

func TestDatesAreReadInTheirOwnOrder(t *testing.T) {
	for in, want := range map[string]string{"2026-12-24": "2026-12-24", "2026/12/24": "2026-12-24", "20261224": "2026-12-24", "20261224120000[0:GMT]": "2026-12-24", "2026-12-24 08:30": "2026-12-24"} {
		if got, err := ParseDay(in, ""); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	if got, err := ParseDay("03/04/2026", "mdy"); err != nil || got != "2026-03-04" {
		t.Errorf("mdy: %q %v", got, err)
	}
	if got, err := ParseDay("03/04/2026", "dmy"); err != nil || got != "2026-04-03" {
		t.Errorf("dmy: %q %v", got, err)
	}
	if got, err := ParseDay("3.4.26", "dmy"); err != nil || got != "2026-04-03" {
		t.Errorf("short year: %q %v", got, err)
	}
	for _, in := range []string{"03/04/2026", "2026-13-01", "2026-02-30", "nope", ""} {
		if got, err := ParseDay(in, ""); err == nil {
			t.Errorf("%q was accepted as %q", in, got)
		}
	}
}

const csvBank = "Date,Description,Debit,Credit,Memo\n2026-12-01,\"CAFE, DOWNTOWN\",4.50,,latte\n2026-12-02,PAYCHECK,,2000.00,\n2026-12-03,MARKET,19.99,,\n\n2026-12-04,BAD AMOUNT,abc,,\nnot a date,X,1.00,,\n"

func TestACSVStatementIsReadWithItsHeadersAndTheBadLinesNamed(t *testing.T) {
	p, err := ParseCSV(csvBank, nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) != 3 || p.Rows[0].Amount != -450 || p.Rows[0].Payee != "CAFE, DOWNTOWN" || p.Rows[0].Note != "latte" || p.Rows[1].Amount != 200000 || p.Rows[2].Amount != -1999 {
		t.Fatalf("%+v", p.Rows)
	}
	if len(p.Warnings) != 2 || !strings.Contains(p.Warnings[0], "Line 6") || !strings.Contains(p.Warnings[1], "Line 7") {
		t.Fatalf("%v", p.Warnings)
	}
	for _, w := range p.Warnings {
		if strings.Contains(w, "abc") || strings.Contains(w, "BAD") {
			t.Fatalf("a warning repeated the file's content: %q", w)
		}
	}
	if p.Mapping == nil || !p.Mapping.HasHeader || p.Mapping.Debit != 2 || p.Mapping.Credit != 3 || p.Mapping.Amount != -1 {
		t.Fatalf("%+v", p.Mapping)
	}
	// a semicolon file with decimal commas and one signed amount column, set by hand
	semi := "2026-12-01;Kaffee;-4,50\n2026-12-02;Gehalt;2.000,00\n"
	p, err = ParseCSV(semi, &CSVMapping{HasHeader: false, Date: 0, Payee: 1, Amount: 2, Debit: -1, Credit: -1, Note: -1}, 2)
	if err != nil || len(p.Rows) != 2 || p.Rows[0].Amount != -450 || p.Rows[1].Amount != 200000 {
		t.Fatalf("%+v %v", p.Rows, err)
	}
}

func TestSlashedDatesNeedTheirOrderUnlessTheFileShowsIt(t *testing.T) {
	ambiguous := "Date,Amount\n03/04/2026,-5.00\n05/06/2026,-6.00\n"
	if _, err := ParseCSV(ambiguous, nil, 2); !errors.Is(err, ErrBad) || !strings.Contains(err.Error(), "month first or day first") {
		t.Fatalf("%v", err)
	}
	m := &CSVMapping{HasHeader: true, Date: 0, Amount: 1, Debit: -1, Credit: -1, Payee: -1, Note: -1, DateOrder: "dmy"}
	if p, err := ParseCSV(ambiguous, m, 2); err != nil || p.Rows[0].Date != "2026-04-03" {
		t.Fatalf("%+v %v", p.Rows, err)
	}
	dayFirst := "Date,Amount\n24/12/2026,-5.00\n03/04/2026,-6.00\n"
	if p, err := ParseCSV(dayFirst, nil, 2); err != nil || p.Rows[0].Date != "2026-12-24" || p.Rows[1].Date != "2026-04-03" {
		t.Fatalf("the file shows day first: %+v %v", p.Rows, err)
	}
	for name, text := range map[string]string{"empty": " \n", "no amount column": "Date,Note\n2026-12-01,x\n", "nothing readable": "Date,Amount\nnope,nope\n"} {
		if _, err := ParseCSV(text, nil, 2); !errors.Is(err, ErrBad) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var big strings.Builder
	big.WriteString("Date,Amount\n")
	for i := 0; i <= MaxImportRows; i++ {
		fmt.Fprintf(&big, "2026-12-01,-1.00\n")
	}
	if _, err := ParseCSV(big.String(), nil, 2); !errors.Is(err, ErrBad) {
		t.Fatalf("too many rows: %v", err)
	}
}

const ofxSGML = `OFXHEADER:100
DATA:OFXSGML
<OFX><BANKMSGSRSV1><STMTTRNRS><STMTRS><CURDEF>USD
<BANKTRANLIST>
<STMTTRN>
<TRNTYPE>DEBIT
<DTPOSTED>20261201120000[0:GMT]
<TRNAMT>-4.50
<FITID>A100
<NAME>CAFE &amp; BAR
<MEMO>latte
</STMTTRN>
<STMTTRN>
<TRNTYPE>CREDIT
<DTPOSTED>20261202
<TRNAMT>2000.00
<FITID>A101
<NAME>PAYCHECK
</STMTTRN>
<STMTTRN>
<DTPOSTED>bad
<TRNAMT>1.00
<FITID>A102
</STMTTRN>
</BANKTRANLIST></STMTRS></STMTTRNRS></BANKMSGSRSV1></OFX>`

const ofxXML = `<?xml version="1.0"?><OFX><CREDITCARDMSGSRSV1><CCSTMTTRNRS><CCSTMTRS><CURDEF>EUR</CURDEF><BANKTRANLIST><STMTTRN><TRNTYPE>DEBIT</TRNTYPE><DTPOSTED>20261203</DTPOSTED><TRNAMT>-12,50</TRNAMT><FITID>X1</FITID><NAME>Shop</NAME></STMTTRN></BANKTRANLIST></CCSTMTRS></CCSTMTTRNRS></CREDITCARDMSGSRSV1></OFX>`

func TestOFXAndQFXAreReadInBothFormsAndNeverLeakContentInWarnings(t *testing.T) {
	p, err := ParseOFX(ofxSGML, 2)
	if err != nil {
		t.Fatal(err)
	}
	if p.Currency != "USD" || len(p.Rows) != 2 || p.Rows[0] != (Row{Date: "2026-12-01", Amount: -450, Payee: "CAFE & BAR", Note: "latte", FITID: "A100"}) || p.Rows[1].Amount != 200000 || p.Rows[1].Date != "2026-12-02" {
		t.Fatalf("%+v %q", p.Rows, p.Currency)
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "Transaction 3") {
		t.Fatalf("%v", p.Warnings)
	}
	x, err := ParseOFX(ofxXML, 2)
	if err != nil || x.Currency != "EUR" || len(x.Rows) != 1 || x.Rows[0].Amount != -1250 || x.Rows[0].FITID != "X1" {
		t.Fatalf("%+v %v", x, err)
	}
	if _, err := ParseOFX("not a statement", 2); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
}

func TestDuplicatesAreFoundOnceEachAndNotMerged(t *testing.T) {
	f, ctx := newFx(t)
	ac := mustAccount(t, f, f.mo, "Checking", "USD", 0)
	other := mustAccount(t, f, f.mo, "Other", "USD", 0)
	csv := "Date,Description,Amount\n2026-12-01,Cafe,-4.50\n2026-12-01,Cafe,-4.50\n2026-12-02,Market,-19.99\n2026-12-03,Pay,2000.00\n"
	// one coffee is already there by hand, and a market purchase under another name
	addTx(t, f, ac.ID, "2026-12-01", -450, TxnInput{Payee: "  CAFE "})
	addTx(t, f, ac.ID, "2026-12-02", -1999, TxnInput{Payee: "Corner market"})
	addTx(t, f, other.ID, "2026-12-03", 200000, TxnInput{Payee: "Pay"}) // another account does not count
	pv, err := f.l.PreviewImport(ctx, f.mo, ac.ID, FormatCSV, csv, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, r := range pv.Rows {
		got = append(got, r.Status)
	}
	if strings.Join(got, ",") != "duplicate,new,possible,new" {
		t.Fatalf("one existing coffee answers one imported coffee only: %v", got)
	}
	if pv.Rows[0].MatchID == "" || pv.Rows[2].MatchID == "" || pv.Currency != "USD" || pv.Mapping == nil || len(pv.Headers) != 3 {
		t.Fatalf("%+v", pv)
	}
	// a file that cannot be read yet comes back with its headers and what is wrong, so the columns can be chosen
	if pv2, err := f.l.PreviewImport(ctx, f.mo, ac.ID, FormatCSV, "Date,Note\n2026-12-01,x\n", nil); err != nil || pv2.Problem == "" || len(pv2.Rows) != 0 || len(pv2.Headers) != 2 || pv2.Mapping == nil {
		t.Fatalf("%+v %v", pv2, err)
	}
	// nothing was stored by looking
	if l, _ := f.l.Transactions(ctx, f.mo, ac.ID, "", "", 0); len(l) != 2 {
		t.Fatalf("a preview stored something: %d", len(l))
	}
	n, err := f.l.Import(ctx, f.mo, ImportInput{AccountID: ac.ID, ChangeID: cid(), Rows: []ImportRow{{Row: pv.Rows[1].Row}, {Row: pv.Rows[3].Row}}})
	if err != nil || n != 2 {
		t.Fatalf("%d %v", n, err)
	}
	// the same file again: every row is now found, the two coffees included
	pv, _ = f.l.PreviewImport(ctx, f.mo, ac.ID, FormatCSV, csv, nil)
	got = got[:0]
	for _, r := range pv.Rows {
		got = append(got, r.Status)
	}
	if strings.Join(got, ",") != "duplicate,duplicate,possible,duplicate" {
		t.Fatalf("a second import was not found out: %v", got)
	}
}

func TestBankIDsDecideAndDifferentIDsAreDifferentTransactions(t *testing.T) {
	f, ctx := newFx(t)
	ac := mustAccount(t, f, f.mo, "Checking", "USD", 0)
	pv, err := f.l.PreviewImport(ctx, f.mo, ac.ID, FormatOFX, ofxSGML, nil)
	if err != nil || len(pv.Rows) != 2 || pv.Rows[0].Status != RowNew {
		t.Fatalf("%+v %v", pv, err)
	}
	cat, _ := f.l.CreateCategory(ctx, f.mo, CategoryInput{Name: "Food", Flow: Expense, ChangeID: cid()})
	rows := []ImportRow{{Row: pv.Rows[0].Row, CategoryID: cat.ID}, {Row: pv.Rows[1].Row}}
	id := cid()
	for i := 0; i < 3; i++ { // a retry adds each row once
		if n, err := f.l.Import(ctx, f.mo, ImportInput{AccountID: ac.ID, ChangeID: id, Rows: rows}); err != nil || n != 2 {
			t.Fatalf("%d %v", n, err)
		}
	}
	l, _ := f.l.Transactions(ctx, f.mo, ac.ID, "", "", 0)
	if len(l) != 2 {
		t.Fatalf("a retry added rows twice: %d", len(l))
	}
	again, _ := f.l.PreviewImport(ctx, f.mo, ac.ID, FormatQFX, ofxSGML, nil)
	if again.Rows[0].Status != RowDuplicate || again.Rows[1].Status != RowDuplicate {
		t.Fatalf("%+v", again.Rows)
	}
	// the same day, amount and payee under a different bank id is a different transaction
	other := strings.Replace(ofxSGML, "A100", "B999", 1)
	pv, _ = f.l.PreviewImport(ctx, f.mo, ac.ID, FormatOFX, other, nil)
	if pv.Rows[0].Status != RowNew || pv.Rows[1].Status != RowDuplicate {
		t.Fatalf("%+v", pv.Rows)
	}
	// a file that repeats a bank id repeats one transaction
	twice := strings.Replace(ofxSGML, "A101", "A100", 1)
	pv, _ = f.l.PreviewImport(ctx, f.mo, ac.ID, FormatOFX, twice, nil)
	if pv.Rows[1].Status != RowDuplicate {
		t.Fatalf("%+v", pv.Rows)
	}
}

func TestImportsRefuseWhatTheyShould(t *testing.T) {
	f, ctx := newFx(t)
	usd := mustAccount(t, f, f.mo, "Checking", "USD", 0)
	if _, err := f.l.PreviewImport(ctx, f.mo, usd.ID, FormatOFX, ofxXML, nil); !errors.Is(err, ErrBad) || !strings.Contains(err.Error(), "never converts") {
		t.Fatalf("a euro statement into a dollar account: %v", err)
	}
	if _, err := f.l.PreviewImport(ctx, f.mo, usd.ID, "pdf", "x", nil); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	if _, err := f.l.PreviewImport(ctx, f.mo, usd.ID, FormatCSV, strings.Repeat("x", MaxImportBytes+1), nil); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	good := Row{Date: "2026-12-01", Amount: -100}
	for name, in := range map[string]ImportInput{
		"no rows":     {AccountID: usd.ID},
		"bad date":    {AccountID: usd.ID, Rows: []ImportRow{{Row: Row{Date: "x", Amount: 1}}}},
		"zero amount": {AccountID: usd.ID, Rows: []ImportRow{{Row: Row{Date: "2026-12-01"}}}},
		"huge amount": {AccountID: usd.ID, Rows: []ImportRow{{Row: Row{Date: "2026-12-01", Amount: MaxMinor + 1}}}},
		"no category": {AccountID: usd.ID, Rows: []ImportRow{{Row: good, CategoryID: "nope"}}},
		"second bad":  {AccountID: usd.ID, Rows: []ImportRow{{Row: good}, {Row: Row{Date: "x", Amount: 1}}}},
	} {
		in.ChangeID = cid()
		if _, err := f.l.Import(ctx, f.mo, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if l, _ := f.l.Transactions(ctx, f.mo, usd.ID, "", "", 0); len(l) != 0 {
		t.Fatalf("a bad import left rows behind: %d", len(l))
	}
	// private like the rest: an admin cannot preview into or import to someone else's account
	if _, err := f.l.PreviewImport(ctx, f.jules, usd.ID, FormatCSV, csvBank, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if _, err := f.l.Import(ctx, f.jules, ImportInput{AccountID: usd.ID, ChangeID: cid(), Rows: []ImportRow{{Row: good}}}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}
