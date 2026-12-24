package launcher

import (
	"context"
	"errors"
	"testing"
	"time"
)

type stubSources struct {
	label   string
	inBlock bool
	known   bool
	wake    string
	resps   []Resp
	respsOK bool
}

func (s *stubSources) Block(context.Context, string, string, time.Time) (string, bool, bool, error) {
	return s.label, s.inBlock, s.known, nil
}
func (s *stubSources) Wake(context.Context, string, string, time.Time) (string, error) {
	return s.wake, nil
}
func (s *stubSources) Responsibilities(context.Context, string, string, time.Time, *time.Location) ([]Resp, bool, error) {
	return s.resps, s.respsOK, nil
}

func device(f *fx, name string, managed bool, subject string) DeviceInput {
	return DeviceInput{Name: name, SubjectID: subject, Mode: "standard", Managed: managed, Zone: "UTC", Level: "launch"}
}

func games() Policy {
	p := DefaultPolicy()
	p.Apps = []AppRule{{App: "games", Access: AccessAllowed, Conditions: &Conditions{Mode: "all", Items: []Condition{
		{Kind: CondWake, State: "up"},
		{Kind: CondResponsibility, RespKind: "routine", RespID: "morning"},
		{Kind: CondTimelineBlock, Label: "Free time"},
	}}}, {App: "video", Access: AccessApproval, DailyMinutes: 30}}
	return p
}

func TestOnlyGuardiansRegisterAndSetRules(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.c.SaveDevice(ctx, f.casey, device(f, "Casey tablet", true, f.caseyMem)); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot register: %v", err)
	}
	d, err := f.c.SaveDevice(ctx, f.robin, device(f, "Casey tablet", true, f.caseyMem))
	if err != nil || !d.Managed || d.Level != "launch" {
		t.Fatalf("guardian: %+v %v", d, err)
	}
	if _, err := f.c.SaveDevice(ctx, f.robin, device(f, "Mine", true, f.robinMem)); !errors.Is(err, ErrBad) {
		t.Fatalf("nobody manages their own device: %v", err)
	}
	if _, err := f.c.SaveDevice(ctx, f.robin, device(f, "Unowned", true, "")); !errors.Is(err, ErrBad) {
		t.Fatalf("a managed device needs a person: %v", err)
	}
	if _, err := f.c.SavePolicy(ctx, f.casey, d.ID, 0, games()); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot change their own rules: %v", err)
	}
	pv, err := f.c.SavePolicy(ctx, f.robin, d.ID, 0, games())
	if err != nil || pv.Version != 1 {
		t.Fatalf("save: %+v %v", pv, err)
	}
	if _, err := f.c.SavePolicy(ctx, f.robin, d.ID, 0, games()); !errors.Is(err, ErrConflict) {
		t.Fatalf("a stale version conflicts: %v", err)
	}
	if _, err := f.c.SavePolicy(ctx, f.jules, d.ID, 1, games()); err != nil {
		t.Fatalf("second guardian: %v", err)
	}
	if got, err := f.c.GetPolicy(ctx, f.casey, d.ID); err != nil || got.Version != 2 {
		t.Fatalf("the child may read their own rules: %+v %v", got, err)
	}
	// A different child's device is invisible to Casey.
	other, _ := f.c.SaveDevice(ctx, f.robin, device(f, "Jules phone", false, f.julesMem))
	if _, err := f.c.GetDevice(ctx, f.casey, other.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else's device is hidden: %v", err)
	}
	if _, err := f.c.SavePolicy(ctx, f.robin, other.ID, 0, games()); !errors.Is(err, ErrBad) {
		t.Fatalf("an unmanaged device has no guardian rules: %v", err)
	}
}

func TestBadPoliciesAreRefused(t *testing.T) {
	f, ctx := newFx(t)
	d, _ := f.c.SaveDevice(ctx, f.robin, device(f, "Casey tablet", true, f.caseyMem))
	cases := map[string]func(*Policy){
		"default":   func(p *Policy) { p.Default = "maybe" },
		"duplicate": func(p *Policy) { p.Apps = []AppRule{{App: "a", Access: "allowed"}, {App: "a", Access: "blocked"}} },
		"access":    func(p *Policy) { p.Apps = []AppRule{{App: "a", Access: "sometimes"}} },
		"condition": func(p *Policy) {
			p.Apps = []AppRule{{App: "a", Access: "allowed", Conditions: &Conditions{Mode: "all", Items: []Condition{{Kind: "moon"}}}}}
		},
		"wake state": func(p *Policy) {
			p.Apps = []AppRule{{App: "a", Access: "allowed", Conditions: &Conditions{Mode: "all", Items: []Condition{{Kind: CondWake, State: "dawn"}}}}}
		},
		"window": func(p *Policy) {
			p.Apps = []AppRule{{App: "a", Access: "allowed", Windows: []Window{{Days: []int{9}, Start: 1, End: 2}}}}
		},
		"bedtime": func(p *Policy) { p.Bedtime = Bedtime{Enabled: true, Start: 100, End: 100} },
		"place":   func(p *Policy) { p.Apps = []AppRule{{App: "a", Access: "allowed", Place: "attic"}} },
	}
	for name, mut := range cases {
		p := DefaultPolicy()
		mut(&p)
		if _, err := f.c.SavePolicy(ctx, f.robin, d.ID, 0, p); !errors.Is(err, ErrBad) {
			t.Errorf("%s: want ErrBad, got %v", name, err)
		}
	}
}

func TestAllowancesNeedTheScreenTimeTool(t *testing.T) {
	f, ctx := newFx(t)
	on := false
	f.c.Enabled = func(context.Context, string, string) (bool, error) { return on, nil }
	d, _ := f.c.SaveDevice(ctx, f.robin, device(f, "Casey tablet", true, f.caseyMem))
	p := DefaultPolicy()
	p.DailyMinutes = 60
	if _, err := f.c.SavePolicy(ctx, f.robin, d.ID, 0, p); !errors.Is(err, ErrOff) {
		t.Fatalf("tool off: %v", err)
	}
	on = true
	if _, err := f.c.SavePolicy(ctx, f.robin, d.ID, 0, p); err != nil {
		t.Fatalf("tool on: %v", err)
	}
}

func TestEvaluateUsesTheChildsOwnFactsAndKeepsUsage(t *testing.T) {
	f, ctx := newFx(t)
	src := f.c.Sources.(*stubSources)
	d, _ := f.c.SaveDevice(ctx, f.robin, device(f, "Casey tablet", true, f.caseyMem))
	if _, err := f.c.SavePolicy(ctx, f.robin, d.ID, 0, games()); err != nil {
		t.Fatal(err)
	}
	*f.now = time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	src.known, src.inBlock, src.label, src.wake = true, true, "Free time", "stay"
	src.respsOK, src.resps = true, []Resp{{Kind: "routine", ID: "morning", Title: "Morning routine", Done: false}}
	ev, err := f.c.Evaluate(ctx, f.casey, d.ID, []string{"games", "video", "org.famlogic.v1.app.dev"}, Usage{"video": 12})
	if err != nil {
		t.Fatal(err)
	}
	if ev.Decisions[0].Allowed || len(ev.Decisions[0].Reasons) != 1 || ev.Decisions[0].Reasons[0].Links[0].ID != "morning" {
		t.Fatalf("games stay closed and point at the routine: %+v", ev.Decisions[0])
	}
	if ev.Decisions[1].Allowed || ev.Decisions[1].Reasons[0].Code != ReasonApproval {
		t.Fatalf("video needs approval: %+v", ev.Decisions[1])
	}
	if !ev.Decisions[2].Allowed || !ev.Decisions[2].Essential {
		t.Fatalf("FamLogic stays open: %+v", ev.Decisions[2])
	}
	if ev.Level != "launch" {
		t.Fatalf("the level is stated: %s", ev.Level)
	}
	// Everything holds now.
	src.wake, src.resps[0].Done = "up", true
	ev, _ = f.c.Evaluate(ctx, f.casey, d.ID, []string{"games"}, nil)
	if !ev.Decisions[0].Allowed {
		t.Fatalf("games open when every condition holds: %+v", ev.Decisions[0])
	}
	// Facts that cannot be read fail closed.
	src.respsOK = false
	ev, _ = f.c.Evaluate(ctx, f.casey, d.ID, []string{"games"}, nil)
	if ev.Decisions[0].Allowed {
		t.Fatalf("unreadable facts fail closed: %+v", ev.Decisions[0])
	}
	// Usage is kept, and the larger report wins.
	f.c.Evaluate(ctx, f.casey, d.ID, nil, Usage{"video": 5})
	ev, _ = f.c.Evaluate(ctx, f.casey, d.ID, []string{"video"}, nil)
	if ev.UsedTotal != 12 {
		t.Fatalf("usage total %d", ev.UsedTotal)
	}
	// A guardian looking in does not record usage.
	f.c.Evaluate(ctx, f.robin, d.ID, nil, Usage{"video": 99})
	ev, _ = f.c.Evaluate(ctx, f.casey, d.ID, nil, nil)
	if ev.UsedTotal != 12 {
		t.Fatalf("only the child's own device reports usage: %d", ev.UsedTotal)
	}
}

func TestRequestsAreAnsweredByAnotherGuardian(t *testing.T) {
	f, ctx := newFx(t)
	d, _ := f.c.SaveDevice(ctx, f.robin, device(f, "Casey tablet", true, f.caseyMem))
	f.c.SavePolicy(ctx, f.robin, d.ID, 0, games())
	*f.now = time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	if _, err := f.c.Ask(ctx, f.robin, d.ID, "app", "video", "Video", 0, ""); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("only the device's person asks: %v", err)
	}
	r, err := f.c.Ask(ctx, f.casey, d.ID, "app", "video", "Video", 0, "for the project")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Ask(ctx, f.casey, d.ID, "app", "video", "Video", 0, ""); !errors.Is(err, ErrBad) {
		t.Fatalf("one open ask per app: %v", err)
	}
	if err := f.c.Decide(ctx, f.casey, r.ID, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot approve: %v", err)
	}
	mine, _ := f.c.Requests(ctx, f.casey, true)
	all, _ := f.c.Requests(ctx, f.jules, true)
	if len(mine) != 1 || len(all) != 1 {
		t.Fatalf("lists: %d %d", len(mine), len(all))
	}
	if err := f.c.Decide(ctx, f.jules, r.ID, true); err != nil {
		t.Fatal(err)
	}
	if err := f.c.Decide(ctx, f.jules, r.ID, true); !errors.Is(err, ErrBad) {
		t.Fatalf("answered once: %v", err)
	}
	ev, _ := f.c.Evaluate(ctx, f.casey, d.ID, []string{"video"}, nil)
	if !ev.Decisions[0].Allowed || ev.Decisions[0].RemainingMinutes == nil || *ev.Decisions[0].RemainingMinutes != 30 {
		t.Fatalf("approved, 30 minutes left: %+v", ev.Decisions[0])
	}
	// Time request: 15 more minutes today.
	f.c.Evaluate(ctx, f.casey, d.ID, nil, Usage{"video": 30})
	if ev, _ = f.c.Evaluate(ctx, f.casey, d.ID, []string{"video"}, nil); ev.Decisions[0].Allowed {
		t.Fatalf("allowance used: %+v", ev.Decisions[0])
	}
	tr, _ := f.c.Ask(ctx, f.casey, d.ID, "time", "", "", 15, "")
	if err := f.c.Decide(ctx, f.jules, tr.ID, true); err != nil {
		t.Fatal(err)
	}
	if ev, _ = f.c.Evaluate(ctx, f.casey, d.ID, []string{"video"}, nil); !ev.Decisions[0].Allowed || *ev.Decisions[0].RemainingMinutes != 15 {
		t.Fatalf("15 extra minutes: %+v", ev.Decisions[0])
	}
	// The extra time belongs to that day only.
	*f.now = f.now.Add(24 * time.Hour)
	if ev, _ = f.c.Evaluate(ctx, f.casey, d.ID, []string{"video"}, nil); *ev.Decisions[0].RemainingMinutes != 30 {
		t.Fatalf("a new day starts fresh: %+v", ev.Decisions[0])
	}
	// Declining grants nothing.
	r2, _ := f.c.Ask(ctx, f.casey, d.ID, "app", "games", "Games", 0, "")
	f.c.Decide(ctx, f.jules, r2.ID, false)
	reqs, _ := f.c.Requests(ctx, f.casey, false)
	declined := 0
	for _, r := range reqs {
		if r.Decided == "declined" {
			declined++
		}
	}
	if declined != 1 {
		t.Fatalf("declined: %d", declined)
	}
}

func TestTemporaryAccessAndRevoke(t *testing.T) {
	f, ctx := newFx(t)
	d, _ := f.c.SaveDevice(ctx, f.robin, device(f, "Casey tablet", true, f.caseyMem))
	p := DefaultPolicy()
	p.Apps = []AppRule{{App: "browser", Access: AccessBlocked}}
	f.c.SavePolicy(ctx, f.robin, d.ID, 0, p)
	if _, err := f.c.Grant(ctx, f.casey, d.ID, GrantInput{Kind: "temporary", App: "browser", ForMinutes: 30}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("child cannot grant: %v", err)
	}
	if _, err := f.c.Grant(ctx, f.robin, d.ID, GrantInput{Kind: "temporary", App: "browser", ForMinutes: 30}); err != nil {
		t.Fatal(err)
	}
	if ev, _ := f.c.Evaluate(ctx, f.casey, d.ID, []string{"browser"}, nil); !ev.Decisions[0].Allowed {
		t.Fatalf("open for 30 minutes: %+v", ev.Decisions[0])
	}
	*f.now = f.now.Add(31 * time.Minute)
	if ev, _ := f.c.Evaluate(ctx, f.casey, d.ID, []string{"browser"}, nil); ev.Decisions[0].Allowed {
		t.Fatalf("closed again: %+v", ev.Decisions[0])
	}
	f.c.Grant(ctx, f.robin, d.ID, GrantInput{Kind: "temporary", App: "browser", ForMinutes: 60})
	if err := f.c.Revoke(ctx, f.robin, d.ID, "browser"); err != nil {
		t.Fatal(err)
	}
	if ev, _ := f.c.Evaluate(ctx, f.casey, d.ID, []string{"browser"}, nil); ev.Decisions[0].Allowed {
		t.Fatalf("revoked: %+v", ev.Decisions[0])
	}
}

func TestAnUnmanagedDeviceHasNoRestrictions(t *testing.T) {
	f, ctx := newFx(t)
	d, _ := f.c.SaveDevice(ctx, f.robin, device(f, "Robin phone", false, f.robinMem))
	ev, err := f.c.Evaluate(ctx, f.robin, d.ID, []string{"games"}, nil)
	if err != nil || !ev.Decisions[0].Allowed || ev.Global.Bedtime {
		t.Fatalf("a personal device is never restricted: %+v %v", ev, err)
	}
}

func TestAGrownUpPlacesAppsAndThePlaceReachesTheDevice(t *testing.T) {
	f, ctx := newFx(t)
	d, _ := f.c.SaveDevice(ctx, f.robin, device(f, "Casey tablet", true, f.caseyMem))
	p := DefaultPolicy()
	p.Apps = []AppRule{
		{App: "reader", Access: "allowed", Place: PlaceHome},
		{App: "games", Access: "blocked", Place: PlaceHidden},
		{App: "video", Access: "allowed", Place: PlaceDrawer},
		{App: "music", Access: "allowed"},
	}
	if _, err := f.c.SavePolicy(ctx, f.robin, d.ID, 0, p); err != nil {
		t.Fatal(err)
	}
	ev, err := f.c.Evaluate(ctx, f.casey, d.ID, []string{"reader", "games"}, Usage{})
	if err != nil {
		t.Fatal(err)
	}
	places := map[string]string{}
	for _, r := range ev.Policy.Policy.Apps {
		places[r.App] = r.Place
	}
	if places["reader"] != PlaceHome || places["games"] != PlaceHidden || places["video"] != PlaceDrawer || places["music"] != "" {
		t.Fatalf("the device gets each app's place: %+v", places)
	}
	// Where an app sits never changes whether it may be opened.
	if !ev.Decisions[0].Allowed {
		t.Fatalf("an app on Home stays allowed: %+v", ev.Decisions[0])
	}
}
