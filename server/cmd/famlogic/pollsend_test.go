package main

import (
	"context"
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/polls"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

type fakeMeals struct {
	id string
	n  int
}

func (f *fakeMeals) SetServings(ctx context.Context, a records.Actor, id string, n int) (meals.Entry, error) {
	f.id, f.n = id, n
	return meals.Entry{ID: id, Servings: n}, nil
}

func votes(n int) *int { return &n }

// A closed "who's home for dinner" poll sets the meal's servings from the chosen option's votes.
func TestServingsDestination(t *testing.T) {
	f := &fakeMeals{}
	d := servingsDestination{f}
	ctx := context.Background()
	a := records.Actor{AccountID: "a", GroupID: "g"}
	meal := polls.Poll{HostKind: "meal", HostID: "ml_1"}
	if ref, err := d.Send(ctx, a, meal, polls.Option{Votes: votes(5)}, polls.SendParams{}); err != nil || ref != "ml_1" || f.n != 5 || f.id != "ml_1" {
		t.Fatalf("send: %q %v %+v", ref, err, f)
	}
	if _, err := d.Send(ctx, a, meal, polls.Option{Votes: votes(0)}, polls.SendParams{}); err != nil || f.n != 1 {
		t.Fatalf("nobody is at least one serving: %v %d", err, f.n)
	}
	if _, err := d.Send(ctx, a, meal, polls.Option{}, polls.SendParams{}); !errors.Is(err, polls.ErrBad) {
		t.Fatalf("hidden votes: %v", err)
	}
	if _, err := d.Send(ctx, a, polls.Poll{HostKind: "record", HostID: "x"}, polls.Option{Votes: votes(3)}, polls.SendParams{}); !errors.Is(err, polls.ErrBad) {
		t.Fatalf("not a meal poll: %v", err)
	}
}
