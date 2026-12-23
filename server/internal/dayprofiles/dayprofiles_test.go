package dayprofiles

import (
	"context"
	"errors"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"strings"
	"testing"
	"time"
)

func TestResolveOrderAndConflicts(t *testing.T) {
	// 2026-12-21 is a Monday.
	school := Rule{ID: "r1", Subject: "sam", ProfileID: "school", Weekdays: 0b0011111, CreatedAt: "1"}
	weekend := Rule{ID: "r2", Subject: "sam", ProfileID: "free", Weekdays: 0b1100000, CreatedAt: "2"}
	groupHoliday := Rule{ID: "r3", Subject: "", ProfileID: "holiday", From: "2026-12-21", To: "2027-01-03", CreatedAt: "3"}
	rules := []Rule{school, weekend}
	if got := Resolve("sam", "2026-12-21", rules, nil); got.ProfileID != "school" || got.Source != "rule" || got.Scope != "person" {
		t.Fatalf("Monday: %+v", got)
	}
	if got := Resolve("sam", "2026-12-20", rules, nil); got.ProfileID != "free" {
		t.Fatalf("Sunday: %+v", got)
	}
	if got := Resolve("robin", "2026-12-21", rules, nil); got.Source != "none" || got.ProfileID != "" {
		t.Fatalf("someone else's rule leaked: %+v", got)
	}
	// A person's own rule beats a group rule, even a dated one; a group rule fills days the person has no rule for.
	rules = append(rules, groupHoliday)
	if got := Resolve("sam", "2026-12-22", rules, nil); got.ProfileID != "school" {
		t.Fatalf("person before group: %+v", got)
	}
	if got := Resolve("robin", "2026-12-22", rules, nil); got.ProfileID != "holiday" || got.Scope != "group" {
		t.Fatalf("group rule for someone with none: %+v", got)
	}
	// An override beats every rule and leaves the rules alone.
	over := Override{ID: "o1", Subject: "sam", ProfileID: "sick", From: "2026-12-22", To: "2026-12-23", CreatedAt: "4"}
	if got := Resolve("sam", "2026-12-22", rules, []Override{over}); got.ProfileID != "sick" || got.Source != "override" {
		t.Fatalf("override: %+v", got)
	}
	if got := Resolve("sam", "2026-12-24", rules, []Override{over}); got.ProfileID != "school" {
		t.Fatalf("after the override ends the rule is back: %+v", got)
	}
	// A dated rule beats an undated one; a shorter span beats a longer one; the newest wins a true tie and says so.
	dated := Rule{ID: "r4", Subject: "sam", ProfileID: "camp", From: "2026-12-21", To: "2026-12-25", CreatedAt: "5"}
	if got := Resolve("sam", "2026-12-21", append(rules, dated), nil); got.ProfileID != "camp" {
		t.Fatalf("dated before undated: %+v", got)
	}
	short := Rule{ID: "r5", Subject: "sam", ProfileID: "trip", From: "2026-12-21", To: "2026-12-22", CreatedAt: "6"}
	if got := Resolve("sam", "2026-12-21", append(rules, dated, short), nil); got.ProfileID != "trip" || got.Conflict {
		t.Fatalf("shorter span: %+v", got)
	}
	twin := Rule{ID: "r6", Subject: "sam", ProfileID: "night", From: "2026-12-21", To: "2026-12-22", CreatedAt: "7"}
	got := Resolve("sam", "2026-12-21", append(rules, dated, short, twin), nil)
	if got.ProfileID != "night" || !got.Conflict || len(got.Others) != 1 || got.Others[0] != "r5" {
		t.Fatalf("a tie: %+v", got)
	}
	if got := Resolve("sam", "not a date", rules, nil); got.Source != "none" {
		t.Fatalf("bad date: %+v", got)
	}
}

func TestWhoCanMakeSetAndSeeWhat(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.SaveProfile(ctx, f.teenA, ProfileInput{Name: "School day", Color: "#3366aa"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a teenager made a kind of day: %v", err)
	}
	school, err := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "School day", Color: "#3366aa", Icon: "book"})
	if err != nil {
		t.Fatal(err)
	}
	sick, _ := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "Sick day", Color: "#aa3333"})
	if _, err := f.c.SaveProfile(ctx, f.robin, ProfileInput{Name: "  school   DAY ", Color: "#112233"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a duplicate name: %v", err)
	}
	if _, err := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "Bad", Color: "blue"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a bad colour: %v", err)
	}
	// Everyone can see the list of kinds of day, which names nobody.
	if l, err := f.c.Profiles(ctx, f.casey); err != nil || len(l) != 2 {
		t.Fatalf("a child sees the list: %v %v", l, err)
	}
	// Only an adult sets days for someone else; a teenager or child cannot set their own either.
	for _, who := range []struct {
		a    string
		act  func() error
		name string
	}{
		{"teen for self", func() error {
			_, err := f.c.AddRule(ctx, f.teenA, RuleInput{Subject: f.teenMem, ProfileID: school.ID})
			return err
		}, "a teenager setting their own"},
		{"child override for self", func() error {
			_, err := f.c.AddOverride(ctx, f.casey, OverrideInput{Subject: f.caseyMem, ProfileID: sick.ID, From: "2026-12-21", To: "2026-12-21"})
			return err
		}, "a child setting their own"},
		{"teen for group", func() error {
			_, err := f.c.AddRule(ctx, f.teenA, RuleInput{ProfileID: school.ID})
			return err
		}, "a teenager setting the group"},
	} {
		if err := who.act(); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%s was allowed: %v", who.name, err)
		}
	}
	rule, err := f.c.AddRule(ctx, f.jules, RuleInput{Subject: f.caseyMem, ProfileID: school.ID, Weekdays: []int{0, 1, 2, 3, 4}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.AddOverride(ctx, f.robin, OverrideInput{Subject: f.caseyMem, ProfileID: sick.ID, From: "2026-12-22", To: "2026-12-22"}); err != nil {
		t.Fatal(err)
	}
	// Casey sees their own days, but not a sibling's; the teenager sees neither Casey's nor anyone's but their own.
	if days, err := f.c.Days(ctx, f.casey, f.caseyMem, "2026-12-21", 3); err != nil || days[0].ProfileID != school.ID || days[1].ProfileID != sick.ID || days[1].Source != "override" {
		t.Fatalf("Casey's own days: %+v %v", days, err)
	}
	if _, err := f.c.Days(ctx, f.casey, f.teenMem, "2026-12-21", 3); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("Casey read Sam's days: %v", err)
	}
	if _, err := f.c.Days(ctx, f.teenA, f.caseyMem, "2026-12-21", 3); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a teenager read Casey's days: %v", err)
	}
	if _, err := f.c.Assignments(ctx, f.casey, f.julesMem); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("Casey read an adult's assignments: %v", err)
	}
	if _, err := f.c.Days(ctx, f.jules, "mem_nobody", "2026-12-21", 3); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone who is not in the group: %v", err)
	}
	// Removing needs the same permission as making.
	if err := f.c.Remove(ctx, f.casey, rule.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("Casey removed their own rule: %v", err)
	}
	if err := f.c.Remove(ctx, f.jules, rule.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.c.Remove(ctx, f.jules, rule.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("twice: %v", err)
	}
}

func TestRetiredKindOfDayStopsApplyingAndAnotherGroupCannotUseIt(t *testing.T) {
	f, ctx := newFx(t)
	school, _ := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "School day", Color: "#3366aa"})
	if _, err := f.c.AddRule(ctx, f.jules, RuleInput{Subject: f.caseyMem, ProfileID: school.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.c.RetireProfile(ctx, f.casey, school.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child retired a kind of day: %v", err)
	}
	if err := f.c.RetireProfile(ctx, f.jules, school.ID); err != nil {
		t.Fatal(err)
	}
	days, _ := f.c.Days(ctx, f.jules, f.caseyMem, "2026-12-21", 1)
	if days[0].ProfileID != "" {
		t.Fatalf("a retired kind of day still applies: %+v", days)
	}
	if _, err := f.c.AddRule(ctx, f.jules, RuleInput{Subject: f.caseyMem, ProfileID: school.ID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a rule for a retired kind of day: %v", err)
	}
	if _, err := f.c.AddRule(ctx, f.jules, RuleInput{Subject: f.caseyMem, ProfileID: "dp_other_group"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a rule for a kind of day from nowhere: %v", err)
	}
	if again, err := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "School day", Color: "#3366aa"}); err != nil || again.ID == school.ID {
		t.Fatalf("the name is free again once retired: %v %v", again, err)
	}
}

func TestPreviewShowsTheDaysAChangeWouldAlterAndSavesNothing(t *testing.T) {
	f, ctx := newFx(t)
	school, _ := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "School day", Color: "#3366aa"})
	holiday, _ := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "Holiday", Color: "#33aa66"})
	if _, err := f.c.AddRule(ctx, f.jules, RuleInput{Subject: f.caseyMem, ProfileID: school.ID, Weekdays: []int{0, 1, 2, 3, 4}}); err != nil {
		t.Fatal(err)
	}
	diff, err := f.c.Preview(ctx, f.jules, f.caseyMem, "2026-12-21", 14, Change{Override: &OverrideInput{ProfileID: holiday.ID, From: "2026-12-22", To: "2026-12-24"}})
	if err != nil || len(diff) != 3 || diff[0].Before.ProfileID != school.ID || diff[0].After.ProfileID != holiday.ID {
		t.Fatalf("preview: %+v %v", diff, err)
	}
	as, _ := f.c.Assignments(ctx, f.jules, f.caseyMem)
	if len(as.Overrides) != 0 || len(as.Rules) != 1 {
		t.Fatalf("a preview saved something: %+v", as)
	}
	// A weekend rule for the group changes the weekend days for someone with no rule of their own.
	diff, err = f.c.Preview(ctx, f.jules, f.julesMem, "2026-12-21", 14, Change{Group: true, Rule: &RuleInput{ProfileID: holiday.ID, Weekdays: []int{5, 6}}})
	if err != nil || len(diff) != 4 {
		t.Fatalf("group preview: %d %v", len(diff), err)
	}
	if _, err := f.c.Preview(ctx, f.casey, f.caseyMem, "2026-12-21", 14, Change{Override: &OverrideInput{ProfileID: holiday.ID, From: "2026-12-22", To: "2026-12-24"}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child previewing a change they could not make: %v", err)
	}
	if _, err := f.c.Preview(ctx, f.jules, f.caseyMem, "2026-12-21", 100, Change{Override: &OverrideInput{ProfileID: holiday.ID, From: "2026-12-22", To: "2026-12-24"}}); !errors.Is(err, ErrBad) {
		t.Fatalf("too many days: %v", err)
	}
	if _, err := f.c.Preview(ctx, f.jules, f.caseyMem, "2026-12-21", 7, Change{}); !errors.Is(err, ErrBad) {
		t.Fatalf("nothing to preview: %v", err)
	}
}

func TestBadRulesAreRefused(t *testing.T) {
	f, ctx := newFx(t)
	school, _ := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "School day", Color: "#3366aa"})
	for name, in := range map[string]RuleInput{
		"weekday 7":     {Subject: f.caseyMem, ProfileID: school.ID, Weekdays: []int{7}},
		"end first":     {Subject: f.caseyMem, ProfileID: school.ID, From: "2026-12-25", To: "2026-12-24"},
		"not a date":    {Subject: f.caseyMem, ProfileID: school.ID, From: "Christmas"},
		"outside group": {Subject: "mem_elsewhere", ProfileID: school.ID},
	} {
		if _, err := f.c.AddRule(ctx, f.jules, in); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := f.c.AddOverride(ctx, f.jules, OverrideInput{Subject: f.caseyMem, ProfileID: school.ID, From: "2026-12-25"}); !errors.Is(err, ErrBad) {
		t.Fatalf("an override with no end: %v", err)
	}
}

const schoolICS = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Test//EN\r\n" +
	"BEGIN:VEVENT\r\nUID:a1\r\nSUMMARY:Winter break\r\nDTSTART;VALUE=DATE:20261221\r\nDTEND;VALUE=DATE:20261224\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:a2\r\nSUMMARY:Break continues\r\nDTSTART;VALUE=DATE:20261224\r\nDTEND;VALUE=DATE:20261226\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:a3\r\nSUMMARY:Training day\r\nDTSTART;VALUE=DATE:20270111\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:a4\r\nSUMMARY:Parents evening\r\nDTSTART:20270105T180000Z\r\nDTEND:20270105T200000Z\r\nEND:VEVENT\r\n" +
	"BEGIN:VEVENT\r\nUID:a5\r\nSUMMARY:Old day\r\nDTSTART;VALUE=DATE:20261201\r\nEND:VEVENT\r\n" +
	"END:VCALENDAR\r\n"

func TestASchoolCalendarMarksOffItsDaysForOneChildAndReplacesTheLastImport(t *testing.T) {
	f, ctx := newFx(t)
	kind, err := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "Holiday", Color: "#33aa66"})
	if err != nil {
		t.Fatal(err)
	}
	// A preview saves nothing and joins the touching events into one stretch; past days and timed events are left out.
	pre, err := f.c.ImportSchool(ctx, f.jules, f.caseyMem, kind.ID, "UTC", []byte(schoolICS), false)
	if err != nil || pre.Saved || len(pre.Spans) != 2 || pre.Spans[0] != (Span{"2026-12-21", "2026-12-25"}) || pre.Spans[1] != (Span{"2027-01-11", "2027-01-11"}) {
		t.Fatalf("preview: %+v %v", pre, err)
	}
	if pre.Skipped < 1 {
		t.Fatalf("the timed event is counted as skipped: %+v", pre)
	}
	if a, _ := f.c.Assignments(ctx, f.jules, f.caseyMem); len(a.Overrides) != 0 {
		t.Fatal("a preview saved something")
	}
	if _, err := f.c.ImportSchool(ctx, f.jules, f.caseyMem, kind.ID, "UTC", []byte(schoolICS), true); err != nil {
		t.Fatal(err)
	}
	// Saving twice does not double up, and a hand-made override is left alone.
	if _, err := f.c.AddOverride(ctx, f.jules, OverrideInput{Subject: f.caseyMem, ProfileID: kind.ID, From: "2027-02-01", To: "2027-02-01"}); err != nil {
		t.Fatal(err)
	}
	res, err := f.c.ImportSchool(ctx, f.jules, f.caseyMem, kind.ID, "UTC", []byte(schoolICS), true)
	if err != nil || !res.Saved || res.Replaced != 2 {
		t.Fatalf("second import: %+v %v", res, err)
	}
	a, _ := f.c.Assignments(ctx, f.jules, f.caseyMem)
	if len(a.Overrides) != 3 {
		t.Fatalf("two imported stretches and one by hand: %+v", a.Overrides)
	}
	if k, _, _ := f.c.KindOn(ctx, f.group, f.caseyMem, "2026-12-24"); k != kind.ID {
		t.Fatalf("a day off from the calendar: %q", k)
	}
	if k, _, _ := f.c.KindOn(ctx, f.group, f.robinMem, "2026-12-24"); k != "" {
		t.Fatalf("another person is untouched: %q", k)
	}
	// Permission and shape.
	if _, err := f.c.ImportSchool(ctx, f.casey, f.robinMem, kind.ID, "UTC", []byte(schoolICS), true); err == nil {
		t.Fatal("a child imported a calendar for someone else")
	}
	if _, err := f.c.ImportSchool(ctx, f.jules, "", kind.ID, "UTC", []byte(schoolICS), true); err == nil {
		t.Fatal("a school calendar is for one person")
	}
	if _, err := f.c.ImportSchool(ctx, f.jules, f.caseyMem, kind.ID, "UTC", []byte("not a calendar"), false); err == nil {
		t.Fatal("a file that is not a calendar is refused")
	}
}

func TestTheCalendarLayerShowsOnlyDatedOverridesForPeopleTheViewerMayRead(t *testing.T) {
	f, ctx := newFx(t)
	kind, err := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "Holiday", Color: "#33aa66"})
	if err != nil {
		t.Fatal(err)
	}
	weekly, _ := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "School day", Color: "#3366aa"})
	if _, err := f.c.AddRule(ctx, f.jules, RuleInput{Subject: f.caseyMem, ProfileID: weekly.ID, Weekdays: []int{0, 1, 2, 3, 4}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.AddOverride(ctx, f.jules, OverrideInput{Subject: f.caseyMem, ProfileID: kind.ID, From: "2026-12-22", To: "2026-12-23"}); err != nil {
		t.Fatal(err)
	}
	from, _ := time.Parse("2006-01-02", "2026-12-20")
	got, err := f.c.ShownKinds(ctx, f.jules, from, from.AddDate(0, 0, 14))
	if err != nil || len(got) != 2 || got[0].Kind != "Holiday" || got[0].Subject != f.caseyMem || got[0].Date != "2026-12-22" {
		t.Fatalf("an adult sees the child's two days and no plain school days: %+v %v", got, err)
	}
	if got, _ := f.c.ShownKinds(ctx, f.robin, from, from.AddDate(0, 0, 14)); len(got) != 2 {
		t.Fatalf("an adult who may assign sees them too: %+v", got)
	}
	if got, _ := f.c.ShownKinds(ctx, f.casey, from, from.AddDate(0, 0, 14)); len(got) != 2 {
		t.Fatalf("the child sees their own days: %+v", got)
	}
	if got, _ := f.c.ShownKinds(ctx, f.teenA, from, from.AddDate(0, 0, 14)); len(got) != 0 {
		t.Fatalf("someone who may not read another person's days sees none: %+v", got)
	}
}

func TestARuleEveryOtherWeekAlternatesFromTheWeekOfItsFirstDay(t *testing.T) {
	f, ctx := newFx(t)
	away, err := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "At the other home", Color: "#aa6633"})
	if err != nil {
		t.Fatal(err)
	}
	// From Monday 2026-12-21: that week and every second one after it, on Friday to Sunday.
	if _, err := f.c.AddRule(ctx, f.jules, RuleInput{Subject: f.caseyMem, ProfileID: away.ID, Weekdays: []int{4, 5, 6}, From: "2026-12-21", EveryWeeks: 2}); err != nil {
		t.Fatal(err)
	}
	for date, want := range map[string]bool{
		"2026-12-25": true,  // Friday of the first week
		"2026-12-27": true,  // Sunday of it
		"2026-12-23": false, // a Wednesday
		"2027-01-01": false, // Friday of the second week
		"2027-01-08": true,  // Friday two weeks on
		"2026-12-18": false, // before the first day
	} {
		k, _, _ := f.c.KindOn(ctx, f.group, f.caseyMem, date)
		if (k == away.ID) != want {
			t.Errorf("%s: at the other home = %v, want %v", date, k == away.ID, want)
		}
	}
	if _, err := f.c.AddRule(ctx, f.jules, RuleInput{Subject: f.caseyMem, ProfileID: away.ID, EveryWeeks: 2}); err == nil {
		t.Fatal("every other week needs a first day")
	}
	if _, err := f.c.AddRule(ctx, f.jules, RuleInput{Subject: f.caseyMem, ProfileID: away.ID, From: "2026-12-21", EveryWeeks: 20}); err == nil {
		t.Fatal("too many weeks apart is refused")
	}
}

type recorder struct{ got []notify.Notice }

func (r *recorder) Notify(_ context.Context, n notify.Notice) (notify.Outcome, int, error) {
	r.got = append(r.got, n)
	return notify.Alert, 1, nil
}

func TestAHandoverIsRemindedTheDayBeforeToThePersonAndThoseWhoSetTheirDaysAndNoOneElse(t *testing.T) {
	f, ctx := newFx(t)
	rec := &recorder{}
	f.c.Notify = rec
	yes := true
	home, err := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "At the other home", Color: "#aa6633", Handover: &yes})
	if err != nil || !home.Handover {
		t.Fatalf("handover flag: %+v %v", home, err)
	}
	// A save that leaves the flag out keeps it.
	if again, err := f.c.SaveProfile(ctx, f.jules, ProfileInput{ID: home.ID, Name: "At the other home", Color: "#aa6633"}); err != nil || !again.Handover {
		t.Fatalf("flag kept across a save that did not say: %+v %v", again, err)
	}
	// Casey is at the other home from Monday 21 December on (a dated rule).
	if _, err := f.c.AddRule(ctx, f.jules, RuleInput{Subject: f.caseyMem, ProfileID: home.ID, From: "2026-12-21"}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC) // the day before the change
	n, err := f.c.SweepHandovers(ctx, now)
	if err != nil || n == 0 {
		t.Fatalf("sweep: %d %v", n, err)
	}
	told := map[string]bool{}
	for _, x := range rec.got {
		told[x.AccountID] = true
		if x.RecordRef != f.caseyMem || x.Preview != "" {
			t.Fatalf("the notice names only the person, never the day: %+v", x)
		}
	}
	if !told["acc_casey"] || !told["acc_jules"] {
		t.Fatalf("the child and an adult who sets days are told: %v", told)
	}
	if told["acc_sam"] {
		t.Fatalf("someone who cannot read the day was told: %v", told)
	}
	before := len(rec.got)
	if n, _ := f.c.SweepHandovers(ctx, now); n != 0 || len(rec.got) != before {
		t.Fatal("running the check twice told people twice")
	}
	// No change tomorrow, no reminder.
	if n, _ := f.c.SweepHandovers(ctx, now.AddDate(0, 0, 3)); n != 0 {
		t.Fatalf("no change, but %d were told", n)
	}
}

func TestAPackingNoteIsEditedByThoseWhoSetDaysAndShownOnTheDaysToThoseWhoReadThem(t *testing.T) {
	f, ctx := newFx(t)
	note := "Swim kit, school bag, charger"
	yes := true
	kind, err := f.c.SaveProfile(ctx, f.jules, ProfileInput{Name: "At the other home", Color: "#aa6633", Handover: &yes, Packing: &note})
	if err != nil || kind.Packing != note {
		t.Fatalf("save: %+v %v", kind, err)
	}
	// A save that leaves the note out keeps it; an empty one clears it.
	if again, _ := f.c.SaveProfile(ctx, f.jules, ProfileInput{ID: kind.ID, Name: "At the other home", Color: "#aa6633"}); again.Packing != note {
		t.Fatalf("kept across a save that did not say: %+v", again)
	}
	long := strings.Repeat("x", 501)
	if _, err := f.c.SaveProfile(ctx, f.jules, ProfileInput{ID: kind.ID, Name: "At the other home", Color: "#aa6633", Packing: &long}); err == nil {
		t.Fatal("a note over 500 characters was accepted")
	}
	if _, err := f.c.AddOverride(ctx, f.jules, OverrideInput{Subject: f.caseyMem, ProfileID: kind.ID, From: "2026-12-24", To: "2026-12-24"}); err != nil {
		t.Fatal(err)
	}
	// The kind list gives the note only to people who set days.
	list, _ := f.c.Profiles(ctx, f.jules)
	if len(list) != 1 || list[0].Packing != note {
		t.Fatalf("an adult who sets days edits it: %+v", list)
	}
	if list, err := f.c.Profiles(ctx, f.casey); err == nil && len(list) == 1 && list[0].Packing != "" {
		t.Fatalf("the child's kind list carries the note: %+v", list)
	}
	// The child reads it on their own day, with the kind.
	days, err := f.c.Days(ctx, f.casey, f.caseyMem, "2026-12-23", 3)
	if err != nil || days[1].Packing != note || days[0].Packing != "" {
		t.Fatalf("the note shows on that day only: %+v %v", days, err)
	}
	// Nobody else can read the child's days, so nobody else gets it.
	if _, err := f.c.Days(ctx, f.teenA, f.caseyMem, "2026-12-23", 3); err == nil {
		t.Fatal("a person who may not read the child's days got them")
	}
	// And the notice for the handover never carries it.
	rec := &recorder{}
	f.c.Notify = rec
	f.c.SweepHandovers(ctx, time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC))
	for _, n := range rec.got {
		if n.Preview != "" || strings.Contains(n.RecordRef, "Swim") {
			t.Fatalf("a notice carried words: %+v", n)
		}
	}
}
