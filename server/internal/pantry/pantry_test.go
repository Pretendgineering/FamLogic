package pantry

import (
	"errors"
	"testing"
)

func q(f float64) *float64 { return &f }

func TestStockIsTheSumOfEventsAndNeverGoesNegative(t *testing.T) {
	f, ctx := newFx(t)
	it, err := f.c.AddItem(ctx, f.robin, "Milk", "l", "Fridge", "Dairy")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.AddItem(ctx, f.robin, "milk", "L", "fridge", ""); !errors.Is(err, ErrBad) {
		t.Fatalf("the same item twice is refused: %v", err)
	}
	if _, err := f.c.Adjust(ctx, f.robin, it.ID, 3, "purchase", ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.c.Adjust(ctx, f.robin, it.ID, -1.5, "used", "pancakes"); got.Quantity != 1.5 {
		t.Fatalf("1.5 left: %+v", got)
	}
	if _, err := f.c.Adjust(ctx, f.robin, it.ID, -2, "discarded", ""); !errors.Is(err, ErrBad) {
		t.Fatalf("cannot take off more than is there: %v", err)
	}
	if _, err := f.c.Adjust(ctx, f.robin, it.ID, 1, "gift", ""); !errors.Is(err, ErrBad) {
		t.Fatalf("a reason from the list is needed: %v", err)
	}
	h, _ := f.c.History(ctx, f.robin, it.ID)
	if len(h) != 2 || h[0].Reason != "used" {
		t.Fatalf("each change is its own dated event, newest first: %+v", h)
	}
}

func TestOnlyAConfirmedPurchaseAddsStockAndNewItemsAreMade(t *testing.T) {
	f, ctx := newFx(t)
	out, err := f.c.ConfirmPurchase(ctx, f.robin, []Purchase{{Name: "Flour", Quantity: 1000, Unit: "g", Location: "Cupboard"}, {Name: "flour", Quantity: 500, Unit: "g"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[1].Quantity != 1500 {
		t.Fatalf("two purchases of the same thing add up: %+v", out)
	}
	items, _ := f.c.Items(ctx, f.robin)
	if len(items) != 1 {
		t.Fatalf("one stock item, not two: %+v", items)
	}
	if _, err := f.c.ConfirmPurchase(ctx, f.casey, []Purchase{{Name: "Sweets", Quantity: 1}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot record a purchase: %v", err)
	}
	if _, err := f.c.ConfirmPurchase(ctx, f.robin, []Purchase{{Name: "Nothing", Quantity: 0}}); !errors.Is(err, ErrBad) {
		t.Fatalf("an amount above zero is needed: %v", err)
	}
}

func TestShortagesCombineWhatIsOnHandAndFlagUncertainUnits(t *testing.T) {
	f, ctx := newFx(t)
	_, _ = f.c.ConfirmPurchase(ctx, f.robin, []Purchase{{Name: "Milk", Quantity: 1, Unit: "l"}, {Name: "Flour", Quantity: 1, Unit: "cup"}, {Name: "Salt", Quantity: 1, Unit: "box"}})
	got, err := f.c.Shortages(ctx, f.robin, []Need{
		{Name: "Milk", Quantity: q(1.5), Unit: "l"},
		{Name: "Flour", Quantity: q(500), Unit: "g"},
		{Name: "Salt", ToTaste: true},
		{Name: "Pepper", ToTaste: true},
		{Name: "Eggs", Quantity: q(6)},
	})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Short{}
	for _, s := range got {
		by[s.Name] = s
	}
	if m := by["Milk"]; m.Quantity == nil || *m.Quantity != 0.5 || m.Have != 1 {
		t.Fatalf("half a litre short: %+v", m)
	}
	if fl := by["Flour"]; !fl.Unsure || *fl.Quantity != 500 {
		t.Fatalf("flour is held in cups so grams stay whole and unsure: %+v", fl)
	}
	if _, ok := by["Salt"]; ok {
		t.Fatalf("salt is in the pantry, a to-taste line needs nothing: %+v", by)
	}
	if _, ok := by["Pepper"]; !ok {
		t.Fatalf("no pepper in the pantry, so it is listed: %+v", by)
	}
	if e := by["Eggs"]; e.Quantity == nil || *e.Quantity != 6 {
		t.Fatalf("eggs: %+v", e)
	}
}

func TestBatchesCarryDatesAndAClosedBatchAdjustsStockOnPurpose(t *testing.T) {
	f, ctx := newFx(t)
	milk, _ := f.c.AddItem(ctx, f.robin, "Milk", "l", "Fridge", "Dairy")
	rice, _ := f.c.AddItem(ctx, f.robin, "Rice", "kg", "Cupboard", "")
	if _, err := f.c.Adjust(ctx, f.robin, milk.ID, 3, "purchase", ""); err != nil {
		t.Fatal(err)
	}
	// A batch needs a quantity and one of the two dates; the two dates are kept apart.
	if _, err := f.c.AddLot(ctx, f.robin, milk.ID, LotInput{Quantity: 1}); !errors.Is(err, ErrBad) {
		t.Fatalf("no date: %v", err)
	}
	if _, err := f.c.AddLot(ctx, f.robin, milk.ID, LotInput{Quantity: 1, UseBy: "next week"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a bad day: %v", err)
	}
	if _, err := f.c.AddLot(ctx, f.casey, milk.ID, LotInput{Quantity: 1, UseBy: "2026-12-22"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child adds: %v", err)
	}
	soon, err := f.c.AddLot(ctx, f.robin, milk.ID, LotInput{Quantity: 1, UseBy: "2026-12-22", BestBefore: "2026-12-30"})
	if err != nil || soon.Due != "2026-12-22" || soon.DueKind != "use_by" || soon.Days != 2 {
		t.Fatalf("a batch: %+v %v", soon, err)
	}
	if _, err := f.c.AddLot(ctx, f.robin, milk.ID, LotInput{Quantity: 2, BestBefore: "2027-01-20"}); err != nil {
		t.Fatal(err)
	}
	past, err := f.c.AddLot(ctx, f.robin, rice.ID, LotInput{Quantity: 5, BestBefore: "2026-12-10"})
	if err != nil || past.Days >= 0 || past.DueKind != "best_before" {
		t.Fatalf("a past batch: %+v %v", past, err)
	}
	// A day passing removes nothing.
	if got, _ := f.c.Items(ctx, f.robin); len(got) != 2 || (got[0].Quantity+got[1].Quantity) != 3 {
		t.Fatalf("stock moved by itself: %+v", got)
	}
	// Use soon lists what is due in a week, including what is already past, soonest first; a child may read.
	list, err := f.c.Lots(ctx, f.casey, 7)
	if err != nil || len(list) != 2 || list[0].Name != "Rice" || list[1].Name != "Milk" {
		t.Fatalf("use soon: %+v %v", list, err)
	}
	if all, _ := f.c.Lots(ctx, f.robin, 0); len(all) != 3 {
		t.Fatalf("all batches: %d", len(all))
	}
	// Closing is deliberate and adjusts stock with its reason; only what is left can come off.
	if _, _, err := f.c.CloseLot(ctx, f.robin, soon.ID, "expired"); !errors.Is(err, ErrBad) {
		t.Fatalf("a reason from the list: %v", err)
	}
	_, got, err := f.c.CloseLot(ctx, f.robin, soon.ID, "discarded")
	if err != nil || got.Quantity != 2 {
		t.Fatalf("closed as discarded: %+v %v", got, err)
	}
	if _, _, err := f.c.CloseLot(ctx, f.robin, soon.ID, "used"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a closed batch closes again: %v", err)
	}
	h, _ := f.c.History(ctx, f.robin, milk.ID)
	if h[0].Reason != "discarded" || h[0].Delta != -1 {
		t.Fatalf("the adjustment says why: %+v", h[0])
	}
	// Stock that is already gone is not taken twice: the batch closes and nothing goes negative.
	if _, err := f.c.Adjust(ctx, f.robin, rice.ID, 2, "purchase", ""); err != nil {
		t.Fatal(err)
	}
	if _, got, err := f.c.CloseLot(ctx, f.robin, past.ID, "used"); err != nil || got.Quantity != 0 {
		t.Fatalf("closing more than is left: %+v %v", got, err)
	}
}
