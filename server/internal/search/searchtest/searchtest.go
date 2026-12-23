// Package searchtest is the conformance test every search adapter must pass.
// It proves the three things that matter: every hit can be opened directly,
// someone who may not read a record never gets it, and taking access away
// removes the result at once.
package searchtest

import (
	"context"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/search"
)

// Case describes one record the adapter should find and who may open it.
type Case struct {
	Adapter search.Adapter
	// Reader may open the record; Outsider is in the group but may not.
	Reader, Outsider records.Actor
	// Term is a word that appears in the record and in no other record the
	// Outsider may open.
	Term string
	// Open opens a hit the way the module's own screen does and returns an
	// error if the actor may not.
	Open func(ctx context.Context, a records.Actor, h search.Hit) error
	// Revoke takes the Reader's access to the record away.
	Revoke func(ctx context.Context) error
}

// Run checks the case.
func Run(t *testing.T, c Case) {
	t.Helper()
	ctx := context.Background()
	q := search.Query{Text: c.Term}
	hits, err := c.Adapter.Search(ctx, c.Reader, q)
	if err != nil || len(hits) == 0 {
		t.Fatalf("%s: the reader found nothing for %q (%v)", c.Adapter.Module(), c.Term, err)
	}
	for _, h := range hits {
		if h.ID == "" || h.Title == "" {
			t.Fatalf("%s: a hit with no id or title: %+v", c.Adapter.Module(), h)
		}
		if err := c.Open(ctx, c.Reader, h); err != nil {
			t.Fatalf("%s: the reader was handed %s which they cannot open: %v", c.Adapter.Module(), h.ID, err)
		}
	}
	if got, err := c.Adapter.Search(ctx, c.Outsider, q); err != nil || len(got) != 0 {
		t.Fatalf("%s: someone who may not read the record got %+v (%v)", c.Adapter.Module(), got, err)
	}
	if got, err := c.Adapter.Search(ctx, c.Reader, search.Query{Text: "zzzqqq"}); err != nil || len(got) != 0 {
		t.Fatalf("%s: a word nothing holds found %+v (%v)", c.Adapter.Module(), got, err)
	}
	if c.Revoke == nil {
		return
	}
	if err := c.Revoke(ctx); err != nil {
		t.Fatalf("%s: revoke: %v", c.Adapter.Module(), err)
	}
	if got, err := c.Adapter.Search(ctx, c.Reader, q); err != nil || len(got) != 0 {
		t.Fatalf("%s: after access was taken away the reader still got %+v (%v)", c.Adapter.Module(), got, err)
	}
}
