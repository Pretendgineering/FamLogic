package api

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/profiles"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
	"github.com/pretendgineering/famlogic/server/internal/vault"
)

// QA-PROFILES: a gift idea about Robin leaves no trace for Robin, and a health
// section stays out of reach of a child.
func TestProfilesAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "p.db"))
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
	mem := map[string]string{}
	for _, who := range []struct{ id, name, preset string }{{robin.ID, "Robin", "adult"}, {casey.ID, "Casey", "younger_child"}} {
		inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
		m, err := gs.Accept(ctx, who.id, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		mem[who.name] = m.MembershipID
		if err := pol.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	// Robin is also a Group Admin: the gift rule holds for admins too.
	if _, err := db.Exec(`UPDATE memberships SET is_group_admin = 1 WHERE id = ?`, mem["Robin"]); err != nil {
		t.Fatal(err)
	}
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(ctx, db, master, nil, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := pol.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	rs := &records.Service{DB: db, Seal: kr, Allow: allow}
	bs := &blobs.Service{DB: db, Dir: filepath.Join(dir, "blobs"), Seal: kr, Records: rs}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Changes: rs, Profiles: &profiles.Service{DB: db, Records: rs, Allow: allow, Files: bs}, Blobs: bs})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	base := "/v1/groups/" + cedar.GroupID
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }

	if rec := do(h, "GET", base+"/profiles", "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	var card Profile
	rec := do(h, "POST", base+"/profiles", jt.Token, map[string]any{"name": "Robin", "member": mem["Robin"], "changeId": "a1"})
	read(rec.Body.Bytes(), &card)
	if rec.Code != 201 || card.Member != mem["Robin"] || card.Mine {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	// A child cannot write a card; a bad birthday is refused.
	if rec := do(h, "POST", base+"/profiles", ct.Token, map[string]any{"name": "Pip", "changeId": "a2"}); rec.Code != 403 {
		t.Fatalf("child create: %d", rec.Code)
	}
	if rec := do(h, "PATCH", base+"/profiles/"+card.Id, jt.Token, map[string]any{"baseRevision": 1, "birthday": "soon", "changeId": "a3"}); rec.Code != 400 {
		t.Fatalf("bad birthday: %d", rec.Code)
	}
	// Gift ideas for Robin, and a health section.
	var gifts, health ProfileSection
	rec = do(h, "POST", base+"/profiles/"+card.Id+"/sections", jt.Token, map[string]any{"kind": "gifts", "fields": []map[string]any{{"label": "Idea", "value": "a very good kettle"}}, "changeId": "a4"})
	read(rec.Body.Bytes(), &gifts)
	if rec.Code != 201 {
		t.Fatalf("gifts: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", base+"/profiles/"+card.Id+"/sections", jt.Token, map[string]any{"kind": "health", "fields": []map[string]any{{"label": "Allergies", "value": "none known"}}, "changeId": "a5"})
	read(rec.Body.Bytes(), &health)
	if rec.Code != 201 || !health.Sensitive {
		t.Fatalf("health: %d %s", rec.Code, rec.Body.String())
	}
	// Robin: a Group Admin and the subject. Nothing of the gift list anywhere.
	for _, path := range []string{"/profiles/" + card.Id, "/profiles", "/profile-sections/" + gifts.Id} {
		rec := do(h, "GET", base+path, rt.Token, nil)
		if strings.Contains(rec.Body.String(), "kettle") || strings.Contains(rec.Body.String(), gifts.Id) {
			t.Fatalf("%s leaks the gift list: %s", path, rec.Body.String())
		}
	}
	var d ProfileDetail
	read(do(h, "GET", base+"/profiles/"+card.Id, rt.Token, nil).Body.Bytes(), &d)
	if len(d.Sections) != 1 || d.Sections[0].Kind != "health" {
		t.Fatalf("Robin sees %+v", d.Sections)
	}
	if rec := do(h, "PATCH", base+"/profile-sections/"+gifts.Id, rt.Token, map[string]any{"baseRevision": 1, "title": "x", "changeId": "a6"}); rec.Code != 404 {
		t.Fatalf("subject edits the list: %d", rec.Code)
	}
	if rec := do(h, "GET", base+"/changes?after=0", rt.Token, nil); strings.Contains(rec.Body.String(), gifts.Id) {
		t.Fatalf("change feed names the list: %s", rec.Body.String())
	}
	// Casey (a child) reads the card, not the health section.
	read(do(h, "GET", base+"/profiles/"+card.Id, ct.Token, nil).Body.Bytes(), &d)
	for _, s := range d.Sections {
		if s.Kind == "health" {
			t.Fatal("a child reads the health section")
		}
	}
	// Putting the subject in the list's audience is refused.
	rec = do(h, "PUT", base+"/profile-sections/"+gifts.Id+"/audience", jt.Token, map[string]any{"audience": map[string]any{"kind": "everyone"}})
	if rec.Code != 400 {
		t.Fatalf("audience everyone: %d %s", rec.Code, rec.Body.String())
	}
	// A sitter card: chosen details only, no sign-in, logged, and revocable.
	var created CreatedCareCard
	pick := []map[string]any{{"section": health.Id, "fields": []string{health.Fields[0].Id}}}
	exp := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	if rec := do(h, "POST", base+"/profiles/"+card.Id+"/care-cards", ct.Token, map[string]any{"recipient": "Sam", "picks": pick, "expiresAt": exp}); rec.Code != 403 {
		t.Fatalf("child makes a care card: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/profiles/"+card.Id+"/care-cards", jt.Token, map[string]any{"recipient": "Sam", "picks": []map[string]any{{"section": gifts.Id, "fields": []string{gifts.Fields[0].Id}}}, "expiresAt": exp}); rec.Code != 400 {
		t.Fatalf("gift ideas on a care card: %d", rec.Code)
	}
	rec = do(h, "POST", base+"/profiles/"+card.Id+"/care-cards", jt.Token, map[string]any{"recipient": "Sam", "template": "babysitter", "picks": pick, "expiresAt": exp})
	read(rec.Body.Bytes(), &created)
	if rec.Code != 201 || !strings.HasPrefix(created.Secret, "cc_") {
		t.Fatalf("care card: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", "/v1/care-cards/open", "", map[string]any{"secret": created.Secret})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "none known") || strings.Contains(rec.Body.String(), "kettle") {
		t.Fatalf("open: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", "/v1/care-cards/open", "", map[string]any{"secret": "cc_guess"}); rec.Code != 404 {
		t.Fatalf("unknown secret: %d", rec.Code)
	}
	var log CareCardAccessList
	read(do(h, "GET", base+"/care-cards/"+created.Card.Id+"/access", jt.Token, nil).Body.Bytes(), &log)
	if len(log.Openings) != 1 {
		t.Fatalf("log: %+v", log)
	}
	if rec := do(h, "POST", base+"/care-cards/"+created.Card.Id+"/revoke", jt.Token, nil); rec.Code != 200 {
		t.Fatalf("revoke: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/care-cards/open", "", map[string]any{"secret": created.Secret}); rec.Code != 404 {
		t.Fatalf("revoked card opens: %d", rec.Code)
	}
	// A pet: shared feeding with a double-feed warning, then a memorial.
	var pet Profile
	rec = do(h, "POST", base+"/profiles", jt.Token, map[string]any{"name": "Rex", "species": "Dog", "changeId": "p1"})
	read(rec.Body.Bytes(), &pet)
	if rec.Code != 201 || pet.Species != "Dog" || pet.Memorial {
		t.Fatalf("pet: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base+"/profiles/"+pet.Id+"/care-log", ct.Token, map[string]any{"kind": "fed", "note": "one scoop", "changeId": "f1"}); rec.Code != 201 {
		t.Fatalf("child feeds: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", base+"/profiles/"+pet.Id+"/care-log", jt.Token, map[string]any{"kind": "fed", "changeId": "f2"})
	var conflict PetCareConflict
	read(rec.Body.Bytes(), &conflict)
	if rec.Code != 409 || conflict.Recent == nil || conflict.Recent.Note != "one scoop" {
		t.Fatalf("double feed: %d %s", rec.Code, rec.Body.String())
	}
	// A vet visit is logged once; a next appointment needs the calendar, which this test does not wire.
	if rec := do(h, "POST", base+"/profiles/"+pet.Id+"/vet-visits", jt.Token, map[string]any{"note": "Booster", "changeId": "vv1"}); rec.Code != 201 || !strings.Contains(rec.Body.String(), "Vet visit") {
		t.Fatalf("a vet visit: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base+"/profiles/"+pet.Id+"/vet-visits", jt.Token, map[string]any{"note": "x", "next": map[string]any{"date": "2027-01-12", "zone": "Europe/London", "calendar": "c"}, "changeId": "vv2"}); rec.Code != 400 {
		t.Fatalf("a next appointment with no calendar service: %d", rec.Code)
	}
	// A vaccination is its own sealed record: written by an adult, never part of the card's sections,
	// and a child sees neither it nor any trace of it.
	rec = do(h, "POST", base+"/profiles/"+pet.Id+"/vaccines", jt.Token, map[string]any{"name": "Rabies", "givenOn": "2026-03-01", "dueOn": "2027-03-01", "changeId": "vx1"})
	var vac ProfileVaccine
	read(rec.Body.Bytes(), &vac)
	if rec.Code != 201 || vac.Name != "Rabies" || vac.DueOn != "2027-03-01" {
		t.Fatalf("add vaccine: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base+"/profiles/"+pet.Id+"/vaccines", ct.Token, map[string]any{"name": "x", "changeId": "vx2"}); rec.Code != 403 {
		t.Fatalf("child adds a vaccine: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/profiles/"+pet.Id+"/vaccines", jt.Token, map[string]any{"name": "x", "dueOn": "next week", "changeId": "vx3"}); rec.Code != 400 {
		t.Fatalf("bad date: %d", rec.Code)
	}
	if rec := do(h, "GET", base+"/profiles/"+pet.Id+"/vaccines", ct.Token, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "Rabies") {
		t.Fatalf("child lists vaccines: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", base+"/profiles/"+pet.Id, jt.Token, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "Rabies") {
		t.Fatalf("a vaccine leaked into the card: %d", rec.Code)
	}
	if rec := do(h, "PATCH", base+"/profile-vaccines/"+vac.Id, jt.Token, map[string]any{"baseRevision": vac.Revision, "dueOn": "2028-03-01", "changeId": "vx4"}); rec.Code != 200 || !strings.Contains(rec.Body.String(), "2028-03-01") {
		t.Fatalf("edit vaccine: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "DELETE", base+"/profile-vaccines/"+vac.Id, ct.Token, nil); rec.Code != 403 && rec.Code != 404 {
		t.Fatalf("child removes a vaccine: %d", rec.Code)
	}
	if rec := do(h, "DELETE", base+"/profile-vaccines/"+vac.Id, jt.Token, nil); rec.Code != 204 {
		t.Fatalf("remove vaccine: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/profiles/"+pet.Id+"/care-log", jt.Token, map[string]any{"kind": "fed", "confirm": true, "changeId": "f2"}); rec.Code != 201 {
		t.Fatalf("confirmed: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/profiles/"+pet.Id+"/memorial", jt.Token, map[string]any{"baseRevision": 1, "memorial": true, "changeId": "m1"}); rec.Code != 200 {
		t.Fatalf("memorial: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", base+"/profiles/"+pet.Id+"/care-log", jt.Token, map[string]any{"kind": "walked", "changeId": "w1"}); rec.Code != 400 {
		t.Fatalf("care after memorial: %d", rec.Code)
	}
	var plog PetCareList
	read(do(h, "GET", base+"/profiles/"+pet.Id+"/care-log", ct.Token, nil).Body.Bytes(), &plog)
	if len(plog.Entries) != 3 {
		t.Fatalf("history: %+v", plog)
	}
	// Delete the section.
	if rec := do(h, "DELETE", base+"/profile-sections/"+gifts.Id, jt.Token, nil); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	// QA-CONTACTS over HTTP: personal by default, notes stay with their writer,
	// a duplicate needs a deliberate confirm, and an import previews first.
	var vet Contact
	rec = do(h, "POST", base+"/contacts", jt.Token, map[string]any{"name": "Dr Okafor", "relationship": "Vet", "shared": true, "notes": "call after 9",
		"details": []map[string]any{{"kind": "phone", "label": "Work", "value": "+1 555 010 0100"}}, "changeId": "k1"})
	if rec.Code != 201 {
		t.Fatalf("create contact: %d %s", rec.Code, rec.Body)
	}
	read(rec.Body.Bytes(), &vet)
	if !vet.Shared || vet.Notes != "call after 9" {
		t.Fatalf("writer sees %+v", vet)
	}
	var seen Contact
	read(do(h, "GET", base+"/contacts/"+vet.Id, rt.Token, nil).Body.Bytes(), &seen)
	if seen.Notes != "" || seen.HasNotes || len(seen.Details) != 1 {
		t.Fatalf("reader sees %+v", seen)
	}
	if rec := do(h, "POST", base+"/contacts", ct.Token, map[string]any{"name": "Anyone", "changeId": "k2"}); rec.Code != 403 {
		t.Fatalf("a child adds a contact: %d", rec.Code)
	}
	rec = do(h, "POST", base+"/contacts", rt.Token, map[string]any{"name": "dr okafor", "changeId": "k3"})
	var dup ContactDuplicate
	read(rec.Body.Bytes(), &dup)
	if rec.Code != 409 || len(dup.Similar) != 1 || dup.Similar[0].Notes != "" {
		t.Fatalf("duplicate: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", base+"/contacts", rt.Token, map[string]any{"name": "dr okafor", "confirm": true, "notes": "mine", "changeId": "k3"}); rec.Code != 201 {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body)
	}
	var list ContactList
	read(do(h, "GET", base+"/contacts", jt.Token, nil).Body.Bytes(), &list)
	if len(list.Contacts) != 1 {
		t.Fatalf("Jules lists %d contacts", len(list.Contacts))
	}
	if rec := do(h, "PATCH", base+"/contacts/"+vet.Id, ct.Token, map[string]any{"baseRevision": 1, "contact": map[string]any{"name": "x", "changeId": "k4"}}); rec.Code != 403 && rec.Code != 404 {
		t.Fatalf("child edits: %d", rec.Code)
	}
	vcf := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Pat Lee\r\nTEL;TYPE=WORK:555 0142\r\nEND:VCARD\r\n"
	var pre ContactImportPreview
	rec = do(h, "POST", base+"/contacts-import/preview", rt.Token, map[string]any{"vcard": vcf})
	read(rec.Body.Bytes(), &pre)
	if rec.Code != 200 || len(pre.Items) != 1 || pre.Items[0].Contact.Name != "Pat Lee" {
		t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	var res ContactImportResult
	rec = do(h, "POST", base+"/contacts-import", rt.Token, map[string]any{"vcard": vcf, "picks": []int{0}, "changeId": "i1"})
	read(rec.Body.Bytes(), &res)
	if rec.Code != 200 || len(res.Added) != 1 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", base+"/contacts/"+res.Added[0].Id+"/vcard", rt.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "FN:Pat Lee") || rec.Header().Get("Content-Type") != "text/vcard; charset=utf-8" {
		t.Fatalf("export: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", base+"/contacts/"+res.Added[0].Id, jt.Token, nil); rec.Code != 404 {
		t.Fatalf("another reads a personal contact: %d", rec.Code)
	}
	if rec := do(h, "DELETE", base+"/contacts/"+vet.Id, jt.Token, nil); rec.Code != 204 {
		t.Fatalf("delete contact: %d", rec.Code)
	}
	// A dog's photo: upload, set, everyone reads it, replace deletes the old one.
	var dog Profile
	rec = do(h, "POST", base+"/profiles", jt.Token, map[string]any{"name": "Biscuit", "species": "Dog", "changeId": "ph0"})
	read(rec.Body.Bytes(), &dog)
	png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0x42}, 3000)...)
	put := func(extra byte) Blob {
		var b Blob
		rec := upload(h, jt.Token, cedar.GroupID, "purpose=profile_photo&name=biscuit.png", append(png, extra))
		read(rec.Body.Bytes(), &b)
		if rec.Code != 201 {
			t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
		}
		return b
	}
	first := put(1)
	rec = do(h, "PUT", base+"/profiles/"+dog.Id+"/photo", jt.Token, map[string]any{"baseRevision": dog.Revision, "blobId": first.Id, "changeId": "ph1"})
	read(rec.Body.Bytes(), &dog)
	if rec.Code != 200 || dog.Photo != first.Id || dog.PhotoRevision != 1 {
		t.Fatalf("set photo: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", base+"/blobs/"+first.Id, ct.Token, nil); rec.Code != 200 {
		t.Fatalf("a child reads the dog's photo: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/profiles/"+dog.Id+"/photo", ct.Token, map[string]any{"baseRevision": dog.Revision, "blobId": "", "changeId": "ph2"}); rec.Code != 403 {
		t.Fatalf("a child removes a photo: %d", rec.Code)
	}
	second := put(2)
	rec = do(h, "PUT", base+"/profiles/"+dog.Id+"/photo", jt.Token, map[string]any{"baseRevision": dog.Revision, "blobId": second.Id, "changeId": "ph3"})
	read(rec.Body.Bytes(), &dog)
	if rec.Code != 200 || dog.PhotoRevision != 2 {
		t.Fatalf("replace photo: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", base+"/blobs/"+first.Id, jt.Token, nil); rec.Code != 404 {
		t.Fatalf("the replaced photo is still there: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/profiles/"+dog.Id+"/photo", jt.Token, map[string]any{"baseRevision": dog.Revision, "blobId": "blob_NOTREAL0000000000000000", "changeId": "ph4"}); rec.Code != 400 {
		t.Fatalf("a photo that is not there: %d", rec.Code)
	}
}

// The vault settings are for Group Admins only, the editor must be a member, and
// an edit made with no editor set shows up as a review item that can be resolved.
func TestVaultSettingsAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "v.db"))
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
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
	rm, err := gs.Accept(ctx, robin.ID, inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	eng := &vault.Engine{DB: db, Root: filepath.Join(dir, "vault")}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Vault: eng})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	base := "/v1/groups/" + cedar.GroupID + "/vault"
	if rec := do(h, "GET", base, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "GET", base, rt.Token, nil); rec.Code != 403 {
		t.Fatalf("a member who is not an admin: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/editor", rt.Token, map[string]any{"membershipId": rm.MembershipID}); rec.Code != 403 {
		t.Fatalf("a member set the editor: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/editor", jt.Token, map[string]any{"membershipId": "mem_nobody"}); rec.Code != 400 {
		t.Fatalf("a stranger became the editor: %d", rec.Code)
	}
	var st VaultStatus
	rec := do(h, "PUT", base+"/editor", jt.Token, map[string]any{"membershipId": rm.MembershipID})
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if rec.Code != 200 || st.EditorMembershipId != rm.MembershipID {
		t.Fatalf("set editor: %d %s", rec.Code, rec.Body)
	}
	rec = do(h, "PUT", base+"/editor", jt.Token, map[string]any{"membershipId": ""})
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if rec.Code != 200 || st.EditorMembershipId != "" {
		t.Fatalf("turn off: %d %s", rec.Code, rec.Body)
	}
	if _, err := db.Exec(`INSERT INTO vault_review (id, group_id, record_id, family, path, copy_path, reason, created_at) VALUES ('vr_1', ?, 'r', 'Tasks', 'Cedar/Tasks/A.md', 'Cedar/_Review/A.md', 'why', ?)`, cedar.GroupID, time.Now().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	rec = do(h, "GET", base, jt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if len(st.Reviews) != 1 || st.Reviews[0].Reason != "why" {
		t.Fatalf("reviews: %s", rec.Body)
	}
	if rec := do(h, "POST", base+"/reviews/vr_1/resolve", rt.Token, nil); rec.Code != 403 {
		t.Fatalf("a member resolved: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/reviews/vr_1/resolve", jt.Token, nil); rec.Code != 204 {
		t.Fatalf("resolve: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/reviews/vr_1/resolve", jt.Token, nil); rec.Code != 404 {
		t.Fatalf("resolved twice: %d", rec.Code)
	}
}
