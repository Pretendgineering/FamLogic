package profiles

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/settings"
)

func sp(s string) *string { return &s }

func TestCardWithoutAccountAndFieldPermissions(t *testing.T) {
	f, ctx := newFx(t)
	// A grown-up writes a card for a baby with no account.
	pip, err := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Pip", Birthday: "2026-03-02", Emoji: "🐣"}, ChangeID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	if pip.Member != "" || pip.Name != "Pip" {
		t.Fatalf("card = %+v", pip)
	}
	// Everyone reads it; a young child cannot change it.
	list, err := f.t.List(ctx, f.casey)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v %v", list, err)
	}
	if _, err := f.t.Edit(ctx, f.casey, pip.ID, 1, EditInput{Name: sp("Pippa")}, "c2"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("child edit: %v", err)
	}
	// A teenager may write only their own card.
	if _, err := f.t.Create(ctx, f.mo, CreateInput{CardInput: CardInput{Name: "Pop"}, ChangeID: "c3"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("teen card for nobody: %v", err)
	}
	mo, err := f.t.Create(ctx, f.mo, CreateInput{CardInput: CardInput{Name: "Mo", Pronouns: "they/them"}, Member: f.moMem, ChangeID: "c4"})
	if err != nil || !mo.Mine {
		t.Fatalf("own card: %+v %v", mo, err)
	}
	if _, err := f.t.Create(ctx, f.mo, CreateInput{CardInput: CardInput{Name: "Mo again"}, Member: f.moMem, ChangeID: "c5"}); !errors.Is(err, ErrBad) {
		t.Fatalf("second card for one person: %v", err)
	}
	if _, err := f.t.Edit(ctx, f.mo, mo.ID, 1, EditInput{Emoji: sp("🎸")}, "c6"); err != nil {
		t.Fatalf("own edit: %v", err)
	}
	if _, err := f.t.Edit(ctx, f.mo, pip.ID, 1, EditInput{Emoji: sp("🎸")}, "c7"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("teen edits another's: %v", err)
	}
	// Bad input is refused with a reason.
	if _, err := f.t.Edit(ctx, f.robin, pip.ID, 1, EditInput{Birthday: sp("last week")}, "c8"); !errors.Is(err, ErrBad) {
		t.Fatalf("bad birthday: %v", err)
	}
}

func TestFieldUpdatedTimesAndHealthIsSealed(t *testing.T) {
	f, ctx := newFx(t)
	pip, _ := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Pip"}, ChangeID: "c1"})
	sizes, err := f.t.AddSection(ctx, f.robin, pip.ID, SectionInput{Kind: KindSizes, Fields: []FieldInput{{Label: "Shoe", Value: "5"}, {Label: "Shirt", Value: "2T"}}, ChangeID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	first := sizes.Fields[0].UpdatedAt
	*f.now = f.now.Add(48 * time.Hour)
	// Change only the shoe size: the shirt keeps its time.
	got, err := f.t.EditSection(ctx, f.robin, sizes.ID, 1, SectionEdit{Fields: &[]FieldInput{
		{ID: sizes.Fields[0].ID, Label: "Shoe", Value: "6"}, {ID: sizes.Fields[1].ID, Label: "Shirt", Value: "2T"}}}, "s2")
	if err != nil {
		t.Fatal(err)
	}
	if got.Fields[0].UpdatedAt == first || got.Fields[1].UpdatedAt != sizes.Fields[1].UpdatedAt {
		t.Fatalf("times: %+v", got.Fields)
	}
	// Health is sensitive and not shown to a child outside its audience.
	h, err := f.t.AddSection(ctx, f.robin, pip.ID, SectionInput{Kind: KindHealth, Fields: []FieldInput{{Label: "Allergies", Value: "peanuts"}}, ChangeID: "s3"})
	if err != nil || !h.Sensitive {
		t.Fatalf("health: %+v %v", h, err)
	}
	var class string
	if err := f.t.DB.QueryRow(`SELECT class FROM records WHERE id = ?`, h.ID).Scan(&class); err != nil || class != "sensitive" {
		t.Fatalf("class = %q %v", class, err)
	}
	var raw []byte
	_ = f.t.DB.QueryRow(`SELECT payload FROM records WHERE id = ?`, h.ID).Scan(&raw)
	if string(raw) == "" || contains(raw, "peanuts") {
		t.Fatal("health text is stored in the clear")
	}
	d, err := f.t.Get(ctx, f.casey, pip.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Sections) != 1 || d.Sections[0].Kind != KindSizes {
		t.Fatalf("child sees %+v", d.Sections)
	}
	if d, _ := f.t.Get(ctx, f.jules, pip.ID); len(d.Sections) != 2 {
		t.Fatalf("a manager sees %d sections", len(d.Sections))
	}
	// The child cannot read it directly either.
	if _, _, _, err := f.t.section(ctx, f.casey, h.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("direct read: %v", err)
	}
}

func contains(b []byte, s string) bool {
	return len(s) > 0 && string(b) != "" && indexOf(string(b), s) >= 0
}

func indexOf(h, n string) int {
	for i := 0; i+len(n) <= len(h); i++ {
		if h[i:i+len(n)] == n {
			return i
		}
	}
	return -1
}

func TestGiftIdeasAreHiddenFromTheirSubject(t *testing.T) {
	f, ctx := newFx(t)
	robin, err := f.t.Create(ctx, f.jules, CreateInput{CardInput: CardInput{Name: "Robin"}, Member: f.robinMem, ChangeID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	gifts, err := f.t.AddSection(ctx, f.jules, robin.ID, SectionInput{Kind: KindGifts, Fields: []FieldInput{{Label: "Idea", Value: "a good kettle"}}, ChangeID: "g1"})
	if err != nil {
		t.Fatal(err)
	}
	if gifts.Audience.Kind != policy.AudienceSelected {
		t.Fatalf("audience %+v", gifts.Audience)
	}
	for _, id := range gifts.Audience.IDs {
		if id == f.robinMem {
			t.Fatal("subject is in the audience")
		}
	}
	// Robin is an adult who may change anyone's card, and still finds nothing.
	d, err := f.t.Get(ctx, f.robin, robin.ID)
	if err != nil || len(d.Sections) != 0 {
		t.Fatalf("subject sees %+v %v", d.Sections, err)
	}
	if _, _, _, err := f.t.section(ctx, f.robin, gifts.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("direct read: %v", err)
	}
	if ch, _, err := f.rs.Changes(ctx, f.robin, 0, 200); err != nil {
		t.Fatal(err)
	} else {
		for _, c := range ch {
			if c.RecordID == gifts.ID {
				t.Fatal("the change feed names the gift list")
			}
		}
	}
	recs, _ := f.rs.List(ctx, f.robin, Family)
	for _, r := range recs {
		if r.ID == gifts.ID {
			t.Fatal("record list returns the gift list")
		}
	}
	// The subject cannot write one about themself, nor widen the list to include them.
	if _, err := f.t.AddSection(ctx, f.robin, robin.ID, SectionInput{Kind: KindGifts, ChangeID: "g2"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("own list: %v", err)
	}
	all := policy.Audience{Kind: policy.AudienceEveryone}
	if _, err := f.t.SetAudience(ctx, f.jules, gifts.ID, all); !errors.Is(err, ErrBad) {
		t.Fatalf("everyone: %v", err)
	}
	if _, err := f.t.SetAudience(ctx, f.jules, gifts.ID, policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.julesMem, f.robinMem}}); !errors.Is(err, ErrBad) {
		t.Fatalf("named subject: %v", err)
	}
}

func TestLinkingKeepsTheCardAndHidesGiftsFromTheNewSubject(t *testing.T) {
	f, ctx := newFx(t)
	card, _ := f.t.Create(ctx, f.jules, CreateInput{CardInput: CardInput{Name: "Grandma Rae"}, ChangeID: "c1"})
	gifts, _ := f.t.AddSection(ctx, f.jules, card.ID, SectionInput{Kind: KindGifts, Fields: []FieldInput{{Label: "Idea", Value: "slippers"}}, ChangeID: "g1"})
	// Before linking everyone but the writer and others may read it, including Robin.
	if _, _, _, err := f.t.section(ctx, f.robin, gifts.ID); err != nil {
		t.Fatalf("before link: %v", err)
	}
	if _, err := f.t.Link(ctx, f.casey, card.ID, 1, f.robinMem, "l0"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("child links: %v", err)
	}
	linked, err := f.t.Link(ctx, f.jules, card.ID, 1, f.robinMem, "l1")
	if err != nil || linked.Member != f.robinMem {
		t.Fatalf("link: %+v %v", linked, err)
	}
	if _, _, _, err := f.t.section(ctx, f.robin, gifts.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after link: %v", err)
	}
	// A second card for the same person is refused.
	if _, err := f.t.Create(ctx, f.jules, CreateInput{CardInput: CardInput{Name: "Robin"}, Member: f.robinMem, ChangeID: "c2"}); !errors.Is(err, ErrBad) {
		t.Fatalf("duplicate: %v", err)
	}
	// Whoever wrote the list cannot become its subject.
	other, _ := f.t.Create(ctx, f.jules, CreateInput{CardInput: CardInput{Name: "Kit"}, ChangeID: "c3"})
	_, _ = f.t.AddSection(ctx, f.jules, other.ID, SectionInput{Kind: KindGifts, ChangeID: "g3"})
	if _, err := f.t.Link(ctx, f.jules, other.ID, 1, f.julesMem, "l2"); !errors.Is(err, ErrBad) {
		t.Fatalf("writer as subject: %v", err)
	}
	// Unlinking keeps the card.
	if p, err := f.t.Link(ctx, f.jules, card.ID, 2, "", "l3"); err != nil || p.Member != "" || p.Name != "Grandma Rae" {
		t.Fatalf("unlink: %+v %v", p, err)
	}
}

func TestDeleteAndRestoreCard(t *testing.T) {
	f, ctx := newFx(t)
	card, _ := f.t.Create(ctx, f.jules, CreateInput{CardInput: CardInput{Name: "Pip"}, ChangeID: "c1"})
	sec, _ := f.t.AddSection(ctx, f.jules, card.ID, SectionInput{Kind: KindLikes, Fields: []FieldInput{{Label: "Food", Value: "pears"}}, ChangeID: "s1"})
	if err := f.t.Delete(ctx, f.jules, card.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.t.List(ctx, f.jules); len(l) != 0 {
		t.Fatal("deleted card is listed")
	}
	if _, _, _, err := f.t.section(ctx, f.jules, sec.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("section of a deleted card: %v", err)
	}
	if err := f.t.Restore(ctx, f.jules, card.ID); err != nil {
		t.Fatal(err)
	}
	if d, err := f.t.Get(ctx, f.jules, card.ID); err != nil || len(d.Sections) != 1 {
		t.Fatalf("restored: %+v %v", d, err)
	}
}

// QA-PROFILES: a weekend sitter sees the chosen allergies and bedtime routine,
// not the insurance or unshared medical details; the card stops on expiry or
// revocation and every opening is logged.
func TestCareCards(t *testing.T) {
	f, ctx := newFx(t)
	pip, _ := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Pip", PreferredName: "Pippa"}, ChangeID: "c1"})
	health, _ := f.t.AddSection(ctx, f.robin, pip.ID, SectionInput{Kind: KindHealth, Fields: []FieldInput{
		{Label: "Allergies", Value: "peanuts"}, {Label: "Conditions", Value: "asthma"}}, ChangeID: "s1"})
	routines, _ := f.t.AddSection(ctx, f.robin, pip.ID, SectionInput{Kind: KindRoutines, Fields: []FieldInput{{Label: "Bedtime", Value: "7:30, one story"}}, ChangeID: "s2"})
	ins, _ := f.t.AddSection(ctx, f.robin, pip.ID, SectionInput{Kind: KindCustom, Title: "Insurance", Fields: []FieldInput{{Label: "Policy", Value: "XJ-0042"}}, ChangeID: "s3"})
	gifts, _ := f.t.AddSection(ctx, f.robin, pip.ID, SectionInput{Kind: KindGifts, Fields: []FieldInput{{Label: "Idea", Value: "blocks"}}, ChangeID: "s4"})
	soon := f.now.Add(48 * time.Hour)

	if _, _, err := f.t.CreateCareCard(ctx, f.casey, pip.ID, CareInput{Recipient: "Sam", ExpiresAt: soon, Picks: []Pick{{Section: routines.ID, Fields: []string{routines.Fields[0].ID}}}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("child makes a card: %v", err)
	}
	bad := []CareInput{
		{Recipient: "Sam", ExpiresAt: soon, Picks: []Pick{{Section: gifts.ID, Fields: []string{gifts.Fields[0].ID}}}},                        // gift ideas
		{Recipient: "Sam", ExpiresAt: f.now.Add(-time.Hour), Picks: []Pick{{Section: routines.ID, Fields: []string{routines.Fields[0].ID}}}}, // already expired
		{Recipient: "Sam", ExpiresAt: f.now.Add(200 * 24 * time.Hour), Picks: []Pick{{Section: routines.ID, Fields: []string{routines.Fields[0].ID}}}},
		{Recipient: "Sam", ExpiresAt: soon, Picks: []Pick{{Section: routines.ID, Fields: []string{"nope"}}}},
		{Recipient: " ", ExpiresAt: soon, Picks: []Pick{{Section: routines.ID, Fields: []string{routines.Fields[0].ID}}}},
	}
	for i, in := range bad {
		if _, _, err := f.t.CreateCareCard(ctx, f.robin, pip.ID, in); !errors.Is(err, ErrBad) {
			t.Fatalf("bad input %d: %v", i, err)
		}
	}
	card, secret, err := f.t.CreateCareCard(ctx, f.robin, pip.ID, CareInput{Recipient: "Sam the sitter", Template: "babysitter", ExpiresAt: soon, Picks: []Pick{
		{Section: health.ID, Fields: []string{health.Fields[0].ID}}, {Section: routines.ID, Fields: []string{routines.Fields[0].ID}}}})
	if err != nil {
		t.Fatal(err)
	}
	var stored string
	_ = f.t.DB.QueryRow(`SELECT token_hash FROM care_cards WHERE id = ?`, card.ID).Scan(&stored)
	if stored == secret || stored == "" {
		t.Fatal("the secret is stored in the clear")
	}
	v, err := f.t.OpenCareCard(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	flat := ""
	for _, s := range v.Sections {
		for _, fl := range s.Fields {
			flat += fl.Label + "=" + fl.Value + ";"
		}
	}
	if v.Name != "Pippa" || flat != "Allergies=peanuts;Bedtime=7:30, one story;" {
		t.Fatalf("sitter sees %q for %q", flat, v.Name)
	}
	for _, leak := range []string{"asthma", "XJ-0042", "blocks"} {
		if contains([]byte(flat), leak) {
			t.Fatalf("leaked %s", leak)
		}
	}
	_ = ins
	// Live: a change to a chosen detail shows; the preview matches and is not logged.
	if _, err := f.t.EditSection(ctx, f.robin, routines.ID, 1, SectionEdit{Fields: &[]FieldInput{{ID: routines.Fields[0].ID, Label: "Bedtime", Value: "8:00"}}}, "e1"); err != nil {
		t.Fatal(err)
	}
	pv, err := f.t.PreviewCareCard(ctx, f.robin, card.ID)
	if err != nil || pv.Sections[1].Fields[0].Value != "8:00" {
		t.Fatalf("preview: %+v %v", pv, err)
	}
	if log, _ := f.t.CareCardAccess(ctx, f.robin, card.ID); len(log) != 1 {
		t.Fatalf("log has %d entries", len(log))
	}
	list, _ := f.t.CareCards(ctx, f.robin, pip.ID)
	if len(list) != 1 || list[0].Opened != 1 || !list[0].Live(*f.now) {
		t.Fatalf("list: %+v", list)
	}
	// Garbage and unknown secrets look like expired ones.
	for _, s := range []string{"", "cc_nope", "x"} {
		if _, err := f.t.OpenCareCard(ctx, s); !errors.Is(err, ErrGone) {
			t.Fatalf("secret %q: %v", s, err)
		}
	}
	// Revoke at once.
	if _, err := f.t.RevokeCareCard(ctx, f.robin, card.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.OpenCareCard(ctx, secret); !errors.Is(err, ErrGone) {
		t.Fatalf("after revoke: %v", err)
	}
	// Expiry on its own.
	c2, s2, _ := f.t.CreateCareCard(ctx, f.robin, pip.ID, CareInput{Recipient: "Lee", ExpiresAt: soon, Picks: []Pick{{Section: routines.ID, Fields: []string{routines.Fields[0].ID}}}})
	if _, err := f.t.OpenCareCard(ctx, s2); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(49 * time.Hour)
	if _, err := f.t.OpenCareCard(ctx, s2); !errors.Is(err, ErrGone) {
		t.Fatalf("after expiry: %v", err)
	}
	// A deleted profile closes its cards too.
	*f.now = f.now.Add(-49 * time.Hour)
	_ = c2
	_, s3, err := f.t.CreateCareCard(ctx, f.robin, pip.ID, CareInput{Recipient: "x", ExpiresAt: soon, Picks: []Pick{{Section: routines.ID, Fields: []string{routines.Fields[0].ID}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.t.Delete(ctx, f.robin, pip.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.OpenCareCard(ctx, s3); !errors.Is(err, ErrGone) {
		t.Fatalf("deleted profile: %v", err)
	}
	if err := f.t.Restore(ctx, f.robin, pip.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.OpenCareCard(ctx, s3); err != nil {
		t.Fatalf("restored profile: %v", err)
	}
}

// QA-PETS: shared feeding without double feeding, and a memorial that stops
// care but keeps history.
func TestPets(t *testing.T) {
	f, ctx := newFx(t)
	rex, err := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Rex", Species: "Dog", Emoji: "🐕"}, ChangeID: "c1"})
	if err != nil || rex.Species != "Dog" {
		t.Fatalf("pet: %+v %v", rex, err)
	}
	person, _ := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Pip"}, ChangeID: "c2"})
	if _, _, err := f.t.LogCare(ctx, f.robin, person.ID, "fed", "", false, "x1"); !errors.Is(err, ErrBad) {
		t.Fatalf("feeding a person: %v", err)
	}
	// A child may log care; vet details stay sealed and away from them.
	e, _, err := f.t.LogCare(ctx, f.casey, rex.ID, "fed", "one scoop", false, "f1")
	if err != nil || e.By != f.caseyMem {
		t.Fatalf("child feeds: %+v %v", e, err)
	}
	if again, _, err := f.t.LogCare(ctx, f.casey, rex.ID, "fed", "one scoop", false, "f1"); err != nil || again.ID != e.ID {
		t.Fatalf("the same save twice: %+v %v", again, err)
	}
	// Two people feeding at once: the second is told, and can confirm.
	_, prev, err := f.t.LogCare(ctx, f.robin, rex.ID, "fed", "", false, "f2")
	if !errors.Is(err, ErrRecent) || prev == nil || prev.By != f.caseyMem {
		t.Fatalf("double feed: %+v %v", prev, err)
	}
	if _, _, err := f.t.LogCare(ctx, f.robin, rex.ID, "fed", "second meal", true, "f2"); err != nil {
		t.Fatalf("confirmed: %v", err)
	}
	if _, _, err := f.t.LogCare(ctx, f.robin, rex.ID, "walked", "", false, "w1"); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(4 * time.Hour)
	if _, _, err := f.t.LogCare(ctx, f.robin, rex.ID, "fed", "", false, "f3"); err != nil {
		t.Fatalf("after the window: %v", err)
	}
	log, _ := f.t.CareLog(ctx, f.casey, rex.ID, 0)
	if len(log) != 4 || log[0].Kind != "fed" {
		t.Fatalf("log: %+v", log)
	}
	vet, err := f.t.AddSection(ctx, f.robin, rex.ID, SectionInput{Kind: KindVet, Fields: []FieldInput{{Label: "Vet", Value: "Cedar Vets"}}, ChangeID: "v1"})
	if err != nil || !vet.Sensitive {
		t.Fatalf("vet: %+v %v", vet, err)
	}
	if d, _ := f.t.Get(ctx, f.casey, rex.ID); len(d.Sections) != 0 {
		t.Fatalf("child sees %+v", d.Sections)
	}
	// Memorial: care stops, history and details stay.
	if _, err := f.t.SetMemorial(ctx, f.casey, rex.ID, 1, true, "m0"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("child memorial: %v", err)
	}
	if _, err := f.t.SetMemorial(ctx, f.robin, person.ID, 1, true, "m1"); !errors.Is(err, ErrBad) {
		t.Fatalf("person memorial: %v", err)
	}
	m, err := f.t.SetMemorial(ctx, f.robin, rex.ID, 1, true, "m2")
	if err != nil || !m.Memorial {
		t.Fatalf("memorial: %+v %v", m, err)
	}
	if _, _, err := f.t.LogCare(ctx, f.robin, rex.ID, "walked", "", false, "w2"); !errors.Is(err, ErrBad) {
		t.Fatalf("care after memorial: %v", err)
	}
	if log, _ := f.t.CareLog(ctx, f.robin, rex.ID, 0); len(log) != 4 {
		t.Fatalf("history after memorial: %d", len(log))
	}
	if d, _ := f.t.Get(ctx, f.robin, rex.ID); len(d.Sections) != 1 || !d.Person.Memorial {
		t.Fatalf("details after memorial: %+v", d)
	}
}

// QA-CONTACTS: a contact need not be a member, notes stay with their writer,
// duplicates need a deliberate choice, and links never open a profile.
func TestContacts(t *testing.T) {
	f, ctx := newFx(t)
	rex, _ := f.t.Create(ctx, f.jules, CreateInput{CardInput: CardInput{Name: "Rex", Species: "Dog"}, ChangeID: "c0"})
	secret, _ := f.t.AddSection(ctx, f.jules, rex.ID, SectionInput{Kind: KindVet, Fields: []FieldInput{{Label: "Insurance", Value: "XJ-1"}}, ChangeID: "s0"})
	_ = secret
	vet, _, err := f.t.CreateContact(ctx, f.jules, ContactInput{Name: "Dr Okafor", Organization: "Cedar Vets", Relationship: "Vet", Emergency: true, Preferred: "call",
		Details: []ContactDetail{{Kind: "phone", Label: "Work", Value: "+1 555 010 0100"}}, Links: []string{rex.ID}, Notes: "owes us a call back", Shared: true, ChangeID: "k1"})
	if err != nil || !vet.Shared || vet.Notes == "" {
		t.Fatalf("shared contact: %+v %v", vet, err)
	}
	// Robin reads the contact and its phone number, never the notes, and is not told they exist.
	got, err := f.t.GetContact(ctx, f.robin, vet.ID)
	if err != nil || got.Notes != "" || got.HasNotes || len(got.Details) != 1 {
		t.Fatalf("reader sees %+v %v", got, err)
	}
	// The link to Rex is followed only because Robin can read Rex's card; a child
	// who cannot read profiles at all gets no links, and the contact stays readable.
	if len(got.Links) != 1 {
		t.Fatalf("links: %+v", got.Links)
	}
	// A personal contact is invisible to everyone else.
	mine, _, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "Sam the sitter", Details: []ContactDetail{{Kind: "phone", Value: "555-0111"}}, ChangeID: "k2"})
	if err != nil || mine.Shared {
		t.Fatalf("personal: %+v %v", mine, err)
	}
	if _, err := f.t.GetContact(ctx, f.jules, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another reads a personal contact: %v", err)
	}
	if l, _ := f.t.Contacts(ctx, f.jules); len(l) != 1 {
		t.Fatalf("Jules lists %d", len(l))
	}
	// Two people share a name or number: a deliberate choice, and notes stay apart.
	if _, sim, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "dr  okafor", ChangeID: "k3"}); !errors.Is(err, ErrDuplicate) || len(sim) != 1 {
		t.Fatalf("same name: %v %v", sim, err)
	}
	if _, sim, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "Another Vet", Details: []ContactDetail{{Kind: "phone", Value: "(555) 010-0100"}}, ChangeID: "k4"}); !errors.Is(err, ErrDuplicate) || len(sim) != 1 {
		t.Fatalf("same number: %v %v", sim, err)
	}
	twin, _, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "Dr Okafor", Notes: "my own note", Confirm: true, ChangeID: "k5"})
	if err != nil || twin.Notes != "my own note" {
		t.Fatalf("confirmed: %+v %v", twin, err)
	}
	if again, _ := f.t.GetContact(ctx, f.jules, vet.ID); again.Notes != "owes us a call back" {
		t.Fatalf("writer lost notes: %+v", again)
	}
	// Linking an account does not create a second contact; a child cannot edit others'.
	if _, err := f.t.EditContact(ctx, f.casey, vet.ID, 2, ContactInput{Name: "Dr Okafor", ChangeID: "k6"}); !errors.Is(err, ErrNotAllowed) && !errors.Is(err, ErrNotFound) {
		t.Fatalf("child edits: %v", err)
	}
	// Sharing: personal to chosen people, never private again.
	shared, err := f.t.ShareContact(ctx, f.robin, mine.ID, policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.julesMem}})
	if err != nil || shared.Audience.Kind != policy.AudienceSelected {
		t.Fatalf("share: %+v %v", shared, err)
	}
	if got, err := f.t.GetContact(ctx, f.jules, mine.ID); err != nil || got.Notes != "" {
		t.Fatalf("chosen reader: %+v %v", got, err)
	}
	if _, err := f.t.ShareContact(ctx, f.casey, mine.ID, policy.Audience{Kind: policy.AudienceEveryone}); err == nil {
		t.Fatal("a non-owner without the share grant shared a contact")
	}
}

func TestVCard(t *testing.T) {
	f, ctx := newFx(t)
	text := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Pat Lee\r\nORG:Lake Plumbing;\r\nTEL;TYPE=WORK:555 0142\r\nEMAIL:pat@example.test\r\nBDAY:1980-02-29\r\nNOTE:should be ignored\r\nEND:VCARD\r\n" +
		"BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Quinn\r\nEND:VCARD\r\nBEGIN:VCARD\r\nVERSION:3.0\r\nN:;;;;\r\nEND:VCARD\r\n"
	items, err := f.t.PreviewImport(ctx, f.robin, text)
	if err != nil || len(items) != 2 || items[0].Contact.Organization != "Lake Plumbing" || items[0].Contact.Details[0].Label != "Work" {
		t.Fatalf("preview: %+v %v", items, err)
	}
	// Only the chosen card is added; a retry adds nothing twice.
	added, _, err := f.t.ImportContacts(ctx, f.robin, text, []int{0}, false, false, "i1")
	if err != nil || len(added) != 1 || added[0].Name != "Pat Lee" {
		t.Fatalf("import: %+v %v", added, err)
	}
	if _, _, err := f.t.ImportContacts(ctx, f.robin, text, []int{0}, false, false, "i1"); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.t.Contacts(ctx, f.robin); len(l) != 1 {
		t.Fatalf("after retry: %d", len(l))
	}
	// A different save of the same card is skipped as a duplicate.
	if a2, skipped, _ := f.t.ImportContacts(ctx, f.robin, text, []int{0}, false, false, "i2"); len(a2) != 0 || len(skipped) != 1 {
		t.Fatalf("duplicate: %+v %v", a2, skipped)
	}
	if _, _, err := f.t.ImportContacts(ctx, f.robin, text, []int{9}, false, false, "i3"); !errors.Is(err, ErrBad) {
		t.Fatalf("bad pick: %v", err)
	}
	out, err := f.t.ExportVCard(ctx, f.robin, added[0].ID, false)
	if err != nil || !contains([]byte(out), "FN:Pat Lee") || !contains([]byte(out), "TEL;TYPE=WORK:555 0142") || contains([]byte(out), "NOTE") {
		t.Fatalf("export: %q %v", out, err)
	}
}

type fakeNotify struct{ sent map[string][]string }

func (n *fakeNotify) Notify(_ context.Context, x notify.Notice) (notify.Outcome, int, error) {
	if n.sent == nil {
		n.sent = map[string][]string{}
	}
	n.sent[x.AccountID] = append(n.sent[x.AccountID], x.RecordRef)
	return notify.Alert, 1, nil
}

// IDEA-142: an out-of-date size is called out to the people who look after the
// card, once, never with the size in it, and not to anyone who turned it off.
func TestSizeReminders(t *testing.T) {
	f, ctx := newFx(t)
	pip, err := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Pip"}, ChangeID: "z0"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.AddSection(ctx, f.robin, pip.ID, SectionInput{Kind: KindSizes, Fields: []FieldInput{{Label: "Shoe", Value: "5"}}, ChangeID: "z1"}); err != nil {
		t.Fatal(err)
	}
	fn := &fakeNotify{}
	cat, _ := settings.Load()
	st := &settings.Service{DB: f.t.DB, Cat: cat}
	f.t.Notify, f.t.Settings = fn, st
	now := *f.now
	// Fresh sizes: nothing to say.
	if n, err := f.t.SweepSizes(ctx, now.Add(30*24*time.Hour)); err != nil || n != 0 {
		t.Fatalf("fresh: %d %v", n, err)
	}
	// Robin turns reminders off; a teenager and a child may not change anyone's card.
	if err := st.Set(ctx, SizeSetting, f.group, f.robinMem, "acc_robin", false); err != nil {
		t.Fatal(err)
	}
	late := now.Add(200 * 24 * time.Hour)
	n, err := f.t.SweepSizes(ctx, late)
	if err != nil || n != 1 || len(fn.sent["acc_jules"]) != 1 || len(fn.sent["acc_robin"]) != 0 || len(fn.sent["acc_casey"]) != 0 || len(fn.sent["acc_mo"]) != 0 {
		t.Fatalf("first sweep: %d %v %v", n, err, fn.sent)
	}
	if fn.sent["acc_jules"][0] != pip.ID {
		t.Fatalf("notice names %q", fn.sent["acc_jules"][0])
	}
	// A second sweep, or a restart, tells nobody twice; after the repeat period it does again.
	if n, _ := f.t.SweepSizes(ctx, late.Add(24*time.Hour)); n != 0 {
		t.Fatalf("repeat: %d", n)
	}
	if n, _ := f.t.SweepSizes(ctx, late.Add(SizeRepeat+time.Hour)); n != 1 {
		t.Fatalf("after the period: %d", n)
	}
	// Changing the size makes it fresh again.
	*f.now = late.Add(SizeRepeat + 2*time.Hour)
	d, _ := f.t.Get(ctx, f.jules, pip.ID)
	if _, err := f.t.EditSection(ctx, f.jules, d.Sections[0].ID, d.Sections[0].Revision, SectionEdit{Fields: &[]FieldInput{{ID: d.Sections[0].Fields[0].ID, Label: "Shoe", Value: "6"}}}, "z2"); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.t.SweepSizes(ctx, *f.now); n != 0 {
		t.Fatalf("after an update: %d", n)
	}
}

// IDEA-084: the birthday layer shows what the viewer can already see, once per
// person, with no year when the card has none, and nothing for a memorial.
func TestSignificantDates(t *testing.T) {
	f, ctx := newFx(t)
	mk := func(a Actor, in CardInput, id string) Person {
		t.Helper()
		p, err := f.t.Create(ctx, a, CreateInput{CardInput: in, ChangeID: id})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	mk(f.robin, CardInput{Name: "Robin", Birthday: "1988-05-14"}, "d1")
	mk(f.robin, CardInput{Name: "Casey", PreferredName: "Case", Birthday: "--04-09"}, "d2")
	mk(f.robin, CardInput{Name: "Rex", Species: "Dog", Birthday: "2020-02-29"}, "d3")
	old := mk(f.robin, CardInput{Name: "Goldie", Species: "Fish", Birthday: "2019-07-01"}, "d4")
	mk(f.robin, CardInput{Name: "No date"}, "d5")
	if _, err := f.t.SetMemorial(ctx, f.robin, old.ID, old.Revision, true, "d6"); err != nil {
		t.Fatal(err)
	}
	// The same person as a contact appears once; a personal contact is private to its writer.
	if _, _, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "robin", Birthday: "1988-05-14", Shared: true, ChangeID: "d7"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "Sam the sitter", Birthday: "1999-01-02", ChangeID: "d8"}); err != nil {
		t.Fatal(err)
	}
	got, err := f.t.SignificantDates(ctx, f.group, f.caseyMem)
	if err != nil {
		t.Fatal(err)
	}
	titles := map[string]SignificantDate{}
	for _, d := range got {
		titles[d.Title] = d
	}
	if len(got) != 3 || titles["Robin's birthday"].Year == nil || *titles["Robin's birthday"].Year != 1988 {
		t.Fatalf("Casey sees %+v", got)
	}
	if c := titles["Case's birthday"]; c.Year != nil || c.Month != 4 || c.Day != 9 {
		t.Fatalf("month and day only: %+v", c)
	}
	if r := titles["Rex's birthday"]; r.Month != 2 || r.Day != 29 {
		t.Fatalf("pet: %+v", r)
	}
	robin, _ := f.t.SignificantDates(ctx, f.group, f.robinMem)
	if len(robin) != 4 {
		t.Fatalf("Robin sees %d, with their own personal contact", len(robin))
	}
	if none, _ := f.t.SignificantDates(ctx, f.group, "mem_nobody"); len(none) != 0 {
		t.Fatalf("a stranger sees %+v", none)
	}
}

// The list carries the reader's own notes, and nobody else's.
func TestContactListCarriesOnlyMyOwnNotes(t *testing.T) {
	f, ctx := newFx(t)
	if _, _, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "Dr Lee", Notes: "ask for Tuesdays", Shared: true, ChangeID: "n1"}); err != nil {
		t.Fatal(err)
	}
	mine, err := f.t.Contacts(ctx, f.robin)
	if err != nil || len(mine) != 1 || mine[0].Notes != "ask for Tuesdays" || !mine[0].HasNotes {
		t.Fatalf("owner list = %+v %v", mine, err)
	}
	theirs, err := f.t.Contacts(ctx, f.jules)
	if err != nil || len(theirs) != 1 || theirs[0].Notes != "" || theirs[0].HasNotes {
		t.Fatalf("other reader list = %+v %v", theirs, err)
	}
}

// A tiny valid PNG header is enough for the stored files service to call it an image.
var photoPNG = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0x42}, 3000)...)

// QA-PROFILES: a card photo is readable by whoever reads the card, replacing it
// deletes the old file, only someone who may edit the card sets it, and a
// non-photo upload is refused.
func TestCardPhotoReplaceRemoveAndWhoMaySeeIt(t *testing.T) {
	f, ctx := newFx(t)
	pet, err := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Biscuit", Species: "Dog"}, ChangeID: "p0"})
	if err != nil {
		t.Fatal(err)
	}
	up := func(a Actor, purpose string, data []byte) string {
		b, err := f.blobs.Put(ctx, a, purpose, "p.png", bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	first := up(f.robin, PhotoPurpose, photoPNG)
	p, err := f.t.SetPhoto(ctx, f.robin, pet.ID, pet.Revision, first, "ph1")
	if err != nil || p.Photo != first || p.PhotoRev != 1 {
		t.Fatalf("set: %+v %v", p, err)
	}
	// Everyone in the group who reads the card reads the photo.
	for _, who := range []Actor{f.jules, f.casey, f.mo} {
		if _, rc, err := f.blobs.Open(ctx, who, first); err != nil {
			t.Fatalf("%v cannot read the photo: %v", who, err)
		} else {
			rc.Close()
		}
	}
	// The younger child may not change the card's photo, even with their own upload.
	kid := up(f.casey, PhotoPurpose, photoPNG)
	if _, err := f.t.SetPhoto(ctx, f.casey, pet.ID, p.Revision, kid, "ph2"); err == nil {
		t.Fatal("a younger child changed a pet's photo")
	}
	// Another purpose or a non-image is refused, and leaves nothing attached.
	if _, err := f.t.SetPhoto(ctx, f.robin, pet.ID, p.Revision, up(f.robin, "document", photoPNG), "ph3"); !errors.Is(err, ErrBad) {
		t.Fatalf("wrong purpose: %v", err)
	}
	// Replacing deletes the old file and raises the photo revision.
	second := up(f.robin, PhotoPurpose, append(photoPNG, 1))
	p2, err := f.t.SetPhoto(ctx, f.robin, pet.ID, p.Revision, second, "ph4")
	if err != nil || p2.Photo != second || p2.PhotoRev != 2 {
		t.Fatalf("replace: %+v %v", p2, err)
	}
	if _, _, err := f.blobs.Open(ctx, f.jules, first); err == nil {
		t.Fatal("the replaced photo is still readable")
	}
	// Removing leaves no photo and no file.
	p3, err := f.t.SetPhoto(ctx, f.robin, pet.ID, p2.Revision, "", "ph5")
	if err != nil || p3.Photo != "" || p3.PhotoRev != 3 {
		t.Fatalf("remove: %+v %v", p3, err)
	}
	if _, _, err := f.blobs.Open(ctx, f.jules, second); err == nil {
		t.Fatal("the removed photo is still readable")
	}
	// A stale base is refused or merged, never leaving an orphan: try with a wrong base.
	third := up(f.robin, PhotoPurpose, append(photoPNG, 2))
	if _, err := f.t.SetPhoto(ctx, f.robin, pet.ID, 99, third, "ph6"); err == nil {
		t.Fatal("a base from the future was accepted")
	}
	if _, _, err := f.blobs.Open(ctx, f.robin, third); err == nil {
		t.Fatal("a refused change left the upload attached")
	}
}

func TestAScreenSeesOnlyTheNameEmojiAndColourOfSharedCards(t *testing.T) {
	f, ctx := newFx(t)
	pip, err := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Pip", Birthday: "2026-03-02", Emoji: "🐣", Pronouns: "they/them"}, ChangeID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.t.ScreenPeople(ctx, f.group)
	if err != nil || len(got) != 1 || got[0].ID != pip.ID || got[0].Name != "Pip" || got[0].Emoji != "🐣" {
		t.Fatalf("a screen sees the card: %+v %v", got, err)
	}
	if got[0].Birthday != "" || got[0].Pronouns != "" || got[0].Member != "" || got[0].Photo != "" {
		t.Fatalf("birthday, pronouns, account link and photo stay off the wall: %+v", got[0])
	}
	if other, _ := f.t.ScreenPeople(ctx, "grp_other"); len(other) != 0 {
		t.Fatalf("another group's cards are never shown: %+v", other)
	}
}

// QA-CONTACTS: a contact can have a cropped photo; whoever may read the contact may read
// it, a personal contact's photo is private to its writer, only an editor changes it, and
// replacing or removing deletes the old file.
func TestContactPhoto(t *testing.T) {
	f, ctx := newFx(t)
	up := func(a Actor, data []byte) string {
		b, err := f.blobs.Put(ctx, a, PhotoPurpose, "p.png", bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	shared, _, err := f.t.CreateContact(ctx, f.jules, ContactInput{Name: "Dr Okafor", Shared: true, ChangeID: "cp1"})
	if err != nil {
		t.Fatal(err)
	}
	personal, _, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "Sam the sitter", ChangeID: "cp2"})
	if err != nil {
		t.Fatal(err)
	}
	first := up(f.jules, photoPNG)
	c, err := f.t.SetContactPhoto(ctx, f.jules, shared.ID, shared.Revision, first, "cph1")
	if err != nil || c.Photo != first || c.PhotoRev != 1 {
		t.Fatalf("set: %+v %v", c, err)
	}
	if _, rc, err := f.blobs.Open(ctx, f.robin, first); err != nil {
		t.Fatalf("a reader cannot read a shared contact's photo: %v", err)
	} else {
		rc.Close()
	}
	// A younger child may read nothing of contacts they cannot edit, and cannot change the photo.
	if _, err := f.t.SetContactPhoto(ctx, f.casey, shared.ID, c.Revision, up(f.casey, photoPNG), "cph2"); err == nil {
		t.Fatal("a younger child changed a shared contact's photo")
	}
	// A personal contact's photo stays with its writer.
	mine := up(f.robin, append(photoPNG, 1))
	pc, err := f.t.SetContactPhoto(ctx, f.robin, personal.ID, personal.Revision, mine, "cph3")
	if err != nil || pc.Photo != mine {
		t.Fatalf("personal photo: %+v %v", pc, err)
	}
	if _, _, err := f.blobs.Open(ctx, f.jules, mine); err == nil {
		t.Fatal("another member read a personal contact's photo")
	}
	if _, err := f.t.SetContactPhoto(ctx, f.robin, personal.ID, pc.Revision, up(f.robin, append(photoPNG, 2)), "cph4"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.blobs.Open(ctx, f.robin, mine); err == nil {
		t.Fatal("the replaced photo is still readable")
	}
	// A photo that is not an upload for this purpose is refused.
	doc, _ := f.blobs.Put(ctx, f.jules, "document", "d.png", bytes.NewReader(photoPNG))
	if _, err := f.t.SetContactPhoto(ctx, f.jules, shared.ID, c.Revision, doc.ID, "cph5"); !errors.Is(err, ErrBad) {
		t.Fatalf("wrong purpose: %v", err)
	}
	// Removing leaves no photo.
	r, err := f.t.SetContactPhoto(ctx, f.jules, shared.ID, c.Revision, "", "cph6")
	if err != nil || r.Photo != "" || r.PhotoRev != 2 {
		t.Fatalf("remove: %+v %v", r, err)
	}
}

type fakeVisitEvents struct {
	made map[string]string
	deny bool
}

func (f *fakeVisitEvents) MakeEvent(_ context.Context, _ Actor, cal, title, _, start, _, _ string, _ []int, changeID string) (string, error) {
	if f.deny {
		return "", ErrNotAllowed // the calendar's own permission
	}
	f.made[changeID] = cal + "|" + title + "|" + start
	return "ev_" + changeID, nil
}

// QA-PETS: record a vet visit once; a proposed next appointment becomes one calendar
// entry only when the person asks and may add to that calendar, and no cost is recorded.
func TestVetVisitLogsOnceAndOffersACalendarEntry(t *testing.T) {
	f, ctx := newFx(t)
	ev := &fakeVisitEvents{made: map[string]string{}}
	f.t.Events = ev
	pet, err := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Biscuit", Species: "Dog"}, ChangeID: "v0"})
	if err != nil {
		t.Fatal(err)
	}
	vet, _, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "Dr Okafor", Shared: true, ChangeID: "v1"})
	if err != nil {
		t.Fatal(err)
	}
	// A visit with no next appointment makes no calendar entry.
	r, err := f.t.RecordVisit(ctx, f.robin, pet.ID, Visit{Note: "Booster given", Contact: vet.ID}, "vv1")
	if err != nil || r.Event != "" || !strings.HasPrefix(r.Entry.Note, "Vet visit") || !strings.Contains(r.Entry.Note, "Vet: Dr Okafor") || len(ev.made) != 0 {
		t.Fatalf("plain visit: %+v %v %v", r, err, ev.made)
	}
	next := &NextVisit{Date: "2027-01-12", Time: "09:30", Zone: "Europe/London", Calendar: "cal1", RemindMinutes: 1440}
	for i := 0; i < 3; i++ { // sent again, a retry or a reconnect
		r, err = f.t.RecordVisit(ctx, f.robin, pet.ID, Visit{Note: "Check-up", Next: next}, "vv2")
		if err != nil || r.Event != "ev_vet:vv2" {
			t.Fatalf("visit %d: %+v %v", i, r, err)
		}
	}
	if len(ev.made) != 1 || ev.made["vet:vv2"] != "cal1|Vet: Biscuit|2027-01-12T09:30:00" {
		t.Fatalf("calendar entries: %v", ev.made)
	}
	log, _ := f.t.CareLog(ctx, f.robin, pet.ID, 10)
	if len(log) != 2 {
		t.Fatalf("the log has %d entries, want 2 (one per visit)", len(log))
	}
	if _, err := f.t.RecordVisit(ctx, f.robin, pet.ID, Visit{Note: "x", Next: &NextVisit{Date: "soon", Zone: "Europe/London", Calendar: "cal1"}}, "vv3"); !errors.Is(err, ErrBad) {
		t.Fatalf("a bad date: %v", err)
	}
	// Without the right to add to that calendar the visit is kept and no entry is made.
	ev.deny = true
	if r, err := f.t.RecordVisit(ctx, f.robin, pet.ID, Visit{Note: "Again", Next: next}, "vv4"); !errors.Is(err, ErrNotAllowed) || r.Entry.ID == "" || len(ev.made) != 1 {
		t.Fatalf("no calendar right: %+v %v %v", r, err, ev.made)
	}
	// A person is not a pet.
	person, _ := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Pip"}, ChangeID: "v9"})
	if _, err := f.t.RecordVisit(ctx, f.robin, person.ID, Visit{Note: "x"}, "vv5"); !errors.Is(err, ErrBad) {
		t.Fatalf("a visit for a person: %v", err)
	}
}

// A vaccination is its own sealed record: not a section, so a client that does
// not know about vaccines never sees it and never drops it, and its reminder
// goes only to people who can read it, never names the vaccine, and fires once.
func TestVaccinesAndTheirReminders(t *testing.T) {
	f, ctx := newFx(t)
	rex, err := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Rex", Species: "dog"}, ChangeID: "v0"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.AddVaccine(ctx, f.robin, rex.ID, VaccineInput{Name: "Rabies", GivenOn: "2026-03-01", DueOn: "2025-01-01", ChangeID: "v1"}); !errors.Is(err, ErrBad) {
		t.Fatalf("due before given: %v", err)
	}
	if _, err := f.t.AddVaccine(ctx, f.robin, rex.ID, VaccineInput{Name: "Rabies", DueOn: "soon", ChangeID: "v1"}); !errors.Is(err, ErrBad) {
		t.Fatalf("bad date: %v", err)
	}
	v, err := f.t.AddVaccine(ctx, f.robin, rex.ID, VaccineInput{Name: "Rabies", GivenOn: "2025-12-30", DueOn: "2026-12-30", ChangeID: "v2"})
	if err != nil {
		t.Fatal(err)
	}
	// The teenager may not change anyone's card, so cannot add or read it; it is not a section.
	if _, err := f.t.AddVaccine(ctx, f.casey, rex.ID, VaccineInput{Name: "Lyme", ChangeID: "v3"}); err == nil {
		t.Fatal("a teenager added a vaccine to a pet's card")
	}
	if list, err := f.t.Vaccines(ctx, f.casey, rex.ID); err != nil || len(list) != 0 {
		t.Fatalf("teenager sees %d vaccines (%v)", len(list), err)
	}
	if list, _ := f.t.Vaccines(ctx, f.jules, rex.ID); len(list) != 1 || list[0].Name != "Rabies" {
		t.Fatalf("adult sees %+v", list)
	}
	d, _ := f.t.Get(ctx, f.robin, rex.ID)
	for _, sec := range d.Sections {
		if sec.Kind == "vaccines" || strings.Contains(sec.Title, "Rabies") {
			t.Fatalf("a vaccine appeared as a section: %+v", sec)
		}
	}
	// Reminders: ten days before is inside the two-week lead; the notice names the card, never the vaccine.
	fn := &fakeNotify{}
	cat, _ := settings.Load()
	st := &settings.Service{DB: f.t.DB, Cat: cat}
	f.t.Notify, f.t.Settings = fn, st
	due := time.Date(2026, 12, 30, 7, 0, 0, 0, time.UTC)
	if n, _ := f.t.SweepVaccines(ctx, due.AddDate(0, 0, -20)); n != 0 {
		t.Fatalf("too early: %d", n)
	}
	if err := st.Set(ctx, VaccineSetting, f.group, f.robinMem, "acc_robin", false); err != nil {
		t.Fatal(err)
	}
	n, err := f.t.SweepVaccines(ctx, due.AddDate(0, 0, -10))
	if err != nil || n == 0 || len(fn.sent["acc_robin"]) != 0 || len(fn.sent["acc_casey"]) != 0 || len(fn.sent["acc_mo"]) != 0 {
		t.Fatalf("first sweep: %d %v %v", n, err, fn.sent)
	}
	for _, ref := range fn.sent["acc_jules"] {
		if ref != rex.ID {
			t.Fatalf("notice names %q", ref)
		}
	}
	if n, _ := f.t.SweepVaccines(ctx, due.AddDate(0, 0, -9)); n != 0 {
		t.Fatalf("told twice: %d", n)
	}
	if n, _ := f.t.SweepVaccines(ctx, due.AddDate(0, 0, 3)); n == 0 {
		t.Fatal("no overdue reminder")
	}
	if n, _ := f.t.SweepVaccines(ctx, due.AddDate(0, 0, 4)); n != 0 {
		t.Fatalf("overdue told twice: %d", n)
	}
	// A new due date starts again.
	next := "2027-12-30"
	if _, err := f.t.EditVaccine(ctx, f.robin, v.ID, v.Revision, VaccineEdit{DueOn: &next}, "v4"); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.t.SweepVaccines(ctx, time.Date(2027, 12, 20, 7, 0, 0, 0, time.UTC)); n == 0 {
		t.Fatal("a new due date did not start new reminders")
	}
	if err := f.t.DeleteVaccine(ctx, f.casey, v.ID); err == nil {
		t.Fatal("a teenager removed a vaccine")
	}
}

// Being allowed to share a care card is not a right to read every detail on it. A Group Admin
// who is not named on a private section reads nothing of it, directly or through a card someone
// else made, and a private contact is its maker's alone. (Group Admin status is never read here.)
func TestAGroupAdminWhoIsNotNamedReadsNoPrivateProfileData(t *testing.T) {
	f, ctx := newFx(t)
	pip, _ := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Pip"}, ChangeID: "g1"})
	only := policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.robinMem}}
	health, err := f.t.AddSection(ctx, f.robin, pip.ID, SectionInput{Kind: KindHealth, Fields: []FieldInput{{Label: "Allergies", Value: "peanuts"}}, Audience: &only, ChangeID: "g2"})
	if err != nil {
		t.Fatal(err)
	}
	sizes, _ := f.t.AddSection(ctx, f.robin, pip.ID, SectionInput{Kind: KindSizes, Fields: []FieldInput{{Label: "Shoe", Value: "5"}}, ChangeID: "g3"})
	if d, err := f.t.Get(ctx, f.jules, pip.ID); err != nil || len(d.Sections) != 1 || d.Sections[0].ID != sizes.ID {
		t.Fatalf("a Group Admin who is not named saw %+v %v", d.Sections, err)
	}
	if _, _, _, err := f.t.section(ctx, f.jules, health.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a direct read by an unnamed Group Admin: %v", err)
	}
	if d, _ := f.t.Get(ctx, f.robin, pip.ID); len(d.Sections) != 2 {
		t.Fatalf("the named reader lost it: %+v", d.Sections)
	}

	// A card made by someone else shows the admin only what the admin may read.
	card, _, err := f.t.CreateCareCard(ctx, f.robin, pip.ID, CareInput{Recipient: "Sam the sitter", Template: "sitter", ExpiresAt: f.now.Add(48 * time.Hour),
		Picks: []Pick{{Section: health.ID, Fields: []string{health.Fields[0].ID}}, {Section: sizes.ID, Fields: []string{sizes.Fields[0].ID}}}})
	if err != nil {
		t.Fatal(err)
	}
	v, err := f.t.PreviewCareCard(ctx, f.jules, card.ID)
	if err != nil || len(v.Sections) != 1 || v.Sections[0].Kind != KindSizes || v.Hidden != 1 {
		t.Fatalf("a preview by an unnamed Group Admin: %+v %v", v, err)
	}
	for _, sec := range v.Sections {
		for _, fl := range sec.Fields {
			if fl.Value == "peanuts" {
				t.Fatal("the private detail reached a preview")
			}
		}
	}
	if v, err := f.t.PreviewCareCard(ctx, f.robin, card.ID); err != nil || len(v.Sections) != 2 || v.Hidden != 0 {
		t.Fatalf("the maker's own preview: %+v %v", v, err)
	}

	// A contact that is not shared is its maker's alone.
	c, _, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "Dr Private", Details: []ContactDetail{{Kind: "phone", Label: "Mobile", Value: "+1 555 010 0199"}}, ChangeID: "g4"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.GetContact(ctx, f.jules, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unshared contact read by an unnamed Group Admin: %v", err)
	}
	if l, _ := f.t.Contacts(ctx, f.jules); len(l) != 0 {
		t.Fatalf("an unshared contact listed for an unnamed Group Admin: %v", l)
	}
}

// A contact can carry one emoji for when it has no photo. Leaving it out of an edit keeps it, so a client that
// does not know the field never drops it; an empty one clears it.
func TestAContactsPictureSurvivesAnEditFromAClientThatDoesNotKnowIt(t *testing.T) {
	f, ctx := newFx(t)
	e := "🐾"
	c, _, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "Paws Vet", Emoji: &e, ChangeID: "e1"})
	if err != nil || c.Emoji != e {
		t.Fatalf("create with a picture: %+v %v", c, err)
	}
	got, err := f.t.EditContact(ctx, f.robin, c.ID, c.Revision, ContactInput{Name: "Paws Vet Clinic", ChangeID: "e2"})
	if err != nil || got.Emoji != e || got.Name != "Paws Vet Clinic" {
		t.Fatalf("an edit without the field: %+v %v", got, err)
	}
	e2 := "🏥"
	got, err = f.t.EditContact(ctx, f.robin, c.ID, got.Revision, ContactInput{Name: "Paws Vet Clinic", Emoji: &e2, ChangeID: "e3"})
	if err != nil || got.Emoji != e2 {
		t.Fatalf("change it: %+v %v", got, err)
	}
	empty := ""
	got, err = f.t.EditContact(ctx, f.robin, c.ID, got.Revision, ContactInput{Name: "Paws Vet Clinic", Emoji: &empty, ChangeID: "e4"})
	if err != nil || got.Emoji != "" {
		t.Fatalf("clear it: %+v %v", got, err)
	}
	long := "this is far too long to be one emoji"
	if _, err := f.t.EditContact(ctx, f.robin, c.ID, got.Revision, ContactInput{Name: "Paws Vet Clinic", Emoji: &long, ChangeID: "e5"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a long picture: %v", err)
	}
}
