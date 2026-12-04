package main

import (
	"testing"
	"time"
)

func TestChatBurstRules(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0)
	var b chatBursts
	alerted := 0
	for i := range 6 {
		if b.let(t0.Add(time.Duration(i)*time.Second), "dad", "c", "", int64(100+i), "kid", "Kid") {
			alerted++
		}
	}
	if alerted != burstAlerts {
		t.Fatalf("alerted %d of 6, want %d", alerted, burstAlerts)
	}
	// Another chat, and another person in this one, have bursts of their own.
	if !b.let(t0.Add(7*time.Second), "dad", "other", "", 200, "kid", "Kid") || !b.let(t0.Add(7*time.Second), "mom", "c", "", 106, "kid", "Kid") {
		t.Fatal("a burst in one chat silenced another")
	}
	// Still quiet a little later; nothing is due yet.
	if b.let(t0.Add(5*time.Minute), "dad", "c", "", 107, "teen", "Teen") || len(b.due(t0.Add(5*time.Minute))) != 0 {
		t.Fatal("cool-down ended early")
	}
	// At the end: one summary of the held messages, from both senders, then alerts again.
	due := b.due(t0.Add(burstCoolDown + 3*time.Second))
	if len(due) != 1 || len(due[0].held) != 4 || due[0].to != "dad" {
		t.Fatalf("due: %+v", due)
	}
	if names, note := summaryText(due[0].held); names != "Kid and Teen" || note != "4 more messages" {
		t.Fatalf("summary: %q %q", names, note)
	}
	if len(b.due(t0.Add(burstCoolDown+time.Hour))) != 0 {
		t.Fatal("summary sent twice")
	}
	if !b.let(t0.Add(burstCoolDown+4*time.Second), "dad", "c", "", 108, "kid", "Kid") {
		t.Fatal("alerts didn't start again after the summary")
	}
}

func TestChatBurstSlowMessagesAllAlert(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0)
	var b chatBursts
	for i := range 10 {
		if !b.let(t0.Add(time.Duration(i)*time.Minute), "dad", "c", "", int64(i), "kid", "Kid") {
			t.Fatalf("message %d, a minute apart, was held", i)
		}
	}
}

func TestChatBurstReadingEndsCoolDown(t *testing.T) {
	t0 := time.Unix(1_800_000_000, 0)
	var b chatBursts
	for i := range 5 {
		b.let(t0, "dad", "c", "", int64(100+i), "kid", "Kid") // 100-102 alert, 103-104 held
	}
	b.read("dad", "c", 104) // Dad opens the chat
	if !b.let(t0.Add(time.Second), "dad", "c", "", 105, "kid", "Kid") {
		t.Fatal("still quiet after Dad read the chat")
	}
	if due := b.due(t0.Add(burstCoolDown + time.Minute)); len(due) != 0 {
		t.Fatalf("summary of messages Dad read: %+v", due)
	}
}

// Through the server: a child's burst reaches Dad as 3 alerts and, later, one summary;
// every message is still in the chat.
func TestChatBurstAlertsAndSummary(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	_, before := e.do("GET", "/api/members?since=0", f.dad, nil)
	cursor := int64(before["cursor"].(float64))
	for i := range 6 {
		e.do("POST", "/api/chat/family/messages", f.kid, map[string]string{"text": "hi " + itoa(int64(i))})
	}
	chatAlerts := func(token string) (n int, summaries []map[string]any) {
		_, out := e.do("GET", "/api/members?since="+itoa(cursor), token, nil)
		for _, ev := range out["events"].([]any) {
			if m := ev.(map[string]any); m["type"] == "chat" {
				if m["kind"] == "summary" {
					summaries = append(summaries, m)
				} else {
					n++
				}
			}
		}
		return
	}
	if n, sums := chatAlerts(f.dad); n != 3 || len(sums) != 0 {
		t.Fatalf("dad: %d alerts, %d summaries", n, len(sums))
	}
	_, msgs := e.do("GET", "/api/chat/family/messages", f.dad, nil)
	if got := len(msgs["messages"].([]any)); got != 6 {
		t.Fatalf("messages in the chat: %d, want 6", got)
	}
	// Mom reads the chat meanwhile; Dad doesn't. Only Dad gets a summary.
	last := msgs["messages"].([]any)[5].(map[string]any)["id"].(float64)
	e.do("POST", "/api/chat/family/read", f.mom, map[string]any{"upTo": last})
	e.app.sendChatSummaries(time.Now().Add(burstCoolDown + time.Minute))
	_, sums := chatAlerts(f.dad)
	if len(sums) != 1 || sums[0]["note"] != "3 more messages" || sums[0]["name"] != "Kid" {
		t.Fatalf("dad's summary: %v", sums)
	}
	if _, sums := chatAlerts(f.mom); len(sums) != 0 {
		t.Fatalf("Mom read them but got a summary: %v", sums)
	}
}
