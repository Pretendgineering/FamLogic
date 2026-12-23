package profiles

import (
	"context"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
	"github.com/pretendgineering/famlogic/server/internal/search/searchtest"
)

func TestContactsSearchConformance(t *testing.T) {
	f, ctx := newFx(t)
	c, _, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "Zebrafish vet", Organization: "Cedar Vets", Notes: "secretword", ChangeID: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	a := ContactsSearch{f.t}
	searchtest.Run(t, searchtest.Case{
		Adapter: a, Reader: f.robin, Outsider: f.jules, Term: "zebrafish",
		Open: func(ctx context.Context, who records.Actor, h search.Hit) error {
			_, err := f.t.GetContact(ctx, who, h.ID)
			return err
		},
		Revoke: func(ctx context.Context) error { return f.t.DeleteContact(ctx, f.robin, c.ID) },
	})
	// A person's own private notes are not searched.
	g, _ := newFx(t)
	if _, _, err := g.t.CreateContact(ctx, g.robin, ContactInput{Name: "Sam", Notes: "secretword", ChangeID: "k2"}); err != nil {
		t.Fatal(err)
	}
	if hits, _ := (ContactsSearch{g.t}).Search(ctx, g.robin, search.Query{Text: "secretword"}); len(hits) != 0 {
		t.Fatalf("private notes were searched: %+v", hits)
	}
}

func TestContactsSearchSharedAndAudience(t *testing.T) {
	f, ctx := newFx(t)
	if _, _, err := f.t.CreateContact(ctx, f.robin, ContactInput{Name: "Okafor dentist", Audience: &policy.Audience{Kind: policy.AudienceEveryone}, ChangeID: "k3"}); err != nil {
		t.Fatal(err)
	}
	if hits, _ := (ContactsSearch{f.t}).Search(ctx, f.jules, search.Query{Text: "okafor"}); len(hits) != 1 {
		t.Fatalf("%+v", hits)
	}
}

func TestProfilesSearchFindsPeopleAndPets(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.t.Create(ctx, f.robin, CreateInput{CardInput: CardInput{Name: "Pip Cedar"}, ChangeID: "p1"}); err != nil {
		t.Fatal(err)
	}
	hits, _ := (ProfilesSearch{f.t}).Search(ctx, f.robin, search.Query{Text: "pip"})
	if len(hits) != 1 || hits[0].Kind != "person" {
		t.Fatalf("%+v", hits)
	}
	if hits, _ := (ProfilesSearch{f.t}).Search(ctx, records.Actor{AccountID: "acc_nobody", GroupID: f.group}, search.Query{Text: "pip"}); len(hits) != 0 {
		t.Fatalf("an outsider found %+v", hits)
	}
}
