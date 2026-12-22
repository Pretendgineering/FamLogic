package main

import (
	"context"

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
