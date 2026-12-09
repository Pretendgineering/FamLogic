package main

import (
	"strings"
	"testing"
)

// Steward sends chat messages, ticks bills paid and posts on the Bulletin Board as the asker,
// only after reading them back, only as far as the asker could by hand, and Undo takes them back.
func TestStewardChatBillsBoard(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "ledger": true, "agents": true, "chat": true}, "setupDone": true})
	e.cookie = nil
	mom, kid, teen := memberByID(e.app, f.momID), memberByID(e.app, f.kidID), memberByID(e.app, f.teenID)
	run := func(m *Member, name, args string) map[string]any {
		out, _ := e.app.runCall(m, name, args)
		got, _ := out.(map[string]any)
		return got
	}
	dadChats := func() string { _, c := e.status("GET", "/api/chat", f.dad, nil); return asJSON(c) }

	// Chat: read back first; nothing is sent until confirmed.
	if got := run(mom, "send_message", `{"chat":"Dad","text":"Test-only: picking up milk"}`); got["not_sent_yet"] != true || !strings.Contains(asJSON(got), "Dad") {
		t.Fatalf("read-back: %v", got)
	}
	if strings.Contains(dadChats(), "picking up milk") {
		t.Fatal("sent before it was confirmed")
	}
	journalStart("")
	journalLive(true)
	if got := run(mom, "send_message", `{"chat":"Dad","text":"Test-only: picking up milk","confirmed":true}`); got["sent"] != true {
		t.Fatalf("send: %v", got)
	}
	journalLive(false)
	_, acts := journalStop()
	if !strings.Contains(dadChats(), "picking up milk") {
		t.Fatal("Dad didn't get it")
	}
	if got := run(mom, "read_chat", `{"chat":"Dad"}`); !strings.Contains(asJSON(got), "Mom: Test-only: picking up milk") {
		t.Fatalf("read back the chat: %v", got)
	}
	if done, kept := e.app.undoActs(mom, acts); len(done) != 1 || len(kept) != 0 {
		t.Fatalf("undo: %v %v", done, kept)
	}
	if strings.Contains(dadChats(), "picking up milk") {
		t.Fatal("undo left the message")
	}
	// A chat the asker isn't in can't be read through Steward.
	run(mom, "send_message", `{"chat":"Dad","text":"Test-only: just us","confirmed":true}`)
	if got := run(teen, "read_chat", `{"chat":"Mom"}`); strings.Contains(asJSON(got), "just us") {
		t.Fatalf("teen read Mom and Dad's chat: %v", got)
	}

	// Bills: grown-ups tick the family's paid; a child can't.
	e.status("POST", "/api/budget/bills", f.mom, map[string]any{"name": "Test Water", "amount": "40", "day": 5})
	e.status("POST", "/api/budget/bills", f.mom, map[string]any{"name": "Test Water softener", "amount": "12", "day": 9})
	if got := run(mom, "bills", `{"op":"paid","bill":"water"}`); got["ask"] == nil {
		t.Fatalf("two bills fit water: %v", got)
	}
	if got := run(mom, "bills", `{"op":"paid","bill":"Test Water"}`); got["ok"] != true {
		t.Fatalf("tick paid: %v", got)
	}
	_, b := e.status("GET", "/api/budget/bills", f.dad, nil)
	if !strings.Contains(asJSON(b), `"paid":true`) {
		t.Fatalf("not paid: %v", asJSON(b))
	}
	if got := run(kid, "bills", `{"op":"paid","bill":"Test Water"}`); got["error"] == nil {
		t.Fatalf("a child ticked a family bill: %v", got)
	}

	// Bulletin Board: read back, then post; a child can't; Undo takes it down.
	if got := run(mom, "bulletin_board", `{"text":"Test-only: pizza night Friday"}`); got["not_sent_yet"] != true {
		t.Fatalf("board read-back: %v", got)
	}
	journalStart("")
	journalLive(true)
	if got := run(mom, "bulletin_board", `{"text":"Test-only: pizza night Friday","confirmed":true}`); got["posted"] != true {
		t.Fatalf("post: %v", got)
	}
	journalLive(false)
	_, acts = journalStop()
	if got := run(kid, "bulletin_board", `{"text":"Test-only: no bedtime","confirmed":true}`); got["error"] == nil {
		t.Fatalf("a child posted: %v", got)
	}
	_, board := e.status("GET", "/api/board", f.dad, nil)
	if !strings.Contains(asJSON(board["posts"]), "pizza night") {
		t.Fatalf("not on the board: %v", asJSON(board))
	}
	if done, _ := e.app.undoActs(mom, acts); len(done) != 1 {
		t.Fatalf("undo post: %v", done)
	}
	_, board = e.status("GET", "/api/board", f.dad, nil)
	if strings.Contains(asJSON(board["posts"]), "pizza night") {
		t.Fatal("undo left the post up")
	}
}
