package calendar

import (
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

func can(c Calendar, action string) bool {
	for _, a := range c.Can {
		if a == action {
			return true
		}
	}
	return false
}

func TestSharedCalendarStartsAtContributeAndOwnerSeesWhatOthersAdd(t *testing.T) {
	f, ctx := newFx(t)
	// Jules shares with Robin only. Robin may add but not edit Jules's events.
	cal := f.cal(t, f.jules, "Cedar chores", f.members(f.robinMem), "c1")
	if !can(cal, "rename") || !can(cal, "delete_list") || !can(cal, "change_sharing") {
		t.Fatalf("the owner manages the calendar: %v", cal.Can)
	}
	rc, err := f.c.GetCalendar(ctx, f.robin, cal.ID)
	if err != nil || !can(rc, "add_items") || can(rc, "edit_items") || can(rc, "rename") {
		t.Fatalf("robin starts at Contribute: %v %v", rc.Can, err)
	}
	mine, err := f.c.CreateEvent(ctx, f.jules, ev(cal.ID, "Bins out", "2026-12-24T07:00:00", "", "Europe/London", "", "e1"))
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Recycling", "2026-12-24T08:00:00", "", "Europe/London", "", "e2"))
	if err != nil {
		t.Fatal(err)
	}
	// The calendar's owner sees an event somebody else added, though the
	// audience names only Robin.
	if _, err := f.c.GetEvent(ctx, f.jules, theirs.ID); err != nil {
		t.Fatalf("owner cannot see what robin added: %v", err)
	}
	// Robin can change his own event but not Jules's.
	if _, err := f.c.EditSeries(ctx, f.robin, theirs.ID, theirs.Revision, Patch{Title: sp("Recycling and glass")}, "x1"); err != nil {
		t.Fatalf("own event: %v", err)
	}
	if _, err := f.c.EditSeries(ctx, f.robin, mine.ID, mine.Revision, Patch{Title: sp("Bins in")}, "x2"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("contributor edited someone else's event: %v", err)
	}
	if err := f.c.DeleteEvent(ctx, f.robin, mine.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("contributor deleted someone else's event: %v", err)
	}
	if err := f.c.DeleteCalendar(ctx, f.robin, cal.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("contributor deleted the calendar: %v", err)
	}
	if _, err := f.c.EditCalendar(ctx, f.robin, cal.ID, rc.Revision, sp("Mine now"), nil, nil, nil, "x3"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("contributor renamed the calendar: %v", err)
	}
	if _, err := f.c.Sharing(ctx, f.robin, cal.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("contributor read the sharing list: %v", err)
	}
}

func TestRaisingAndLoweringALevelChangesWhatPeopleCanDo(t *testing.T) {
	f, ctx := newFx(t)
	cal := f.cal(t, f.jules, "Family", &policy.Audience{Kind: policy.AudienceEveryone}, "c1")
	e, _ := f.c.CreateEvent(ctx, f.jules, ev(cal.ID, "Pizza night", "2026-12-24T18:00:00", "", "Europe/London", "", "e1"))
	if _, err := f.c.EditSeries(ctx, f.robin, e.ID, e.Revision, Patch{Title: sp("Pasta night")}, "x1"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("contributor edit: %v", err)
	}
	// Edit for Robin, view only for Casey, everyone else Contribute.
	rules := []ShareRule{{MemberID: AllMembers, Level: policy.LevelContribute}, {MemberID: f.robinMem, Level: policy.LevelEdit}, {MemberID: f.caseyMem, Level: policy.LevelView}}
	if err := f.c.SetSharing(ctx, f.jules, cal.ID, rules, "s1"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.EditSeries(ctx, f.robin, e.ID, e.Revision, Patch{Title: sp("Pasta night")}, "x2"); err != nil {
		t.Fatalf("an Edit level may edit: %v", err)
	}
	cc, err := f.c.GetCalendar(ctx, f.casey, cal.ID)
	if err != nil || can(cc, "add_items") || !can(cc, "view") {
		t.Fatalf("casey is view only: %v %v", cc.Can, err)
	}
	if _, err := f.c.CreateEvent(ctx, f.casey, ev(cal.ID, "Sleepover", "2026-12-26T18:00:00", "", "Europe/London", "", "e2")); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("view-only member added an event: %v", err)
	}
	// Remove Casey entirely: the calendar and its events disappear for her.
	rules = []ShareRule{{MemberID: AllMembers, Level: policy.LevelContribute}, {MemberID: f.caseyMem, NoAccess: true}}
	if err := f.c.SetSharing(ctx, f.jules, cal.ID, rules, "s2"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.GetCalendar(ctx, f.casey, cal.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no access should hide the calendar: %v", err)
	}
	if _, err := f.c.GetEvent(ctx, f.casey, e.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an event that follows the calendar should follow its sharing: %v", err)
	}
	if _, err := f.c.GetEvent(ctx, f.robin, e.ID); err != nil {
		t.Fatalf("robin still sees it: %v", err)
	}
}

func TestEventsSharedOnTheirOwnStayWhenCalendarSharingChanges(t *testing.T) {
	f, ctx := newFx(t)
	cal := f.cal(t, f.jules, "Jules", nil, "c1")
	one := ev(cal.ID, "Dinner with Casey", "2026-12-26T19:00:00", "", "Europe/London", "", "e1")
	one.Audience = f.members(f.julesMem, f.caseyMem)
	e, err := f.c.CreateEvent(ctx, f.jules, one)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.SetSharing(ctx, f.jules, cal.ID, []ShareRule{{MemberID: f.robinMem, Level: policy.LevelView}}, "s1"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.GetEvent(ctx, f.casey, e.ID); err != nil {
		t.Fatalf("casey lost the appointment shared with her: %v", err)
	}
	if _, err := f.c.GetEvent(ctx, f.robin, e.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("robin gained an appointment that was shared on its own: %v", err)
	}
	// Making it private again turns the calendar back into a sealed one.
	if err := f.c.SetSharing(ctx, f.jules, cal.ID, nil, "s2"); err != nil {
		t.Fatal(err)
	}
	got, err := f.c.GetCalendar(ctx, f.jules, cal.ID)
	if err != nil || !got.Private {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestAManagerCanChangeSharingAndMovingAnEventNeedsAddRightThere(t *testing.T) {
	f, ctx := newFx(t)
	a := f.cal(t, f.jules, "A", f.members(f.robinMem), "c1")
	b := f.cal(t, f.jules, "B", f.members(f.robinMem), "c2")
	if err := f.c.SetSharing(ctx, f.jules, a.ID, []ShareRule{{MemberID: f.robinMem, Level: policy.LevelManage}}, "s1"); err != nil {
		t.Fatal(err)
	}
	if err := f.c.SetSharing(ctx, f.robin, a.ID, []ShareRule{{MemberID: f.robinMem, Level: policy.LevelManage}, {MemberID: f.caseyMem, Level: policy.LevelView}}, "s2"); err != nil {
		t.Fatalf("a manager changes sharing: %v", err)
	}
	if _, err := f.c.GetCalendar(ctx, f.casey, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.c.SetSharing(ctx, f.jules, b.ID, []ShareRule{{MemberID: f.robinMem, Level: policy.LevelView}}, "s3"); err != nil {
		t.Fatal(err)
	}
	e, err := f.c.CreateEvent(ctx, f.robin, ev(a.ID, "Walk", "2026-12-27T10:00:00", "", "Europe/London", "", "e1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.EditSeries(ctx, f.robin, e.ID, e.Revision, Patch{CalendarID: sp(b.ID)}, "x1"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("moved an event into a calendar they can only view: %v", err)
	}
	if err := f.c.SetSharing(ctx, f.jules, b.ID, []ShareRule{{MemberID: f.robinMem, Level: policy.LevelContribute}}, "s4"); err != nil {
		t.Fatal(err)
	}
	moved, err := f.c.EditSeries(ctx, f.robin, e.ID, e.Revision, Patch{CalendarID: sp(b.ID)}, "x2")
	if err != nil || moved.CalendarID != b.ID {
		t.Fatalf("%+v %v", moved, err)
	}
	if _, err := f.c.GetEvent(ctx, f.casey, e.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("moving it should have taken casey's view away with the old calendar's: %v", err)
	}
}
