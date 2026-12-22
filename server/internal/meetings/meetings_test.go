package meetings

import (
	"context"
	"errors"
	"github.com/pretendgineering/famlogic/server/internal/polls"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"strings"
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

type fakeRotation struct{ who map[string]string }

func (r fakeRotation) PreviewTurns(_ context.Context, _ records.Actor, chore string, dates []string) ([]string, error) {
	if chore != "chore1" {
		return nil, errors.New("no such chore")
	}
	out := []string{}
	for _, d := range dates {
		out = append(out, r.who[d])
	}
	return out, nil
}

// IDEA-220, IDEA-221: recurring items arrive in each new meeting once, topics of a
// skipped meeting move over once, and the chair follows the chore rotation with a
// manual override.
func TestRecurringItemsCarryOverAndTheRotatingChair(t *testing.T) {
	f, ctx := newFx(t)
	f.t.Rotation = fakeRotation{who: map[string]string{"2026-12-27": f.moMem}}
	if _, err := f.t.SaveSettings(ctx, f.mo, 0, SettingsInput{Standing: []Standing{{Title: "Calendar for the week"}}}, "s0"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a teenager saving settings: %v", err)
	}
	if _, err := f.t.SaveSettings(ctx, f.robin, 0, SettingsInput{ChairChore: "nope"}, "s1"); !errors.Is(err, ErrBad) {
		t.Fatalf("a chore that does not exist: %v", err)
	}
	set, err := f.t.SaveSettings(ctx, f.robin, 0, SettingsInput{ChairChore: "chore1", Standing: []Standing{{Title: "Calendar for the week"}, {Title: "Money"}}}, "s2")
	if err != nil || len(set.Standing) != 2 || set.ChairChore != "chore1" {
		t.Fatalf("settings: %+v %v", set, err)
	}
	// A first meeting, planned for 20 Dec (today) and never started.
	first, err := f.t.Create(ctx, f.robin, Input{Title: "Week 1", Scheduled: "2026-12-20", ChangeID: "m1", Items: []ItemInput{{Title: "Money"}, {Title: "Trip ideas", Jobs: []JobInput{{Text: "Look up trains"}}}}})
	if err != nil || len(first.Items) != 3 || first.Items[0].Title != "Calendar for the week" || first.Items[0].Standing == "" {
		t.Fatalf("first: %+v %v", first, err)
	}
	// The next meeting: recurring items come once (Money is not doubled), and the
	// skipped meeting's own topic moves over with its job.
	second, err := f.t.Create(ctx, f.robin, Input{Title: "Week 2", Scheduled: "2026-12-27", ChangeID: "m2", Items: []ItemInput{{Title: "Holiday plans"}}})
	if err != nil {
		t.Fatal(err)
	}
	titles := []string{}
	for _, it := range second.Items {
		titles = append(titles, it.Title)
	}
	if got := strings.Join(titles, "|"); got != "Calendar for the week|Money|Trip ideas|Holiday plans" {
		t.Fatalf("second agenda = %s", got)
	}
	if !second.Items[2].Carried || len(second.Items[2].Jobs) != 1 || second.Items[2].Jobs[0].Task {
		t.Fatalf("carried topic: %+v", second.Items[2])
	}
	if old, _ := f.t.Get(ctx, f.robin, first.ID); old.State != StateSkipped {
		t.Fatalf("the skipped meeting is %s", old.State)
	}
	// The rotation put Mo in the chair for 27 Dec, and the chair can run it.
	if second.Chair != f.moMem || !contains(mustGet(t, f, ctx, f.mo, second.ID).Can, "run") {
		t.Fatalf("chair = %q", second.Chair)
	}
	if _, err := f.t.Start(ctx, f.mo, second.ID, "st1"); err != nil {
		t.Fatalf("the chair starting the meeting: %v", err)
	}
	// A third meeting does not carry the same topic again.
	third, _ := f.t.Create(ctx, f.robin, Input{Title: "Week 3", Scheduled: "2027-01-03", ChangeID: "m3"})
	for _, it := range third.Items {
		if it.Title == "Trip ideas" {
			t.Fatalf("a topic was carried twice: %+v", third.Items)
		}
	}
	// A manual override by someone who can run it.
	got, err := f.t.Update(ctx, f.robin, second.ID, mustGet(t, f, ctx, f.robin, second.ID).Revision, Edit{Chair: &f.robinMem}, "ov")
	if err != nil || got.Chair != f.robinMem {
		t.Fatalf("override: %+v %v", got, err)
	}
}

func mustGet(t *testing.T, f *fx, ctx context.Context, a records.Actor, id string) Meeting {
	t.Helper()
	m, err := f.t.Get(ctx, a, id)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

type fakeStars struct {
	posted map[string]int
	deny   bool
}

func (f *fakeStars) Award(_ context.Context, _ records.Actor, member string, amount int, _, changeID string) (string, error) {
	if f.deny {
		return "", ErrNotAllowed // the rewards area's own "give stars" right
	}
	f.posted[changeID] = amount
	return "e_" + changeID, nil
}

// QA-MEETING: stars need the meeting run by someone who may also give stars, start only
// once the meeting has started, and go to a member once.
func TestStarsAndTheNextMeeting(t *testing.T) {
	f, ctx := newFx(t)
	fs := &fakeStars{posted: map[string]int{}}
	f.t.Stars = fs
	// Made latest date first, so planning one does not carry another over.
	later, _ := f.t.Create(ctx, f.robin, Input{Title: "Later", Scheduled: "2027-01-10", ChangeID: "n2"})
	soon, _ := f.t.Create(ctx, f.robin, Input{Title: "Soon", Scheduled: "2026-12-25", ChangeID: "n1"})
	undated, _ := f.t.Create(ctx, f.robin, Input{Title: "Someday", ChangeID: "n3"})
	_, _ = later, undated
	if n, err := f.t.Next(ctx, f.robin, "2026-12-22"); err != nil || n == nil || n.ID != soon.ID {
		t.Fatalf("next = %+v %v", n, err)
	}
	if n, _ := f.t.Next(ctx, f.robin, "2026-12-30"); n == nil || n.Title != "Later" {
		t.Fatalf("after the soon one: %+v", n)
	}
	if _, err := f.t.AwardStars(ctx, f.robin, soon.ID, f.moMem, 2, "Ran the chores talk", "a1"); !errors.Is(err, ErrState) {
		t.Fatalf("stars before the start: %v", err)
	}
	if _, err := f.t.Start(ctx, f.robin, soon.ID, "st"); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.t.Next(ctx, f.robin, "2026-12-30"); n == nil || n.ID != soon.ID {
		t.Fatalf("a meeting under way comes first: %+v", n)
	}
	if _, err := f.t.AwardStars(ctx, f.mo, soon.ID, f.moMem, 2, "Me", "a0"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a teenager who cannot run it: %v", err)
	}
	if _, err := f.t.AwardStars(ctx, f.robin, soon.ID, f.moMem, 11, "Too many", "a2"); !errors.Is(err, ErrBad) {
		t.Fatalf("too many stars: %v", err)
	}
	m, err := f.t.AwardStars(ctx, f.robin, soon.ID, f.moMem, 2, "Ran the chores talk", "a1")
	if err != nil || len(m.Stars) != 1 || m.Stars[0].Amount != 2 || fs.posted["meeting:"+soon.ID+":a1"] != 2 {
		t.Fatalf("award: %+v %v %v", m, err, fs.posted)
	}
	if m2, err := f.t.AwardStars(ctx, f.robin, soon.ID, f.moMem, 2, "Ran the chores talk", "a1"); err != nil || len(m2.Stars) != 1 || len(fs.posted) != 1 {
		t.Fatalf("the same request again: %+v %v %v", m2, err, fs.posted)
	}
	if _, err := f.t.AwardStars(ctx, f.robin, soon.ID, f.moMem, 3, "Again", "a3"); !errors.Is(err, ErrState) || len(fs.posted) != 1 {
		t.Fatalf("a second award to the same member: %v %v", err, fs.posted)
	}
	fs.deny = true
	if _, err := f.t.AwardStars(ctx, f.robin, soon.ID, f.robinMem, 1, "No right", "a4"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("without the right to give stars: %v", err)
	}
}
