package api

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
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

// Every Budget address in the contract (the personal ledger and the family's bills) must be served: the web and
// Android clients are built from the contract, so an address the server does not answer is a screen that fails
// with "not found" in use while every mock passes. A request with made-up ids may be refused for many reasons,
// but never because there is no such route (the router's own plain "404 page not found") or no such method (405).
func TestEveryBudgetAddressInTheContractIsServed(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "r.db"))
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
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	ps := policy.NewService(db, cat, time.Now)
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
	tok, _ := svc.Login(ctx, "Jules", pw, "phone", "web")

	pathRe := regexp.MustCompile(`^  (/v1/groups/\{groupId\}/(?:ledger|household-bills)[^:]*):$`)
	methodRe := regexp.MustCompile(`^    (get|post|put|patch|delete):$`)
	var path string
	seen := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if m := pathRe.FindStringSubmatch(line); m != nil {
			path = m[1]
			continue
		}
		if strings.HasPrefix(line, "  /") {
			path = ""
			continue
		}
		m := methodRe.FindStringSubmatch(line)
		if m == nil || path == "" {
			continue
		}
		seen++
		url := strings.ReplaceAll(path, "{groupId}", cedar.GroupID)
		url = regexp.MustCompile(`\{[A-Za-z]+\}`).ReplaceAllString(url, "x")
		var body any
		if m[1] == "post" || m[1] == "put" || m[1] == "patch" {
			body = map[string]any{}
		}
		rec := do(h, strings.ToUpper(m[1]), url, tok.Token, body)
		if rec.Code == 405 || strings.HasPrefix(rec.Body.String(), "404 page not found") {
			t.Errorf("%s %s is in the contract but the server does not serve it (%d)", strings.ToUpper(m[1]), path, rec.Code)
		}
	}
	if seen < 40 {
		t.Fatalf("only %d Budget addresses found in the contract; the scan is broken", seen)
	}
}
