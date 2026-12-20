package ids

import (
	"sort"
	"strings"
	"testing"
	"time"
)

func TestShapeAndUniqueness(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		id := New("acc", now) // same millisecond every time
		if !strings.HasPrefix(id, "acc_") || len(id) != len("acc_")+26 {
			t.Fatalf("unexpected id %q", id)
		}
		if seen[id] {
			t.Fatalf("duplicate %q", id)
		}
		seen[id] = true
	}
}

func TestSortsByCreationTime(t *testing.T) {
	base := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	var made []string
	for i := 0; i < 50; i++ {
		made = append(made, New("t", base.Add(time.Duration(i)*time.Millisecond)))
	}
	sorted := append([]string(nil), made...)
	sort.Strings(sorted)
	for i := range made {
		if made[i] != sorted[i] {
			t.Fatalf("ids do not sort in creation order at %d", i)
		}
	}
}
