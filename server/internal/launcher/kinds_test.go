package launcher

import (
	"errors"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/dayprofiles"
)

// A holiday's looser school hours apply only when a guardian set the day, are sent with no kind named, and
// give way to the usual rules the next day.
func TestAKindOfDayLoosensRulesOnlyWhenAGuardianSetIt(t *testing.T) {
	f, ctx := newFx(t)
	dp := &dayprofiles.Service{DB: f.db, Allow: f.c.Allow}
	f.c.Day = dp.KindOn
	d, _ := f.c.SaveDevice(ctx, f.robin, device(f, "Casey tablet", true, f.caseyMem))
	holiday, err := dp.SaveProfile(ctx, f.robin, dayprofiles.ProfileInput{Name: "Holiday", Color: "#33aa66"})
	if err != nil {
		t.Fatal(err)
	}
	p := DefaultPolicy()
	p.Default = AccessAllowed
	p.School.Enabled = true
	off := p.School
	off.Enabled = false
	p.Kinds = []KindRule{{Kind: holiday.ID, School: &off}}
	if _, err := f.c.SavePolicy(ctx, f.robin, d.ID, 0, p); err != nil {
		t.Fatal(err)
	}
	bad := p
	bad.Kinds = []KindRule{{Kind: "nope", School: &off}}
	if _, err := f.c.SavePolicy(ctx, f.robin, d.ID, 1, bad); !errors.Is(err, ErrBad) {
		t.Fatalf("an unknown kind of day is refused: %v", err)
	}
	// Monday 21 December, 10:00, school time. Nothing is set for the day yet: the usual rules.
	*f.now = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ask := func() Evaluation {
		ev, err := f.c.Evaluate(ctx, f.casey, d.ID, []string{"camera"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return ev
	}
	if ev := ask(); ev.Decisions[0].Allowed || !ev.Global.School {
		t.Fatalf("school closes the app on an ordinary day: %+v", ev)
	}
	// A guardian sets the holiday.
	ov, err := dp.AddOverride(ctx, f.robin, dayprofiles.OverrideInput{Subject: f.caseyMem, ProfileID: holiday.ID, From: "2026-12-21", To: "2026-12-21"})
	if err != nil {
		t.Fatal(err)
	}
	ev := ask()
	if !ev.Decisions[0].Allowed || ev.Global.School {
		t.Fatalf("on the holiday school hours are off: %+v", ev)
	}
	if len(ev.Policy.Policy.Kinds) != 0 || ev.Policy.Policy.Day == nil || ev.Policy.Policy.Day.Date != "2026-12-21" || !ev.Policy.Policy.Day.Base.School.Enabled {
		t.Fatalf("the child's policy names no kind, says its date and carries the usual rules: %+v", ev.Policy.Policy)
	}
	// What the child's device fetches is the same; a guardian reads it as written.
	mine, err := f.c.GetPolicy(ctx, f.casey, d.ID)
	if err != nil || len(mine.Policy.Kinds) != 0 || mine.Policy.School.Enabled {
		t.Fatalf("the child's fetch holds today's rules only: %+v %v", mine.Policy, err)
	}
	raw, err := f.c.GetPolicy(ctx, f.robin, d.ID)
	if err != nil || len(raw.Policy.Kinds) != 1 || !raw.Policy.School.Enabled || raw.Policy.Day != nil {
		t.Fatalf("a guardian reads the rules as written: %+v %v", raw.Policy, err)
	}
	// The next day the holiday is over.
	*f.now = time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	if ev := ask(); ev.Decisions[0].Allowed {
		t.Fatalf("the day after, the usual rules apply: %+v", ev)
	}
	// A day set by someone who may not set launcher rules (here, the child's own mark) never loosens anything.
	*f.now = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	if _, err := f.db.Exec(`UPDATE day_profile_overrides SET created_by = ? WHERE id = ?`, f.caseyMem, ov.ID); err != nil {
		t.Fatal(err)
	}
	if ev := ask(); ev.Decisions[0].Allowed || ev.Policy.Policy.Day != nil {
		t.Fatalf("a child cannot loosen their own rules by setting the day: %+v", ev)
	}
}
