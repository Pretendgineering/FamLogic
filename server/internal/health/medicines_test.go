package health

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// Medicines and their doses are the maker's alone, like every other health record: no role, grant or
// Group Admin status reads them, and they never show up among measurements.
func TestAGroupAdminWhoIsNotTheMakerReadsNoMedicine(t *testing.T) {
	f, ctx := newFx(t)
	m, err := f.h.AddMedicine(ctx, f.robin, MedicineInput{Name: "Ibuprofen", Dose: "5 ml", MinGapMinutes: 240, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	d, _, err := f.h.AddDose(ctx, f.robin, m.ID, DoseInput{ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	for name, who := range map[string]Actor{"the Group Admin": f.jules, "a child": f.casey, "a teenager": f.mo} {
		if l, err := f.h.ListMedicines(ctx, who); err != nil || len(l) != 0 {
			t.Fatalf("%s lists someone else's medicine: %v %v", name, l, err)
		}
		if _, err := f.h.ListDoses(ctx, who, m.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s lists the doses: %v", name, err)
		}
		if _, _, err := f.h.AddDose(ctx, who, m.ID, DoseInput{ChangeID: cid()}); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s logged a dose on it: %v", name, err)
		}
		if _, err := f.h.EditMedicine(ctx, who, m.ID, m.Revision, MedicineEdit{Name: ptr("mine")}, cid()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s edited it: %v", name, err)
		}
		if err := f.h.RemoveMedicine(ctx, who, m.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s removed it: %v", name, err)
		}
		if err := f.h.RemoveDose(ctx, who, d.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s removed a dose: %v", name, err)
		}
		if _, err := f.rs.Get(ctx, who, m.ID); err == nil {
			t.Fatalf("%s read the record itself", name)
		}
	}
	if l, _ := f.h.List(ctx, f.robin, Filter{}); len(l) != 0 {
		t.Fatalf("a medicine showed up among measurements: %v", l)
	}
	// A measurement cannot be removed through the medicine door, nor a medicine through the entry door.
	if err := f.h.Remove(ctx, f.robin, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a medicine removed as an entry: %v", err)
	}
	if err := f.h.RemoveMedicine(ctx, f.robin, m.ID); err != nil {
		t.Fatal(err)
	}
	if bin, _ := f.rs.RecycleBin(ctx, f.jules); len(bin) != 0 {
		t.Fatalf("the Group Admin sees a deleted medicine or dose in the bin: %d", len(bin))
	}
	if l, _ := f.h.ListMedicines(ctx, f.robin); len(l) != 0 {
		t.Fatalf("the medicine is still listed: %v", l)
	}
}

func TestAMedicineKeepsWhatWasTypedAndNeverFillsInAGap(t *testing.T) {
	f, ctx := newFx(t)
	m, err := f.h.AddMedicine(ctx, f.robin, MedicineInput{Name: "  Vitamin D ", Dose: "1,5 tablets", ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "Vitamin D" || m.Dose != "1,5 tablets" || m.MinGapMinutes != 0 {
		t.Fatalf("typed text kept and no gap invented: %+v", m)
	}
	for name, in := range map[string]MedicineInput{
		"no name":        {Name: " ", ChangeID: cid()},
		"a negative gap": {Name: "X", MinGapMinutes: -5, ChangeID: cid()},
		"a gap too long": {Name: "X", MinGapMinutes: 7*24*60 + 1, ChangeID: cid()},
		"a bad day":      {Name: "X", RefillOn: "next week", ChangeID: cid()},
		"no change id":   {Name: "X"},
	} {
		if _, err := f.h.AddMedicine(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%s accepted: %v", name, err)
		}
	}
	e, err := f.h.EditMedicine(ctx, f.robin, m.ID, m.Revision, MedicineEdit{MinGapMinutes: ptr(360), RefillOn: ptr("2027-01-10")}, cid())
	if err != nil || e.MinGapMinutes != 360 || e.RefillOn != "2027-01-10" || e.Dose != "1,5 tablets" {
		t.Fatalf("edit: %+v %v", e, err)
	}
	e, err = f.h.EditMedicine(ctx, f.robin, m.ID, e.Revision, MedicineEdit{RefillOn: ptr(""), StoppedOn: ptr("2027-02-01")}, cid())
	if err != nil || e.RefillOn != "" || e.StoppedOn != "2027-02-01" || e.MinGapMinutes != 360 {
		t.Fatalf("clearing a day: %+v %v", e, err)
	}
}

// A repeat dose closer than the gap the person set is always kept and only warns, whichever order the
// two arrive in (an offline entry can arrive after the next one). With no gap set there is no warning.
func TestADoseCloserThanTheSetGapWarnsAndIsStillKept(t *testing.T) {
	f, ctx := newFx(t)
	m, _ := f.h.AddMedicine(ctx, f.robin, MedicineInput{Name: "Ibuprofen", Dose: "5 ml", MinGapMinutes: 240, ChangeID: cid()})
	free, _ := f.h.AddMedicine(ctx, f.robin, MedicineInput{Name: "Vitamin D", ChangeID: cid()})
	at := func(h, min int) string { return time.Date(2026, 12, 20, h, min, 0, 0, time.UTC).Format(time.RFC3339) }
	d1, w, err := f.h.AddDose(ctx, f.robin, m.ID, DoseInput{At: at(1, 0), ChangeID: cid()})
	if err != nil || w != "" {
		t.Fatalf("the first dose: %q %v", w, err)
	}
	d2, w, err := f.h.AddDose(ctx, f.robin, m.ID, DoseInput{At: at(3, 30), ChangeID: cid()})
	if err != nil || !strings.Contains(w, "2 h 30 min") || !strings.Contains(w, "4 hours") {
		t.Fatalf("a dose 2.5 hours later: %q %v", w, err)
	}
	if strings.Contains(strings.ToLower(w), "should") || strings.Contains(strings.ToLower(w), "recommend") {
		t.Fatalf("a warning must never advise: %q", w)
	}
	// Exactly the gap is fine; an earlier one arriving late is compared with both neighbours.
	if _, w, _ := f.h.AddDose(ctx, f.robin, m.ID, DoseInput{At: at(7, 30), ChangeID: cid()}); w != "" {
		t.Fatalf("a dose exactly on the gap: %q", w)
	}
	if _, w, _ := f.h.AddDose(ctx, f.robin, m.ID, DoseInput{At: at(5, 15), ChangeID: cid()}); w == "" {
		t.Fatal("a late entry between two doses did not warn")
	}
	// A skipped dose neither warns nor counts as a dose taken.
	if _, w, _ := f.h.AddDose(ctx, f.robin, m.ID, DoseInput{At: at(11, 45), Outcome: DoseSkipped, ChangeID: cid()}); w != "" {
		t.Fatalf("a skipped dose warned: %q", w)
	}
	if _, w, _ := f.h.AddDose(ctx, f.robin, m.ID, DoseInput{At: at(11, 50), ChangeID: cid()}); w != "" {
		t.Fatalf("a skipped dose counted as a dose taken: %q", w)
	}
	// No gap set: never a warning.
	f.h.AddDose(ctx, f.robin, free.ID, DoseInput{At: at(2, 0), ChangeID: cid()})
	if _, w, _ := f.h.AddDose(ctx, f.robin, free.ID, DoseInput{At: at(2, 1), ChangeID: cid()}); w != "" {
		t.Fatalf("a warning with no gap set: %q", w)
	}
	doses, err := f.h.ListDoses(ctx, f.robin, m.ID)
	if err != nil || len(doses) != 6 || doses[0].At < doses[len(doses)-1].At {
		t.Fatalf("every dose is kept, newest first: %d %v", len(doses), err)
	}
	// A mistake can be taken back, and a future time is refused.
	if err := f.h.RemoveDose(ctx, f.robin, d2.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.h.AddDose(ctx, f.robin, m.ID, DoseInput{At: at(23, 0), ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("a dose in the future: %v", err)
	}
	if _, _, err := f.h.AddDose(ctx, f.robin, m.ID, DoseInput{Outcome: "doubled", ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unknown outcome: %v", err)
	}
	_ = d1
}

func TestAFriendKeepsNoMedicinesAndRemovingOneRemovesItsHistory(t *testing.T) {
	f, ctx := newFx(t)
	m, _ := f.h.AddMedicine(ctx, f.casey, MedicineInput{Name: "Inhaler", ChangeID: cid()})
	d, _, _ := f.h.AddDose(ctx, f.casey, m.ID, DoseInput{ChangeID: cid()})
	if err := f.h.RemoveMedicine(ctx, f.casey, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.rs.Get(ctx, f.casey, d.ID); err == nil {
		t.Fatal("the history of a removed medicine is still readable")
	}
}
