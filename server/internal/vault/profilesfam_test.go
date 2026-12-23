package vault

import (
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/profiles"
)

// DATA-01: a family card is a note with only its plain family sections; health,
// contact, sizes, a section shown to fewer people and the gift list never reach
// a file, and an edit to the note changes nothing.
func TestProfileNoteHoldsOnlyPlainFamilySections(t *testing.T) {
	f, ctx := newFx(t)
	ps := &profiles.Service{DB: f.db, Records: f.rs, Allow: f.allow, Now: func() time.Time { return *f.now }}
	f.e.Families = append(f.e.Families, &Profiles{Records: f.rs})
	if err := f.e.SetEditor(ctx, f.group, "acc_robin"); err != nil {
		t.Fatal(err)
	}
	pip, err := ps.Create(ctx, f.jules, profiles.CreateInput{CardInput: profiles.CardInput{Name: "Pip", PreferredName: "Pippa", Birthday: "2016-04-09"}, ChangeID: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	add := func(kind, label, value, cid string, aud *policy.Audience) {
		t.Helper()
		if _, err := ps.AddSection(ctx, f.jules, pip.ID, profiles.SectionInput{Kind: kind, Fields: []profiles.FieldInput{{Label: label, Value: value}}, Audience: aud, ChangeID: cid}); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	add(profiles.KindLikes, "Food", "Pancakes", "s1", nil)
	add(profiles.KindHealth, "Allergy", "Peanuts", "s2", nil)
	add(profiles.KindContact, "Phone", "555 0142", "s3", nil)
	add(profiles.KindSizes, "Shoe", "5", "s4", nil)
	add(profiles.KindRoutines, "Bedtime", "Eight", "s5", &policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.robinMem}})
	f.sync(t)
	note := read(t, f.path("People", "Pippa.md"))
	for _, want := range []string{"type: profile", "# Pippa", "Full name: Pip", "Birthday: 2016-04-09", "## Likes", "- Food: Pancakes"} {
		if !strings.Contains(note, want) {
			t.Fatalf("missing %q in:\n%s", want, note)
		}
	}
	for _, leak := range []string{"Peanuts", "555 0142", "Shoe", "Bedtime", "Eight"} {
		if strings.Contains(note, leak) {
			t.Fatalf("%q reached the file:\n%s", leak, note)
		}
	}
	p := f.path("People", "Pippa.md")
	edit(t, p, func(s string) string { return strings.Replace(s, "Pancakes", "Pizza", 1) })
	f.sync(t)
	d, _ := ps.Get(ctx, f.jules, pip.ID)
	for _, s := range d.Sections {
		if s.Kind == profiles.KindLikes && s.Fields[0].Value != "Pancakes" {
			t.Fatalf("the section after the edit: %+v", s)
		}
	}
	if rep := f.sync(t); rep != (Report{}) {
		t.Fatalf("a settled pass did %+v", rep)
	}
}
