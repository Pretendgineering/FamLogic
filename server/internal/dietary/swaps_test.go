package dietary

import (
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/profiles"
)

// A group's swap list is its own, starts empty, shows beside a conflict and never clears it.
func TestSwapsSitBesideAConflictAndNeverClearIt(t *testing.T) {
	f, ctx := newFx(t)
	ps := &profiles.Service{DB: f.rs.DB, Records: f.rs, Allow: f.t.Allow}
	casey, err := ps.Create(ctx, f.robin, profiles.CreateInput{CardInput: profiles.CardInput{Name: "Casey"}, Member: f.caseyMem, ChangeID: "p2"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.Add(ctx, f.robin, Input{Person: casey.ID, Kind: "allergy", Label: "peanuts", Level: "required", ChangeID: "t1"}); err != nil {
		t.Fatal(err)
	}
	// Nothing ships in the list.
	if list, err := f.t.Swaps(ctx, f.robin); err != nil || len(list) != 0 {
		t.Fatalf("the list starts empty: %v %v", list, err)
	}
	res, err := f.t.Check(ctx, f.robin, []string{casey.ID}, []string{"peanut butter"})
	if err != nil || len(res.Conflicts) != 1 || len(res.Conflicts[0].Swaps) != 0 || res.SwapNote != "" {
		t.Fatalf("no swaps yet: %+v %v", res, err)
	}
	// Adults add; a younger child and a teenager (who may not edit shared tags) do not.
	if _, err := f.t.AddSwap(ctx, f.casey, "peanut butter", "sunflower seed butter", ""); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child adds a swap: %v", err)
	}
	sw, err := f.t.AddSwap(ctx, f.robin, "peanut butter", "sunflower seed butter", "Check the jar for nuts")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.AddSwap(ctx, f.robin, "Peanut Butter", "Sunflower seed butter", ""); !errors.Is(err, ErrBad) {
		t.Fatalf("the same swap twice: %v", err)
	}
	if _, err := f.t.AddSwap(ctx, f.robin, "milk", "milk", ""); !errors.Is(err, ErrBad) {
		t.Fatalf("a swap for itself: %v", err)
	}
	// Anyone who may view sees it, and it sits beside the conflict without removing it.
	if list, err := f.t.Swaps(ctx, f.mo); err != nil || len(list) != 1 {
		t.Fatalf("a teenager sees the list: %v %v", list, err)
	}
	res, err = f.t.Check(ctx, f.robin, []string{casey.ID}, []string{"peanut butter", "bread"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Conflicts) != 1 || res.Conflicts[0].Level != "required" {
		t.Fatalf("a swap never clears the conflict: %+v", res)
	}
	if len(res.Conflicts[0].Swaps) != 1 || res.Conflicts[0].Swaps[0].Use != "sunflower seed butter" || res.SwapNote == "" {
		t.Fatalf("the swap sits beside it with its note: %+v", res)
	}
	// An ingredient with no conflict gets no suggestion, and bread is still unchecked or safe-by-name only.
	for _, c := range res.Conflicts {
		if c.Ingredient == "bread" {
			t.Fatalf("bread is not a conflict: %+v", c)
		}
	}
	// Removing the swap leaves the conflict as it was.
	if err := f.t.RemoveSwap(ctx, f.casey, sw.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a younger child removes a swap: %v", err)
	}
	if err := f.t.RemoveSwap(ctx, f.robin, sw.ID); err != nil {
		t.Fatal(err)
	}
	res, _ = f.t.Check(ctx, f.robin, []string{casey.ID}, []string{"peanut butter"})
	if len(res.Conflicts) != 1 || len(res.Conflicts[0].Swaps) != 0 {
		t.Fatalf("after removal: %+v", res)
	}
}
