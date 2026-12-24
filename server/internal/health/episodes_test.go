package health

import (
	"errors"
	"testing"
)

// Visit notes and illness episodes are the maker's alone: no role reads them, a carer named for
// every section still does not, and they never turn up among the other records.
func TestAGroupAdminOrACarerReadsNoVisitNoteOrIllnessEpisode(t *testing.T) {
	f, ctx := newFx(t)
	ap, err := f.h.AddAppointment(ctx, f.robin, AppointmentInput{Title: "Dr Okafor check-up", On: "2027-01-12", Questions: []string{" Is this cough normal? ", ""}, Notes: "bring the inhaler", ChangeID: cid()})
	if err != nil || len(ap.Questions) != 1 || ap.Questions[0] != "Is this cough normal?" {
		t.Fatalf("a visit note keeps typed words and drops blank questions: %+v %v", ap, err)
	}
	il, err := f.h.AddIllness(ctx, f.robin, IllnessInput{Title: "Chest cold", Started: "2026-12-10", Log: []IllnessLine{{On: "2026-12-12", Text: "fever gone"}, {On: "2026-12-10", Text: "sore throat"}}, ChangeID: cid()})
	if err != nil || il.Log[0].Text != "sore throat" {
		t.Fatalf("an episode keeps its notes in day order: %+v %v", il, err)
	}
	for name, who := range map[string]Actor{"the Group Admin": f.jules, "a child": f.casey, "a teenager": f.mo} {
		if l, err := f.h.ListAppointments(ctx, who); err != nil || len(l) != 0 {
			t.Fatalf("%s lists someone else's visit notes: %v %v", name, l, err)
		}
		if l, err := f.h.ListIllnesses(ctx, who); err != nil || len(l) != 0 {
			t.Fatalf("%s lists someone else's episodes: %v %v", name, l, err)
		}
		if _, err := f.h.EditAppointment(ctx, who, ap.ID, ap.Revision, AppointmentEdit{Title: ptr("mine")}, cid()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s edited a visit note: %v", name, err)
		}
		if err := f.h.RemoveIllness(ctx, who, il.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s removed an episode: %v", name, err)
		}
		if _, err := f.rs.Get(ctx, who, ap.ID); err == nil {
			t.Fatalf("%s read the record itself", name)
		}
	}
	if l, _ := f.h.List(ctx, f.robin, Filter{}); len(l) != 0 {
		t.Fatalf("a note showed up among measurements: %v", l)
	}
	if l, _ := f.h.ListConditions(ctx, f.robin); len(l) != 0 {
		t.Fatalf("a note showed up among conditions: %v", l)
	}
	// A carer named for every section reads none of it.
	if _, err := f.h.NameCarer(ctx, f.robin, CareInput{Subject: f.robinMem, Carer: f.julesMem, Sections: Sections}); err != nil {
		t.Fatal(err)
	}
	r, err := f.h.ReadFor(ctx, f.jules, f.robinMem)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Entries)+len(r.Medicines)+len(r.Conditions) != 0 {
		t.Fatalf("a carer read something that was never shared: %+v", r)
	}
}

func TestVisitNotesAndEpisodesCheckWhatIsTyped(t *testing.T) {
	f, ctx := newFx(t)
	for name, in := range map[string]AppointmentInput{
		"no title":  {ChangeID: cid()},
		"a bad day": {Title: "x", On: "soon", ChangeID: cid()},
		"no id":     {Title: "x"},
	} {
		if _, err := f.h.AddAppointment(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%s accepted: %v", name, err)
		}
	}
	for name, in := range map[string]IllnessInput{
		"no start":    {Title: "x", ChangeID: cid()},
		"ends before": {Title: "x", Started: "2026-12-10", Ended: "2026-12-01", ChangeID: cid()},
		"blank note":  {Title: "x", Started: "2026-12-10", Log: []IllnessLine{{On: "2026-12-10", Text: " "}}, ChangeID: cid()},
	} {
		if _, err := f.h.AddIllness(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("%s accepted: %v", name, err)
		}
	}
	ap, _ := f.h.AddAppointment(ctx, f.robin, AppointmentInput{Title: "Dentist", On: "2027-02-01", ChangeID: cid()})
	done, err := f.h.EditAppointment(ctx, f.robin, ap.ID, ap.Revision, AppointmentEdit{Done: ptr2(true)}, cid())
	if err != nil || !done.Done {
		t.Fatalf("ticking it done: %+v %v", done, err)
	}
	f.h.AddAppointment(ctx, f.robin, AppointmentInput{Title: "Eyes", On: "2027-01-05", ChangeID: cid()})
	l, _ := f.h.ListAppointments(ctx, f.robin)
	if len(l) != 2 || l[0].Title != "Eyes" || !l[1].Done {
		t.Fatalf("the ones still to come first, done ones last: %+v", l)
	}
}

func ptr2(b bool) *bool { return &b }
