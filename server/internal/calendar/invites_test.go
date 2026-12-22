package calendar

import (
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

func TestInvitingLetsSomeoneSeeAndAnswerWithoutGivingThemTheCalendar(t *testing.T) {
	f, ctx := newFx(t)
	cal := f.cal(t, f.robin, "Robin", nil, "c1")
	e, err := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Birthday party", "2026-12-28T15:00:00", "2026-12-28T17:00:00", "Europe/London", "", "e1"))
	if err != nil || !e.Private {
		t.Fatalf("%+v %v", e, err)
	}
	if _, err := f.c.GetEvent(ctx, f.jules, e.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("before the invitation: %v", err)
	}
	if err := f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.julesMem, Required: true}}); err != nil {
		t.Fatal(err)
	}
	got, err := f.c.GetEvent(ctx, f.jules, e.ID)
	if err != nil || got.Private {
		t.Fatalf("invited person should see the event: %+v %v", got, err)
	}
	if _, err := f.c.GetCalendar(ctx, f.jules, cal.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an invitation must not open the calendar: %v", err)
	}
	pending, err := f.c.Invitations(ctx, f.jules)
	if err != nil || len(pending) != 1 || pending[0].Response != Awaiting || !pending[0].Required || pending[0].Title != "Birthday party" {
		t.Fatalf("%+v %v", pending, err)
	}
	if err := f.c.Respond(ctx, f.jules, e.ID, "", Attending, 2); err != nil {
		t.Fatal(err)
	}
	list, err := f.c.Invites(ctx, f.robin, e.ID)
	if err != nil || len(list) != 1 || list[0].Response != Attending || list[0].Guests != 2 || list[0].RespondedAt.IsZero() {
		t.Fatalf("organiser's list: %+v %v", list, err)
	}
	if _, err := f.c.Invites(ctx, f.jules, e.ID); err != nil {
		t.Fatalf("an invitee sees the list: %v", err)
	}
	// An invitee cannot change the event or the list.
	if _, err := f.c.EditSeries(ctx, f.jules, e.ID, got.Revision, Patch{Title: sp("Mine")}, "x1"); err == nil {
		t.Fatal("an invitee edited the event")
	}
	if err := f.c.Invite(ctx, f.jules, e.ID, nil); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("invitee changed the list: %v", err)
	}
	// Someone not invited cannot answer or read the list.
	if err := f.c.Respond(ctx, f.casey, e.ID, "", Attending, 0); err == nil {
		t.Fatal("an uninvited person answered")
	}
	if _, err := f.c.Invites(ctx, f.casey, e.ID); err == nil {
		t.Fatal("an uninvited person read the list")
	}
}

func TestSeeingAnEventNeverRevealsWhoWasInvited(t *testing.T) {
	f, ctx := newFx(t)
	cal := f.cal(t, f.robin, "Family", &policy.Audience{Kind: policy.AudienceEveryone}, "c1")
	e, _ := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Party", "2026-12-28T15:00:00", "", "Europe/London", "", "e1"))
	if err := f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.julesMem}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.GetEvent(ctx, f.casey, e.ID); err != nil {
		t.Fatalf("the household still sees the party: %v", err)
	}
	if _, err := f.c.Invites(ctx, f.casey, e.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a viewer saw the RSVP list: %v", err)
	}
}

func TestInvitationsFollowChangesAndUninvitingTakesAccessBack(t *testing.T) {
	f, ctx := newFx(t)
	cal := f.cal(t, f.robin, "Robin", nil, "c1")
	e, _ := f.c.CreateEvent(ctx, f.robin, ev(cal.ID, "Choir", "2026-12-28T19:00:00", "", "Europe/London", "FREQ=WEEKLY", "e1"))
	if err := f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.julesMem}, {MemberID: f.caseyMem}}); err != nil {
		t.Fatal(err)
	}
	// One date can be answered differently from the whole.
	if err := f.c.Respond(ctx, f.jules, e.ID, "", Attending, 0); err != nil {
		t.Fatal(err)
	}
	if err := f.c.Respond(ctx, f.jules, e.ID, "2027-01-04T19:00:00", NotAttending, 0); err != nil {
		t.Fatal(err)
	}
	if err := f.c.Respond(ctx, f.jules, e.ID, "2027-01-05T19:00:00", Attending, 0); !errors.Is(err, ErrBad) {
		t.Fatalf("not a date of the event: %v", err)
	}
	if err := f.c.Respond(ctx, f.jules, e.ID, "", "perhaps", 0); !errors.Is(err, ErrBad) {
		t.Fatalf("bad answer: %v", err)
	}
	if err := f.c.Respond(ctx, f.jules, e.ID, "", Attending, 99); !errors.Is(err, ErrBad) {
		t.Fatalf("too many guests: %v", err)
	}
	list, _ := f.c.Invites(ctx, f.robin, e.ID)
	var j Invite
	for _, i := range list {
		if i.MemberID == f.julesMem {
			j = i
		}
	}
	if j.Response != Attending || j.Dates["2027-01-04T19:00:00"].Response != NotAttending {
		t.Fatalf("%+v", j)
	}
	// Sharing the calendar differently must not drop an invitee's access.
	if err := f.c.SetSharing(ctx, f.robin, cal.ID, []ShareRule{{MemberID: f.caseyMem, Level: policy.LevelView}}, "s1"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.GetEvent(ctx, f.jules, e.ID); err != nil {
		t.Fatalf("invitee lost the event: %v", err)
	}
	// Uninvite Jules: access and answers go; Casey stays.
	if err := f.c.Invite(ctx, f.robin, e.ID, []InviteInput{{MemberID: f.caseyMem, Required: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.GetEvent(ctx, f.jules, e.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("uninvited person still sees it: %v", err)
	}
	if got, _ := f.c.Invitations(ctx, f.jules); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	list, _ = f.c.Invites(ctx, f.robin, e.ID)
	if len(list) != 1 || list[0].MemberID != f.caseyMem || !list[0].Required {
		t.Fatalf("%+v", list)
	}
	// Bad lists.
	for name, in := range map[string][]InviteInput{
		"organiser": {{MemberID: f.robinMem}},
		"stranger":  {{MemberID: "m_nobody"}},
		"twice":     {{MemberID: f.julesMem}, {MemberID: f.julesMem}},
	} {
		if err := f.c.Invite(ctx, f.robin, e.ID, in); !errors.Is(err, ErrBad) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
