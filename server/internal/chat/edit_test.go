package chat

import (
	"errors"
	"testing"
	"time"
)

func channelOf(t *testing.T, f *fx) string {
	t.Helper()
	ch, err := f.c.Channel(t.Context(), f.pat)
	if err != nil {
		t.Fatal(err)
	}
	return ch.ID
}

func TestEditingKeepsTheOriginalAndStopsAfterThirtyMinutes(t *testing.T) {
	f, ctx := newFx(t)
	ch := channelOf(t, f)
	m, _ := f.c.Send(ctx, f.pat, ch, "Dinner at six")
	f.tick(10 * time.Minute)
	e, err := f.c.Edit(ctx, f.pat, m.ID, "Dinner at seven")
	if err != nil || !e.Edited || e.Text != "Dinner at seven" || e.SentAt != m.SentAt {
		t.Fatalf("edit after ten minutes: %v %+v", err, e)
	}
	got, _ := f.c.Messages(ctx, f.robin, ch, 0)
	if len(got) != 1 || !got[0].Edited || got[0].Text != "Dinner at seven" {
		t.Fatalf("everyone sees the Edited label: %+v", got)
	}
	vs, err := f.c.Versions(ctx, f.robin, m.ID)
	if err != nil || len(vs) != 1 || vs[0].Text != "Dinner at six" {
		t.Fatalf("a participant sees the original: %v %+v", err, vs)
	}
	var blob []byte
	f.db.QueryRow(`SELECT sealed FROM chat_message_versions`).Scan(&blob)
	if len(blob) == 0 || string(blob) == "Dinner at six" {
		t.Fatal("previous versions are sealed too")
	}
	if _, err := f.c.Edit(ctx, f.sam, m.ID, "mine now"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("only the sender edits: %v", err)
	}
	if _, err := f.c.Edit(ctx, f.pat, m.ID, "  "); !errors.Is(err, ErrBad) {
		t.Fatalf("empty: %v", err)
	}
	if _, err := f.c.Edit(ctx, f.pat, m.ID, "Dinner at seven"); !errors.Is(err, ErrBad) {
		t.Fatalf("an unchanged text is not an edit: %v", err)
	}
	f.tick(20 * time.Minute) // exactly thirty minutes after sending
	if _, err := f.c.Edit(ctx, f.pat, m.ID, "At the limit"); err != nil {
		t.Fatalf("the last instant of the window is allowed: %v", err)
	}
	f.tick(time.Nanosecond)
	if _, err := f.c.Edit(ctx, f.pat, m.ID, "Too late"); !errors.Is(err, ErrTooLate) {
		t.Fatalf("after the window: %v", err)
	}
	vs, _ = f.c.Versions(ctx, f.pat, m.ID)
	if len(vs) != 2 || vs[0].Text != "Dinner at six" || vs[1].Text != "Dinner at seven" {
		t.Fatalf("every earlier text is kept in order: %+v", vs)
	}
}

func TestEditingNeverMovesAMessageOutOfOrIntoAGuardiansReach(t *testing.T) {
	f, ctx := newFx(t)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	before, _ := f.c.Send(ctx, f.robin, dm.ID, "before supervision")
	f.tick(time.Minute)
	f.c.SetSupervision(ctx, f.jules, f.robinM, true)
	during, _ := f.c.Send(ctx, f.robin, dm.ID, "during supervision")
	f.tick(time.Minute)
	f.c.SetSupervision(ctx, f.jules, f.robinM, false)
	f.tick(time.Minute)
	// edits after supervision ended change the text but not when it was sent
	if _, err := f.c.Edit(ctx, f.robin, during.ID, "edited after it ended"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Edit(ctx, f.robin, before.ID, "edited into view"); err != nil {
		t.Fatal(err)
	}
	got, err := f.c.Messages(ctx, f.jules, dm.ID, 0)
	if err != nil || !has(got, "edited after it ended") || has(got, "edited into view") || has(got, "before supervision") {
		t.Fatalf("the guardian reads the sent-during message as it is now, and nothing outside the interval: %v %v", err, texts(got))
	}
	if vs, err := f.c.Versions(ctx, f.jules, during.ID); err != nil || len(vs) != 1 || vs[0].Text != "during supervision" {
		t.Fatalf("an edit cannot hide what was said while supervised: %v %+v", err, vs)
	}
	if _, err := f.c.Versions(ctx, f.jules, before.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("and the earlier message stays out of reach: %v", err)
	}
	if _, err := f.c.Edit(ctx, f.jules, during.ID, "x"); err == nil {
		t.Fatal("a guardian reading through supervision edits nothing")
	}
}

func TestDeleteForMeHidesOnlyMyCopyAndDeleteForEveryoneLeavesAPlaceholder(t *testing.T) {
	f, ctx := newFx(t)
	ch := channelOf(t, f)
	a, _ := f.c.Send(ctx, f.pat, ch, "keep me")
	b, _ := f.c.Send(ctx, f.pat, ch, "hide me from Sam")
	c, _ := f.c.Send(ctx, f.pat, ch, "delete me for all")
	if err := f.c.Delete(ctx, f.sam, b.ID, false); err != nil {
		t.Fatal(err)
	}
	sam, _ := f.c.Messages(ctx, f.sam, ch, 0)
	robin, _ := f.c.Messages(ctx, f.robin, ch, 0)
	if has(sam, "hide me from Sam") || !has(robin, "hide me from Sam") {
		t.Fatalf("delete for me changes nobody else's copy: %v %v", texts(sam), texts(robin))
	}
	if err := f.c.Delete(ctx, f.sam, c.ID, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("nobody removes someone else's message for others: %v", err)
	}
	if err := f.c.Delete(ctx, f.jules, c.ID, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a Group Admin has no moderation of it either: %v", err)
	}
	f.c.React(ctx, f.sam, c.ID, "👍", true)
	f.tick(23 * time.Hour)
	if err := f.c.Delete(ctx, f.pat, c.ID, true); err != nil {
		t.Fatalf("inside the day: %v", err)
	}
	robin, _ = f.c.Messages(ctx, f.robin, ch, 0)
	var ph *Message
	for i := range robin {
		if robin[i].ID == c.ID {
			ph = &robin[i]
		}
	}
	if ph == nil || !ph.Deleted || ph.Text != "" || len(ph.Reactions) != 0 {
		t.Fatalf("everyone sees a placeholder with no text: %+v", ph)
	}
	if vs, _ := f.c.Versions(ctx, f.robin, c.ID); len(vs) != 0 {
		t.Fatal("a deleted message shows no versions")
	}
	if _, err := f.c.Edit(ctx, f.pat, c.ID, "back again"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a deleted message is not edited: %v", err)
	}
	if _, err := f.c.React(ctx, f.sam, c.ID, "👍", true); !errors.Is(err, ErrBad) {
		t.Fatalf("or reacted to: %v", err)
	}
	if err := f.c.Delete(ctx, f.pat, c.ID, true); err != nil {
		t.Fatalf("deleting twice is harmless: %v", err)
	}
	if !has(robin, "keep me") || a.ID == "" {
		t.Fatal("other messages are untouched")
	}
	f.tick(2 * time.Hour) // 25 hours after sending
	late, _ := f.c.Send(ctx, f.pat, ch, "x")
	f.tick(24*time.Hour + time.Nanosecond)
	if err := f.c.Delete(ctx, f.pat, late.ID, true); !errors.Is(err, ErrTooLate) {
		t.Fatalf("after the day: %v", err)
	}
	if err := f.c.Delete(ctx, f.pat, late.ID, false); err != nil {
		t.Fatalf("but anyone can still hide it from their own view: %v", err)
	}
}

func TestDeletedContentIsHeldForThirtyDaysThenEmptiedAndOnlyThen(t *testing.T) {
	f, ctx := newFx(t)
	ch := channelOf(t, f)
	gone, _ := f.c.Send(ctx, f.pat, ch, "reported and deleted")
	f.c.Edit(ctx, f.pat, gone.ID, "reported and deleted, edited")
	live, _ := f.c.Send(ctx, f.pat, ch, "still here")
	f.c.Delete(ctx, f.pat, gone.ID, true)
	size := func(id string) (n int) {
		f.db.QueryRow(`SELECT length(sealed) FROM chat_messages WHERE id = ?`, id).Scan(&n)
		return
	}
	versions := func() (n int) { f.db.QueryRow(`SELECT COUNT(*) FROM chat_message_versions`).Scan(&n); return }
	f.tick(30*24*time.Hour - time.Second)
	if err := f.c.Sweep(ctx); err != nil || size(gone.ID) == 0 || versions() != 1 {
		t.Fatalf("one second before the hold ends the content is still held: %v %d %d", err, size(gone.ID), versions())
	}
	f.tick(time.Second)
	if err := f.c.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if size(gone.ID) != 0 || versions() != 0 {
		t.Fatalf("at the end of the hold the content and versions are emptied: %d %d", size(gone.ID), versions())
	}
	if size(live.ID) == 0 {
		t.Fatal("a message that was not deleted is never emptied")
	}
	got, err := f.c.Messages(ctx, f.robin, ch, 0)
	if err != nil || len(got) != 2 || !got[1].Deleted {
		t.Fatalf("the placeholder stays and still reads: %v %+v", err, got)
	}
	if err := f.c.Sweep(ctx); err != nil {
		t.Fatalf("sweeping again is harmless: %v", err)
	}
}

func TestReactionsCountPeopleAndOnlyParticipantsReact(t *testing.T) {
	f, ctx := newFx(t)
	ch := channelOf(t, f)
	m, _ := f.c.Send(ctx, f.pat, ch, "Pizza?")
	f.c.React(ctx, f.sam, m.ID, "👍", true)
	f.c.React(ctx, f.sam, m.ID, "👍", true) // again: still one
	r, err := f.c.React(ctx, f.robin, m.ID, "👍", true)
	if err != nil || len(r.Reactions) != 1 || r.Reactions[0].Count != 2 || !r.Reactions[0].Mine {
		t.Fatalf("two people, one emoji: %v %+v", err, r.Reactions)
	}
	r, _ = f.c.React(ctx, f.robin, m.ID, "👍", false)
	if r.Reactions[0].Count != 1 || r.Reactions[0].Mine {
		t.Fatalf("taking mine back: %+v", r.Reactions)
	}
	if _, err := f.c.React(ctx, f.sam, m.ID, "", true); !errors.Is(err, ErrBad) {
		t.Fatalf("empty: %v", err)
	}
	for i := 0; i < MaxReactions; i++ {
		f.c.React(ctx, f.pat, m.ID, string(rune('a'+i)), true)
	}
	if _, err := f.c.React(ctx, f.pat, m.ID, "z", true); !errors.Is(err, ErrBad) {
		t.Fatalf("a message holds a bounded number of different reactions: %v", err)
	}
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	f.c.SetSupervision(ctx, f.jules, f.robinM, true)
	d, _ := f.c.Send(ctx, f.robin, dm.ID, "private")
	if _, err := f.c.React(ctx, f.jules, d.ID, "👍", true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a guardian reading through supervision does not take part: %v", err)
	}
}

func TestReadStateCountsOnlyOthersMessagesIAmAllowedToSee(t *testing.T) {
	f, ctx := newFx(t)
	ch := channelOf(t, f)
	unread := func() int {
		l, err := f.c.List(ctx, f.sam)
		if err != nil {
			t.Fatal(err)
		}
		return l[0].Unread
	}
	if unread() != 0 {
		t.Fatal("nothing yet")
	}
	f.c.Send(ctx, f.pat, ch, "one")
	gone, _ := f.c.Send(ctx, f.pat, ch, "two")
	f.c.Send(ctx, f.sam, ch, "my own")
	hide, _ := f.c.Send(ctx, f.pat, ch, "three")
	if unread() != 3 {
		t.Fatalf("my own messages do not count: %d", unread())
	}
	f.c.Delete(ctx, f.pat, gone.ID, true)
	f.c.Delete(ctx, f.sam, hide.ID, false)
	if unread() != 1 {
		t.Fatalf("deleted and hidden ones do not count: %d", unread())
	}
	f.tick(time.Second)
	if err := f.c.MarkRead(ctx, f.sam, ch); err != nil || unread() != 0 {
		t.Fatalf("marked read: %v %d", err, unread())
	}
	f.tick(time.Second)
	f.c.Send(ctx, f.pat, ch, "four")
	if unread() != 1 {
		t.Fatalf("only what came after: %d", unread())
	}
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	if err := f.c.MarkRead(ctx, f.sam, dm.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a conversation I am not in: %v", err)
	}
}
