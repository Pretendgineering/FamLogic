package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/health"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func TestHealthEntriesAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "t.db"))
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
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	master, _ := crypto.NewKey()
	kr, _ := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	hs := &health.Service{Records: rs, Allow: allow, DB: db}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Health: hs})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt1, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/health/entries"
	if rec := do(h, "GET", g, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	var e HealthEntry
	rec := do(h, "POST", g, rt1.Token, map[string]any{"kind": "measure", "metric": "weight", "value": "72.50", "unit": "kg", "changeId": "h1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	if rec.Code != 201 || e.Value != "72.50" || e.Unit != "kg" || e.Source != "manual" {
		t.Fatalf("add: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g, rt1.Token, map[string]any{"kind": "measure", "metric": "weight", "value": "heavy", "changeId": "h2"}); rec.Code != 400 {
		t.Fatalf("a value that is not a number: %d", rec.Code)
	}
	if rec := do(h, "POST", g, rt1.Token, map[string]any{"kind": "measure", "metric": "weight", "value": "70", "unit": "kg", "source": "imported", "changeId": "h3"}); rec.Code != 400 {
		t.Fatalf("an imported source cannot be sent: %d", rec.Code)
	}
	// Nobody else reads it: not the Group Admin, not another adult, not a child.
	for name, tok := range map[string]string{"admin": jt.Token, "child": ct.Token} {
		rec := do(h, "GET", g, tok, nil)
		var l HealthEntryList
		_ = json.Unmarshal(rec.Body.Bytes(), &l)
		if rec.Code != 200 || len(l.Entries) != 0 || strings.Contains(rec.Body.String(), "72.50") {
			t.Fatalf("%s sees someone else's entry: %d %s", name, rec.Code, rec.Body.String())
		}
		if rec := do(h, "PATCH", g+"/"+e.Id, tok, map[string]any{"baseRevision": e.Revision, "value": "1", "changeId": "x-" + name}); rec.Code != 404 {
			t.Fatalf("%s edits it: %d", name, rec.Code)
		}
		if rec := do(h, "DELETE", g+"/"+e.Id, tok, nil); rec.Code != 404 {
			t.Fatalf("%s deletes it: %d", name, rec.Code)
		}
	}
	// A young child keeps their own.
	if rec := do(h, "POST", g, ct.Token, map[string]any{"kind": "water", "value": "250", "unit": "ml", "changeId": "h4"}); rec.Code != 201 {
		t.Fatalf("a child keeps water: %d %s", rec.Code, rec.Body.String())
	}
	// The maker lists, filters, edits and removes.
	rec = do(h, "GET", g+"?kind=measure&metric=weight", rt1.Token, nil)
	var l HealthEntryList
	_ = json.Unmarshal(rec.Body.Bytes(), &l)
	if rec.Code != 200 || len(l.Entries) != 1 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"?limit=0", rt1.Token, nil); rec.Code != 400 {
		t.Fatalf("limit: %d", rec.Code)
	}
	rec = do(h, "PATCH", g+"/"+e.Id, rt1.Token, map[string]any{"baseRevision": e.Revision, "value": "73,0", "changeId": "h5"})
	var e2 HealthEntry
	_ = json.Unmarshal(rec.Body.Bytes(), &e2)
	if rec.Code != 200 || e2.Value != "73,0" || e2.Revision <= e.Revision {
		t.Fatalf("edit keeps what was typed: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", g+"/"+e.Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("remove: %d", rec.Code)
	}
	if rec := do(h, "GET", g, rt1.Token, nil); !strings.Contains(rec.Body.String(), `"entries":[]`) {
		t.Fatalf("after remove: %s", rec.Body.String())
	}
	// Medicines and doses: kept as typed, the maker's alone, a close repeat warns and is still kept.
	m := g[:len(g)-len("/entries")] + "/medicines"
	var med HealthMedicine
	rec = do(h, "POST", m, rt1.Token, map[string]any{"name": "Ibuprofen", "dose": "5 ml", "minGapMinutes": 240, "changeId": "m1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &med)
	if rec.Code != 201 || med.Dose != "5 ml" || med.MinGapMinutes != 240 {
		t.Fatalf("add a medicine: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", m, rt1.Token, map[string]any{"name": "X", "minGapMinutes": -1, "changeId": "m2"}); rec.Code != 400 {
		t.Fatalf("a negative gap: %d", rec.Code)
	}
	for name, tok := range map[string]string{"admin": jt.Token, "child": ct.Token} {
		rec := do(h, "GET", m, tok, nil)
		if rec.Code != 200 || strings.Contains(rec.Body.String(), "Ibuprofen") {
			t.Fatalf("%s sees someone else's medicine: %d %s", name, rec.Code, rec.Body.String())
		}
		if rec := do(h, "GET", m+"/"+med.Id+"/doses", tok, nil); rec.Code != 404 {
			t.Fatalf("%s lists the doses: %d", name, rec.Code)
		}
		if rec := do(h, "POST", m+"/"+med.Id+"/doses", tok, map[string]any{"changeId": "d-" + name}); rec.Code != 404 {
			t.Fatalf("%s logs a dose: %d", name, rec.Code)
		}
	}
	var added HealthDoseAdded
	rec = do(h, "POST", m+"/"+med.Id+"/doses", rt1.Token, map[string]any{"changeId": "d1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &added)
	if rec.Code != 201 || added.Warning != nil || added.Dose.Outcome != "taken" {
		t.Fatalf("a first dose: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", m+"/"+med.Id+"/doses", rt1.Token, map[string]any{"changeId": "d2"})
	_ = json.Unmarshal(rec.Body.Bytes(), &added)
	if rec.Code != 201 || added.Warning == nil || !strings.Contains(*added.Warning, "4 hours") {
		t.Fatalf("a repeat dose warns and is kept: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "GET", m+"/"+med.Id+"/doses", rt1.Token, nil)
	var dl HealthDoseList
	_ = json.Unmarshal(rec.Body.Bytes(), &dl)
	if rec.Code != 200 || len(dl.Doses) != 2 {
		t.Fatalf("both doses are kept: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", g[:len(g)-len("/entries")]+"/doses/"+dl.Doses[0].Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("take back a dose: %d", rec.Code)
	}
	rec = do(h, "PATCH", m+"/"+med.Id, rt1.Token, map[string]any{"baseRevision": med.Revision, "minGapMinutes": 0, "changeId": "m3"})
	_ = json.Unmarshal(rec.Body.Bytes(), &med)
	if rec.Code != 200 || med.MinGapMinutes != 0 {
		t.Fatalf("clear the gap: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", m+"/"+med.Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("delete a medicine: %d", rec.Code)
	}
	// Conditions and allergies: private, never shown to anyone else.
	cd := g[:len(g)-len("/entries")] + "/conditions"
	var cond HealthCondition
	rec = do(h, "POST", cd, rt1.Token, map[string]any{"kind": "allergy", "name": "Peanuts", "detail": "hives", "changeId": "c1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &cond)
	if rec.Code != 201 || cond.Name != "Peanuts" || cond.Kind != "allergy" {
		t.Fatalf("add an allergy: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", cd, rt1.Token, map[string]any{"kind": "allergy", "name": " ", "changeId": "c2"}); rec.Code != 400 {
		t.Fatalf("no name: %d", rec.Code)
	}
	for name, tok := range map[string]string{"admin": jt.Token, "child": ct.Token} {
		if rec := do(h, "GET", cd, tok, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "Peanuts") {
			t.Fatalf("%s sees someone else's allergy: %d %s", name, rec.Code, rec.Body.String())
		}
		if rec := do(h, "PATCH", cd+"/"+cond.Id, tok, map[string]any{"baseRevision": cond.Revision, "name": "x", "changeId": "cx-" + name}); rec.Code != 404 {
			t.Fatalf("%s edits it: %d", name, rec.Code)
		}
	}
	rec = do(h, "PATCH", cd+"/"+cond.Id, rt1.Token, map[string]any{"baseRevision": cond.Revision, "endedOn": "2026-12-01", "changeId": "c3"})
	_ = json.Unmarshal(rec.Body.Bytes(), &cond)
	if rec.Code != 200 || cond.EndedOn != "2026-12-01" {
		t.Fatalf("edit: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", cd+"/"+cond.Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	// Visit notes and illness episodes: private the same way.
	ap := g[:len(g)-len("/entries")] + "/appointments"
	var visit HealthAppointment
	rec = do(h, "POST", ap, rt1.Token, map[string]any{"title": "Dr Okafor", "day": "2027-01-12", "questions": []string{"Is the cough normal?"}, "changeId": "ap1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &visit)
	if rec.Code != 201 || visit.Day != "2027-01-12" || len(visit.Questions) != 1 {
		t.Fatalf("add a visit note: %d %s", rec.Code, rec.Body.String())
	}
	il := g[:len(g)-len("/entries")] + "/illnesses"
	var ep HealthIllness
	rec = do(h, "POST", il, rt1.Token, map[string]any{"title": "Chest cold", "started": "2026-12-10", "log": []map[string]any{{"day": "2026-12-11", "text": "fever"}}, "changeId": "il1"})
	_ = json.Unmarshal(rec.Body.Bytes(), &ep)
	if rec.Code != 201 || ep.Title != "Chest cold" || len(ep.Log) != 1 {
		t.Fatalf("add an episode: %d %s", rec.Code, rec.Body.String())
	}
	for name, tok := range map[string]string{"admin": jt.Token, "child": ct.Token} {
		for _, u := range []string{ap, il} {
			if rec := do(h, "GET", u, tok, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "Chest cold") || strings.Contains(rec.Body.String(), "Okafor") {
				t.Fatalf("%s sees someone else's note: %d %s", name, rec.Code, rec.Body.String())
			}
		}
		if rec := do(h, "DELETE", il+"/"+ep.Id, tok, nil); rec.Code != 404 {
			t.Fatalf("%s removes an episode: %d", name, rec.Code)
		}
	}
	if rec := do(h, "PATCH", ap+"/"+visit.Id, rt1.Token, map[string]any{"baseRevision": visit.Revision, "done": true, "changeId": "ap2"}); rec.Code != 200 {
		t.Fatalf("tick a visit done: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", ap+"/"+visit.Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("delete a visit note: %d", rec.Code)
	}
	if rec := do(h, "DELETE", il+"/"+ep.Id, rt1.Token, nil); rec.Code != 204 {
		t.Fatalf("delete an episode: %d", rec.Code)
	}
}

func TestHealthCareGrantsAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "t.db"))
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
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	master, _ := crypto.NewKey()
	kr, _ := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	hs := &health.Service{Records: rs, Allow: allow, DB: db}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Health: hs})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID + "/health"
	if rec := do(h, "POST", g+"/medicines", ct.Token, map[string]any{"name": "Cedar syrup", "dose": "5 ml", "changeId": "m1"}); rec.Code != 201 {
		t.Fatalf("the child keeps a medicine: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", g+"/care/"+mem["Casey"]+"/records", rt.Token, nil); rec.Code != 404 {
		t.Fatalf("a parent reads without being named: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/care", ct.Token, map[string]any{"carer": mem["Robin"]}); rec.Code != 403 {
		t.Fatalf("a younger child named a carer: %d", rec.Code)
	}
	rec := do(h, "POST", g+"/care", jt.Token, map[string]any{"subject": mem["Casey"], "carer": mem["Robin"], "sections": []string{"medicines"}, "logDoses": true})
	var gr HealthCareGrant
	_ = json.Unmarshal(rec.Body.Bytes(), &gr)
	if rec.Code != 201 || gr.Id == "" || len(gr.Sections) != 1 || gr.CanEnd != true {
		t.Fatalf("name a carer: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "GET", g+"/care/"+mem["Casey"]+"/records", rt.Token, nil)
	var rr HealthCareRecords
	_ = json.Unmarshal(rec.Body.Bytes(), &rr)
	if rec.Code != 200 || len(rr.Medicines) != 1 || rr.Medicines[0].Name != "Cedar syrup" || len(rr.Entries) != 0 {
		t.Fatalf("a carer reads: %d %s", rec.Code, rec.Body.String())
	}
	// A carer allowed to log records a dose, which joins the child's own history and says who gave it.
	var meds HealthMedicineList
	_ = json.Unmarshal(do(h, "GET", g+"/medicines", ct.Token, nil).Body.Bytes(), &meds)
	if len(meds.Medicines) != 1 {
		t.Fatalf("the child's medicines: %+v", meds)
	}
	rec = do(h, "POST", g+"/care/"+mem["Casey"]+"/medicines/"+meds.Medicines[0].Id+"/doses", rt.Token, map[string]any{"changeId": "d1"})
	var added HealthDoseAdded
	_ = json.Unmarshal(rec.Body.Bytes(), &added)
	if rec.Code != 201 || added.Dose.By == nil || *added.Dose.By != mem["Robin"] {
		t.Fatalf("a carer's dose: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/care/"+mem["Casey"]+"/medicines/"+meds.Medicines[0].Id+"/doses", jt.Token, map[string]any{"changeId": "d2"}); rec.Code != 404 {
		t.Fatalf("a Group Admin who is not the carer logged a dose: %d", rec.Code)
	}
	rec = do(h, "GET", g+"/medicines/"+meds.Medicines[0].Id+"/doses", ct.Token, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), mem["Robin"]) {
		t.Fatalf("the child's history shows who gave it: %d %s", rec.Code, rec.Body.String())
	}
	// Reading is read-only and the Group Admin as such still reads nothing.
	if rec := do(h, "GET", g+"/care/"+mem["Casey"]+"/records", jt.Token, nil); rec.Code != 404 {
		t.Fatalf("a Group Admin who is not the carer reads: %d", rec.Code)
	}
	rec = do(h, "GET", g+"/care", ct.Token, nil)
	var l HealthCareList
	_ = json.Unmarshal(rec.Body.Bytes(), &l)
	if rec.Code != 200 || len(l.Grants) != 1 || !l.Grants[0].Mine || l.Grants[0].CanEnd {
		t.Fatalf("the child sees who may read and cannot end it: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", g+"/care/"+gr.Id, ct.Token, nil); rec.Code != 403 {
		t.Fatalf("a younger child ended access: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/care/"+gr.Id, jt.Token, nil); rec.Code != 204 {
		t.Fatalf("the Group Admin ends it: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/care/"+mem["Casey"]+"/records", rt.Token, nil); rec.Code != 404 {
		t.Fatalf("read after it ended: %d", rec.Code)
	}
	// A grant that lets a carer read and add visit notes and illness episodes: they join the child's own lists.
	if rec := do(h, "POST", g+"/care", jt.Token, map[string]any{"subject": mem["Casey"], "carer": mem["Robin"], "addEpisodes": true}); rec.Code != 400 {
		t.Fatalf("adding without reading: %d", rec.Code)
	}
	rec = do(h, "POST", g+"/care", jt.Token, map[string]any{"subject": mem["Casey"], "carer": mem["Robin"], "readEpisodes": true, "addEpisodes": true})
	gr = HealthCareGrant{}
	_ = json.Unmarshal(rec.Body.Bytes(), &gr)
	if rec.Code != 201 || gr.ReadEpisodes == nil || !*gr.ReadEpisodes || gr.AddEpisodes == nil || !*gr.AddEpisodes {
		t.Fatalf("name a carer with episodes: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", g+"/care/"+mem["Casey"]+"/illnesses", rt.Token, map[string]any{"title": "Cold", "started": "2026-12-20", "changeId": "i1"})
	var il HealthIllness
	_ = json.Unmarshal(rec.Body.Bytes(), &il)
	if rec.Code != 201 || il.By == nil || *il.By != mem["Robin"] {
		t.Fatalf("a carer's episode: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/care/"+mem["Casey"]+"/appointments", rt.Token, map[string]any{"title": "Check-up", "day": "2027-01-10", "changeId": "a1"}); rec.Code != 201 {
		t.Fatalf("a carer's visit note: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/care/"+mem["Casey"]+"/illnesses", jt.Token, map[string]any{"title": "Cold", "started": "2026-12-20", "changeId": "i2"}); rec.Code != 404 {
		t.Fatalf("a Group Admin who is not the carer added an episode: %d", rec.Code)
	}
	rec = do(h, "GET", g+"/care/"+mem["Casey"]+"/records", rt.Token, nil)
	rr = HealthCareRecords{}
	_ = json.Unmarshal(rec.Body.Bytes(), &rr)
	if rec.Code != 200 || rr.Illnesses == nil || len(*rr.Illnesses) != 1 || rr.Appointments == nil || len(*rr.Appointments) != 1 || rr.CanAddEpisodes == nil {
		t.Fatalf("the carer reads them back: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "GET", g+"/illnesses", ct.Token, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), mem["Robin"]) {
		t.Fatalf("the child's own list says who added it: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", g+"/illnesses/"+il.Id, ct.Token, nil); rec.Code != 204 {
		t.Fatalf("the child takes it back: %d", rec.Code)
	}
}
