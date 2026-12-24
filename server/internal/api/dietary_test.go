package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/dietary"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/profiles"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// Dietary tags over HTTP: an adult tags a child and checks a meal; a younger
// child sees nothing and cannot check; the result never says a meal is safe.
func TestDietaryAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "m.db"))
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
	pol := policy.NewService(db, cat, time.Now)
	for _, who := range []struct{ id, name, preset string }{{robin.ID, "Robin", "adult"}, {casey.ID, "Casey", "younger_child"}} {
		inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
		m, err := gs.Accept(ctx, who.id, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := pol.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	master, _ := crypto.NewKey()
	kr, _ := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := pol.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	calSvc := &calendar.Service{DB: db, Records: rs}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Changes: rs, Calendar: calSvc, Profiles: &profiles.Service{DB: db, Records: rs, Allow: allow}, Dietary: &dietary.Service{Records: rs, Allow: allow, Events: dietEvents{}, DB: db}})
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	var kid Profile
	rec := do(h, "POST", "/v1/groups/"+cedar.GroupID+"/profiles", rt.Token, map[string]any{"name": "Casey Cedar", "changeId": "p1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &kid)
	if rec.Code != 201 {
		t.Fatalf("profile: %d %s", rec.Code, rec.Body.String())
	}
	base := "/v1/groups/" + cedar.GroupID + "/dietary-tags"
	if rec := do(h, "GET", base, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	var tag DietaryTag
	rec = do(h, "POST", base, rt.Token, map[string]any{"person": kid.Id, "kind": "allergy", "label": "peanuts", "level": "required", "changeId": "t1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &tag)
	if rec.Code != 201 || tag.Level != "required" {
		t.Fatalf("tag: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base, ct.Token, map[string]any{"person": kid.Id, "kind": "dislike", "label": "peas", "level": "ordinary", "changeId": "t2"}); rec.Code != 403 {
		t.Fatalf("a younger child tags: %d", rec.Code)
	}
	if rec := do(h, "POST", base, rt.Token, map[string]any{"person": kid.Id, "kind": "bogus", "label": "x", "level": "required", "changeId": "t3"}); rec.Code != 400 {
		t.Fatalf("bad kind: %d", rec.Code)
	}
	var list DietaryTagList
	_ = json.Unmarshal(do(h, "GET", base+"?person="+kid.Id, rt.Token, nil).Body.Bytes(), &list)
	if len(list.Tags) != 1 {
		t.Fatalf("tags: %+v", list)
	}
	_ = json.Unmarshal(do(h, "GET", base, ct.Token, nil).Body.Bytes(), &list)
	if len(list.Tags) != 0 {
		t.Fatalf("a younger child sees tags: %+v", list)
	}
	chk := "/v1/groups/" + cedar.GroupID + "/dietary-check"
	var res DietaryCheckResult
	rec = do(h, "POST", chk, rt.Token, map[string]any{"diners": []string{kid.Id}, "ingredients": []string{"Peanut butter", "carrots"}})
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	if rec.Code != 200 || len(res.Conflicts) != 1 || len(res.Unchecked) != 1 || res.Unchecked[0] != "carrots" || res.Note == "" {
		t.Fatalf("check: %d %+v", rec.Code, res)
	}
	if rec := do(h, "POST", chk, ct.Token, map[string]any{"diners": []string{kid.Id}, "ingredients": []string{"milk"}}); rec.Code != 403 {
		t.Fatalf("a younger child checking: %d", rec.Code)
	}
	if rec := do(h, "DELETE", base+"/"+tag.Id, rt.Token, nil); rec.Code != 204 {
		t.Fatalf("remove: %d", rec.Code)
	}
	// A guest of an event: a temporary tag that ends on the event's last day, found by the event.
	var gt DietaryTag
	rec = do(h, "POST", base, rt.Token, map[string]any{"person": "", "event": "ev1", "guest": "Aunt Sam", "kind": "allergy", "label": "peanuts", "level": "required", "changeId": "g1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &gt)
	if rec.Code != 201 || gt.Until != "2099-01-01" || gt.Guest == nil || *gt.Guest != "Aunt Sam" || gt.Source != "rsvp" {
		t.Fatalf("guest tag: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", chk, rt.Token, map[string]any{"diners": []string{"event:ev1"}, "ingredients": []string{"peanut butter"}})
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	if rec.Code != 200 || len(res.Conflicts) != 1 || res.Conflicts[0].Person != "Aunt Sam" {
		t.Fatalf("check by event: %d %s", rec.Code, rec.Body.String())
	}
	// The group's swap list: empty at first, an adult adds, a younger child cannot see or add, and a
	// swap sits beside the conflict without clearing it.
	sw := "/v1/groups/" + cedar.GroupID + "/dietary-swaps"
	var sl DietarySwapList
	_ = json.Unmarshal(do(h, "GET", sw, rt.Token, nil).Body.Bytes(), &sl)
	if len(sl.Swaps) != 0 || sl.Note == "" {
		t.Fatalf("the swap list starts empty: %+v", sl)
	}
	if rec := do(h, "POST", sw, ct.Token, map[string]any{"insteadOf": "peanut butter", "use": "seed butter"}); rec.Code != 403 {
		t.Fatalf("a younger child adds a swap: %d", rec.Code)
	}
	if rec := do(h, "GET", sw, ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a younger child reads the swaps: %d", rec.Code)
	}
	var one DietarySwap
	rec = do(h, "POST", sw, rt.Token, map[string]any{"insteadOf": "peanut butter", "use": "seed butter", "note": "check the jar"})
	_ = json.Unmarshal(rec.Body.Bytes(), &one)
	if rec.Code != 201 || one.Use != "seed butter" {
		t.Fatalf("add a swap: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", sw, rt.Token, map[string]any{"insteadOf": "peanut butter", "use": "Seed butter"}); rec.Code != 400 {
		t.Fatalf("the same swap twice: %d", rec.Code)
	}
	rec = do(h, "POST", chk, rt.Token, map[string]any{"diners": []string{"event:ev1"}, "ingredients": []string{"peanut butter"}})
	res = DietaryCheckResult{}
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	if rec.Code != 200 || len(res.Conflicts) != 1 || res.Conflicts[0].Level != "required" || res.Conflicts[0].Swaps == nil || len(*res.Conflicts[0].Swaps) != 1 || res.SwapNote == nil {
		t.Fatalf("a swap sits beside the conflict: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", sw+"/"+one.Id, ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a younger child removes a swap: %d", rec.Code)
	}
	if rec := do(h, "DELETE", sw+"/"+one.Id, rt.Token, nil); rec.Code != 204 {
		t.Fatalf("remove a swap: %d", rec.Code)
	}
	if rec := do(h, "DELETE", sw+"/"+one.Id, rt.Token, nil); rec.Code != 404 {
		t.Fatalf("remove it again: %d", rec.Code)
	}
}

type dietEvents struct{}

func (dietEvents) LastDay(_ context.Context, _ records.Actor, id string) (string, error) {
	if id == "ev1" {
		return "2099-01-01", nil
	}
	return "", dietary.ErrNotAllowed
}
