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
