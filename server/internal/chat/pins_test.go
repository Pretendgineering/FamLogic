package chat

import (
	"errors"
	"testing"
	"time"
)

func iso(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func TestPersonalPinsArePrivateSharedPinsAreForTheConversationAndPinsKeepNoCopy(t *testing.T) {
	f, ctx := newFx(t)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	m, _ := f.c.Send(ctx, f.sam, dm.ID, "Wifi code is on the fridge")
	if _, err := f.c.PinMessage(ctx, f.pat, PinInput{MessageID: m.ID}); err != nil {
		t.Fatal(err)
	}
	if ps, _ := f.c.Pins(ctx, f.sam, dm.ID); len(ps) != 0 {
		t.Fatalf("a personal pin is only mine: %+v", ps)
	}
	if ps, _ := f.c.Pins(ctx, f.pat, dm.ID); len(ps) != 1 || ps[0].Shared || ps[0].Message.Text != "Wifi code is on the fridge" {
		t.Fatalf("my pin: %+v", ps)
	}
	sid, err := f.c.PinMessage(ctx, f.sam, PinInput{MessageID: m.ID, Shared: true})
	if err != nil {
		t.Fatalf("anyone taking part may pin for everyone in a direct conversation: %v", err)
	}
	if ps, _ := f.c.Pins(ctx, f.pat, dm.ID); len(ps) != 2 {
		t.Fatalf("the shared pin shows to the other person too: %+v", ps)
	}
	var cols string
	f.db.QueryRow(`SELECT group_concat(name) FROM pragma_table_info('chat_pins')`).Scan(&cols)
	if cols != "id,group_id,conversation_id,message_id,owner_id,pinned_by,created_at,expires_at" {
		t.Fatalf("a pin is a pointer and holds no text: %s", cols)
	}
	if err := f.c.Unpin(ctx, f.pat, sid); err != nil {
		t.Fatalf("either person may take a shared pin down: %v", err)
	}
	if _, err := f.c.PinMessage(ctx, f.jules, PinInput{MessageID: m.ID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone outside the conversation cannot pin or learn it exists, even a Group Admin: %v", err)
	}
}

func TestPinsExpireVanishWithADeletedMessageAndTheChannelNeedsAGroupAdmin(t *testing.T) {
	f, ctx := newFx(t)
	ch, _ := f.c.Channel(ctx, f.pat)
	m, _ := f.c.Send(ctx, f.pat, ch.ID, "Dinner at six")
	if _, err := f.c.PinMessage(ctx, f.pat, PinInput{MessageID: m.ID, Shared: true}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("pinning for the whole family channel is for Group Admins: %v", err)
	}
	soon := iso(f.now.Add(time.Hour))
	if _, err := f.c.PinMessage(ctx, f.jules, PinInput{MessageID: m.ID, Shared: true, ExpiresAt: soon}); err != nil {
		t.Fatal(err)
	}
	if ps, _ := f.c.Pins(ctx, f.sam, ch.ID); len(ps) != 1 {
		t.Fatalf("everyone sees it: %+v", ps)
	}
	f.tick(2 * time.Hour)
	if ps, _ := f.c.Pins(ctx, f.sam, ch.ID); len(ps) != 0 {
		t.Fatalf("an expired pin disappears: %+v", ps)
	}
	if _, err := f.c.PinMessage(ctx, f.jules, PinInput{MessageID: m.ID, ExpiresAt: iso(f.now.Add(-time.Hour))}); !errors.Is(err, ErrBad) {
		t.Fatalf("an expiry in the past: %v", err)
	}
	pid, _ := f.c.PinMessage(ctx, f.jules, PinInput{MessageID: m.ID, Shared: true})
	if err := f.c.Unpin(ctx, f.sam, pid); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a teenager cannot take down the family's pin: %v", err)
	}
	if err := f.c.Delete(ctx, f.pat, m.ID, true); err != nil {
		t.Fatal(err)
	}
	if ps, _ := f.c.Pins(ctx, f.sam, ch.ID); len(ps) != 0 {
		t.Fatalf("a message deleted for everyone shows no pin: %+v", ps)
	}
}

func TestPinsFollowWhatThePersonCanReadAndBlocking(t *testing.T) {
	f, ctx := newFx(t)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	before, _ := f.c.Send(ctx, f.pat, dm.ID, "before supervision")
	f.tick(time.Minute)
	f.c.SetSupervision(ctx, f.jules, f.robinM, true)
	f.tick(time.Minute)
	during, _ := f.c.Send(ctx, f.robin, dm.ID, "during")
	f.c.PinMessage(ctx, f.pat, PinInput{MessageID: before.ID, Shared: true})
	f.c.PinMessage(ctx, f.pat, PinInput{MessageID: during.ID, Shared: true})
	ps, err := f.c.Pins(ctx, f.jules, dm.ID)
	if err != nil || len(ps) != 1 || ps[0].Message.Text != "during" {
		t.Fatalf("a guardian sees a pin only for what supervision lets them read: %v %+v", err, ps)
	}
	if _, err := f.c.PinMessage(ctx, f.jules, PinInput{MessageID: before.ID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("and cannot pin what they cannot read: %v", err)
	}
	f.c.Block(ctx, f.pat, f.robinM, true)
	if ps, _ := f.c.Pins(ctx, f.pat, dm.ID); len(ps) != 1 || ps[0].Message.Text != "before supervision" {
		t.Fatalf("someone I blocked stays hidden in pins: %+v", ps)
	}
}
