package main

import "testing"

// A send retried with the same key (a dropped connection, a second tap) is saved and announced
// once; different keys, or no key, are separate messages even with the same words.
func TestChatSendRetryIsSavedOnce(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	_, before := e.do("GET", "/api/members?since=0", f.kid, nil)
	cursor := int64(before["cursor"].(float64))

	send := func(token string, body map[string]any) float64 {
		t.Helper()
		st, m := e.status("POST", "/api/chat/family/messages", token, body)
		if st != 200 {
			t.Fatalf("send: %d %v", st, m)
		}
		return m["id"].(float64)
	}
	a := send(f.mom, map[string]any{"text": "Dinner at 6", "clientKey": "k1"})
	if b := send(f.mom, map[string]any{"text": "Dinner at 6", "clientKey": "k1"}); b != a {
		t.Fatalf("retry saved again: %v then %v", a, b)
	}
	// Another person's key is theirs alone.
	if c := send(f.dad, map[string]any{"text": "Dinner at 6", "clientKey": "k1"}); c == a {
		t.Fatal("Dad's send was taken for Mom's")
	}
	// A new key, or none, is a new message: repeating yourself on purpose still works.
	d := send(f.mom, map[string]any{"text": "Dinner at 6", "clientKey": "k2"})
	e1 := send(f.mom, map[string]any{"text": "Dinner at 6"})
	e2 := send(f.mom, map[string]any{"text": "Dinner at 6"})
	if d == a || e1 == d || e2 == e1 {
		t.Fatalf("separate sends merged: %v %v %v %v", a, d, e1, e2)
	}

	_, msgs := e.do("GET", "/api/chat/family/messages", f.kid, nil)
	if n := len(msgs["messages"].([]any)); n != 5 {
		t.Fatalf("want 5 saved messages, got %d", n)
	}
	// The retry set off no second alert: no message is alerted twice, and the first send was.
	_, after := e.do("GET", "/api/members?since="+itoa(cursor), f.kid, nil)
	seen := map[float64]int{}
	for _, ev := range after["events"].([]any) {
		if m := ev.(map[string]any); m["type"] == "chat" {
			seen[m["message"].(float64)]++
		}
	}
	if seen[a] != 1 {
		t.Fatalf("alerts for the retried message: %d, want 1", seen[a])
	}
	for id, n := range seen {
		if n > 1 {
			t.Fatalf("message %v alerted %d times", id, n)
		}
	}
}
