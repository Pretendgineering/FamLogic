package main

import "testing"

// Steward voices for each person; chats are read in each sender's voice.
func TestVoiceChoices(t *testing.T) {
	f := newChatFamily(t)
	e := f.e

	st, out := e.status("PATCH", "/api/me", f.mom, map[string]any{"stewardVoice": "butler"})
	if st != 200 || out["stewardVoice"] != "butler" {
		t.Fatalf("steward voice: %d %v", st, out)
	}
	if st, _ := e.status("PATCH", "/api/me", f.mom, map[string]any{"stewardVoice": "robot"}); st != 400 {
		t.Fatalf("unknown voice: %d", st)
	}
	_, list := e.status("GET", "/api/voice/voices", "", nil)
	// Two accents × two genders × four tones, every one there.
	if v, _ := list["voices"].([]any); len(v) != 16 {
		t.Fatalf("voices: %v", list)
	}
	if st, out := e.status("PATCH", "/api/me", f.mom, map[string]any{"stewardVoice": "gb-f-calm"}); st != 200 || out["stewardVoice"] != "gb-f-calm" {
		t.Fatalf("a new voice id: %d %v", st, out)
	}
	// Every old id still reads (as its new name), so saved choices keep working.
	for old, now := range voiceAliases {
		if !validVoice(old) || canonVoice(old) != now || voiceSpeakers[now] == 0 && now != "" {
			t.Fatalf("old voice %q → %q", old, canonVoice(old))
		}
	}
	if voiceSpeakers[canonVoice("bright-male")] != 18 || voiceSpeakers[canonVoice("butler")] != 26 {
		t.Fatal("the liked voices changed speaker")
	}
	// Speeds: the usual, a chosen one (kept in range), slower for young children.
	for _, c := range []struct {
		chosen, want float64
		slow         bool
	}{{0, normalSpeed, false}, {1, normalSpeed, false}, {1.2, normalSpeed * 1.2, false},
		{5, normalSpeed * 1.4, false}, {0.1, normalSpeed * 0.6, false}, {0, slowSpeed, true}} {
		if got := readingSpeed(c.chosen, c.slow); got < c.want-1e-9 || got > c.want+1e-9 {
			t.Fatalf("readingSpeed(%v, %v) = %v, want %v", c.chosen, c.slow, got, c.want)
		}
	}

	// A chat has no voice of its own any more: messages are read in each sender's voice. A voice
	// saved for a chat before (0.75-0.80) is kept, but not sent, so no app reads in it.
	if err := e.app.chat.SetVoice("family", "bright-female"); err != nil {
		t.Fatal(err)
	}
	_, chats := e.status("GET", "/api/chat", f.teen, nil)
	if got, ok := convIDs(chats)["family"]["voice"]; ok {
		t.Fatalf("a chat's old voice is still sent: %v", got)
	}
	if conv, err := e.app.chat.conversation("family", nil); err != nil || conv.Voice != "bright-female" {
		t.Fatalf("the saved voice was lost: %q", conv.Voice)
	}
	st, out = e.status("PATCH", "/api/chat/family", f.dad, map[string]any{"voice": "bright-female"})
	if st != 400 {
		t.Fatalf("setting a chat's voice: %d %v", st, out)
	}
	// An older app choosing "each person's own" still works (and clears the old one).
	if st, _ := e.status("PATCH", "/api/chat/family", f.dad, map[string]any{"voice": ""}); st != 200 {
		t.Fatalf("each person's own: %d", st)
	}
	// No voice tools here: a sample says so instead of failing oddly.
	if st, _ := e.status("GET", "/api/voice/sample?voice=butler", f.mom, nil); st != 503 {
		t.Fatalf("sample without tools: %d", st)
	}
}

// The voice someone's messages are read in is an admin's choice; Steward's voice is their own.
func TestVoiceWhoChooses(t *testing.T) {
	f := newDeleteFamily(t) // Gran is an admin
	e := f.e
	e.cookie = nil
	if st, out := e.status("PATCH", "/api/me", f.kid, map[string]any{"voice": "male"}); st != 403 {
		t.Fatalf("kid chose their own reading voice: %d %v", st, out)
	}
	if st, _ := e.status("PATCH", "/api/me", f.mom, map[string]any{"voice": "male"}); st != 403 {
		t.Fatalf("a parent who isn't an admin chose theirs: %d", st)
	}
	if st, _ := e.status("PATCH", "/api/me", f.gran, map[string]any{"voice": "mature-female"}); st != 200 {
		t.Fatalf("admin: %d", st)
	}
	// Saying the same again (an app sending the whole profile) is fine.
	if st, _ := e.status("PATCH", "/api/me", f.mom, map[string]any{"voice": ""}); st != 200 {
		t.Fatalf("unchanged: %d", st)
	}
	// Steward's voice: everyone their own, children too.
	if st, out := e.status("PATCH", "/api/me", f.kid, map[string]any{"stewardVoice": "butler"}); st != 200 || out["stewardVoice"] != "butler" {
		t.Fatalf("kid's Steward voice: %d %v", st, out)
	}
	// The console's admin assigns anyone's reading voice.
	e.cookie = f.owner
	if st, out := e.status("PATCH", "/api/admin/members/"+f.kidID, "", map[string]any{"voice": "bright-female"}); st != 200 || out["voice"] != "bright-female" {
		t.Fatalf("assign: %d %v", st, out)
	}
	_, ms := e.status("GET", "/api/members", f.mom, nil)
	for _, m := range ms["members"].([]any) {
		if m := m.(map[string]any); m["id"] == f.kidID && (m["voice"] != "bright-female" || m["stewardVoice"] != "butler") {
			t.Fatalf("kid as everyone sees them: %v", m)
		}
	}
}
