package chat

import (
	"errors"
	"testing"
	"time"
)

func TestAScheduledMessageIsHeldSealedAndSentWhenItsTimeComes(t *testing.T) {
	f, ctx := newFx(t)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	when := iso(f.now.Add(2 * time.Hour))
	sc, err := f.c.Schedule(ctx, f.pat, dm.ID, "Remember your coat", when)
	if err != nil || sc.State != SchedPending {
		t.Fatalf("schedule: %v %+v", err, sc)
	}
	var blob []byte
	f.db.QueryRow(`SELECT sealed FROM chat_scheduled WHERE id = ?`, sc.ID).Scan(&blob)
	if len(blob) == 0 || string(blob) == "Remember your coat" {
		t.Fatal("held sealed")
	}
	if ms, _ := f.c.Messages(ctx, f.sam, dm.ID, 0); has(ms, "Remember your coat") {
		t.Fatal("nobody sees it before its time, not even the other person")
	}
	if l, _ := f.c.Scheduled(ctx, f.pat); len(l) != 1 || l[0].Text != "Remember your coat" {
		t.Fatalf("my list: %+v", l)
	}
	if l, _ := f.c.Scheduled(ctx, f.sam); len(l) != 0 {
		t.Fatalf("it is private to the sender: %+v", l)
	}
	f.tick(time.Hour)
	f.c.SendDue(ctx)
	if ms, _ := f.c.Messages(ctx, f.sam, dm.ID, 0); has(ms, "Remember your coat") {
		t.Fatal("not yet")
	}
	f.tick(90 * time.Minute)
	n := len(f.sent)
	f.c.SendDue(ctx)
	if ms, _ := f.c.Messages(ctx, f.sam, dm.ID, 0); !has(ms, "Remember your coat") {
		t.Fatal("sent when its time came")
	}
	if len(f.sent) == n {
		t.Fatal("the other person is told, as for any message")
	}
	f.c.SendDue(ctx)
	if ms, _ := f.c.Messages(ctx, f.sam, dm.ID, 0); len(ms) != 1 {
		t.Fatalf("only once: %v", texts(ms))
	}
	if l, _ := f.c.Scheduled(ctx, f.pat); len(l) != 0 {
		t.Fatalf("a sent message leaves the list: %+v", l)
	}
	var left []byte
	f.db.QueryRow(`SELECT sealed FROM chat_scheduled WHERE id = ?`, sc.ID).Scan(&left)
	if len(left) != 0 {
		t.Fatal("the held copy is emptied once sent")
	}
}

func TestChecksAndTimesAreEnforced(t *testing.T) {
	f, ctx := newFx(t)
	ch, _ := f.c.Channel(ctx, f.pat)
	for name, at := range map[string]string{"past": iso(f.now.Add(-time.Hour)), "too soon": iso(f.now.Add(10 * time.Second)), "too far": iso(f.now.Add(400 * 24 * time.Hour)), "not a time": "tomorrow"} {
		if _, err := f.c.Schedule(ctx, f.pat, ch.ID, "x", at); !errors.Is(err, ErrBad) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	good := iso(f.now.Add(time.Hour))
	if _, err := f.c.Schedule(ctx, f.pat, ch.ID, "  ", good); !errors.Is(err, ErrBad) {
		t.Fatalf("empty: %v", err)
	}
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	if _, err := f.c.Schedule(ctx, f.jules, dm.ID, "x", good); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not in the conversation, not even a Group Admin: %v", err)
	}
	for i := 0; i < MaxScheduled; i++ {
		if _, err := f.c.Schedule(ctx, f.pat, ch.ID, "x", good); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
	if _, err := f.c.Schedule(ctx, f.pat, ch.ID, "one more", good); !errors.Is(err, ErrBad) {
		t.Fatalf("at most %d waiting: %v", MaxScheduled, err)
	}
}

func TestAChangedAudienceHoldsTheMessageUntilTheSenderLooksAndTheOtherCasesFail(t *testing.T) {
	f, ctx := newFx(t)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	sc, _ := f.c.Schedule(ctx, f.pat, dm.ID, "See you at five", iso(f.now.Add(time.Hour)))
	f.c.SetSupervision(ctx, f.jules, f.robinM, true) // someone now supervises the other person
	f.tick(2 * time.Hour)
	f.c.SendDue(ctx)
	if ms, _ := f.c.Messages(ctx, f.robin, dm.ID, 0); has(ms, "See you at five") {
		t.Fatal("held, not sent, after a change of who is involved")
	}
	l, _ := f.c.Scheduled(ctx, f.pat)
	if len(l) != 1 || l[0].State != SchedHeld || l[0].Reason == "" {
		t.Fatalf("held with a reason the sender can read: %+v", l)
	}
	f.c.SendDue(ctx)
	if l, _ := f.c.Scheduled(ctx, f.pat); l[0].State != SchedHeld {
		t.Fatal("it stays held, not retried")
	}
	if _, err := f.c.SendHeld(ctx, f.sam, sc.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("only the sender may release it: %v", err)
	}
	if _, err := f.c.SendHeld(ctx, f.pat, sc.ID); err != nil {
		t.Fatalf("the sender looks and sends: %v", err)
	}
	if ms, _ := f.c.Messages(ctx, f.robin, dm.ID, 0); !has(ms, "See you at five") {
		t.Fatal("sent after the sender confirmed")
	}

	// editing a held message takes the audience afresh, so it can go on its own
	dm2, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	s2, _ := f.c.Schedule(ctx, f.pat, dm2.ID, "first", iso(f.now.Add(time.Hour)))
	f.c.SetSupervision(ctx, f.jules, f.samM, true)
	f.tick(2 * time.Hour)
	f.c.SendDue(ctx)
	if l, _ := f.c.Scheduled(ctx, f.pat); len(l) != 1 || l[0].State != SchedHeld {
		t.Fatalf("held: %+v", l)
	}
	if _, err := f.c.EditScheduled(ctx, f.pat, s2.ID, "second", iso(f.now.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	f.tick(2 * time.Hour)
	f.c.SendDue(ctx)
	if ms, _ := f.c.Messages(ctx, f.sam, dm2.ID, 0); !has(ms, "second") || has(ms, "first") {
		t.Fatalf("the edited words went: %v", texts(ms))
	}

	// the sender leaves the group: it fails with a reason and never goes
	dm3, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.julesM}})
	f.c.Schedule(ctx, f.pat, dm3.ID, "late", iso(f.now.Add(time.Hour)))
	f.db.Exec(`UPDATE memberships SET removed_at = ? WHERE id = ?`, stamp(f.now.UTC()), f.patM)
	f.tick(2 * time.Hour)
	f.c.SendDue(ctx)
	var state, reason string
	f.db.QueryRow(`SELECT state, reason FROM chat_scheduled WHERE sealed <> x'' AND conversation_id = ?`, dm3.ID).Scan(&state, &reason)
	if state != SchedFailed || reason == "" {
		t.Fatalf("a sender who left: %s %s", state, reason)
	}
	if ms, _ := f.c.Messages(ctx, f.jules, dm3.ID, 0); has(ms, "late") {
		t.Fatal("nothing sent for someone who left")
	}
}

func TestCancelStopsAMessageForGood(t *testing.T) {
	f, ctx := newFx(t)
	ch, _ := f.c.Channel(ctx, f.pat)
	a, _ := f.c.Schedule(ctx, f.pat, ch.ID, "never", iso(f.now.Add(time.Hour)))
	if err := f.c.CancelScheduled(ctx, f.sam, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not someone else's: %v", err)
	}
	if err := f.c.CancelScheduled(ctx, f.pat, a.ID); err != nil {
		t.Fatal(err)
	}
	f.tick(2 * time.Hour)
	f.c.SendDue(ctx)
	if ms, _ := f.c.Messages(ctx, f.sam, ch.ID, 0); has(ms, "never") {
		t.Fatal("cancelled means never")
	}
	if _, err := f.c.EditScheduled(ctx, f.pat, a.ID, "x", iso(f.now.Add(time.Hour))); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a cancelled message cannot be brought back: %v", err)
	}
}
