package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Steward's conversations: the model sees the open conversation, a closed one for five minutes
// after (reopening it carries on), and nothing of it after that. Each person has their own, and
// closing it on one device doesn't end it on another that still has it open.
func TestStewardSessions(t *testing.T) {
	f, _, _ := remindFamily(t)
	e := f.e
	var mu sync.Mutex
	var sent [][]string // what each request to the model held, besides the system prompt
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		var got []string
		for _, m := range req.Messages {
			if m.Role != "system" {
				got = append(got, m.Role+":"+m.Content)
			}
		}
		mu.Lock()
		sent = append(sent, got)
		n := len(sent)
		mu.Unlock()
		fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":"Answer %d"}}]}`, n)
	}))
	defer llm.Close()
	e.cookie = f.owner
	e.status("PUT", "/api/admin/steward", "", map[string]any{"enabled": true, "url": llm.URL, "model": "test", "key": "k"})
	e.cookie = nil

	clock := time.Now()
	old := stewardNow
	stewardNow = func() time.Time { return clock }
	defer func() { stewardNow = old }()
	last := func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(sent[len(sent)-1], "\n")
	}
	say := func(who, text string) map[string]any {
		t.Helper()
		st, res := e.status("POST", "/api/steward", who, map[string]any{"text": text})
		if st != 200 {
			t.Fatalf("say %q: %d %v", text, st, res)
		}
		return res
	}
	shown := func(who, client string) int {
		t.Helper()
		_, res := e.status("GET", "/api/steward?client="+client, who, nil)
		return len(res["messages"].([]any))
	}
	closeOn := func(who, client string) {
		t.Helper()
		if st, _ := e.status("POST", "/api/steward/close", who, map[string]any{"client": client}); st != 204 {
			t.Fatalf("close: %d", st)
		}
	}

	// Open on the phone, two turns: the second request carries the first.
	shown(f.mom, "phone")
	say(f.mom, "What is for dinner?")
	clock = clock.Add(time.Minute)
	say(f.mom, "And tomorrow?")
	if l := last(); !strings.Contains(l, "What is for dinner?") || !strings.Contains(l, "Answer 1") {
		t.Fatalf("an open conversation keeps its context:\n%s", l)
	}

	// Closed, and reopened four minutes later: the same conversation, shown and sent.
	closeOn(f.mom, "phone")
	clock = clock.Add(4 * time.Minute)
	if n := shown(f.mom, "phone"); n != 4 {
		t.Fatalf("reopened within five minutes shows %d messages", n)
	}
	say(f.mom, "Who is cooking?")
	if l := last(); !strings.Contains(l, "What is for dinner?") || !strings.Contains(l, "And tomorrow?") {
		t.Fatalf("reopened in time should carry on:\n%s", l)
	}

	// Closed for longer than five minutes: blank, and the model is sent none of the old one.
	closeOn(f.mom, "phone")
	clock = clock.Add(5*time.Minute + time.Second)
	if n := shown(f.mom, "phone"); n != 0 {
		t.Fatalf("after five minutes it starts blank, shown %d", n)
	}
	say(f.mom, "Remind me about swim")
	if l := last(); strings.Contains(l, "dinner") || strings.Contains(l, "cooking") || strings.Contains(l, "Answer") {
		t.Fatalf("an ended conversation must not reach the model:\n%s", l)
	}
	// The saved conversation isn't deleted by that: only the model's view starts over.
	if b := e.app.assistantHistory(f.momID); len(b) < 8 {
		t.Fatalf("history kept: %d messages", len(b))
	}

	// Two devices: closing it on the laptop doesn't end it while the phone still has it open.
	shown(f.mom, "laptop")
	closeOn(f.mom, "laptop")
	clock = clock.Add(10 * time.Minute)
	say(f.mom, "And the bag?")
	if l := last(); !strings.Contains(l, "Remind me about swim") {
		t.Fatalf("still open on the phone, so it carries on:\n%s", l)
	}

	// Nobody heard from for half an hour (an app that never says it closed): it ends.
	clock = clock.Add(31 * time.Minute)
	say(f.mom, "Fresh question")
	if l := last(); strings.Contains(l, "swim") || strings.Contains(l, "bag") {
		t.Fatalf("idle half an hour, it starts over:\n%s", l)
	}

	// Each person's own: another grown-up's request has nothing of Mom's.
	if st, _ := e.status("POST", "/api/steward", f.dad, map[string]any{"text": "Hello"}); st != 200 {
		t.Fatalf("dad: %d", st)
	}
	if l := last(); strings.Contains(l, "Fresh question") || !strings.Contains(l, "Hello") {
		t.Fatalf("someone else's conversation reached the model:\n%s", l)
	}

	// Start over still clears the saved conversation, and the next request is blank.
	e.status("DELETE", "/api/steward", f.mom, nil)
	say(f.mom, "After starting over")
	if l := last(); strings.Contains(l, "Fresh question") {
		t.Fatalf("start over:\n%s", l)
	}
}
