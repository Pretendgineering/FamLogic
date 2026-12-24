package pantry

import (
	"context"
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/notify"
)

type tellAll struct{ sent []notify.Notice }

func (t *tellAll) Notify(_ context.Context, n notify.Notice) (notify.Outcome, int, error) {
	t.sent = append(t.sent, n)
	return "", 1, nil
}

// A use-by reminder is off until someone asks for it, tells each person once a day, only when food is
// due within their chosen days, and never says what the food is.
func TestAUseByReminderIsOffByDefaultAndTellsOnceADay(t *testing.T) {
	f, ctx := newFx(t)
	milk, _ := f.c.AddItem(ctx, f.robin, "Milk", "l", "Fridge", "Dairy")
	if _, err := f.c.AddLot(ctx, f.robin, milk.ID, LotInput{Quantity: 1, UseBy: "2026-12-22"}); err != nil {
		t.Fatal(err)
	}
	n := &tellAll{}
	// Nobody has asked: nothing is sent, and the default is off.
	if d, _ := f.c.Reminder(ctx, f.robin); d != 0 {
		t.Fatalf("default: %d", d)
	}
	if sent, err := f.c.Remind(ctx, n); err != nil || sent != 0 || len(n.sent) != 0 {
		t.Fatalf("nobody asked: %d %v", sent, err)
	}
	// Out of range.
	if _, err := f.c.SetReminder(ctx, f.robin, 31); !errors.Is(err, ErrBad) {
		t.Fatalf("too far: %v", err)
	}
	// One day ahead does not reach a batch two days away; three days does.
	if _, err := f.c.SetReminder(ctx, f.robin, 1); err != nil {
		t.Fatal(err)
	}
	if sent, _ := f.c.Remind(ctx, n); sent != 0 {
		t.Fatalf("not yet due within one day: %d", sent)
	}
	if _, err := f.c.SetReminder(ctx, f.robin, 3); err != nil {
		t.Fatal(err)
	}
	if sent, err := f.c.Remind(ctx, n); err != nil || sent != 1 || len(n.sent) != 1 {
		t.Fatalf("due within three days: %d %v", sent, err)
	}
	got := n.sent[0]
	if got.Category != Area || got.AccountID != "acc_robin" || got.Priority != notify.Normal || got.Preview != "Some food in the pantry is due soon." {
		t.Fatalf("the notice: %+v", got)
	}
	// Once a day only; the next day tells again; switching it off stops it.
	if sent, _ := f.c.Remind(ctx, n); sent != 0 {
		t.Fatalf("a second notice the same day: %d", sent)
	}
	*f.now = f.now.AddDate(0, 0, 1)
	if sent, _ := f.c.Remind(ctx, n); sent != 1 {
		t.Fatalf("the next day: %d", sent)
	}
	if _, err := f.c.SetReminder(ctx, f.robin, 0); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.AddDate(0, 0, 1)
	if sent, _ := f.c.Remind(ctx, n); sent != 0 {
		t.Fatalf("switched off: %d", sent)
	}
}
