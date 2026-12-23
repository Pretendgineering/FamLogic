package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/chores"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/rewards"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestRewardsAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "t.db"))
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
	robin, _ := svc.CreateAccount(ctx, "Robin", pw)
	casey, _ := svc.CreateAccount(ctx, "Casey", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	ps := policy.NewService(db, cat, time.Now)
	mem := map[string]string{"Jules": cedar.MembershipID}
	for _, who := range []struct{ id, name, preset string }{{robin.ID, "Robin", "adult"}, {casey.ID, "Casey", "younger_child"}} {
		inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
		m, err := gs.Accept(ctx, who.id, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		mem[who.name] = m.MembershipID
		if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	master, _ := crypto.NewKey()
	kr, _ := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	clock := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	now := func() time.Time { return clock }
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	ts := &tasks.Service{DB: db, Records: rs, Allow: allow, Now: now}
	rw := &rewards.Service{DB: db, Allow: allow, Now: now}
	cs := &chores.Service{DB: db, Tasks: ts, Jobs: &jobs.Engine{DB: db, Now: now}, Allow: allow, Now: now, Rewards: rw}
	cs.Register()
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Tasks: ts, Chores: cs, Rewards: rw})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/rewards"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }

	if rec := do(h, "GET", g+"/catalog", "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/catalog", ct.Token, map[string]any{"title": "Everything", "cost": 1}); rec.Code != 403 {
		t.Fatalf("a child added a reward: %d", rec.Code)
	}
	var item RewardItem
	rec := do(h, "POST", g+"/catalog", jt.Token, map[string]any{"title": "Movie night pick", "cost": 3})
	read(rec.Body.Bytes(), &item)
	if rec.Code != 201 || item.Approval != RewardItemApprovalRequired {
		t.Fatalf("add: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/catalog", jt.Token, map[string]any{"title": "", "cost": 3}); rec.Code != 400 {
		t.Fatalf("nameless: %d", rec.Code)
	}
	// Stars arrive from an adult adjustment, with a reason.
	adj := map[string]any{"memberId": mem["Casey"], "amount": 3, "reason": "helped with the move", "changeId": "a1"}
	if rec := do(h, "POST", g+"/adjust", ct.Token, adj); rec.Code != 403 {
		t.Fatalf("a child adjusted: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/adjust", rt.Token, adj); rec.Code != 200 {
		t.Fatalf("adjust: %d %s", rec.Code, rec.Body.String())
	}
	var bal RewardBalance
	read(do(h, "GET", g+"/balance", ct.Token, nil).Body.Bytes(), &bal)
	if bal.Balance != 3 {
		t.Fatalf("balance %+v", bal)
	}
	if rec := do(h, "GET", g+"/balance?member="+mem["Robin"], ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child read an adult's balance: %d", rec.Code)
	}
	// Casey asks; the request waits; Robin approves; the stars go once.
	var req RewardRequest
	rec = do(h, "POST", g+"/requests", ct.Token, map[string]any{"itemId": item.Id, "changeId": "r1"})
	read(rec.Body.Bytes(), &req)
	if rec.Code != 201 || req.Status != RewardRequestStatusPending {
		t.Fatalf("request: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/requests/"+req.Id+"/approve", ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child approved: %d", rec.Code)
	}
	for i := 0; i < 2; i++ {
		if rec := do(h, "POST", g+"/requests/"+req.Id+"/approve", rt.Token, nil); rec.Code != 200 {
			t.Fatalf("approve %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	read(do(h, "GET", g+"/balance", ct.Token, nil).Body.Bytes(), &bal)
	if bal.Balance != 0 {
		t.Fatalf("balance after approval %+v", bal)
	}
	if rec := do(h, "POST", g+"/requests/"+req.Id+"/decline", rt.Token, map[string]any{"reason": "late"}); rec.Code != 200 && rec.Code != 409 {
		t.Fatalf("decline after approval: %d", rec.Code)
	}
	// A correction brings the exact balance back, with its reason.
	var led RewardLedger
	read(do(h, "GET", g+"/ledger", ct.Token, nil).Body.Bytes(), &led)
	var debit string
	for _, e := range led.Entries {
		if e.Kind == RewardEntryKind("redeem") {
			debit = e.Id
		}
	}
	if debit == "" {
		t.Fatalf("no debit in %+v", led)
	}
	if rec := do(h, "POST", g+"/ledger/"+debit+"/reverse", rt.Token, map[string]any{"reason": ""}); rec.Code != 400 {
		t.Fatalf("a correction without a reason: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/ledger/"+debit+"/reverse", rt.Token, map[string]any{"reason": "outing cancelled"}); rec.Code != 200 {
		t.Fatalf("reverse: %d %s", rec.Code, rec.Body.String())
	}
	read(do(h, "GET", g+"/balance", ct.Token, nil).Body.Bytes(), &bal)
	if bal.Balance != 3 {
		t.Fatalf("balance after correction %+v", bal)
	}
	// Overspending is a conflict, not a negative balance.
	if rec := do(h, "POST", g+"/adjust", rt.Token, map[string]any{"memberId": mem["Casey"], "amount": -9, "reason": "x", "changeId": "a2"}); rec.Code != 409 {
		t.Fatalf("overdraw: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/catalog/"+item.Id, jt.Token, nil); rec.Code != 204 {
		t.Fatalf("retire: %d", rec.Code)
	}
	var cat2 RewardCatalog
	read(do(h, "GET", g+"/catalog", ct.Token, nil).Body.Bytes(), &cat2)
	if len(cat2.Items) != 0 {
		t.Fatalf("retired reward still offered: %+v", cat2)
	}
	// The chores queue is for approvers only.
	if rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/chores/pending", ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child read the queue: %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/chores/pending", rt.Token, nil); rec.Code != 200 {
		t.Fatalf("queue: %d", rec.Code)
	}
	// Habits: off by default, deductions a second switch, reasons private to the ledger.
	var hs HabitSettings
	read(do(h, "GET", g+"/habits/settings", ct.Token, nil).Body.Bytes(), &hs)
	if hs.Enabled || hs.Deductions {
		t.Fatalf("habits on by default: %+v", hs)
	}
	if rec := do(h, "PUT", g+"/habits/settings", ct.Token, map[string]any{"enabled": true, "deductions": true}); rec.Code != 403 {
		t.Fatalf("a child switched habits on: %d", rec.Code)
	}
	if rec := do(h, "PUT", g+"/habits/settings", jt.Token, map[string]any{"enabled": true, "deductions": true}); rec.Code != 200 {
		t.Fatalf("switch on: %d %s", rec.Code, rec.Body.String())
	}
	var hab Habit
	rec = do(h, "POST", g+"/habits", jt.Token, map[string]any{"title": "Toys left out", "kind": "deduct", "points": 5})
	read(rec.Body.Bytes(), &hab)
	if rec.Code != 201 {
		t.Fatalf("add habit: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/habits/"+hab.Id+"/record", ct.Token, map[string]any{"memberId": mem["Robin"], "reason": "x", "changeId": "h0"}); rec.Code != 403 {
		t.Fatalf("a child recorded a deduction: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/habits/"+hab.Id+"/record", rt.Token, map[string]any{"memberId": mem["Casey"], "changeId": "h1"}); rec.Code != 400 {
		t.Fatalf("a deduction without a reason: %d", rec.Code)
	}
	var ent RewardEntry
	rec = do(h, "POST", g+"/habits/"+hab.Id+"/record", rt.Token, map[string]any{"memberId": mem["Casey"], "reason": "left on the stairs", "changeId": "h2"})
	read(rec.Body.Bytes(), &ent)
	if rec.Code != 200 || ent.Amount != -3 {
		t.Fatalf("record: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/habits/"+hab.Id+"/record", rt.Token, map[string]any{"memberId": mem["Casey"], "reason": "again", "changeId": "h3"}); rec.Code != 409 {
		t.Fatalf("took from nothing: %d", rec.Code)
	}
	var list HabitList
	read(do(h, "GET", g+"/habits", ct.Token, nil).Body.Bytes(), &list)
	if len(list.Habits) != 0 {
		t.Fatalf("a child sees the deduction list: %+v", list)
	}
	// Trades: listed for everyone, decided by the right people.
	cg := "/v1/groups/" + cedar.GroupID + "/chores/trades"
	if rec := do(h, "GET", cg, ct.Token, nil); rec.Code != 200 {
		t.Fatalf("trades: %d", rec.Code)
	}
	if rec := do(h, "POST", cg+"/nope/accept", ct.Token, nil); rec.Code != 404 {
		t.Fatalf("unknown trade: %d", rec.Code)
	}
	if rec := do(h, "POST", cg+"/nope/approve", ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child approved a trade: %d", rec.Code)
	}
	if rec := do(h, "POST", cg+"/nope/reject", rt.Token, map[string]any{"reason": ""}); rec.Code != 400 {
		t.Fatalf("reject without a reason: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/groups/"+cedar.GroupID+"/chores/occurrences/nope/trade", ct.Token, map[string]any{"recipient": mem["Robin"], "changeId": "t1"}); rec.Code != 404 {
		t.Fatalf("offer on nothing: %d", rec.Code)
	}
	// Fairness is for authorised adults only.
	fg := "/v1/groups/" + cedar.GroupID + "/chores/fairness"
	if rec := do(h, "GET", fg, ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a child read the fairness view: %d", rec.Code)
	}
	var fair ChoreFairness
	rec = do(h, "GET", fg+"?measure=count", rt.Token, nil)
	read(rec.Body.Bytes(), &fair)
	if rec.Code != 200 || len(fair.Members) != 3 {
		t.Fatalf("fairness: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", fg+"?measure=speed", rt.Token, nil); rec.Code != 400 {
		t.Fatalf("unknown measure: %d", rec.Code)
	}
	if rec := do(h, "PUT", fg+"/measure", ct.Token, map[string]any{"measure": "minutes"}); rec.Code != 403 {
		t.Fatalf("a child set the measure: %d", rec.Code)
	}
	if rec := do(h, "PUT", fg+"/measure", rt.Token, map[string]any{"measure": "minutes"}); rec.Code != 200 {
		t.Fatalf("set measure: %d", rec.Code)
	}
}
