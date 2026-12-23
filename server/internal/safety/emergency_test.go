package safety

import (
	"errors"
	"strings"
	"testing"
)

func TestEmergencyCardIsSealedAndOnlyReadByWhoTheOwnerNamed(t *testing.T) {
	f, ctx := newFx(t)
	card, err := f.c.SaveCard(ctx, f.robin, CardInput{Allergies: []string{"Peanuts", " peanuts ", "Bee stings"}, Medications: []string{"Inhaler"}, Notes: "Spare inhaler in the blue bag", LockScreen: true, Viewers: []string{f.julesMem}})
	if err != nil || len(card.Allergies) != 2 || !card.LockScreen || len(card.Viewers) != 1 {
		t.Fatalf("save: %v %+v", err, card)
	}
	var blob []byte
	f.db.QueryRow(`SELECT sealed FROM safety_emergency_cards WHERE membership_id = ?`, f.robinMem).Scan(&blob)
	if strings.Contains(string(blob), "Peanuts") || strings.Contains(string(blob), "inhaler") {
		t.Fatal("the card is stored sealed, never as plain text")
	}
	if _, err := f.c.CardOf(ctx, f.pat, f.robinMem); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an adult who is not on the list cannot read it, and cannot tell it exists: %v", err)
	}
	if _, err := f.c.CardOf(ctx, f.jules, f.robinMem); err != nil {
		t.Fatalf("a named person can: %v", err)
	}
	if _, err := f.c.CardOf(ctx, f.jules, f.robinMem); err != nil {
		t.Fatal(err)
	}
	mine, _ := f.c.MyCard(ctx, f.robin)
	if len(mine.Views) != 2 || mine.Views[0].Viewer != "Jules" {
		t.Fatalf("the owner sees each read of their card: %+v", mine.Views)
	}
	shared, _ := f.c.SharedWithMe(ctx, f.jules)
	if len(shared) != 1 || shared[0].Name != "Robin" {
		t.Fatalf("the list of cards shared with me: %+v", shared)
	}
	again, _ := f.c.CardOf(ctx, f.jules, f.robinMem)
	if again.Viewers != nil || again.Views != nil || again.Mine {
		t.Fatalf("a reader never sees who else may read or who has: %+v", again)
	}
}

func TestEmergencyCardLimitsListsAndMembersAndRemoval(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.SaveCard(ctx, f.robin, CardInput{Notes: strings.Repeat("x", MaxCardNotes+1)}); !errors.Is(err, ErrBad) {
		t.Fatalf("long notes: %v", err)
	}
	if _, err := f.c.SaveCard(ctx, f.robin, CardInput{Conditions: []string{strings.Repeat("y", MaxCardItem+1)}}); !errors.Is(err, ErrBad) {
		t.Fatalf("long item: %v", err)
	}
	if _, err := f.c.SaveCard(ctx, f.robin, CardInput{Viewers: []string{"mem_nobody"}}); !errors.Is(err, ErrBad) {
		t.Fatalf("a reader must be in the group: %v", err)
	}
	if _, err := f.c.SaveCard(ctx, f.robin, CardInput{Viewers: []string{f.robinMem}}); err != nil {
		t.Fatalf("naming myself is ignored, not an error: %v", err)
	}
	empty, _ := f.c.CardOf(ctx, f.robin, f.robinMem)
	if empty.Exists != true || !empty.Mine {
		t.Fatalf("my own card: %+v", empty)
	}
	f.c.SaveCard(ctx, f.robin, CardInput{Allergies: []string{"Pollen"}, Viewers: []string{f.julesMem}})
	f.c.CardOf(ctx, f.jules, f.robinMem)
	if err := f.c.RemoveCard(ctx, f.robin); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.CardOf(ctx, f.jules, f.robinMem); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a removed card is gone for everyone: %v", err)
	}
	var n int
	f.db.QueryRow(`SELECT (SELECT COUNT(*) FROM safety_emergency_views) + (SELECT COUNT(*) FROM safety_emergency_viewers)`).Scan(&n)
	if n != 0 {
		t.Fatalf("removing a card removes its list and log: %d", n)
	}
}
