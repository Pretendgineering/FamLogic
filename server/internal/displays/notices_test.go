package displays

import (
	"errors"
	"testing"
	"time"
)

func TestMessagesAndQuietTimeReachTheRightScreensForAWhile(t *testing.T) {
	f, ctx := newFx(t)
	p, _ := f.c.SaveProfile(ctx, f.jules, Input{Name: "Kitchen", Body: body()})
	kitchen, err := f.c.SaveDisplay(ctx, f.jules, DisplayInput{Name: "Kitchen TV", ProfileID: p.ID, Viewer: DefaultViewer()})
	if err != nil {
		t.Fatal(err)
	}
	hall, err := f.c.SaveDisplay(ctx, f.jules, DisplayInput{Name: "Hall", ProfileID: p.ID, Viewer: DefaultViewer()})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	f.c.Clock = func() time.Time { return now }

	if _, err := f.c.SendMessage(ctx, f.casey, "Dinner", nil, 10); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child does not send to screens: %v", err)
	}
	if _, err := f.c.SendMessage(ctx, f.robin, "  ", nil, 10); !errors.Is(err, ErrBad) {
		t.Fatalf("an empty message: %v", err)
	}
	if _, err := f.c.SendMessage(ctx, f.robin, "Dinner", nil, 0); !errors.Is(err, ErrBad) {
		t.Fatalf("no time: %v", err)
	}
	if _, err := f.c.SendMessage(ctx, f.robin, "Dinner", []string{"ds_nope"}, 5); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown screen: %v", err)
	}
	msg, err := f.c.SendMessage(ctx, f.robin, "Dinner in five", nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	quiet, err := f.c.StartQuiet(ctx, f.robin, []string{kitchen.ID}, 30)
	if err != nil {
		t.Fatal(err)
	}
	k, _ := f.c.ScreenNotices(ctx, f.group, kitchen.ID)
	h, _ := f.c.ScreenNotices(ctx, f.group, hall.ID)
	if len(k) != 2 || len(h) != 1 || h[0].ID != msg.ID || h[0].Text != "Dinner in five" {
		t.Fatalf("kitchen %d, hall %d: %+v", len(k), len(h), h)
	}
	for _, n := range k {
		if n.SentBy != "" {
			t.Fatalf("a screen is never told who sent it: %+v", n)
		}
	}
	// The sender's own list names the person, by first name.
	mine, _ := f.c.ActiveNotices(ctx, f.robin)
	if len(mine) != 2 || mine[0].SentBy == "" {
		t.Fatalf("active: %+v", mine)
	}
	// Ends on time, and can be cancelled.
	if err := f.c.CancelNotice(ctx, f.robin, quiet.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.c.CancelNotice(ctx, f.robin, quiet.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cancelling twice: %v", err)
	}
	now = now.Add(11 * time.Minute)
	if k, _ := f.c.ScreenNotices(ctx, f.group, kitchen.ID); len(k) != 0 {
		t.Fatalf("both are over: %+v", k)
	}
}
