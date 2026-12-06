package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestBillParts(t *testing.T) {
	for in, want := range map[string]int64{"85": 8500, "85.5": 8550, "1,200.05": 120005, "$12": 1200, ".5": 50} {
		if got, err := parseCents(in); err != nil || got != want {
			t.Errorf("parseCents(%q) = %d, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "abc", "1.234", "-5"} {
		if _, err := parseCents(bad); err == nil {
			t.Errorf("parseCents(%q) took it", bad)
		}
	}
	now := time.Date(2026, 2, 20, 9, 0, 0, 0, time.UTC)
	b := Bill{Day: 31, Cents: 100}
	billState(&b, now)
	if b.NextDue != "2026-02-28" || b.Status != "" { // February is short; 8 days away
		t.Fatalf("%+v", b)
	}
	b = Bill{Day: 25}
	billState(&b, now)
	if b.Status != "soon" {
		t.Fatalf("%+v", b)
	}
	b = Bill{Day: 3}
	billState(&b, now)
	if b.Status != "overdue" || b.NextDue != "2026-02-03" {
		t.Fatalf("%+v", b)
	}
	b = Bill{Day: 3, PaidFor: "2026-02"}
	billState(&b, now)
	if b.Status != "paid" || b.NextDue != "2026-03-03" {
		t.Fatalf("%+v", b)
	}
}

func TestBills(t *testing.T) {
	f := newDeleteFamily(t)
	e := f.e
	e.cookie = f.owner
	if code, _ := e.status("GET", "/api/budget/bills", f.mom, nil); code != 403 {
		t.Fatalf("Budget off: %d", code)
	}
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "ledger": true}, "setupDone": true})
	e.cookie = nil

	// Children can't see the family's money.
	if code, _ := e.status("GET", "/api/budget/bills", f.kid, nil); code != 403 {
		t.Fatalf("kid: %d", code)
	}
	if code, _ := e.status("POST", "/api/budget/bills", f.teen, map[string]any{"name": "Phone", "amount": "20", "day": 5}); code != 403 {
		t.Fatalf("teen: %d", code)
	}
	if code, _ := e.status("POST", "/api/budget/bills", f.mom, map[string]any{"name": "Rent", "amount": "x", "day": 1}); code != 400 {
		t.Fatalf("bad amount: %d", code)
	}
	if code, _ := e.status("POST", "/api/budget/bills", f.mom, map[string]any{"name": "Rent", "amount": "1,200", "day": 32}); code != 400 {
		t.Fatalf("bad day: %d", code)
	}
	code, out := e.status("POST", "/api/budget/bills", f.mom, map[string]any{"name": "Rent", "amount": "1,200", "day": 1})
	if code != 201 {
		t.Fatalf("add: %d %v", code, out)
	}
	e.status("POST", "/api/budget/bills", f.dad, map[string]any{"name": "Internet: fibre", "amount": "45.5", "day": 15})
	_, out = e.status("GET", "/api/budget/bills", f.dad, nil)
	bills := out["bills"].([]any)
	if len(bills) != 2 || out["monthly"] != "1245.50" {
		t.Fatalf("%v", out)
	}
	rent, net := bills[0].(map[string]any), bills[1].(map[string]any)
	if rent["id"] != "rent" || rent["canDelete"] != false || net["name"] != "Internet fibre" || net["canDelete"] != true {
		t.Fatalf("%v %v", rent, net)
	}

	// Anyone grown-up ticks it paid; only Mom (who added it) or an admin deletes it.
	code, out = e.status("PATCH", "/api/budget/bills/rent", f.dad, map[string]any{"paid": true})
	if code != 200 || out["bills"].([]any)[0].(map[string]any)["status"] != "paid" {
		t.Fatalf("paid: %d %v", code, out)
	}
	if code, _ := e.status("DELETE", "/api/budget/bills/rent", f.dad, nil); code != 403 {
		t.Fatalf("dad deletes mom's: %d", code)
	}
	if code, _ := e.status("DELETE", "/api/budget/bills/nope", f.mom, nil); code != 404 {
		t.Fatalf("missing: %d", code)
	}

	// The note is readable, and hand edits (a line it doesn't know, a hand-added bill) are kept.
	b, _ := os.ReadFile(e.app.billsPath())
	text := string(b)
	month := time.Now().Format("2006-01")
	if !strings.Contains(text, "- Rent: $1200.00, day 1, monthly, paid "+month+" %%by:"+f.momID+"%%") {
		t.Fatalf("%s", text)
	}
	os.WriteFile(e.app.billsPath(), []byte(text+"Just a note.\n- Water: 30, due on the 2nd\n- Electric: $120, day 15, monthly\n- Insurance: $600, day 1, yearly\n"), 0o644)
	_, out = e.status("GET", "/api/budget/bills", f.mom, nil)
	if len(out["bills"].([]any)) != 4 { // Rent, Internet, Water, Electric (Insurance isn't monthly: left alone)
		t.Fatalf("%v", out)
	}
	// Water has no creator: only an admin (Gran) in Admin Mode may delete it.
	if code, _ := e.status("DELETE", "/api/budget/bills/water", f.mom, nil); code != 403 {
		t.Fatalf("legacy: %d", code)
	}
	if code, _ := e.status("DELETE", "/api/budget/bills/water", f.gran, nil); code != 403 {
		t.Fatalf("admin, Admin Mode off: %d", code)
	}
	if code, _ := e.status("DELETE", "/api/budget/bills/water?adminMode=1", f.gran, nil); code != 200 {
		t.Fatalf("admin in Admin Mode: %d", code)
	}
	if code, _ := e.status("DELETE", "/api/budget/bills/rent", f.mom, nil); code != 200 {
		t.Fatalf("mom: %d", code)
	}
	b, _ = os.ReadFile(e.app.billsPath())
	if !strings.Contains(string(b), "Just a note.") || strings.Contains(string(b), "Rent") || strings.Contains(string(b), "Water") || !strings.Contains(string(b), "- Insurance: $600, day 1, yearly") {
		t.Fatalf("%s", b)
	}
}
