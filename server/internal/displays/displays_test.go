package displays

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/homelayout"
)

func body() Body {
	return Body{
		Orientation: "landscape",
		TextScale:   120,
		Pages: []Page{
			{ID: "p1", Name: "Today", Columns: 4, PageRows: 4, Items: []homelayout.Item{
				{ID: "i1", Tile: "clock", W: 2, H: 2, Col: 0, Row: 0},
				{ID: "i2", Tile: "board", W: 2, H: 2, Col: 2, Row: 0},
				{ID: "i3", Tile: "feed", W: 4, H: 2, Col: 0, Row: 2},
			}},
			{ID: "p2", Name: "Evening", Columns: 4, PageRows: 4, Items: []homelayout.Item{{ID: "j1", Tile: "clock", W: 2, H: 2, Col: 0, Row: 0}}},
		},
		Rotation: Rotation{Enabled: true, Seconds: 30},
		Schedule: []Rule{{ID: "r1", Days: []int{0, 1, 2, 3, 4}, Start: 17 * 60, End: 6 * 60, PageID: "p2"}},
		Dimming:  Dimming{DimAfterMinutes: 10, NightStart: 22 * 60, NightEnd: 6 * 60, NightMode: "clock"},
		Timeline: TimelineBar{Enabled: true, Edge: "bottom", Size: "medium", Ticks: true},
	}
}

func TestAdultsSaveProfilesAndKidsOnlyLook(t *testing.T) {
	f, ctx := newFx(t)
	p, err := f.c.SaveProfile(ctx, f.jules, Input{Name: "Kitchen", Body: body()})
	if err != nil || p.Version != 1 || !p.CanEdit {
		t.Fatalf("adult save: %+v %v", p, err)
	}
	if _, err := f.c.SaveProfile(ctx, f.casey, Input{Name: "Mine", Body: body()}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot create a profile: %v", err)
	}
	got, err := f.c.GetProfile(ctx, f.casey, p.ID)
	if err != nil || got.CanEdit || got.Name != "Kitchen" {
		t.Fatalf("a child may look: %+v %v", got, err)
	}
	if err := f.c.RetireProfile(ctx, f.casey, p.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot retire: %v", err)
	}
}

func TestSavingNeedsTheVersionYouRead(t *testing.T) {
	f, ctx := newFx(t)
	p, _ := f.c.SaveProfile(ctx, f.jules, Input{Name: "Kitchen", Body: body()})
	b := body()
	b.TextScale = 150
	q, err := f.c.SaveProfile(ctx, f.robin, Input{ID: p.ID, Version: 1, Name: "Kitchen", Body: b})
	if err != nil || q.Version != 2 || q.TextScale != 150 {
		t.Fatalf("update: %+v %v", q, err)
	}
	if _, err := f.c.SaveProfile(ctx, f.jules, Input{ID: p.ID, Version: 1, Name: "Kitchen", Body: b}); !errors.Is(err, ErrConflict) {
		t.Fatalf("a stale version must conflict: %v", err)
	}
	if _, err := f.c.SaveProfile(ctx, f.jules, Input{ID: "dp_nope", Version: 1, Name: "x", Body: b}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestBadProfilesAreRefused(t *testing.T) {
	f, ctx := newFx(t)
	cases := map[string]func(*Body){
		"orientation":  func(b *Body) { b.Orientation = "diagonal" },
		"text scale":   func(b *Body) { b.TextScale = 10 },
		"no pages":     func(b *Body) { b.Pages = nil },
		"unknown tile": func(b *Body) { b.Pages[0].Items[0].Tile = "nope" },
		"overlap":      func(b *Body) { b.Pages[0].Items[1].Col = 1 },
		"personal tile": func(b *Body) {
			b.Pages[0].Items[0] = homelayout.Item{ID: "x", Tile: "tasks.mine", W: 2, H: 1, Col: 0, Row: 0}
		},
		"server tile": func(b *Body) {
			b.Pages[0].Items[0] = homelayout.Item{ID: "x", Tile: "server.health", W: 2, H: 1, Col: 0, Row: 0}
		},
		"rotation":         func(b *Body) { b.Rotation.Seconds = 1 },
		"rule page":        func(b *Body) { b.Schedule[0].PageID = "zzz" },
		"rule empty span":  func(b *Body) { b.Schedule[0].End = b.Schedule[0].Start },
		"rule day":         func(b *Body) { b.Schedule[0].Days = []int{7} },
		"night half":       func(b *Body) { b.Dimming.NightEnd = -1 },
		"night mode":       func(b *Body) { b.Dimming.NightMode = "strobe" },
		"edge":             func(b *Body) { b.Timeline.Edge = "middle" },
		"scheme":           func(b *Body) { b.Appearance = &Appearance{Scheme: "neon"} },
		"day without span": func(b *Body) { b.Appearance = &Appearance{Scheme: "day", LightFrom: 420, LightUntil: 420} },
		"private timeline": func(b *Body) { b.Timeline.TimelineID = "tl_missing" },
	}
	for name, mutate := range cases {
		b := body()
		mutate(&b)
		if _, err := f.c.SaveProfile(ctx, f.jules, Input{Name: "Kitchen", Body: b}); !errors.Is(err, ErrBad) {
			t.Errorf("%s: want ErrBad, got %v", name, err)
		}
	}
}

func TestOnlyAGroupSharedTimelineCanBeShown(t *testing.T) {
	f, ctx := newFx(t)
	for id, aud := range map[string]string{"tl_shared": "group", "tl_private": "private"} {
		if _, err := f.db.Exec(`INSERT INTO timelines (id, group_id, owner_id, name, zone, audience, created_at) VALUES (?, ?, ?, 'Day', 'UTC', ?, '2026-12-20T00:00:00Z')`, id, f.group, f.julesMem, aud); err != nil {
			t.Fatal(err)
		}
	}
	b := body()
	b.Timeline.TimelineID = "tl_shared"
	if _, err := f.c.SaveProfile(ctx, f.jules, Input{Name: "A", Body: b}); err != nil {
		t.Fatalf("shared timeline: %v", err)
	}
	b.Timeline.TimelineID = "tl_private"
	if _, err := f.c.SaveProfile(ctx, f.jules, Input{Name: "B", Body: b}); !errors.Is(err, ErrBad) {
		t.Fatalf("a private timeline must not reach a shared screen: %v", err)
	}
}

func TestDuplicateLeavesTheOriginalAlone(t *testing.T) {
	f, ctx := newFx(t)
	p, _ := f.c.SaveProfile(ctx, f.jules, Input{Name: "Weekday", Body: body()})
	d, err := f.c.DuplicateProfile(ctx, f.jules, p.ID, "Weekend")
	if err != nil || d.ID == p.ID || d.Name != "Weekend" || len(d.Pages) != 2 {
		t.Fatalf("duplicate: %+v %v", d, err)
	}
	b := body()
	b.Pages = b.Pages[:1]
	b.Schedule = nil
	if _, err := f.c.SaveProfile(ctx, f.jules, Input{ID: d.ID, Version: d.Version, Name: "Weekend", Body: b}); err != nil {
		t.Fatal(err)
	}
	orig, _ := f.c.GetProfile(ctx, f.jules, p.ID)
	if len(orig.Pages) != 2 || orig.Version != 1 {
		t.Fatalf("original changed: %+v", orig)
	}
}

func TestDisplaysNeedManageAndKeepTheirOwnViewer(t *testing.T) {
	f, ctx := newFx(t)
	p, _ := f.c.SaveProfile(ctx, f.jules, Input{Name: "Kitchen", Body: body()})
	if _, err := f.c.SaveDisplay(ctx, f.robin, DisplayInput{Name: "Kitchen TV", ProfileID: p.ID, Viewer: DefaultViewer()}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an adult preset does not manage screens: %v", err)
	}
	// The group's creator is its admin and may manage.
	d, err := f.c.SaveDisplay(ctx, f.jules, DisplayInput{Name: "Kitchen TV", Room: "Kitchen", ProfileID: p.ID, Viewer: Viewer{Modules: []string{"meals", "calendar", "meals"}, AddGroceries: true}})
	if err != nil {
		t.Fatalf("admin: %v", err)
	}
	if len(d.Viewer.Modules) != 2 || !d.Viewer.AddGroceries || d.ProfileID != p.ID {
		t.Fatalf("display: %+v", d)
	}
	for _, m := range []string{"server", "vault", "bogus"} {
		if _, err := f.c.SaveDisplay(ctx, f.jules, DisplayInput{Name: "Bad", Viewer: Viewer{Modules: []string{m}}}); !errors.Is(err, ErrBad) {
			t.Errorf("module %s: %v", m, err)
		}
	}
	list, _ := f.c.ListDisplays(ctx, f.casey)
	if len(list) != 1 || list[0].CanEdit {
		t.Fatalf("a child lists but does not edit: %+v", list)
	}
	if err := f.c.RetireProfile(ctx, f.jules, p.ID); err != nil {
		t.Fatal(err)
	}
	after, _ := f.c.GetDisplay(ctx, f.jules, d.ID)
	if after.ProfileID != "" {
		t.Fatalf("a retired profile leaves the screen with none: %+v", after)
	}
}

func TestPreviewUsesTheScreensOwnViewerNotTheEditors(t *testing.T) {
	f, ctx := newFx(t)
	b := body()
	b.Pages[0].Items = append(b.Pages[0].Items[:0:0], homelayout.Item{ID: "i1", Tile: "clock", W: 2, H: 2, Col: 0, Row: 0}, homelayout.Item{ID: "i2", Tile: "board", W: 2, H: 2, Col: 2, Row: 0}, homelayout.Item{ID: "i3", Tile: "feed", W: 4, H: 2, Col: 0, Row: 2})
	p, _ := f.c.SaveProfile(ctx, f.jules, Input{Name: "Kitchen", Body: b})
	d, _ := f.c.SaveDisplay(ctx, f.jules, DisplayInput{Name: "Hall", ProfileID: p.ID, Viewer: Viewer{Modules: []string{"board"}}})
	pv, err := f.c.Preview(ctx, f.jules, p.ID, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	pg := pv.Pages[0]
	if len(pg.Items) != 2 || len(pg.Hidden) != 1 || pg.Hidden[0].Tile != "feed" || pg.Hidden[0].Reason == "" {
		t.Fatalf("clock and board show, feed is hidden with a reason: %+v", pg)
	}
	def, _ := f.c.Preview(ctx, f.jules, p.ID, "")
	if len(def.Pages[0].Items) != 1 {
		t.Fatalf("the default viewer sees only the clock here: %+v", def.Pages[0])
	}
}

func TestSchedulePicksPagesAndOvernightSpansWrap(t *testing.T) {
	b := body()
	utc := time.UTC
	at := func(day, h, m int) string {
		// 21 December 2026 is a Monday.
		return PageAt(b, time.Date(2026, 12, 21+day, h, m, 0, 0, utc), utc).ID
	}
	for _, c := range []struct {
		day, h, m int
		want      string
	}{{0, 12, 0, "p1"}, {0, 17, 0, "p2"}, {0, 23, 59, "p2"}, {1, 5, 59, "p2"}, {1, 6, 0, "p1"}, {5, 18, 0, "p1"}} {
		if got := at(c.day, c.h, c.m); got != c.want {
			t.Errorf("day %d %02d:%02d = %s, want %s", c.day, c.h, c.m, got, c.want)
		}
	}
	d := b.Dimming
	if !IsNight(d, time.Date(2026, 12, 21, 23, 0, 0, 0, utc), utc) || !IsNight(d, time.Date(2026, 12, 21, 5, 0, 0, 0, utc), utc) || IsNight(d, time.Date(2026, 12, 21, 12, 0, 0, 0, utc), utc) {
		t.Fatal("night wraps midnight")
	}
	d.NightStart, d.NightEnd = -1, -1
	if IsNight(d, time.Date(2026, 12, 21, 23, 0, 0, 0, utc), utc) {
		t.Fatal("night mode off never applies")
	}
}

func TestSharedScheduleCases(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/fixtures/display-schedule.json")
	if err != nil {
		t.Fatal(err)
	}
	var fx struct {
		Pages    []string `json:"pages"`
		Schedule []Rule   `json:"schedule"`
		Night    struct{ Start, End int }
		Cases    []struct {
			About, Zone, At, Page string
			Night, NoNight        bool
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatal(err)
	}
	b := Body{Schedule: fx.Schedule}
	for _, id := range fx.Pages {
		b.Pages = append(b.Pages, Page{ID: id})
	}
	for _, c := range fx.Cases {
		loc, err := time.LoadLocation(c.Zone)
		if err != nil {
			t.Fatal(err)
		}
		at, _ := time.Parse(time.RFC3339, c.At)
		d := Dimming{NightStart: fx.Night.Start, NightEnd: fx.Night.End}
		if c.NoNight {
			d.NightStart, d.NightEnd = -1, -1
		}
		if got := PageAt(b, at, loc).ID; got != c.Page {
			t.Errorf("%s: page %s, want %s", c.About, got, c.Page)
		}
		if got := IsNight(d, at, loc); got != c.Night {
			t.Errorf("%s: night %v, want %v", c.About, got, c.Night)
		}
	}
}

func TestMarkingTasksDoneAtAScreenNeedsIdentifying(t *testing.T) {
	if _, err := cleanViewer(Viewer{Modules: []string{"calendar"}, IdentifyComplete: true}); err == nil {
		t.Fatal("completing without identifying is refused")
	}
	if v, err := cleanViewer(Viewer{Modules: []string{"calendar"}, Identify: true, IdentifyComplete: true}); err != nil || !v.IdentifyComplete {
		t.Fatalf("allowed once people can identify: %+v %v", v, err)
	}
}

func TestAScreenCanBeLightByDay(t *testing.T) {
	f, ctx := newFx(t)
	b := body()
	b.Appearance = &Appearance{Scheme: "day", LightFrom: 7 * 60, LightUntil: 19 * 60}
	p, err := f.c.SaveProfile(ctx, f.jules, Input{Name: "Kitchen", Body: b})
	if err != nil || p.Appearance == nil || p.Appearance.LightUntil != 19*60 {
		t.Fatalf("light by day is kept: %+v %v", p.Appearance, err)
	}
}

func TestAScreenCanNameTheOnlyPeopleItOffers(t *testing.T) {
	if _, err := cleanViewer(Viewer{Modules: []string{"calendar"}, IdentifyPeople: []string{"m1"}}); err == nil {
		t.Fatal("naming people needs identify")
	}
	v, err := cleanViewer(Viewer{Modules: []string{"calendar"}, Identify: true, IdentifyPeople: []string{"m2", "m1", "m2"}})
	if err != nil || len(v.IdentifyPeople) != 2 || v.IdentifyPeople[0] != "m1" {
		t.Fatalf("tidied and sorted: %+v %v", v, err)
	}
	if _, err := cleanViewer(Viewer{Modules: []string{"calendar"}, Identify: true, IdentifyPeople: []string{""}}); err == nil {
		t.Fatal("a blank name")
	}
	f, ctx := newFx(t)
	if _, err := f.c.SaveDisplay(ctx, f.jules, DisplayInput{Name: "Kids", Viewer: Viewer{Modules: []string{"calendar"}, Identify: true, IdentifyPeople: []string{"m_nobody"}}}); !errors.Is(err, ErrBad) {
		t.Fatalf("someone who is not in the group: %v", err)
	}
	d, err := f.c.SaveDisplay(ctx, f.jules, DisplayInput{Name: "Kids", Viewer: Viewer{Modules: []string{"calendar"}, Identify: true, IdentifyPeople: []string{f.caseyMem}}})
	if err != nil || len(d.Viewer.IdentifyPeople) != 1 {
		t.Fatalf("a member of the group: %+v %v", d, err)
	}
}

func TestAScreenWearsOneOfTheKnownThemes(t *testing.T) {
	f, ctx := newFx(t)
	b := body()
	b.Theme = "forest"
	if p, err := f.c.SaveProfile(ctx, f.jules, Input{Name: "Kitchen", Body: b}); err != nil || p.Theme != "forest" {
		t.Fatalf("a known theme: %+v %v", p, err)
	}
	b.Theme = "neon"
	if _, err := f.c.SaveProfile(ctx, f.jules, Input{Name: "Kitchen", Body: b}); !errors.Is(err, ErrBad) {
		t.Fatalf("an unknown theme: %v", err)
	}
	// The list here is the design tokens' own list, in the same order.
	raw, err := os.ReadFile("../../../contracts/design/tokens.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range regexp.MustCompile(`(?m)^  ([a-z]+):\n    name:`).FindAllStringSubmatch(string(raw), -1) {
		ids = append(ids, m[1])
	}
	if strings.Join(ids, ",") != strings.Join(Themes, ",") {
		t.Fatalf("themes drifted from contracts/design/tokens.yaml: %v vs %v", ids, Themes)
	}
}
