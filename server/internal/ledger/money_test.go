package ledger

import (
	"math/rand"
	"testing"
)

func sum(x []int64) (s int64) {
	for _, v := range x {
		s += v
	}
	return
}

// A split always adds up to the total, whatever the weights, the sign or the size.
func TestAllocateAlwaysAddsUpExactly(t *testing.T) {
	cases := []struct {
		total int64
		w     []int64
		want  []int64
	}{
		{100, []int64{1, 1, 1}, []int64{34, 33, 33}},
		{-100, []int64{1, 1, 1}, []int64{-34, -33, -33}},
		{1, []int64{1, 1}, []int64{1, 0}},
		{10, []int64{1, 2, 3}, []int64{2, 3, 5}},
		{5, []int64{0, 1}, []int64{0, 5}},
		{1000, []int64{50, 30, 20}, []int64{500, 300, 200}},
	}
	for _, c := range cases {
		got, err := Allocate(c.total, c.w)
		if err != nil {
			t.Fatal(err)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("Allocate(%d, %v) = %v, want %v", c.total, c.w, got, c.want)
			}
		}
	}
	r := rand.New(rand.NewSource(7))
	for n := 0; n < 20000; n++ {
		w := make([]int64, 1+r.Intn(12))
		var pos bool
		for i := range w {
			w[i] = int64(r.Intn(1000))
			if r.Intn(5) == 0 {
				w[i] = r.Int63n(MaxMinor)
			}
			pos = pos || w[i] > 0
		}
		if !pos {
			w[0] = 1
		}
		total := r.Int63n(2*MaxMinor+1) - MaxMinor
		if r.Intn(3) == 0 {
			total = int64(r.Intn(2001) - 1000)
		}
		got, err := Allocate(total, w)
		if err != nil {
			t.Fatal(err)
		}
		if sum(got) != total {
			t.Fatalf("Allocate(%d, %v) = %v adds up to %d", total, w, got, sum(got))
		}
		for i, v := range got {
			if w[i] == 0 && v != 0 {
				t.Fatalf("a zero weight got %d", v)
			}
			if (total >= 0 && v < 0) || (total <= 0 && v > 0) {
				t.Fatalf("a part %d goes the wrong way for %d", v, total)
			}
		}
	}
}

func TestAllocateRefusesNothingToShare(t *testing.T) {
	for _, w := range [][]int64{nil, {}, {0, 0}, {-1, 2}} {
		if _, err := Allocate(10, w); err == nil {
			t.Fatalf("Allocate accepted %v", w)
		}
	}
}

func TestCurrencyDigits(t *testing.T) {
	for code, want := range map[string]int{"USD": 2, "JPY": 0, "KWD": 3} {
		if e, ok := Exponent(code); !ok || e != want {
			t.Fatalf("%s: %d %v", code, e, ok)
		}
	}
	if _, ok := Exponent("XXX"); ok {
		t.Fatal("an unknown currency was accepted")
	}
}
