package main

import (
	"strings"
	"testing"
)

func TestShush(t *testing.T) {
	got := speakable("Shhhhhh! The baby is asleep")
	if !strings.Contains(got, "SHUSHMARK6") || !strings.Contains(got, "baby") {
		t.Fatalf("marked: %q", got)
	}
	if got := speakable("shh"); !strings.Contains(got, "SHUSHMARK2") {
		t.Fatalf("short: %q", got)
	}
	if got := speakable("she shops"); strings.Contains(got, "SHUSH") {
		t.Fatalf("words with sh aren't shushes: %q", got)
	}
	w := shushWav(24000, 5)
	if r, ok := wavRate16Mono(w); !ok || r != 24000 {
		t.Fatalf("format: %d %v", r, ok)
	}
	if secs := float64(len(wavData(w))) / 48000; secs < 0.6 || secs > 0.9 {
		t.Fatalf("length: %v", secs)
	}
	j := joinWavs(24000, [][]byte{w, w})
	if len(wavData(j)) != 2*len(wavData(w)) {
		t.Fatal("join")
	}
}
