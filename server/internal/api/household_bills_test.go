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

// The family's bills are for grown-ups: they see, add, change and note payments; a teenager sees nothing;
// anyone deletes only what they added, a Group Admin anything; nobody's personal ledger shows in them or
// the other way round, and a family bill never links or adds an expense.
func TestHouseholdBillsAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "h.db"))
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
	pat, _ := svc.CreateAccount(ctx, "Pat", pw)
	mo, _ := svc.CreateAccount(ctx, "Moss", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	ps := policy.NewService(db, cat, time.Now)
	invP, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
	mp, err := gs.Accept(ctx, pat.ID, invP.Token, "Pat")
	if err != nil {
		t.Fatal(err)
	}
	if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, mp.MembershipID, "adult"); err != nil {
		t.Fatal(err)
	}
	invM, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
	mm, err := gs.Accept(ctx, mo.ID, invM.Token, "Moss")
	if err != nil {
		t.Fatal(err)
	}
	if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, mm.MembershipID, "teenager"); err != nil {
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
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs,
		Ledger:         &ledger.Service{Records: rs, Allow: allow},
		HouseholdBills: &ledger.Service{Records: rs, Allow: allow, Household: true}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	pt, _ := svc.Login(ctx, "Pat", pw, "phone", "web")
	mt, _ := svc.Login(ctx, "Moss", pw, "phone", "web")
	hb := "/v1/groups/" + cedar.GroupID + "/household-bills"
	pb := "/v1/groups/" + cedar.GroupID + "/ledger/bills"
	bill := func(name, id string) map[string]any {
		return map[string]any{"name": name, "currency": "USD", "amount": 8000, "start": "2026-12-20", "rule": "FREQ=MONTHLY", "changeId": id}
	}

	if rec := do(h, "GET", hb, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	var b LedgerBill
	rec := do(h, "POST", hb, jt.Token, bill("Electric", "hb1"))
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	if rec.Code != 201 || b.Id == "" {
		t.Fatalf("a Group Admin adding: %d %s", rec.Code, rec.Body)
	}
	// a grown-up sees it and notes a payment by hand
	var list LedgerBillList
	rec = do(h, "GET", hb, pt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Bills) != 1 {
		t.Fatalf("an adult should see the family's bill: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", hb+"/"+b.Id+"/payments", pt.Token, map[string]any{"occurrence": "2026-12-20", "amount": 3000, "date": "2026-12-21", "changeId": "hp1"}); rec.Code != 201 {
		t.Fatalf("an adult noting a payment: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PUT", hb+"/"+b.Id, pt.Token, map[string]any{"name": "Electric", "amount": 9000, "start": "2026-12-20", "rule": "FREQ=MONTHLY", "effectiveFrom": "2027-01-01", "changeId": "hb2"}); rec.Code != 200 {
		t.Fatalf("an adult changing a bill: %d %s", rec.Code, rec.Body)
	}
	// nobody's accounts are reachable from a family bill
	if rec := do(h, "POST", hb+"/"+b.Id+"/payments", pt.Token, map[string]any{"occurrence": "2026-12-20", "amount": 100, "date": "2026-12-21", "newEntry": map[string]any{"accountId": "x"}, "changeId": "hp2"}); rec.Code != 400 {
		t.Fatalf("a family bill added an expense: %d", rec.Code)
	}
	// a teenager sees nothing and cannot add
	rec = do(h, "GET", hb, mt.Token, nil)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "Electric") {
		t.Fatalf("a teenager saw the family's bills: %d %s", rec.Code, rec.Body)
	}
	rec = do(h, "GET", hb+"/occurrences", mt.Token, nil)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "Electric") {
		t.Fatalf("a teenager saw a due date: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", hb, mt.Token, bill("Sneaky", "hb3")); rec.Code != 403 {
		t.Fatalf("a teenager added a family bill: %d", rec.Code)
	}
	// deleting: Pat cannot remove Jules's bill; Jules, a Group Admin, can remove anything
	if rec := do(h, "DELETE", hb+"/"+b.Id, pt.Token, nil); rec.Code == 204 {
		t.Fatal("an adult removed a bill someone else added")
	}
	// a chore ahead of each due date: family bills may name people, personal bills may not, and the lead is checked
	ch := bill("Water", "hb4")
	ch["choreLead"], ch["choreAssignees"] = 3, []string{mp.MembershipID}
	var cb LedgerBill
	rec = do(h, "POST", hb, jt.Token, ch)
	_ = json.Unmarshal(rec.Body.Bytes(), &cb)
	if rec.Code != 201 || cb.ChoreLead == nil || *cb.ChoreLead != 3 || cb.ChoreAssignees == nil || len(*cb.ChoreAssignees) != 1 {
		t.Fatalf("a family bill with a chore: %d %s", rec.Code, rec.Body)
	}
	bad := bill("Gas", "hb5")
	bad["choreLead"] = 2
	if rec := do(h, "POST", hb, jt.Token, bad); rec.Code != 400 {
		t.Fatalf("a lead of two days: %d", rec.Code)
	}
	own := bill("Own water", "pb2")
	own["choreLead"], own["choreAssignees"] = 3, []string{mp.MembershipID}
	if rec := do(h, "POST", pb, jt.Token, own); rec.Code != 400 {
		t.Fatalf("a personal bill named someone for its chore: %d", rec.Code)
	}
	own["choreAssignees"] = []string{}
	if rec := do(h, "POST", pb, jt.Token, own); rec.Code != 201 || !strings.Contains(rec.Body.String(), `"choreLead":3`) {
		t.Fatalf("a personal bill with a private chore: %d %s", rec.Code, rec.Body)
	}
	// the look ahead: the family's bills show what falls due, a teenager sees nothing, the days are checked
	var fc LedgerForecast
	rec = do(h, "GET", hb+"/forecast?days=30&period=week", pt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &fc)
	if rec.Code != 200 || len(fc.Items) == 0 || fc.Period != "week" || len(fc.Accounts) != 0 {
		t.Fatalf("the family's forecast: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", hb+"/forecast", mt.Token, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "Water") {
		t.Fatalf("a teenager saw the family's forecast: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", hb+"/forecast?days=3", pt.Token, nil); rec.Code != 400 {
		t.Fatalf("a window of three days: %d", rec.Code)
	}
	if rec := do(h, "GET", hb+"/forecast?days=x", pt.Token, nil); rec.Code != 400 {
		t.Fatalf("days that is not a number: %d", rec.Code)
	}
	// a pay schedule: private to a person, counted in their own forecast, never in the family's
	pays := "/v1/groups/" + cedar.GroupID + "/ledger/pays"
	var pay LedgerPay
	rec = do(h, "POST", pays, jt.Token, map[string]any{"name": "Job", "currency": "USD", "amount": 50000, "start": "2026-12-30", "rule": "FREQ=MONTHLY", "changeId": "py1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &pay)
	if rec.Code != 201 || pay.Id == "" || pay.Amount != 50000 {
		t.Fatalf("adding a pay schedule: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", pays, jt.Token, map[string]any{"name": "Job", "currency": "USD", "amount": 0, "start": "2026-12-30", "changeId": "py2"}); rec.Code != 400 {
		t.Fatalf("a pay of nothing: %d", rec.Code)
	}
	if rec := do(h, "GET", pays, pt.Token, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "Job") {
		t.Fatalf("another person saw a pay schedule: %d %s", rec.Code, rec.Body)
	}
	fc = LedgerForecast{}
	rec = do(h, "GET", pb+"/forecast?days=60", jt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &fc)
	if rec.Code != 200 || fc.Income == nil || len(*fc.Income) == 0 {
		t.Fatalf("the person's own forecast: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", hb+"/forecast?days=60", jt.Token, nil); strings.Contains(rec.Body.String(), `"name":"Job"`) {
		t.Fatalf("pay showed in the family's forecast: %s", rec.Body)
	}
	if rec := do(h, "PUT", pays+"/"+pay.Id, pt.Token, map[string]any{"name": "x", "amount": 1, "start": "2026-12-30", "changeId": "py3"}); rec.Code != 404 {
		t.Fatalf("another person changing it: %d", rec.Code)
	}
	if rec := do(h, "DELETE", pays+"/"+pay.Id, jt.Token, nil); rec.Code != 204 {
		t.Fatalf("removing it: %d", rec.Code)
	}
	if rec := do(h, "DELETE", hb+"/"+cb.Id, jt.Token, nil); rec.Code != 204 {
		t.Fatalf("removing the chore bill: %d", rec.Code)
	}
	// the personal ledger and the family's bills stay apart, in both directions
	if rec := do(h, "GET", pb, jt.Token, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "Electric") {
		t.Fatalf("a family bill showed in a personal ledger: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", pb, jt.Token, bill("Own phone", "pb1")); rec.Code != 201 {
		t.Fatalf("a personal bill: %d %s", rec.Code, rec.Body)
	}
	rec = do(h, "GET", hb, jt.Token, nil)
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "Own phone") {
		t.Fatalf("a personal bill showed among the family's: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "DELETE", hb+"/"+b.Id, jt.Token, nil); rec.Code != 204 {
		t.Fatalf("a Group Admin removing: %d", rec.Code)
	}

	// subscriptions follow the same rules, at their own address in both ledgers
	sub := map[string]any{"name": "Films", "currency": "USD", "cycle": "monthly", "amount": 1599, "renews": "2027-01-05", "changeId": "hs1"}
	var sv LedgerSubscription
	rec = do(h, "POST", hb+"/subscriptions", jt.Token, sub)
	_ = json.Unmarshal(rec.Body.Bytes(), &sv)
	if rec.Code != 201 || sv.Annual != 19188 || sv.Monthly != 1599 || len(sv.Prices) != 1 {
		t.Fatalf("a family subscription: %d %s", rec.Code, rec.Body)
	}
	var sl LedgerSubscriptionList
	rec = do(h, "GET", hb+"/subscriptions", pt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &sl)
	if rec.Code != 200 || len(sl.Subscriptions) != 1 || len(sl.Totals) != 1 || sl.Totals[0].Annual != 19188 {
		t.Fatalf("an adult should see it: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", hb+"/subscriptions", mt.Token, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "Films") {
		t.Fatalf("a teenager saw a family subscription: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", hb+"/subscriptions", mt.Token, map[string]any{"name": "Sneaky", "currency": "USD", "cycle": "monthly", "amount": 100, "renews": "2027-01-05", "changeId": "hs2"}); rec.Code != 403 {
		t.Fatalf("a teenager added a family subscription: %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/ledger/subscriptions", jt.Token, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "Films") {
		t.Fatalf("a family subscription showed in a personal ledger: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "PUT", hb+"/subscriptions/"+sv.Id, pt.Token, map[string]any{"name": "Films", "cycle": "monthly", "amount": 1799, "renews": "2027-01-05", "state": "plan_to_cancel", "changeId": "hs3"}); rec.Code != 200 {
		t.Fatalf("an adult changing the price: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "DELETE", hb+"/subscriptions/"+sv.Id, pt.Token, nil); rec.Code == 204 {
		t.Fatal("an adult removed a subscription someone else added")
	}
	if rec := do(h, "DELETE", hb+"/subscriptions/"+sv.Id, jt.Token, nil); rec.Code != 204 {
		t.Fatalf("a Group Admin removing: %d", rec.Code)
	}
}
