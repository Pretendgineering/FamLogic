package chat

import (
	"strings"
	"testing"
	"time"
)

func noticeTexts(ms []Message) []string {
	out := []string{}
	for _, m := range ms {
		if m.Kind == MsgSystem {
			out = append(out, m.Text)
		}
	}
	return out
}

func TestYoungerChildIsSupervisedByDefaultFromNowOnAndEveryoneIsTold(t *testing.T) {
	f, ctx := newFx(t)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	f.c.Send(ctx, f.pat, dm.ID, "hello Robin")
	f.tick(time.Minute)
	f.pol.SetOverride(ctx, "acc_jules", f.group, f.robinM, "chat", "supervised", "inherit") // the role default applies
	if _, err := f.c.Send(ctx, f.robin, dm.ID, "hi Pat"); err != nil {
		t.Fatal(err)
	}
	ms, err := f.c.Messages(ctx, f.jules, dm.ID, 0)
	if err != nil || !has(ms, "hi Pat") {
		t.Fatalf("the guardian reads what is sent from the moment it began: %v %v", err, texts(ms))
	}
	if has(ms, "hello Robin") {
		t.Fatal("a message sent before the default began is never readable")
	}
	notes := noticeTexts(ms)
	if len(notes) == 0 || !strings.Contains(notes[len(notes)-1], "by default for this role") || !strings.Contains(notes[len(notes)-1], "not earlier ones") {
		t.Fatalf("everyone is told, in words: %v", notes)
	}
	pm, _ := f.c.Messages(ctx, f.pat, dm.ID, 0)
	if len(noticeTexts(pm)) == 0 {
		t.Fatal("the other person sees the notice too")
	}
	l, _ := f.c.List(ctx, f.pat)
	found := false
	for _, c := range l {
		if c.ID == dm.ID && c.Supervised {
			found = true
		}
	}
	if !found {
		t.Fatal("the conversation is marked as supervised for everyone in it")
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM chat_supervision WHERE supervised = ?`, f.robinM).Scan(&n)
	f.c.List(ctx, f.pat)
	f.c.Messages(ctx, f.robin, dm.ID, 0)
	var n2 int
	f.db.QueryRow(`SELECT COUNT(*) FROM chat_supervision WHERE supervised = ?`, f.robinM).Scan(&n2)
	if n != 1 || n2 != n {
		t.Fatalf("started once, one guardian here: %d then %d", n, n2)
	}
}

func TestDefaultNeverReachesBackNeverRestartsAndFollowsThePresetAndOverrides(t *testing.T) {
	f, ctx := newFx(t)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	f.c.Send(ctx, f.pat, dm.ID, "before the default")
	f.tick(time.Minute)
	f.pol.SetOverride(ctx, "acc_jules", f.group, f.robinM, "chat", "supervised", "inherit")
	ms, _ := f.c.Messages(ctx, f.jules, dm.ID, 0)
	if has(ms, "before the default") {
		t.Fatal("what was sent before the default began is never readable by the guardian")
	}
	f.tick(time.Minute)
	if _, err := f.c.SetSupervision(ctx, f.jules, f.robinM, false); err != nil {
		t.Fatalf("a guardian can turn it off: %v", err)
	}
	f.tick(time.Minute)
	f.c.Send(ctx, f.robin, dm.ID, "after it was turned off")
	f.c.List(ctx, f.pat)
	if ms, _ := f.c.Messages(ctx, f.jules, dm.ID, 0); has(ms, "after it was turned off") {
		t.Fatal("turned off stays off: the default never restarts a decision")
	}
	// someone who does not hold the default is never started, and a Group Admin is never supervised by it
	f.c.List(ctx, f.sam)
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM chat_supervision WHERE supervised IN (?, ?, ?)`, f.samM, f.julesM, f.patM).Scan(&n)
	if n != 0 {
		t.Fatalf("only memberships holding the default: %d", n)
	}
	// turning the grant on for an Older Child (the setting can be changed) starts it from then on
	f.pol.SetPreset(ctx, "acc_jules", f.group, f.samM, "older_child")
	f.pol.SetOverride(ctx, "acc_jules", f.group, f.samM, "chat", "supervised", "allow")
	f.c.List(ctx, f.pat)
	f.db.QueryRow(`SELECT COUNT(*) FROM chat_supervision WHERE supervised = ?`, f.samM).Scan(&n)
	if n != 1 {
		t.Fatalf("the setting can be changed for one member: %d", n)
	}
}

func TestNothingStartsWhenNoGroupAdminMaySupervise(t *testing.T) {
	f, ctx := newFx(t)
	f.pol.SetOverride(ctx, "acc_jules", f.group, f.robinM, "chat", "supervised", "inherit")
	f.db.Exec(`UPDATE memberships SET is_group_admin = 0 WHERE id = ?`, f.julesM)
	f.c.List(ctx, f.pat)
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM chat_supervision`).Scan(&n)
	if n != 0 {
		t.Fatalf("with nobody authorised nothing starts, and nobody is told it has: %d", n)
	}
}
