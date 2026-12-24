package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/ledger"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestLedgerAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	jules, _ := svc.CreateAccount(ctx, "Jules", pw)
	mo, _ := svc.CreateAccount(ctx, "Moss", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	ps := policy.NewService(db, cat, time.Now)
	inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
	m, err := gs.Accept(ctx, mo.ID, inv.Token, "Moss")
	if err != nil {
		t.Fatal(err)
	}
	if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, "teenager"); err != nil {
		t.Fatal(err)
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	mk, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(ctx, db, mk, nil, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	rs := &records.Service{DB: db, Seal: kr, Now: time.Now, Allow: allow}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Ledger: &ledger.Service{Records: rs, Allow: allow}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	mt, _ := svc.Login(ctx, "Moss", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/ledger"
	if rec := do(h, "GET", g+"/accounts", "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	var ac LedgerAccount
	rec := do(h, "POST", g+"/accounts", mt.Token, map[string]any{"name": "Wallet", "kind": "cash", "currency": "USD", "opening": 5000, "changeId": "a1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &ac)
	if rec.Code != 201 || ac.Currency != "USD" || ac.Opening != 5000 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/accounts", mt.Token, map[string]any{"name": "Odd", "kind": "cash", "currency": "ZZZ", "changeId": "a2"}); rec.Code != 400 {
		t.Fatalf("an unknown currency: %d", rec.Code)
	}
	var food LedgerCategory
	rec = do(h, "POST", g+"/categories", mt.Token, map[string]any{"name": "Food", "flow": "expense", "changeId": "k1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &food)
	var fun LedgerCategory
	rec = do(h, "POST", g+"/categories", mt.Token, map[string]any{"name": "Fun", "flow": "expense", "changeId": "k2"})
	_ = json.Unmarshal(rec.Body.Bytes(), &fun)
	if food.Id == "" || fun.Id == "" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var tx LedgerTransaction
	rec = do(h, "POST", g+"/transactions", mt.Token, map[string]any{"accountId": ac.Id, "date": "2026-12-10", "amount": -1001, "payee": "Cafe", "splitEvenly": []string{food.Id, fun.Id}, "changeId": "t1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &tx)
	if rec.Code != 201 || tx.Splits == nil || len(*tx.Splits) != 2 || (*tx.Splits)[0].Amount != -501 || (*tx.Splits)[1].Amount != -500 {
		t.Fatalf("an odd cent is not lost: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/transactions", mt.Token, map[string]any{"accountId": ac.Id, "date": "2026-12-10", "amount": -1001, "splits": []map[string]any{{"categoryId": food.Id, "amount": -500}, {"categoryId": fun.Id, "amount": -500}}, "changeId": "t2"}); rec.Code != 400 {
		t.Fatalf("a split that is a cent short: %d", rec.Code)
	}
	var list LedgerAccountList
	rec = do(h, "GET", g+"/accounts", mt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Accounts) != 1 || list.Accounts[0].Balance != 3999 || len(list.Totals) != 1 || len(list.Currencies) < 10 {
		t.Fatalf("%s", rec.Body)
	}
	// Jules is a Group Admin and sees nothing: no accounts, no transactions, no sign one exists.
	for _, path := range []string{"/accounts", "/categories", "/transactions", "/transactions?accountId=" + ac.Id} {
		rec := do(h, "GET", g+path, jt.Token, nil)
		body := rec.Body.String()
		if strings.Contains(body, "Wallet") || strings.Contains(body, "Cafe") || strings.Contains(body, "Food") || strings.Contains(body, "3999") {
			t.Fatalf("%s showed the owner's data to an admin: %d %s", path, rec.Code, body)
		}
	}
	if rec := do(h, "GET", g+"/transactions?accountId="+ac.Id, jt.Token, nil); rec.Code != 404 {
		t.Fatalf("an admin reached an account: %d", rec.Code)
	}
	if rec := do(h, "PUT", g+"/transactions/"+tx.Id, jt.Token, map[string]any{"date": "2026-12-10", "amount": -1, "changeId": "x"}); rec.Code != 404 {
		t.Fatalf("an admin changed a transaction: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/transactions/"+tx.Id, jt.Token, nil); rec.Code != 404 {
		t.Fatalf("an admin deleted a transaction: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/accounts", jt.Token, map[string]any{"name": "Jules", "kind": "cash", "currency": "USD", "changeId": "j1"}); rec.Code != 201 {
		// A Group Admin holds every grant, so may keep a ledger of their own.
		t.Fatalf("%d", rec.Code)
	}
	rec = do(h, "GET", g+"/accounts", mt.Token, nil)
	if strings.Contains(rec.Body.String(), "\"Jules\"") {
		t.Fatalf("one person's accounts showed in another's ledger: %s", rec.Body)
	}
	if rec := do(h, "DELETE", g+"/transactions/"+tx.Id, mt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "POST", g+"/transfers", mt.Token, map[string]any{"fromAccountId": ac.Id, "toAccountId": ac.Id, "date": "2026-12-11", "amount": 5, "changeId": "x1"}); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	// Budgets and goals are private too, and a split of an odd amount loses nothing.
	var bd LedgerBudget
	rec = do(h, "POST", g+"/budgets", mt.Token, map[string]any{"name": "Dec", "currency": "USD", "period": "month", "rollover": true, "since": "2026-11-01", "lines": []map[string]any{{"categoryId": food.Id, "limit": 30000}}, "changeId": "b1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &bd)
	if rec.Code != 201 || bd.Id == "" || !bd.Rollover || len(bd.Lines) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/budgets", mt.Token, map[string]any{"name": "Bad", "currency": "USD", "period": "month", "lines": []map[string]any{{"categoryId": food.Id, "limit": 0}}, "changeId": "b2"}); rec.Code != 400 {
		t.Fatalf("a zero limit: %d", rec.Code)
	}
	var rep LedgerBudgetReport
	rec = do(h, "GET", g+"/budgets/"+bd.Id+"/report?day=2026-12-15", mt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &rep)
	if rec.Code != 200 || rep.Start != "2026-12-01" || len(rep.Lines) != 1 || rep.Lines[0].Carry != 30000 || rep.Lines[0].Available != 60000 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var goal LedgerGoal
	rec = do(h, "POST", g+"/goals", mt.Token, map[string]any{"name": "Bike", "currency": "USD", "target": 10001, "deadline": "2099-12-31", "changeId": "g1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &goal)
	if rec.Code != 201 || goal.Id == "" || goal.Plan == nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var sum int64
	for _, p := range *goal.Plan {
		sum += p
	}
	if sum != 10001 {
		t.Fatalf("the plan does not add up: %d", sum)
	}
	rec = do(h, "POST", g+"/goals/"+goal.Id+"/contributions", mt.Token, map[string]any{"date": "2026-12-20", "amount": 2501, "changeId": "gc1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &goal)
	if rec.Code != 201 || goal.Saved != 2501 || goal.Permille != 250 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	for _, path := range []string{"/budgets", "/goals"} {
		if body := do(h, "GET", g+path, jt.Token, nil).Body.String(); strings.Contains(body, "Dec") || strings.Contains(body, "Bike") {
			t.Fatalf("%s showed the owner's plans to an admin: %s", path, body)
		}
	}
	if rec := do(h, "GET", g+"/budgets/"+bd.Id+"/report", jt.Token, nil); rec.Code != 404 {
		t.Fatalf("an admin read a budget report: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/goals/"+goal.Id+"/contributions", jt.Token, map[string]any{"date": "2026-12-20", "amount": 5, "changeId": "gc2"}); rec.Code != 404 {
		t.Fatalf("an admin paid into a goal: %d", rec.Code)
	}
	// Importing a statement: the preview stores nothing and finds duplicates, the import adds the chosen rows once.
	var wallet LedgerAccount
	rec = do(h, "POST", g+"/accounts", mt.Token, map[string]any{"name": "Bank", "kind": "checking", "currency": "USD", "changeId": "ia1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &wallet)
	csv := "Date,Description,Amount\n2026-12-01,Cafe,-4.50\n2026-12-02,Pay,2000.00\n"
	var pv LedgerImportPreview
	rec = do(h, "POST", g+"/imports/preview", mt.Token, map[string]any{"accountId": wallet.Id, "format": "csv", "content": csv})
	_ = json.Unmarshal(rec.Body.Bytes(), &pv)
	if rec.Code != 200 || len(pv.Rows) != 2 || pv.Rows[0].Status != "new" || pv.Rows[0].Amount != -450 || pv.Mapping == nil || pv.Headers == nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if body := do(h, "GET", g+"/transactions?accountId="+wallet.Id, mt.Token, nil).Body.String(); strings.Contains(body, "Cafe") {
		t.Fatalf("a preview stored a row: %s", body)
	}
	chosen := []map[string]any{{"date": "2026-12-01", "amount": -450, "payee": "Cafe"}, {"date": "2026-12-02", "amount": 200000, "payee": "Pay"}}
	for i := 0; i < 2; i++ {
		rec = do(h, "POST", g+"/imports", mt.Token, map[string]any{"accountId": wallet.Id, "rows": chosen, "changeId": "imp1"})
		if rec.Code != 201 || !strings.Contains(rec.Body.String(), `"added":2`) {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	}
	rec = do(h, "POST", g+"/imports/preview", mt.Token, map[string]any{"accountId": wallet.Id, "format": "csv", "content": csv})
	_ = json.Unmarshal(rec.Body.Bytes(), &pv)
	if pv.Rows[0].Status != "duplicate" || pv.Rows[1].Status != "duplicate" {
		t.Fatalf("a second import was not found out: %s", rec.Body)
	}
	rec = do(h, "POST", g+"/imports/preview", mt.Token, map[string]any{"accountId": wallet.Id, "format": "csv", "content": "Date,Note\n2026-12-01,x\n"})
	_ = json.Unmarshal(rec.Body.Bytes(), &pv)
	if rec.Code != 200 || pv.Problem == nil || len(pv.Rows) != 0 || pv.Headers == nil {
		t.Fatalf("a file that cannot be read yet gives its headers: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/imports/preview", mt.Token, map[string]any{"accountId": wallet.Id, "format": "pdf", "content": "x"}); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "POST", g+"/imports/preview", jt.Token, map[string]any{"accountId": wallet.Id, "format": "csv", "content": csv}); rec.Code != 404 {
		t.Fatalf("an admin previewed into someone's account: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/imports", jt.Token, map[string]any{"accountId": wallet.Id, "rows": chosen, "changeId": "imp2"}); rec.Code != 404 {
		t.Fatalf("an admin imported into someone's account: %d", rec.Code)
	}
	// Bills: made, listed with their due dates, paid in part, corrected, and invisible to a Group Admin.
	due := time.Now().UTC().AddDate(0, 0, 3).Format("2006-01-02")
	rec = do(h, "POST", g+"/bills", mt.Token, map[string]any{"name": "Power", "currency": "USD", "amount": 8000, "start": due, "rule": "FREQ=MONTHLY", "autopay": true, "portalUrl": "https://pay.example/x", "changeId": "bill-1"})
	var bill LedgerBill
	_ = json.Unmarshal(rec.Body.Bytes(), &bill)
	if rec.Code != 201 || bill.Id == "" || len(bill.Terms) != 1 || bill.DueSoonDays != 5 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/bills", mt.Token, map[string]any{"name": "Bad", "currency": "USD", "amount": 1, "start": due, "portalUrl": "http://pay.example", "changeId": "bill-2"}); rec.Code != 400 {
		t.Fatalf("an http payment link: %d", rec.Code)
	}
	var occs LedgerBillOccurrenceList
	rec = do(h, "GET", g+"/bills/occurrences", mt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &occs)
	if rec.Code != 200 || len(occs.Occurrences) < 2 || occs.Occurrences[0].Date != due || occs.Occurrences[0].Status != "due_soon" || !occs.Occurrences[0].Autopay || occs.Occurrences[0].Outstanding != 8000 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var one LedgerBillOccurrence
	rec = do(h, "POST", g+"/bills/"+bill.Id+"/payments", mt.Token, map[string]any{"occurrence": due, "amount": 3000, "date": due, "newEntry": map[string]any{"accountId": wallet.Id}, "changeId": "bpay-1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &one)
	if rec.Code != 201 || one.Status != "partial" || one.Paid != 3000 || one.Outstanding != 5000 || len(one.Payments) != 1 || !one.Payments[0].Linked {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", g+"/bills/"+bill.Id+"/payments", mt.Token, map[string]any{"occurrence": due, "amount": 5001, "date": due, "changeId": "bpay-2"}); rec.Code != 400 {
		t.Fatalf("more than is left: %d", rec.Code)
	}
	rec = do(h, "PUT", g+"/bills/"+bill.Id+"/occurrences/"+due, mt.Token, map[string]any{"state": "disputed", "changeId": "bmark-1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &one)
	if rec.Code != 200 || one.Status != "partial" && one.Status != "disputed" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = do(h, "DELETE", g+"/bills/"+bill.Id+"/payments/"+one.Payments[0].Id, mt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &one)
	if rec.Code != 200 || one.Paid != 0 || one.Status != "disputed" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	for _, c := range []struct{ m, p string }{{"GET", "/bills"}, {"GET", "/bills/occurrences"}} {
		if body := do(h, c.m, g+c.p, jt.Token, nil).Body.String(); strings.Contains(body, "Power") {
			t.Fatalf("an admin saw a bill: %s", body)
		}
	}
	if rec := do(h, "POST", g+"/bills/"+bill.Id+"/payments", jt.Token, map[string]any{"occurrence": due, "amount": 1, "date": due, "changeId": "bpay-9"}); rec.Code != 404 {
		t.Fatalf("an admin paid someone's bill: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/bills/"+bill.Id, jt.Token, nil); rec.Code != 404 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/bills/"+bill.Id, mt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
}
