package main

import (
	"context"
	"fmt"

	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/polls"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// mealDestination puts a closed poll's winner in a meal slot. It acts as the
// person who sent it, so the meal planner's own permission decides.
type mealDestination struct{ meals *meals.Service }

func (d mealDestination) Send(ctx context.Context, a records.Actor, _ polls.Poll, winner polls.Option, p polls.SendParams) (string, error) {
	e, err := d.meals.Plan(ctx, a, meals.Input{Day: p.Day, Slot: p.Slot, Title: winner.Text})
	if err != nil {
		return "", err
	}
	return e.ID, nil
}

// calendarDestination makes an event titled with the winner. The calendar's own
// permission decides whether the sender may add to it.
type calendarDestination struct{ cal *calendar.Service }

func (d calendarDestination) Send(ctx context.Context, a records.Actor, p polls.Poll, winner polls.Option, in polls.SendParams) (string, error) {
	ev, err := d.cal.CreateEvent(ctx, a, calendar.EventInput{CalendarID: in.CalendarID, Title: winner.Text, Start: in.Start, End: in.End, Zone: in.Zone, ChangeID: "poll-send-" + p.ID})
	if err != nil {
		return "", err
	}
	return ev.ID, nil
}

// servingsDestination sets a planned meal's servings from a closed "Who's home for dinner?" poll
// (IDEA-128): the chosen option is the one that means "I'll be there", and the number of people
// who chose it becomes the meal's servings. Only a poll hung on a planned meal can be sent here,
// it happens once per poll, and the meal planner's own permission decides.
type servingsDestination struct{ meals servingsSetter }

type servingsSetter interface {
	SetServings(ctx context.Context, a records.Actor, id string, servings int) (meals.Entry, error)
}

func (d servingsDestination) Send(ctx context.Context, a records.Actor, p polls.Poll, chosen polls.Option, _ polls.SendParams) (string, error) {
	if p.HostKind != "meal" || p.HostID == "" {
		return "", fmt.Errorf("%w: only a poll on a planned meal can set its servings", polls.ErrBad)
	}
	if chosen.Votes == nil {
		return "", fmt.Errorf("%w: the answers are hidden, so there is no number to use", polls.ErrBad)
	}
	n := *chosen.Votes
	if n < 1 {
		n = 1
	}
	if _, err := d.meals.SetServings(ctx, a, p.HostID, n); err != nil {
		return "", err
	}
	return p.HostID, nil
}
