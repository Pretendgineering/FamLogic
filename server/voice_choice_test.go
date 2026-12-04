package main

import "testing"

// Steward voices for each person, and a voice for a chat.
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
	if v, _ := list["voices"].([]any); len(v) != 7 {
		t.Fatalf("voices: %v", list)
	}

	// A chat's voice: anyone in it can set it; it shows on the chat.
	st, conv := e.status("PATCH", "/api/chat/family", f.dad, map[string]any{"voice": "bright-female"})
	if st != 200 {
		t.Fatalf("chat voice: %d %v", st, conv)
	}
	_, chats := e.status("GET", "/api/chat", f.teen, nil)
	if got := convIDs(chats)["family"]["voice"]; got != "bright-female" {
		t.Fatalf("family chat voice = %v", got)
	}
	if st, _ := e.status("PATCH", "/api/chat/family", f.dad, map[string]any{"voice": "robot"}); st != 400 {
		t.Fatalf("bad chat voice: %d", st)
	}
	// Back to each sender's own.
	e.status("PATCH", "/api/chat/family", f.dad, map[string]any{"voice": ""})
	_, chats = e.status("GET", "/api/chat", f.teen, nil)
	if got, ok := convIDs(chats)["family"]["voice"]; ok {
		t.Fatalf("voice should be cleared, got %v", got)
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
