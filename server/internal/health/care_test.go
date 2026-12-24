package health

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/audit"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

type fakeAudit struct{ actions []string }

func (a *fakeAudit) RecordLater(_ context.Context, e audit.Entry) { a.actions = append(a.actions, e.Action) }

// fill gives a person one of each kind of record.
func (f *fx) fill(t *testing.T, ctx context.Context, who records.Actor) {
	t.Helper()
	if _, err := f.h.Add(ctx, who, Input{Kind: KindWater, Value: "250", Unit: "ml", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.Add(ctx, who, Input{Kind: KindMeasure, Metric: "weight", Value: "31.5", Unit: "kg", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.AddMedicine(ctx, who, MedicineInput{Name: "Cedar syrup", Dose: "5 ml", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.AddCondition(ctx, who, ConditionInput{Kind: "allergy", Name: "Lake pollen", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
}

func TestAGroupAdminNamesCarersForAYoungerChildWhoCannotEndThem(t *testing.T) {
	f, ctx := newFx(t)
	au := &fakeAudit{}
	f.h.Audit = au
	f.fill(t, ctx, f.casey)
	if _, err := f.h.ReadFor(ctx, f.robin, f.caseyMem); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a parent reads nothing without being named: %v", err)
	}
	if _, err := f.h.ReadFor(ctx, f.jules, f.caseyMem); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a Group Admin as such reads nothing: %v", err)
	}
	// The child cannot name carers for herself, a plain adult cannot name one for her, and holding care_for
	// does not let an adult add themselves.
	if _, err := f.h.NameCarer(ctx, f.casey, CareInput{Carer: f.robinMem}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child named a carer: %v", err)
	}
	if _, err := f.h.NameCarer(ctx, f.robin, CareInput{Subject: f.caseyMem, Carer: f.robinMem}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an adult named themselves: %v", err)
	}
	if _, err := f.h.NameCarer(ctx, f.jules, CareInput{Subject: f.caseyMem, Carer: f.moMem}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a teen cannot be a carer without care_for: %v", err)
	}
	g, err := f.h.NameCarer(ctx, f.jules, CareInput{Subject: f.caseyMem, Carer: f.robinMem, Sections: []string{SectionMedicines}})
	if err != nil || g.CarerID != f.robinMem {
		t.Fatalf("name: %+v %v", g, err)
	}
	got, err := f.h.ReadFor(ctx, f.robin, f.caseyMem)
	if err != nil || len(got.Medicines) != 1 || len(got.Entries) != 0 || len(got.Conditions) != 0 {
		t.Fatalf("a carer reads only what was named: %+v %v", got, err)
	}
	if len(got.Sections) != 1 || got.Sections[0] != SectionMedicines {
		t.Fatalf("sections: %v", got.Sections)
	}
	// Reading never changes anything: the carer holds no edit path, and the child's own list is untouched.
	if own, _ := f.h.ListMedicines(ctx, f.casey); len(own) != 1 {
		t.Fatalf("the child's own list: %+v", own)
	}
	// The child sees who may read, and cannot end it. A Group Admin can.
	seen, _ := f.h.Care(ctx, f.casey)
	if len(seen) != 1 || !seen[0].Mine || seen[0].CanEnd {
		t.Fatalf("the child's view: %+v", seen)
	}
	if err := f.h.EndCare(ctx, f.casey, g.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child ended access: %v", err)
	}
	if err := f.h.EndCare(ctx, f.mo, g.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone with no part in it: %v", err)
	}
	if adminSees, _ := f.h.Care(ctx, f.jules); len(adminSees) != 1 || !adminSees[0].CanEnd {
		t.Fatalf("the Group Admin's view: %+v", adminSees)
	}
	// Moving the child to a preset that can end access keeps the grant and lets her end it.
	if err := f.p.SetPreset(ctx, "acc_jules", f.group, f.caseyMem, "teenager"); err != nil {
		t.Fatal(err)
	}
	if still, err := f.h.ReadFor(ctx, f.robin, f.caseyMem); err != nil || len(still.Medicines) != 1 {
		t.Fatalf("the grant did not stay: %+v %v", still, err)
	}
	if err := f.h.EndCare(ctx, f.casey, g.ID); err != nil {
		t.Fatalf("she could not end it after the preset changed: %v", err)
	}
	if _, err := f.h.ReadFor(ctx, f.robin, f.caseyMem); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an ended grant still reads: %v", err)
	}
	named, ended, read := 0, 0, 0
	for _, a := range au.actions {
		switch a {
		case "health.care.named":
			named++
		case "health.care.ended":
			ended++
		case "health.care.read":
			read++
		}
	}
	if named != 1 || ended != 1 || read != 1 {
		t.Fatalf("audit: %v", au.actions)
	}
}

func TestATeenagerNamesAndEndsTheirOwnCarersAndNobodyCanOverrideThem(t *testing.T) {
	f, ctx := newFx(t)
	f.fill(t, ctx, f.mo)
	// Nobody else names a carer for a person who can end access, not even a Group Admin.
	if _, err := f.h.NameCarer(ctx, f.jules, CareInput{Subject: f.moMem, Carer: f.robinMem}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a Group Admin named a carer for a teenager: %v", err)
	}
	g, err := f.h.NameCarer(ctx, f.mo, CareInput{Carer: f.robinMem, Sections: []string{SectionWater, SectionConditions}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.NameCarer(ctx, f.mo, CareInput{Carer: f.robinMem}); err == nil {
		t.Fatal("two grants for one carer")
	}
	got, err := f.h.ReadFor(ctx, f.robin, f.moMem)
	if err != nil || len(got.Conditions) != 1 || len(got.Medicines) != 0 || len(got.Entries) != 1 || got.Entries[0].Kind != KindWater {
		t.Fatalf("a carer reads the chosen sections: %+v %v", got, err)
	}
	if err := f.h.EndCare(ctx, f.jules, g.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a Group Admin ended a teenager's grant: %v", err)
	}
	if _, err := f.h.ReadFor(ctx, f.jules, f.moMem); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a Group Admin who is not the carer reads: %v", err)
	}
	if err := f.h.EndCare(ctx, f.mo, g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.ReadFor(ctx, f.robin, f.moMem); !errors.Is(err, ErrNotFound) {
		t.Fatalf("read after the teenager ended it: %v", err)
	}
}

func TestAnEndDayAndALostCareForGrantStopAccess(t *testing.T) {
	f, ctx := newFx(t)
	f.fill(t, ctx, f.mo)
	if _, err := f.h.NameCarer(ctx, f.mo, CareInput{Carer: f.robinMem, EndsOn: "2020-01-01"}); !errors.Is(err, ErrBad) {
		t.Fatalf("an end day in the past: %v", err)
	}
	if _, err := f.h.NameCarer(ctx, f.mo, CareInput{Carer: f.robinMem, Sections: []string{"mind"}}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unknown section: %v", err)
	}
	if _, err := f.h.NameCarer(ctx, f.mo, CareInput{Carer: f.robinMem, EndsOn: "2026-12-21"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.ReadFor(ctx, f.robin, f.moMem); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(48 * time.Hour)
	if _, err := f.h.ReadFor(ctx, f.robin, f.moMem); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an expired grant still reads: %v", err)
	}
	// A carer whose preset loses care_for reads nothing, whatever grants remain.
	if _, err := f.h.NameCarer(ctx, f.mo, CareInput{Carer: f.robinMem}); err != nil {
		t.Fatal(err)
	}
	if err := f.p.SetPreset(ctx, "acc_jules", f.group, f.robinMem, "teenager"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.ReadFor(ctx, f.robin, f.moMem); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a carer without care_for reads: %v", err)
	}
}
