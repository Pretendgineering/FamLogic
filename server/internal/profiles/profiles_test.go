package profiles

import (
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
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
