package chat

import (
	"context"

	"errors"
	"github.com/pretendgineering/famlogic/server/internal/audit"
	"strings"
	"testing"
	"time"
)

func texts(ms []Message) []string {
	out := []string{}
	for _, m := range ms {
		out = append(out, m.Text)
	}
	return out
}

func has(ms []Message, text string) bool {
	for _, m := range ms {
		if m.Text == text {
			return true
		}
	}
	return false
}

func TestChannelMessagesAreSealedAndEveryoneInTheGroupReadsThem(t *testing.T) {
	f, ctx := newFx(t)
	ch, err := f.c.Channel(ctx, f.pat)
	if err != nil || ch.Kind != KindChannel || len(ch.Participants) != 4 {
		t.Fatalf("channel: %v %+v", err, ch)
	}
	if _, err := f.c.Send(ctx, f.pat, ch.ID, "Dinner at six"); err != nil {
		t.Fatal(err)
	}
	var blob []byte
	f.db.QueryRow(`SELECT sealed FROM chat_messages WHERE kind = 'message'`).Scan(&blob)
	if strings.Contains(string(blob), "Dinner") {
		t.Fatal("a message body is stored sealed, never as plain text")
	}
	got, err := f.c.Messages(ctx, f.robin, ch.ID, 0)
	if err != nil || len(got) != 1 || got[0].Text != "Dinner at six" || got[0].Sender != "Pat" {
		t.Fatalf("read: %v %+v", err, got)
	}
	if len(f.sent) != 3 {
		t.Fatalf("the other three are told, with no text: %v", f.sent)
	}
	if _, err := f.c.Send(ctx, f.pat, ch.ID, "   "); !errors.Is(err, ErrBad) {
		t.Fatalf("empty: %v", err)
	}
}

func TestGroupAdminAloneReadsNoPrivateConversation(t *testing.T) {
	f, ctx := newFx(t)
	dm, err := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	if err != nil || dm.Kind != KindDirect {
		t.Fatalf("start: %v %+v", err, dm)
	}
	again, _ := f.c.Start(ctx, f.sam, StartInput{With: []string{f.patM}})
	if again.ID != dm.ID {
		t.Fatalf("one direct conversation per pair: %v %v", again.ID, dm.ID)
	}
	f.c.Send(ctx, f.pat, dm.ID, "Surprise for Jules")
	if _, err := f.c.Messages(ctx, f.jules, dm.ID, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a Group Admin who is not in it reads nothing: %v", err)
	}
	if _, err := f.c.Send(ctx, f.jules, dm.ID, "hello"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("nor writes: %v", err)
	}
	list, _ := f.c.List(ctx, f.jules)
	if len(list) != 1 || list[0].Kind != KindChannel {
		t.Fatalf("it is not even listed: %+v", list)
	}
}

func TestAChildMayOnlyMessageApprovedContactsAndNobodyMayMessageThemUnapproved(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a new adult cannot message a child by joining: %v", err)
	}
	if _, err := f.c.Start(ctx, f.robin, StartInput{With: []string{f.patM}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot message an unapproved person: %v", err)
	}
	if err := f.c.ApproveContact(ctx, f.pat, f.robinM, f.patM, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("only a guardian approves: %v", err)
	}
	if err := f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}}); err != nil {
		t.Fatalf("approved, so it works from either side: %v", err)
	}
	if _, err := f.c.Start(ctx, f.robin, StartInput{With: []string{f.samM}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("approval for one person is not approval for another: %v", err)
	}
}

func TestSupervisionReadsOnlyWhatWasSentWhileItWasOn(t *testing.T) {
	f, ctx := newFx(t)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	other, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	f.c.Send(ctx, f.pat, other.ID, "unrelated private thread")
	f.tick(time.Minute)
	f.c.Send(ctx, f.robin, dm.ID, "A before")
	f.tick(time.Hour)
	if _, err := f.c.Messages(ctx, f.jules, dm.ID, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("before supervision a guardian reads nothing: %v", err)
	}
	iv, err := f.c.SetSupervision(ctx, f.jules, f.robinM, true)
	if err != nil || iv.EndAt != "" {
		t.Fatalf("on: %v %+v", err, iv)
	}
	f.c.Send(ctx, f.pat, dm.ID, "B at the very start")
	f.tick(time.Minute)
	f.c.Send(ctx, f.robin, dm.ID, "B during")
	f.tick(time.Hour)
	if _, err := f.c.SetSupervision(ctx, f.jules, f.robinM, false); err != nil {
		t.Fatal(err)
	}
	f.c.Send(ctx, f.robin, dm.ID, "C at the very end")
	f.tick(time.Minute)
	f.c.Send(ctx, f.pat, dm.ID, "C after")

	got, err := f.c.Messages(ctx, f.jules, dm.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !has(got, "B at the very start") || !has(got, "B during") {
		t.Fatalf("messages sent while it was on are readable, including at the first instant: %v", texts(got))
	}
	if has(got, "A before") || has(got, "C at the very end") || has(got, "C after") {
		t.Fatalf("nothing before or after: %v", texts(got))
	}
	if _, err := f.c.Messages(ctx, f.jules, other.ID, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("it never opens an unrelated thread: %v", err)
	}
	if _, err := f.c.Send(ctx, f.jules, dm.ID, "I am reading"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a guardian reads but does not write: %v", err)
	}
	// both participants saw a permanent notice at each change
	pm, _ := f.c.Messages(ctx, f.pat, dm.ID, 0)
	notices := 0
	for _, m := range pm {
		if m.Kind == MsgSystem {
			notices++
		}
	}
	if notices != 2 {
		t.Fatalf("an on and an off notice for the other person: %v", texts(pm))
	}
}

func TestGuardianLosingAuthorityOrAChildLeavingEndsAccessAtTheRightPlace(t *testing.T) {
	f, ctx := newFx(t)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	f.c.SetSupervision(ctx, f.jules, f.robinM, true)
	f.tick(time.Minute)
	f.c.Send(ctx, f.robin, dm.ID, "during")
	f.tick(time.Minute)
	if _, err := f.c.Messages(ctx, f.jules, dm.ID, 0); err != nil {
		t.Fatal(err)
	}
	f.db.Exec(`UPDATE memberships SET is_group_admin = 0 WHERE id = ?`, f.julesM)
	if _, err := f.c.Messages(ctx, f.jules, dm.ID, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("losing Group Admin authority ends reading, even of the supervised period: %v", err)
	}
	if l, _ := f.c.List(ctx, f.jules); len(l) != 1 {
		t.Fatalf("and it is no longer listed: %+v", l)
	}
	f.db.Exec(`UPDATE memberships SET is_group_admin = 1 WHERE id = ?`, f.julesM)
	if got, err := f.c.Messages(ctx, f.jules, dm.ID, 0); err != nil || !has(got, "during") {
		t.Fatalf("authority back, supervised messages readable again: %v %v", err, got)
	}

	// the child leaves the group
	f.tick(time.Minute)
	f.db.Exec(`UPDATE memberships SET removed_at = ? WHERE id = ?`, stamp(f.now.UTC()), f.robinM)
	if got, err := f.c.Messages(ctx, f.robin, dm.ID, 0); err == nil || len(got) != 0 {
		t.Fatalf("someone who left reads nothing: %v %v", err, got)
	}
	f.tick(time.Minute)
	f.c.Send(ctx, f.pat, dm.ID, "after Robin left")
	got, err := f.c.Messages(ctx, f.jules, dm.ID, 0)
	if err != nil || !has(got, "during") || has(got, "after Robin left") {
		t.Fatalf("the guardian keeps the supervised period but not what came after the child left: %v %v", err, texts(got))
	}
}

func TestEveryoneInASupervisedConversationSeesThatItIsSupervisedEvenIfTheyJoinLater(t *testing.T) {
	f, ctx := newFx(t)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	if dm.Supervised {
		t.Fatal("not supervised yet")
	}
	f.c.SetSupervision(ctx, f.jules, f.robinM, true)
	v, _ := f.c.Messages(ctx, f.robin, dm.ID, 0)
	if len(v) != 1 || v[0].Kind != MsgSystem {
		t.Fatalf("the child sees the notice: %v", texts(v))
	}
	list, _ := f.c.List(ctx, f.pat)
	var seen Conversation
	for _, c := range list {
		if c.ID == dm.ID {
			seen = c
		}
	}
	if !seen.Supervised || len(seen.SupervisedBy) != 1 || seen.SupervisedBy[0] != "Jules" {
		t.Fatalf("the other person sees it is supervised, and by whom: %+v", seen)
	}
	f.tick(time.Hour)
	f.db.Exec(`INSERT INTO chat_participants (conversation_id, membership_id, joined_at, history_from) VALUES (?, ?, ?, ?)`, dm.ID, f.samM, stamp(f.now.UTC()), stamp(f.now.UTC()))
	sl, _ := f.c.List(ctx, f.sam)
	late := Conversation{}
	for _, c := range sl {
		if c.ID == dm.ID {
			late = c
		}
	}
	if !late.Supervised {
		t.Fatalf("someone who joins after the notice still sees that it is supervised: %+v", late)
	}
	if ms, _ := f.c.Messages(ctx, f.sam, dm.ID, 0); len(ms) != 0 {
		t.Fatalf("and does not see what came before they joined: %v", texts(ms))
	}
	ch, _ := f.c.Channel(ctx, f.sam)
	if !ch.Supervised {
		t.Fatalf("a group channel the supervised person is in says so too: %+v", ch)
	}
}

func TestOnlyAnAuthorisedGuardianSupervisesAndNotThemself(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.SetSupervision(ctx, f.pat, f.robinM, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an adult who is not a Group Admin cannot: %v", err)
	}
	if _, err := f.c.SetSupervision(ctx, f.jules, f.julesM, true); !errors.Is(err, ErrBad) {
		t.Fatalf("not themself: %v", err)
	}
	if _, err := f.c.SetSupervision(ctx, f.jules, f.robinM, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("nothing to turn off: %v", err)
	}
	f.c.SetSupervision(ctx, f.jules, f.robinM, true)
	v, _ := f.c.Supervision(ctx, f.robin)
	if len(v.Of) != 1 || v.Of[0].Guardian.Name != "Jules" || len(v.Mine) != 0 {
		t.Fatalf("the supervised person is told who supervises them: %+v", v)
	}
}

type auditSink struct{ got []audit.Entry }

func (a *auditSink) RecordLater(_ context.Context, e audit.Entry) { a.got = append(a.got, e) }

func TestAGuardiansReadingIsOnTheAuditLogByIdsAndNotRepeatedForTenMinutes(t *testing.T) {
	f, ctx := newFx(t)
	sink := &auditSink{}
	f.c.Audit = sink
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	f.c.SetSupervision(ctx, f.jules, f.robinM, true)
	f.c.Send(ctx, f.robin, dm.ID, "a private hello")
	if _, err := f.c.Messages(ctx, f.robin, dm.ID, 0); err != nil || len(sink.got) != 0 {
		t.Fatalf("a person reading their own conversation is not a guardian's read: %v %v", err, sink.got)
	}
	for i := 0; i < 3; i++ {
		if _, err := f.c.Messages(ctx, f.jules, dm.ID, 0); err != nil {
			t.Fatal(err)
		}
	}
	if len(sink.got) != 1 || sink.got[0].Action != "chat.supervised.read" || sink.got[0].Target != dm.ID || sink.got[0].Actor != f.jules.AccountID {
		t.Fatalf("one entry, by ids: %+v", sink.got)
	}
	if strings.Contains(sink.got[0].Detail+sink.got[0].Target, "hello") {
		t.Fatal("never any text")
	}
	f.tick(11 * time.Minute)
	f.c.Messages(ctx, f.jules, dm.ID, 0)
	if len(sink.got) != 2 {
		t.Fatalf("recorded again after ten minutes: %d", len(sink.got))
	}
}
