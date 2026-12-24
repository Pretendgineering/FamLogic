package ledger

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

const maxPlanMonths = 120

// Goal is something to save toward, in one currency. It is a note of intent: nothing moves between accounts.
// Saved is the sum of its contributions (a withdrawal is a negative one). Plan, when there is a deadline and an
// amount still to save, is how much to put by in each remaining month, ending with the deadline's month; the
// amounts add up to exactly what is left, the odd units going to the earlier months.
type Goal struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Currency  string  `json:"currency"`
	Target    int64   `json:"target"`
	Deadline  string  `json:"deadline,omitempty"`
	Archived  bool    `json:"archived"`
	Saved     int64   `json:"saved"`
	Remaining int64   `json:"remaining"`
	Permille  int     `json:"permille"`
	Reached   bool    `json:"reached"`
	Plan      []int64 `json:"plan,omitempty"`
}

// Contribution is money put toward a goal (or taken back, when negative).
type Contribution struct {
	ID     string `json:"id"`
	GoalID string `json:"goalId"`
	Date   string `json:"date"`
	Amount int64  `json:"amount"`
	Note   string `json:"note,omitempty"`
}

// GoalInput makes or replaces a goal.
type GoalInput struct {
	Name     string
	Currency string
	Target   int64
	Deadline string
	Archived bool
	ChangeID string
}

func (in *GoalInput) check() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 80 {
		return bad("a goal name of up to 80 characters")
	}
	if _, ok := Exponent(in.Currency); !ok {
		return bad("that currency is not supported")
	}
	if in.Target <= 0 || in.Target > MaxMinor {
		return bad("a goal has a target above zero")
	}
	if in.Deadline != "" {
		if _, ok := day(in.Deadline); !ok {
			return bad("the deadline is a date")
		}
	}
	return nil
}

func goalOf(r records.Record, saved int64, today time.Time) Goal {
	g := Goal{ID: r.ID, Name: str(r.Payload, "name"), Currency: str(r.Payload, "currency"), Target: num(r.Payload, "target"),
		Deadline: str(r.Payload, "deadline"), Archived: flag(r.Payload, "archived"), Saved: saved}
	g.Remaining = g.Target - saved
	if g.Remaining < 0 {
		g.Remaining = 0
	}
	g.Reached = saved >= g.Target
	if g.Target > 0 && saved > 0 {
		// saved is at most 10^15 and 1000*10^15 fits in an int64
		p := saved * 1000 / g.Target
		if p > 1000 {
			p = 1000
		}
		g.Permille = int(p)
	}
	if g.Deadline != "" && g.Remaining > 0 {
		if d, ok := day(g.Deadline); ok {
			months := (d.Year()-today.Year())*12 + int(d.Month()) - int(today.Month()) + 1
			if months < 1 {
				months = 1
			}
			if months > maxPlanMonths {
				months = maxPlanMonths
			}
			w := make([]int64, months)
			for i := range w {
				w[i] = 1
			}
			if plan, err := Allocate(g.Remaining, w); err == nil {
				g.Plan = plan
			}
		}
	}
	return g
}

func savedBy(sn snapshot) map[string]int64 {
	out := map[string]int64{}
	for _, c := range sn.gifts {
		out[str(c.Payload, "goalId")] += num(c.Payload, "amount")
	}
	return out
}

// CreateGoal makes a savings goal.
func (s *Service) CreateGoal(ctx context.Context, a records.Actor, in GoalInput) (Goal, error) {
	if err := s.writer(ctx, a); err != nil {
		return Goal{}, err
	}
	if in.ChangeID == "" {
		return Goal{}, bad("missing change id")
	}
	if err := in.check(); err != nil {
		return Goal{}, err
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassPrivate, ChangeID: in.ChangeID,
		Payload: map[string]any{"type": typeGoal, "name": in.Name, "currency": in.Currency, "target": in.Target, "deadline": in.Deadline, "archived": false}})
	if err != nil {
		return Goal{}, err
	}
	return goalOf(res.Record, 0, s.today()), nil
}

// UpdateGoal changes a goal's name, target, deadline or archive state. The currency stays.
func (s *Service) UpdateGoal(ctx context.Context, a records.Actor, id string, in GoalInput) (Goal, error) {
	if err := s.writer(ctx, a); err != nil {
		return Goal{}, err
	}
	if in.ChangeID == "" {
		return Goal{}, bad("missing change id")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return Goal{}, err
	}
	r, ok := sn.goals[id]
	if !ok {
		return Goal{}, ErrNotFound
	}
	in.Currency = str(r.Payload, "currency")
	if err := in.check(); err != nil {
		return Goal{}, err
	}
	res, err := s.Records.Update(ctx, a, id, r.Revision, map[string]any{"name": in.Name, "target": in.Target, "deadline": in.Deadline, "archived": in.Archived}, in.ChangeID)
	if err != nil {
		return Goal{}, err
	}
	return goalOf(res.Record, savedBy(sn)[id], s.today()), nil
}

// Goals lists the actor's goals with what is saved toward each.
func (s *Service) Goals(ctx context.Context, a records.Actor) ([]Goal, error) {
	if err := s.member(ctx, a); err != nil {
		return nil, err
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return nil, err
	}
	saved := savedBy(sn)
	today := s.today()
	out := make([]Goal, 0, len(sn.goals))
	for _, r := range sn.goals {
		out = append(out, goalOf(r, saved[r.ID], today))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Archived != out[j].Archived {
			return !out[i].Archived
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// DeleteGoal moves a goal and its contributions to the recycle bin.
func (s *Service) DeleteGoal(ctx context.Context, a records.Actor, id string) error {
	if err := s.member(ctx, a); err != nil {
		return err
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return err
	}
	if _, ok := sn.goals[id]; !ok {
		return ErrNotFound
	}
	for _, c := range sn.gifts {
		if str(c.Payload, "goalId") == id {
			if err := s.Records.Delete(ctx, a, c.ID); err != nil {
				return err
			}
		}
	}
	return s.Records.Delete(ctx, a, id)
}

// Contribute puts an amount toward a goal, or takes one back when negative. What is saved never goes below zero
// or above the largest amount a ledger holds.
func (s *Service) Contribute(ctx context.Context, a records.Actor, goalID, date string, amount int64, note, changeID string) (Goal, error) {
	if err := s.writer(ctx, a); err != nil {
		return Goal{}, err
	}
	if changeID == "" {
		return Goal{}, bad("missing change id")
	}
	if _, ok := day(date); !ok {
		return Goal{}, bad("the date is a day such as 2026-12-24")
	}
	note = strings.TrimSpace(note)
	if amount == 0 || amount > MaxMinor || amount < -MaxMinor || len(note) > 500 {
		return Goal{}, bad("an amount that is not zero, and a note of up to 500 characters")
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return Goal{}, err
	}
	g, ok := sn.goals[goalID]
	if !ok {
		return Goal{}, ErrNotFound
	}
	if flag(g.Payload, "archived") {
		return Goal{}, bad("that goal is archived")
	}
	if next := savedBy(sn)[goalID] + amount; next < 0 || next > MaxMinor {
		return Goal{}, bad("what is saved stays between zero and the largest amount")
	}
	if _, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassPrivate, ChangeID: changeID,
		Payload: map[string]any{"type": typeContribution, "goalId": goalID, "date": date, "amount": amount, "note": note}}); err != nil {
		return Goal{}, err
	}
	sn, err = s.load(ctx, a)
	if err != nil {
		return Goal{}, err
	}
	return goalOf(g, savedBy(sn)[goalID], s.today()), nil
}

// Contributions lists what was put toward a goal, newest first.
func (s *Service) Contributions(ctx context.Context, a records.Actor, goalID string) ([]Contribution, error) {
	if err := s.member(ctx, a); err != nil {
		return nil, err
	}
	sn, err := s.load(ctx, a)
	if err != nil {
		return nil, err
	}
	if _, ok := sn.goals[goalID]; !ok {
		return nil, ErrNotFound
	}
	out := []Contribution{}
	for _, c := range sn.gifts {
		if str(c.Payload, "goalId") == goalID {
			out = append(out, Contribution{ID: c.ID, GoalID: goalID, Date: str(c.Payload, "date"), Amount: num(c.Payload, "amount"), Note: str(c.Payload, "note")})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date > out[j].Date
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}
