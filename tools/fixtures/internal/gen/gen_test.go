package gen

import (
	"bytes"
	"testing"
)

func TestSameSeedIsByteIdentical(t *testing.T) {
	a, _ := JSON(Generate(7))
	b, _ := JSON(Generate(7))
	if !bytes.Equal(a, b) {
		t.Fatal("same seed gave different bytes")
	}
	c, _ := JSON(Generate(8))
	if bytes.Equal(a, c) {
		t.Fatal("different seeds gave the same bytes")
	}
}

func TestOverlappingNamesAndDistinctMembershipIDs(t *testing.T) {
	f := Generate(1)
	names := map[string]int{}
	for _, p := range f.People {
		names[p.DisplayName]++
	}
	if names["Sam"] != 2 {
		t.Fatalf("want two different people named Sam, got %d", names["Sam"])
	}
	jules := ""
	count := 0
	ids := map[string]bool{}
	for _, p := range f.People {
		if p.DisplayName == "Jules" {
			jules = p.ID
		}
	}
	for _, m := range f.Memberships {
		if ids[m.ID] {
			t.Fatalf("duplicate membership id %s", m.ID)
		}
		ids[m.ID] = true
		if m.Person == jules {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("Jules should have a membership in each group, got %d", count)
	}
}
