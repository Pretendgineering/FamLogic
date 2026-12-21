package records

import (
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

func caseyMem(t *testing.T, f *fx) string {
	t.Helper()
	var id string
	if err := f.s.DB.QueryRow(`SELECT id FROM memberships WHERE account_id = 'acc_casey'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestShareMovesBetweenPrivateAndShared(t *testing.T) {
	f, ctx := newFx(t)
	res, err := f.s.Create(ctx, f.jules, CreateInput{Family: "calendar", Class: ClassPrivate, Payload: map[string]any{"name": "Cedar plans"}, ChangeID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	id := res.Record.ID
	if _, err := f.s.Update(ctx, f.jules, id, 1, map[string]any{"name": "Cedar plans 2"}, "c2"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, f.robin, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("private record visible: %v", err)
	}
	rules := []ShareRule{{MemberID: f.robinMem, Level: policy.LevelContribute}}
	if err := f.s.SetShares(ctx, f.jules, id, rules, "s1"); err != nil {
		t.Fatal(err)
	}
	got, err := f.s.Get(ctx, f.robin, id)
	if err != nil || got.Payload["name"] != "Cedar plans 2" || got.Class != ClassShared {
		t.Fatalf("robin sees %+v %v", got, err)
	}
	if got.Audience.Kind != policy.AudienceSelected || len(got.Audience.IDs) != 1 || got.Audience.IDs[0] != f.robinMem {
		t.Fatalf("audience %+v", got.Audience)
	}
	if _, err := f.s.Get(ctx, f.casey, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("casey should not see it: %v", err)
	}
	// History opens under the new class, and a later save works.
	if _, err := f.s.Update(ctx, f.jules, id, 2, map[string]any{"name": "Cedar plans 3"}, "c3"); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	if err := f.s.DB.QueryRow(`SELECT payload FROM record_revisions WHERE record_id = ? AND revision = 1`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if string(raw[:1]) != "{" {
		t.Fatal("shared history should be stored plain")
	}
	// Back to nobody: private again, sealed, still readable by the owner.
	if err := f.s.SetShares(ctx, f.jules, id, nil, "s2"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, f.robin, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("still visible after unsharing: %v", err)
	}
	own, err := f.s.Get(ctx, f.jules, id)
	if err != nil || own.Class != ClassPrivate || own.Payload["name"] != "Cedar plans 3" {
		t.Fatalf("owner %+v %v", own, err)
	}
	if err := f.s.DB.QueryRow(`SELECT payload FROM record_revisions WHERE record_id = ? AND revision = 1`, id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if string(raw[:1]) == "{" {
		t.Fatal("private history should be sealed")
	}
}

func TestShareLevelsAndMostSpecificRule(t *testing.T) {
	f, ctx := newFx(t)
	res, _ := f.s.Create(ctx, f.jules, CreateInput{Family: "calendar", Class: ClassShared, Audience: policy.Audience{Kind: policy.AudienceEveryone}, Payload: map[string]any{"name": "Lake"}, ChangeID: "c1"})
	id := res.Record.ID
	all := policy.AllListActions()
	casey := caseyMem(t, f)
	rules := []ShareRule{
		{MemberID: AllMembers, Level: policy.LevelEdit},
		{MemberID: casey, Level: policy.LevelView},
	}
	if err := f.s.SetShares(ctx, f.jules, id, rules, "s1"); err != nil {
		t.Fatal(err)
	}
	r, err := f.s.ItemActions(ctx, f.robin, id, all)
	if err != nil || !r["edit_items"] || !r["add_items"] || r["change_sharing"] || r["rename"] {
		t.Fatalf("robin %v %v", r, err)
	}
	c, err := f.s.ItemActions(ctx, f.casey, id, all)
	if err != nil || !c["view"] || c["add_items"] || c["edit_items"] {
		t.Fatalf("casey individual rule should replace the broader one: %v %v", c, err)
	}
	o, _ := f.s.ItemActions(ctx, f.jules, id, all)
	if !o["delete_list"] || !o["change_sharing"] {
		t.Fatalf("owner %v", o)
	}
	// Everyone stays "everyone" so later joiners are reached.
	g, _ := f.s.Get(ctx, f.robin, id)
	if g.Audience.Kind != policy.AudienceEveryone {
		t.Fatalf("audience %+v", g.Audience)
	}
	// No access for one person removes them even though everyone has Edit.
	rules = []ShareRule{{MemberID: AllMembers, Level: policy.LevelEdit}, {MemberID: casey, NoAccess: true}}
	if err := f.s.SetShares(ctx, f.jules, id, rules, "s2"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, f.casey, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no access should hide it: %v", err)
	}
	if _, err := f.s.Get(ctx, f.robin, id); err != nil {
		t.Fatal(err)
	}
}

func TestShareCustomAndManage(t *testing.T) {
	f, ctx := newFx(t)
	res, _ := f.s.Create(ctx, f.jules, CreateInput{Family: "calendar", Class: ClassPrivate, Payload: map[string]any{"name": "Lake"}, ChangeID: "c1"})
	id := res.Record.ID
	rules := []ShareRule{{MemberID: f.robinMem, Custom: []string{"view", "add_items"}}}
	if err := f.s.SetShares(ctx, f.jules, id, rules, "s1"); err != nil {
		t.Fatal(err)
	}
	r, _ := f.s.ItemActions(ctx, f.robin, id, policy.AllListActions())
	if !r["view"] || !r["add_items"] || r["check_off"] || r["edit_items"] {
		t.Fatalf("custom %v", r)
	}
	if err := f.s.SetShares(ctx, f.robin, id, nil, "s2"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("contributor changed sharing: %v", err)
	}
	if _, err := f.s.Shares(ctx, f.robin, id); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("contributor read the sharing list: %v", err)
	}
	rules = []ShareRule{{MemberID: f.robinMem, Level: policy.LevelManage}}
	if err := f.s.SetShares(ctx, f.jules, id, rules, "s3"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetShares(ctx, f.robin, id, []ShareRule{{MemberID: f.robinMem, Level: policy.LevelManage}, {MemberID: AllMembers, Level: policy.LevelView}}, "s4"); err != nil {
		t.Fatalf("manager could not change sharing: %v", err)
	}
	got, err := f.s.Shares(ctx, f.robin, id)
	if err != nil || len(got) != 2 {
		t.Fatalf("shares %v %v", got, err)
	}
	if _, err := f.s.Get(ctx, f.casey, id); err != nil {
		t.Fatalf("everyone rule should reach casey: %v", err)
	}
}

func TestShareChecksInput(t *testing.T) {
	f, ctx := newFx(t)
	res, _ := f.s.Create(ctx, f.jules, CreateInput{Family: "calendar", Class: ClassPrivate, Payload: map[string]any{"name": "Lake"}, ChangeID: "c1"})
	id := res.Record.ID
	for name, rules := range map[string][]ShareRule{
		"unknown person": {{MemberID: "m_nobody", Level: policy.LevelView}},
		"owner":          {{MemberID: f.julesMem, Level: policy.LevelView}},
		"bad level":      {{MemberID: f.robinMem, Level: "boss"}},
		"twice":          {{MemberID: f.robinMem, Level: policy.LevelView}, {MemberID: f.robinMem, Level: policy.LevelEdit}},
		"no view":        {{MemberID: f.robinMem, Custom: []string{"add_items"}}},
		"bad action":     {{MemberID: f.robinMem, Custom: []string{"view", "fly"}}},
	} {
		if err := f.s.SetShares(ctx, f.jules, id, rules, "x-"+name); !errors.Is(err, ErrBadInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := f.s.SetShares(ctx, f.jules, id, nil, ""); !errors.Is(err, ErrBadInput) {
		t.Errorf("missing change id: %v", err)
	}
	// Repeating a change does nothing new.
	rules := []ShareRule{{MemberID: f.robinMem, Level: policy.LevelView}}
	if err := f.s.SetShares(ctx, f.jules, id, rules, "same"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.SetShares(ctx, f.jules, id, nil, "same"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, f.robin, id); err != nil {
		t.Fatalf("replay should not have undone the share: %v", err)
	}
}
