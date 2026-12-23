package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/feed"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/kudos"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/rewards"
	"github.com/pretendgineering/famlogic/server/internal/store"
)

func TestKudosAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "t.db"))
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
	rw := &rewards.Service{DB: db, Allow: allow, Now: now}
	fs := &feed.Service{Records: rs, DB: db}
	ks := &kudos.Service{DB: db, Allow: allow, Stars: apiKudosStars{rw}, Feed: apiKudosFeed{fs}, Now: now}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Rewards: rw, Feed: fs, Kudos: ks})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/kudos"
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }

	if rec := do(h, "GET", g, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	// By default only adults post, so a young child cannot give one (spec: anyone permitted to post).
	if rec := do(h, "POST", g, ct.Token, map[string]any{"toMemberId": mem["Robin"], "note": "Thanks", "changeId": "k0"}); rec.Code != 403 {
		t.Fatalf("a child without posting rights gave kudos: %d", rec.Code)
	}
	var k Kudos
	rec := do(h, "POST", g, rt.Token, map[string]any{"toMemberId": mem["Casey"], "note": "Fed the cat without a reminder", "stars": 2, "changeId": "k1"})
	read(rec.Body.Bytes(), &k)
	if rec.Code != 201 || k.Status != KudosStatusCredited || k.Stars != 2 {
		t.Fatalf("give: %d %s", rec.Code, rec.Body.String())
	}
	var bal RewardBalance
	read(do(h, "GET", "/v1/groups/"+cedar.GroupID+"/rewards/balance", ct.Token, nil).Body.Bytes(), &bal)
	if bal.Balance != 2 {
		t.Fatalf("balance %+v", bal)
	}
	if rec := do(h, "POST", g, rt.Token, map[string]any{"toMemberId": mem["Casey"], "note": "Fed the cat without a reminder", "stars": 2, "changeId": "k1"}); rec.Code != 201 {
		t.Fatalf("repeat: %d", rec.Code)
	}
	read(do(h, "GET", "/v1/groups/"+cedar.GroupID+"/rewards/balance", ct.Token, nil).Body.Bytes(), &bal)
	if bal.Balance != 2 {
		t.Fatalf("the repeat credited again: %+v", bal)
	}
	// The thank-you is a Feed post.
	if rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/feed/posts", ct.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Thank you, Casey: Fed the cat") {
		t.Fatalf("feed: %d %s", rec.Code, rec.Body.String())
	}
	// A private kudos is for its two people only, and it makes no post.
	rec = do(h, "POST", g, rt.Token, map[string]any{"toMemberId": mem["Casey"], "note": "Proud of you", "private": true, "changeId": "k2"})
	if rec.Code != 201 {
		t.Fatalf("private: %d %s", rec.Code, rec.Body.String())
	}
	var mine KudosList
	read(do(h, "GET", g, jt.Token, nil).Body.Bytes(), &mine)
	if len(mine.Kudos) != 0 {
		t.Fatalf("a third person lists kudos: %+v", mine)
	}
	read(do(h, "GET", g, ct.Token, nil).Body.Bytes(), &mine)
	if len(mine.Kudos) != 2 {
		t.Fatalf("the receiver lists: %+v", mine)
	}
	if rec := do(h, "GET", "/v1/groups/"+cedar.GroupID+"/feed/posts", ct.Token, nil); strings.Contains(rec.Body.String(), "Proud of you") {
		t.Fatalf("a private kudos reached the feed")
	}
	// Reversal needs the adjust right and is linked.
	if rec := do(h, "POST", g+"/"+k.Id+"/reverse", ct.Token, map[string]any{"reason": "no"}); rec.Code != 403 {
		t.Fatalf("a child reversed: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/"+k.Id+"/reverse", jt.Token, map[string]any{"reason": "Given to the wrong child"}); rec.Code != 200 {
		t.Fatalf("reverse: %d %s", rec.Code, rec.Body.String())
	}
	read(do(h, "GET", "/v1/groups/"+cedar.GroupID+"/rewards/balance", ct.Token, nil).Body.Bytes(), &bal)
	if bal.Balance != 0 {
		t.Fatalf("balance after reversal %+v", bal)
	}
	var wait KudosList
	read(do(h, "GET", g+"/waiting", ct.Token, nil).Body.Bytes(), &wait)
	if len(wait.Kudos) != 0 {
		t.Fatalf("a child sees the waiting list: %+v", wait)
	}
	for _, bad := range []map[string]any{
		{"toMemberId": mem["Robin"], "note": "me", "changeId": "k3"},
		{"toMemberId": "nobody", "note": "x", "changeId": "k4"},
		{"toMemberId": mem["Casey"], "note": "x", "stars": 99, "changeId": "k5"},
	} {
		if rec := do(h, "POST", g, rt.Token, bad); rec.Code != 400 {
			t.Fatalf("accepted %v: %d", bad, rec.Code)
		}
	}
}

type apiKudosStars struct{ r *rewards.Service }

func (k apiKudosStars) Award(ctx context.Context, a records.Actor, member string, amount int, reason, changeID string) (string, error) {
	e, err := k.r.Adjust(ctx, a, member, amount, reason, changeID)
	return e.ID, err
}

func (k apiKudosStars) Reverse(ctx context.Context, a records.Actor, entryID, reason string) (string, error) {
	e, err := k.r.Reverse(ctx, a, entryID, reason)
	return e.ID, err
}

type apiKudosFeed struct{ f *feed.Service }

func (k apiKudosFeed) CanPost(ctx context.Context, a records.Actor) (bool, error) {
	return k.f.CanPost(ctx, a)
}

func (k apiKudosFeed) Post(ctx context.Context, a records.Actor, text, changeID string) (string, error) {
	p, err := k.f.CreatePost(ctx, a, feed.PostInput{Text: text, ChangeID: changeID})
	return p.ID, err
}
