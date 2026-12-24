package health

import (
	"errors"
	"testing"
)

// Conditions and allergies are the maker's alone and never leave Health: no role reads them, and they
// are not mixed in with the other records.
func TestAGroupAdminWhoIsNotTheMakerReadsNoCondition(t *testing.T) {
	f, ctx := newFx(t)
	c, err := f.h.AddCondition(ctx, f.robin, ConditionInput{Kind: KindAllergy, Name: "Peanuts", Detail: "hives, carries an inhaler", Since: "2015-03-01", ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Peanuts" || c.Detail != "hives, carries an inhaler" {
		t.Fatalf("typed text kept: %+v", c)
	}
	for name, who := range map[string]Actor{"the Group Admin": f.jules, "a child": f.casey, "a teenager": f.mo} {
		if l, err := f.h.ListConditions(ctx, who); err != nil || len(l) != 0 {
			t.Fatalf("%s lists someone else's: %v %v", name, l, err)
		}
		if _, err := f.h.EditCondition(ctx, who, c.ID, c.Revision, ConditionEdit{Name: ptr("mine")}, cid()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s edited it: %v", name, err)
		}
		if err := f.h.RemoveCondition(ctx, who, c.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s removed it: %v", name, err)
		}
		if _, err := f.rs.Get(ctx, who, c.ID); err == nil {
			t.Fatalf("%s read the record itself", name)
		}
	}
	if l, _ := f.h.List(ctx, f.robin, Filter{}); len(l) != 0 {
		t.Fatalf("a condition showed up among measurements: %v", l)
	}
	if l, _ := f.h.ListMedicines(ctx, f.robin); len(l) != 0 {
		t.Fatalf("a condition showed up among medicines: %v", l)
	}
	if err := f.h.Remove(ctx, f.robin, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removed through the wrong door: %v", err)
	}
	if err := f.h.RemoveCondition(ctx, f.robin, c.ID); err != nil {
		t.Fatal(err)
	}
	if bin, _ := f.rs.RecycleBin(ctx, f.jules); len(bin) != 0 {
		t.Fatalf("the Group Admin sees it in the bin: %d", len(bin))
	}
}

func TestConditionsAreCheckedAndListedAllergiesFirst(t *testing.T) {
	f, ctx := newFx(t)
	for name, in := range map[string]ConditionInput{
		"no kind":      {Name: "X", ChangeID: cid()},
		"no name":      {Kind: KindCondition, Name: " ", ChangeID: cid()},
		"a bad day":    {Kind: KindCondition, Name: "X", Since: "last year", ChangeID: cid()},
		"ends before":  {Kind: KindCondition, Name: "X", Since: "2026-05-01", EndedOn: "2026-01-01", ChangeID: cid()},
		"no change id": {Kind: KindCondition, Name: "X"},
	} {
		if _, err := f.h.AddCondition(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%s accepted: %v", name, err)
		}
	}
	f.h.AddCondition(ctx, f.robin, ConditionInput{Kind: KindCondition, Name: "Asthma", ChangeID: cid()})
	f.h.AddCondition(ctx, f.robin, ConditionInput{Kind: KindAllergy, Name: "Penicillin", ChangeID: cid()})
	f.h.AddCondition(ctx, f.robin, ConditionInput{Kind: KindAllergy, Name: "Bees", ChangeID: cid()})
	l, err := f.h.ListConditions(ctx, f.robin)
	if err != nil || len(l) != 3 || l[0].Name != "Bees" || l[1].Name != "Penicillin" || l[2].Name != "Asthma" {
		t.Fatalf("allergies first, then by name: %+v %v", l, err)
	}
	e, err := f.h.EditCondition(ctx, f.robin, l[2].ID, l[2].Revision, ConditionEdit{EndedOn: ptr("2026-06-01")}, cid())
	if err != nil || e.EndedOn != "2026-06-01" || e.Name != "Asthma" {
		t.Fatalf("edit: %+v %v", e, err)
	}
}
