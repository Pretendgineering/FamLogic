package main

import (
	"slices"
	"testing"
)

// Free placement: a tile's column and row are kept; an odd one falls back to the usual size.
func TestHomeKeepsTilePlaces(t *testing.T) {
	got, ok := cleanHome([]string{"map:2x2@0,0", "chat:2x2@2,5", "sos:2x1@1", "clock:2x1@1,999", "feed:2x2@9,1"})
	if !ok {
		t.Fatal("refused")
	}
	want := []string{"map:2x2@0,0", "chat:2x2@2,5", "sos:2x1@1", "clock", "feed"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
