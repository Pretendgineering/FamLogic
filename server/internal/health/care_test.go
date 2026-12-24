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

func (a *fakeAudit) RecordLater(_ context.Context, e audit.Entry) {
	a.actions = append(a.actions, e.Action)
}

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

func TestACarerAllowedToLogDosesRecordsThemInThePersonsHistory(t *testing.T) {
	f, ctx := newFx(t)
	au := &fakeAudit{}
	f.h.Audit = au
	med, err := f.h.AddMedicine(ctx, f.casey, MedicineInput{Name: "Cedar syrup", Dose: "5 ml", MinGapMinutes: 240, ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	when := f.now.Add(-time.Hour).UTC().Format(time.RFC3339)
	if _, _, err := f.h.CareDose(ctx, f.robin, f.caseyMem, med.ID, DoseInput{At: when, ChangeID: "c0"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a dose without a grant: %v", err)
	}
	// A grant that only reads cannot log; one that allows it can; asking for it without medicines is refused.
	if _, err := f.h.NameCarer(ctx, f.jules, CareInput{Subject: f.caseyMem, Carer: f.robinMem, Sections: []string{SectionWater}, LogDoses: true}); !errors.Is(err, ErrBad) {
		t.Fatalf("logging without medicines: %v", err)
	}
	g, err := f.h.NameCarer(ctx, f.jules, CareInput{Subject: f.caseyMem, Carer: f.robinMem, Sections: []string{SectionMedicines}})
	if err != nil || g.LogDoses {
		t.Fatalf("a read-only grant: %+v %v", g, err)
	}
	if _, _, err := f.h.CareDose(ctx, f.robin, f.caseyMem, med.ID, DoseInput{At: when, ChangeID: "c1"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a read-only carer logged a dose: %v", err)
	}
	if err := f.h.EndCare(ctx, f.jules, g.ID); err != nil {
		t.Fatal(err)
	}
	if g, err = f.h.NameCarer(ctx, f.jules, CareInput{Subject: f.caseyMem, Carer: f.robinMem, Sections: []string{SectionMedicines}, LogDoses: true}); err != nil || !g.LogDoses {
		t.Fatalf("a logging grant: %+v %v", g, err)
	}
	d, warn, err := f.h.CareDose(ctx, f.robin, f.caseyMem, med.ID, DoseInput{At: when, ChangeID: "c2"})
	if err != nil || d.By != f.robinMem || warn != "" {
		t.Fatalf("the carer's dose: %+v %q %v", d, warn, err)
	}
	if again, _, err := f.h.CareDose(ctx, f.robin, f.caseyMem, med.ID, DoseInput{At: when, ChangeID: "c2"}); err != nil || again.ID != d.ID {
		t.Fatalf("a replay made a second dose: %+v %v", again, err)
	}
	// A repeat inside the typed gap still saves, with a warning that never suggests a gap.
	soon := f.now.Add(-30 * time.Minute).UTC().Format(time.RFC3339)
	d2, warn, err := f.h.CareDose(ctx, f.robin, f.caseyMem, med.ID, DoseInput{At: soon, ChangeID: "c3"})
	if err != nil || warn == "" {
		t.Fatalf("a close repeat: %+v %q %v", d2, warn, err)
	}
	// The person's own history shows who gave each dose, and the carer reads the whole history.
	own, err := f.h.ListDoses(ctx, f.casey, med.ID)
	if err != nil || len(own) != 2 || own[0].By != f.robinMem {
		t.Fatalf("the person's history: %+v %v", own, err)
	}
	got, err := f.h.ReadFor(ctx, f.robin, f.caseyMem)
	if err != nil || len(got.Doses) != 2 || !got.CanLog {
		t.Fatalf("the carer's view: %+v %v", got, err)
	}
	// The person's own dose within the gap warns too, so neither side repeats the other.
	if _, warn, err := f.h.AddDose(ctx, f.casey, med.ID, DoseInput{At: soon, ChangeID: cid()}); err != nil || warn == "" {
		t.Fatalf("a repeat of a carer's dose: %q %v", warn, err)
	}
	// A carer takes back their own dose; the person can take back any; nobody else can.
	if err := f.h.RemoveCareDose(ctx, f.mo, d2.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else took it back: %v", err)
	}
	if err := f.h.RemoveCareDose(ctx, f.robin, d2.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.h.RemoveDose(ctx, f.casey, d.ID); err != nil {
		t.Fatalf("the person took back a carer's dose: %v", err)
	}
	// Ending the grant stops logging at once.
	if err := f.h.EndCare(ctx, f.jules, g.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.h.CareDose(ctx, f.robin, f.caseyMem, med.ID, DoseInput{ChangeID: "c9"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("logging after the grant ended: %v", err)
	}
	logged := 0
	for _, a := range au.actions {
		if a == "health.care.dose" {
			logged++
		}
	}
	if logged != 2 {
		t.Fatalf("audit: %v", au.actions)
	}
}

func TestACarerReadsAndAddsVisitNotesAndEpisodesOnlyWhenTheGrantSaysSo(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.h.AddAppointment(ctx, f.casey, AppointmentInput{Title: "Dentist", On: "2027-02-03", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.AddIllness(ctx, f.casey, IllnessInput{Title: "Chicken pox", Started: "2026-11-01", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	// A grant that existed before (neither switch) reads and adds neither, whatever sections it holds.
	g, err := f.h.NameCarer(ctx, f.jules, CareInput{Subject: f.caseyMem, Carer: f.robinMem})
	if err != nil || g.ReadEpisodes || g.AddEpisodes {
		t.Fatalf("a plain grant: %+v %v", g, err)
	}
	got, err := f.h.ReadFor(ctx, f.robin, f.caseyMem)
	if err != nil || got.ReadEpisodes || len(got.Appointments) != 0 || len(got.Illnesses) != 0 {
		t.Fatalf("a plain grant read visit notes: %+v %v", got, err)
	}
	if _, err := f.h.CareAddIllness(ctx, f.robin, f.caseyMem, IllnessInput{Title: "Cold", Started: "2026-12-20", ChangeID: "n0"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a plain grant added an episode: %v", err)
	}
	if err := f.h.EndCare(ctx, f.jules, g.ID); err != nil {
		t.Fatal(err)
	}
	// Adding needs reading.
	if _, err := f.h.NameCarer(ctx, f.jules, CareInput{Subject: f.caseyMem, Carer: f.robinMem, AddEpisodes: true}); !errors.Is(err, ErrBad) {
		t.Fatalf("add without read: %v", err)
	}
	// Reading only.
	g, err = f.h.NameCarer(ctx, f.jules, CareInput{Subject: f.caseyMem, Carer: f.robinMem, ReadEpisodes: true})
	if err != nil || !g.ReadEpisodes || g.AddEpisodes {
		t.Fatalf("a reading grant: %+v %v", g, err)
	}
	got, err = f.h.ReadFor(ctx, f.robin, f.caseyMem)
	if err != nil || !got.ReadEpisodes || got.CanAddEpisodes || len(got.Appointments) != 1 || len(got.Illnesses) != 1 {
		t.Fatalf("a reading carer: %+v %v", got, err)
	}
	if _, err := f.h.CareAddIllness(ctx, f.robin, f.caseyMem, IllnessInput{Title: "Cold", Started: "2026-12-20", ChangeID: "n1"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a reading carer added an episode: %v", err)
	}
	if err := f.h.EndCare(ctx, f.jules, g.ID); err != nil {
		t.Fatal(err)
	}
	// Reading and adding.
	if _, err = f.h.NameCarer(ctx, f.jules, CareInput{Subject: f.caseyMem, Carer: f.robinMem, ReadEpisodes: true, AddEpisodes: true}); err != nil {
		t.Fatal(err)
	}
	il, err := f.h.CareAddIllness(ctx, f.robin, f.caseyMem, IllnessInput{Title: "Cold", Started: "2026-12-20", Log: []IllnessLine{{On: "2026-12-21", Text: "fever"}}, ChangeID: "n2"})
	if err != nil || il.By != f.robinMem || il.Title != "Cold" {
		t.Fatalf("the carer's episode: %+v %v", il, err)
	}
	if again, err := f.h.CareAddIllness(ctx, f.robin, f.caseyMem, IllnessInput{Title: "Cold", Started: "2026-12-20", ChangeID: "n2"}); err != nil || again.ID != il.ID {
		t.Fatalf("a replay made a second episode: %+v %v", again, err)
	}
	ap, err := f.h.CareAddAppointment(ctx, f.robin, f.caseyMem, AppointmentInput{Title: "Check-up", On: "2027-01-10", Questions: []string{"Growth?"}, ChangeID: "n3"})
	if err != nil || ap.By != f.robinMem {
		t.Fatalf("the carer's visit note: %+v %v", ap, err)
	}
	if _, err := f.h.CareAddIllness(ctx, f.robin, f.caseyMem, IllnessInput{Title: "", Started: "2026-12-20", ChangeID: "n4"}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unnamed episode: %v", err)
	}
	// The person's own lists carry what the carer added, marked with who added it.
	mine, err := f.h.ListIllnesses(ctx, f.casey)
	if err != nil || len(mine) != 2 || mine[0].By != f.robinMem {
		t.Fatalf("the person's episodes: %+v %v", mine, err)
	}
	aps, err := f.h.ListAppointments(ctx, f.casey)
	if err != nil || len(aps) != 2 {
		t.Fatalf("the person's visit notes: %+v %v", aps, err)
	}
	got, err = f.h.ReadFor(ctx, f.robin, f.caseyMem)
	if err != nil || !got.CanAddEpisodes || len(got.Illnesses) != 2 || len(got.Appointments) != 2 {
		t.Fatalf("the carer reads both: %+v %v", got, err)
	}
	// A carer cannot change or remove what the person wrote; the person can take back what a carer added.
	for _, x := range got.Illnesses {
		if x.By == "" {
			if err := f.h.CareRemoveIllness(ctx, f.robin, x.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("a carer removed the person's own episode: %v", err)
			}
		}
	}
	if err := f.h.RemoveIllness(ctx, f.casey, il.ID); err != nil {
		t.Fatalf("the person takes back a carer's episode: %v", err)
	}
	if err := f.h.CareRemoveAppointment(ctx, f.robin, ap.ID); err != nil {
		t.Fatalf("the carer takes back their own visit note: %v", err)
	}
	// A Group Admin who is not named reads and adds nothing.
	if _, err := f.h.CareAddIllness(ctx, f.jules, f.caseyMem, IllnessInput{Title: "Cold", Started: "2026-12-20", ChangeID: "n5"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a Group Admin added an episode: %v", err)
	}
	if _, err := f.h.ReadFor(ctx, f.jules, f.caseyMem); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a Group Admin read: %v", err)
	}
}
