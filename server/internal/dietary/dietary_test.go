package dietary

import (
	"context"
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/profiles"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

func TestTagsAndTheCheck(t *testing.T) {
	f, ctx := newFx(t)
	ps := &profiles.Service{DB: f.rs.DB, Records: f.rs, Allow: f.t.Allow}
	mo, err := ps.Create(ctx, f.robin, profiles.CreateInput{CardInput: profiles.CardInput{Name: "Mo"}, Member: f.moMem, ChangeID: "p1"})
	if err != nil {
		t.Fatal(err)
	}
	casey, err := ps.Create(ctx, f.robin, profiles.CreateInput{CardInput: profiles.CardInput{Name: "Casey"}, Member: f.caseyMem, ChangeID: "p2"})
	if err != nil {
		t.Fatal(err)
	}
	cedar, _ := ps.Create(ctx, f.robin, profiles.CreateInput{CardInput: profiles.CardInput{Name: "Grandad Cedar"}, ChangeID: "p3"})
	// An adult tags anyone; Mo (teenager) tags only their own card.
	if _, err := f.t.Add(ctx, f.robin, Input{Person: casey.ID, Kind: "allergy", Label: "peanuts", Level: "required", ChangeID: "t1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.Add(ctx, f.robin, Input{Person: cedar.ID, Kind: "dislike", Label: "mushrooms", Level: "ordinary", ChangeID: "t2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.Add(ctx, f.mo, Input{Person: mo.ID, Kind: "ethical", Label: "pork", Level: "strong", Source: "self", ChangeID: "t3"}); err != nil {
		t.Fatalf("a teenager tags themselves: %v", err)
	}
	if _, err := f.t.Add(ctx, f.mo, Input{Person: casey.ID, Kind: "dislike", Label: "peas", Level: "ordinary", ChangeID: "t4"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a teenager tags someone else: %v", err)
	}
	if _, err := f.t.Add(ctx, f.casey, Input{Person: casey.ID, Kind: "dislike", Label: "peas", Level: "ordinary", ChangeID: "t5"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child tags: %v", err)
	}
	if _, err := f.t.Add(ctx, f.robin, Input{Person: casey.ID, Kind: "nonsense", Label: "x", Level: "required", ChangeID: "t6"}); !errors.Is(err, ErrBad) {
		t.Fatalf("bad kind: %v", err)
	}
	// A younger child cannot see the tags or use the check.
	if l, _ := f.t.List(ctx, f.casey, ""); len(l) != 0 {
		t.Fatalf("a younger child sees %d tags", len(l))
	}
	if _, err := f.t.Check(ctx, f.casey, []string{casey.ID}, []string{"peanut butter"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child checking: %v", err)
	}
	res, err := f.t.Check(ctx, f.robin, []string{casey.ID, mo.ID}, []string{"Peanut butter", "pork sausages", "carrots", "Milk"})
	if err != nil || len(res.Conflicts) != 2 || res.Conflicts[0].Level != "required" || res.Conflicts[0].Ingredient != "Peanut butter" || res.Conflicts[1].Label != "pork" {
		t.Fatalf("check: %+v %v", res, err)
	}
	if len(res.Unchecked) != 1 || res.Unchecked[0] != "carrots" || res.Note == "" {
		t.Fatalf("an unplaced ingredient is unchecked, never safe: %+v", res)
	}
	// Someone who is not at the table is not checked.
	if res, _ := f.t.Check(ctx, f.robin, []string{cedar.ID}, []string{"peanut butter"}); len(res.Conflicts) != 0 {
		t.Fatalf("a diner without the tag: %+v", res)
	}
	// A temporary guest tag stops counting after its date.
	if _, err := f.t.Add(ctx, f.robin, Input{Person: cedar.ID, Kind: "allergy", Label: "shellfish", Level: "required", Until: "2026-12-19", Source: "rsvp", ChangeID: "t7"}); err != nil {
		t.Fatal(err)
	}
	if res, _ := f.t.Check(ctx, f.robin, []string{cedar.ID}, []string{"prawns"}); len(res.Conflicts) != 0 {
		t.Fatalf("an expired tag still counted: %+v", res)
	}
}

type fakeEvents struct{ day map[string]string }

func (e fakeEvents) LastDay(_ context.Context, a records.Actor, id string) (string, error) {
	if d, ok := e.day[id]; ok && a.AccountID != "acc_casey" {
		return d, nil
	}
	return "", ErrNotAllowed
}

// IDEA-125: a guest's answer at an event becomes a temporary tag that ends with the event,
// is used by the check only when the event is named, and needs the right to change the event.
func TestGuestTagsEndWithTheEvent(t *testing.T) {
	f, ctx := newFx(t)
	f.t.Events = fakeEvents{day: map[string]string{"ev1": "2026-12-24"}}
	in := Input{Event: "ev1", Guest: "Aunt Sam", Kind: "allergy", Label: "peanuts", Level: "required", ChangeID: "g1"}
	if _, err := f.t.Add(ctx, f.casey, in); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child tagging a guest: %v", err)
	}
	in.Event = "ev2"
	if _, err := f.t.Add(ctx, f.robin, in); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an event the planner cannot change: %v", err)
	}
	in.Event = "ev1"
	tag, err := f.t.Add(ctx, f.robin, in)
	if err != nil || tag.Until != "2026-12-24" || tag.Source != "rsvp" || tag.Person != "" || tag.Guest != "Aunt Sam" {
		t.Fatalf("guest tag: %+v %v", tag, err)
	}
	in.Person = "x"
	if _, err := f.t.Add(ctx, f.robin, in); !errors.Is(err, ErrBad) {
		t.Fatalf("a guest tag with a person: %v", err)
	}
	named, err := f.t.Check(ctx, f.robin, []string{"event:ev1"}, []string{"peanut butter", "rice"})
	if err != nil || len(named.Conflicts) != 1 || named.Conflicts[0].Person != "Aunt Sam" || named.Conflicts[0].Level != "required" {
		t.Fatalf("check with the event: %+v %v", named, err)
	}
	other, _ := f.t.Check(ctx, f.robin, []string{"event:ev9"}, []string{"peanut butter"})
	if len(other.Conflicts) != 0 {
		t.Fatalf("another event picked up the tag: %+v", other)
	}
	*f.now = f.now.AddDate(0, 0, 5) // after the party
	if l, _ := f.t.List(ctx, f.robin, ""); len(l) != 0 {
		t.Fatalf("the tag outlived the event: %+v", l)
	}
}
