package meetings

import (
	"context"
	"errors"
	"github.com/pretendgineering/famlogic/server/internal/polls"
	"sync"
	"testing"
)

type madeTasks struct {
	mu   sync.Mutex
	made map[string]string
	fail map[string]bool
}

func (m *madeTasks) MakeTask(_ context.Context, _, _, title, _, _ string, assignees []string, changeID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail[changeID] {
		return errors.New("tasks are down")
	}
	if m.made == nil {
		m.made = map[string]string{}
	}
	m.made[changeID] = title + " for " + assignees[0] // a repeat of one change id is one task
	return nil
}

// QA-MEETING: finishing twice, or after a reconnect, makes each accepted task once;
// a job nobody holds makes none; a volunteer never edits the agenda.
func TestEndMakesEachAcceptedTaskOnce(t *testing.T) {
	f, ctx := newFx(t)
	m, err := f.t.Create(ctx, f.robin, Input{Title: "Sunday family meeting", Scheduled: "2026-12-27", ChangeID: "m1", Items: []ItemInput{
		{Title: "Holiday chores", Jobs: []JobInput{{Text: "Take the tree down", Assignee: f.moMem}, {Text: "Wash the car"}, {Text: "Plan the menu", Assignee: f.robinMem, Due: "2026-12-30"}}},
		{Title: "Money for the trip"},
	}})
	if err != nil || m.State != StatePlanned || len(m.Items) != 2 || len(m.Items[0].Jobs) != 3 {
		t.Fatalf("create: %+v %v", m, err)
	}
	if !contains(m.Can, "run") {
		t.Fatalf("the organizer cannot run it: %v", m.Can)
	}
	tree, car, menu := m.Items[0].Jobs[0].ID, m.Items[0].Jobs[1].ID, m.Items[0].Jobs[2].ID
	if _, err := f.t.Start(ctx, f.robin, m.ID, "s1"); err != nil {
		t.Fatal(err)
	}
	// Casey (younger child) may look and take a job, but not run the meeting.
	if _, err := f.t.Start(ctx, f.casey, m.ID, "s2"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child starting the meeting: %v", err)
	}
	got, err := f.t.Volunteer(ctx, f.casey, m.ID, car, true, "v1")
	if err != nil || got.Items[0].Jobs[1].Assignee != f.caseyMem {
		t.Fatalf("casey volunteers: %+v %v", got, err)
	}
	if _, err := f.t.Volunteer(ctx, f.mo, m.ID, car, true, "v2"); !errors.Is(err, ErrState) {
		t.Fatalf("a taken job: %v", err)
	}
	if _, err := f.t.Volunteer(ctx, f.mo, m.ID, car, false, "v3"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("giving up someone else's job: %v", err)
	}
	if _, err := f.t.Update(ctx, f.casey, m.ID, got.Revision, Edit{Minutes: ptr("hello")}, "e1"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child editing the minutes: %v", err)
	}
	pv, err := f.t.Preview(ctx, f.robin, m.ID)
	if err != nil || len(pv.Planned) != 3 || len(pv.Unassigned) != 0 {
		t.Fatalf("preview: %+v %v", pv, err)
	}
	tm := &madeTasks{}
	f.t.Tasks = tm
	// Accept two of the three; the menu job is left out on purpose.
	for i := 0; i < 3; i++ { // press Finish three times, as after reconnects
		ended, err := f.t.End(ctx, f.robin, m.ID, []string{tree, car}, "end1")
		if err != nil || ended.State != StateEnded || ended.EndedAt == "" {
			t.Fatalf("end %d: %+v %v", i, ended, err)
		}
	}
	if len(tm.made) != 2 || tm.made["meeting:"+m.ID+":"+menu] != "" {
		t.Fatalf("tasks made: %v", tm.made)
	}
	if _, err := f.t.Update(ctx, f.robin, m.ID, 99, Edit{Minutes: ptr("late")}, "e2"); !errors.Is(err, ErrState) {
		t.Fatalf("editing an ended meeting: %v", err)
	}
}

// A task that cannot be made leaves the meeting open with what was made recorded,
// and closing again finishes the rest without repeating the first.
func TestEndAfterAFailureFinishesTheRest(t *testing.T) {
	f, ctx := newFx(t)
	m, _ := f.t.Create(ctx, f.robin, Input{Title: "Weekly", ChangeID: "m1", Items: []ItemInput{{Title: "Jobs", Jobs: []JobInput{{Text: "A", Assignee: f.moMem}, {Text: "B", Assignee: f.moMem}}}}})
	a, b := m.Items[0].Jobs[0].ID, m.Items[0].Jobs[1].ID
	tm := &madeTasks{fail: map[string]bool{"meeting:" + m.ID + ":" + b: true}}
	f.t.Tasks = tm
	if _, err := f.t.End(ctx, f.robin, m.ID, []string{a, b}, "end1"); !errors.Is(err, ErrState) {
		t.Fatalf("partial close: %v", err)
	}
	if now, _ := f.t.Get(ctx, f.robin, m.ID); now.State == StateEnded || !now.Items[0].Jobs[0].Task || now.Items[0].Jobs[1].Task {
		t.Fatalf("after the failure: %+v", now)
	}
	tm.fail = nil
	if ended, err := f.t.End(ctx, f.robin, m.ID, []string{a, b}, "end2"); err != nil || ended.State != StateEnded || len(tm.made) != 2 {
		t.Fatalf("second close: %+v %v %v", ended, err, tm.made)
	}
}

// Jobs go only to members of this group, and a switched-off tool refuses everything.
func TestAssigneesAndTheToolSwitch(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.t.Create(ctx, f.robin, Input{Title: "x", ChangeID: "m1", Items: []ItemInput{{Title: "t", Jobs: []JobInput{{Text: "j", Assignee: "mem_stranger"}}}}}); !errors.Is(err, ErrBad) {
		t.Fatalf("a stranger as assignee: %v", err)
	}
	f.t.Enabled = func(context.Context, string, string) (bool, error) { return false, nil }
	if _, err := f.t.List(ctx, f.robin); !errors.Is(err, ErrOff) {
		t.Fatalf("tool off: %v", err)
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
func ptr(s string) *string { return &s }

// A meeting hosts shared polls as a plain record host: whoever may make meetings
// may make a poll on one, and a younger child, who may not, can still be given a
// vote through the polls grant but cannot add one.
func TestMeetingVotesUseSharedPolls(t *testing.T) {
	f, ctx := newFx(t)
	m, _ := f.t.Create(ctx, f.robin, Input{Title: "Weekly", ChangeID: "m1"})
	ps := &polls.Service{Records: f.rs, DB: f.rs.DB}
	p, err := ps.Create(ctx, f.robin, polls.Input{HostID: m.ID, Question: "Pizza or tacos?", Options: []string{"Pizza", "Tacos"}, ChangeID: "p1"})
	if err != nil {
		t.Fatalf("a poll on a meeting: %v", err)
	}
	if _, err := ps.Create(ctx, f.casey, polls.Input{HostID: m.ID, Question: "Bedtime later?", Options: []string{"Yes", "No"}, ChangeID: "p2"}); !errors.Is(err, polls.ErrNotAllowed) {
		t.Fatalf("a younger child making a poll on a meeting: %v", err)
	}
	if got, err := ps.OnHost(ctx, f.mo, "", m.ID); err != nil || len(got) != 1 || got[0].ID != p.ID {
		t.Fatalf("polls on the meeting: %+v %v", got, err)
	}
}
