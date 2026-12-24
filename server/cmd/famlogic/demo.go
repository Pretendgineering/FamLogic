package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/board"
	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/chores"
	"github.com/pretendgineering/famlogic/server/internal/feed"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/ledger"
	"github.com/pretendgineering/famlogic/server/internal/maintenance"
	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/profiles"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/thereabouts"
	"github.com/pretendgineering/famlogic/server/internal/tools"
	"github.com/pretendgineering/famlogic/server/internal/trips"
)

// Demo mode (spec 12.11, IDEA-344): a made-up family on a throwaway server.
// It never touches a real install, because it only wipes a folder that carries
// its own marker (or is empty), and it sends nothing out.

const demoMarker = ".famlogic-demo"

// DemoPassword is the made-up password every demo person signs in with. It
// protects nothing real, so it is written down in docs/Install.md.
const DemoPassword = "demo-password-cedar"

// demoReset wipes the demo data and key folders so every start begins at the
// baseline. It refuses any folder that has files in it but no demo marker, so
// turning demo mode on by mistake can never erase a real install.
func demoReset(dirs ...string) error {
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			if _, err := os.Stat(filepath.Join(d, demoMarker)); err != nil {
				return fmt.Errorf("%s has files in it and is not a demo folder (it has no %s marker), so demo mode will not wipe it. Use empty folders for the demo", d, demoMarker)
			}
		}
		for _, e := range entries {
			if err := os.RemoveAll(filepath.Join(d, e.Name())); err != nil {
				return err
			}
		}
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(d, demoMarker), []byte("This folder belongs to FamLogic demo mode. It is wiped at every start.\n"), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// seedDemo makes the Cedar demo family: one adult, a teenager, a child and a
// grandparent, with a few shared tasks. Everyone is made up.
// demoFamily is who the first seed made, for the second seed that needs services built later.
type demoFamily struct {
	Account, Group string
	Member         map[string]string
	Accounts       map[string]string // each person's account id
}

func seedDemo(ctx context.Context, ids *identity.Service, db groups.DBTX, pol *policy.Service, taskSvc *tasks.Service, cal *calendar.Service, now func() time.Time) (*demoFamily, error) {
	fam, err := seedDemoCore(ctx, ids, db, pol, taskSvc, cal, now)
	return fam, err
}

func seedDemoCore(ctx context.Context, ids *identity.Service, db groups.DBTX, pol *policy.Service, taskSvc *tasks.Service, cal *calendar.Service, now func() time.Time) (*demoFamily, error) {
	boot, err := ids.Bootstrap(ctx, identity.BootstrapInput{Username: "Jules", Password: DemoPassword, GroupName: "Cedar (demo)", DeviceName: "Demo", DeviceKind: "web"})
	if err != nil {
		return nil, err
	}
	people := []struct{ name, preset string }{{"Sam", "teenager"}, {"Robin", "younger_child"}, {"Pat", "grandparent"}}
	member := map[string]string{"Jules": boot.Membership.ID}
	accounts := map[string]string{"Jules": boot.Account.ID}
	for _, p := range people {
		acc, err := ids.CreateAccount(ctx, p.name, DemoPassword)
		if err != nil {
			return nil, err
		}
		m, err := groups.AddMembership(ctx, db, boot.Group.ID, acc.ID, p.name, false, now())
		if err != nil {
			return nil, err
		}
		if err := pol.SetPreset(ctx, boot.Account.ID, boot.Group.ID, m.ID, p.preset); err != nil {
			return nil, err
		}
		member[p.name] = m.ID
		accounts[p.name] = acc.ID
	}
	actor := tasks.Actor{AccountID: boot.Account.ID, GroupID: boot.Group.ID}
	day := func(n int) string { return now().UTC().Add(time.Duration(n) * 24 * time.Hour).Format(time.RFC3339) }
	for i, t := range []struct {
		title, who string
		due        int
	}{
		{"Put the recycling out", "Sam", 1},
		{"Feed the fish", "Robin", 0},
		{"Water the tomato plants", "Pat", 2},
		{"Plan the weekend picnic", "Jules", 3},
		{"Return the library books", "Sam", 4},
		{"Book the dentist", "Jules", 6},
		{"Call Grandma Pat about Sunday", "Jules", 1},
	} {
		if _, err := taskSvc.Create(ctx, actor, tasks.CreateInput{Title: t.title, Due: day(t.due), Assignees: []string{member[t.who]}, ChangeID: fmt.Sprintf("demo-seed-%d", i)}); err != nil {
			return nil, fmt.Errorf("demo task %q: %w", t.title, err)
		}
	}
	// A shared family calendar with a few events, so the calendar is not empty on first look.
	everyone := policy.Audience{Kind: policy.AudienceEveryone}
	c, err := cal.CreateCalendar(ctx, actor, calendar.CalendarInput{Name: "Family", Color: calendar.Palette[0], Audience: &everyone, ChangeID: "demo-cal"})
	if err != nil {
		return nil, fmt.Errorf("demo calendar: %w", err)
	}
	at := func(days, hour int) string {
		n := now()
		return time.Date(n.Year(), n.Month(), n.Day()+days, hour, 0, 0, 0, time.UTC).Format("2006-01-02T15:04:05")
	}
	for i, e := range []struct {
		title, rule string
		days, hour  int
	}{
		{"Picnic in the park", "", 3, 11},
		{"Soccer practice", "FREQ=WEEKLY", 1, 16},
		{"Pat's visit", "", 5, 14},
		{"Dentist: Robin", "", 2, 9},
		{"Family movie night", "FREQ=WEEKLY", 2, 19},
		{"Book club", "", 8, 18},
		{"Sam's school concert", "", 10, 17},
	} {
		if _, err := cal.CreateEvent(ctx, actor, calendar.EventInput{CalendarID: c.ID, Title: e.title, Start: at(e.days, e.hour), End: at(e.days, e.hour+2), Zone: "UTC", Rule: e.rule, Audience: &everyone, ChangeID: fmt.Sprintf("demo-event-%d", i)}); err != nil {
			return nil, fmt.Errorf("demo event %q: %w", e.title, err)
		}
	}
	return &demoFamily{Account: boot.Account.ID, Group: boot.Group.ID, Member: member, Accounts: accounts}, nil
}

// seedDemoMore fills the rest of the demo family's week once the other services
// exist: chores, a shopping list, meals, a few posts and a notice. A step that
// fails is skipped, because the demo is only for looking around.
func seedDemoMore(ctx context.Context, fam *demoFamily, taskSvc *tasks.Service, mealSvc *meals.Service, feedSvc *feed.Service, boardSvc *board.Service, choreSvc *chores.Service, profileSvc *profiles.Service, placeSvc *places.Service, locSvc *thereabouts.Service, now func() time.Time) error {
	actor := tasks.Actor{AccountID: fam.Account, GroupID: fam.Group}
	rec := records.Actor{AccountID: fam.Account, GroupID: fam.Group}
	day := func(n int) string { return now().UTC().Add(time.Duration(n) * 24 * time.Hour).Format(time.RFC3339) }
	skip := func(what string, err error) {
		if err != nil {
			fmt.Fprintf(os.Stderr, "demo: skipped %s: %s\n", what, err)
		}
	}
	everyone := policy.Audience{Kind: policy.AudienceEveryone}
	start := now().UTC().Add(24 * time.Hour).Format("2006-01-02T15:04:00") // tomorrow carries on; today's turn is made below
	for i, c := range []struct {
		title, who, rule string
		due              int
	}{
		{"Take out the trash", "Sam", "FREQ=WEEKLY", 1},
		{"Do the dishes", "Jules", "FREQ=DAILY", 0},
		{"Feed the fish", "Robin", "FREQ=DAILY", 0},
		{"Set the table", "Robin", "FREQ=DAILY", 0},
		{"Water the plants", "Pat", "FREQ=WEEKLY", 2},
	} {
		t, err := taskSvc.Create(ctx, actor, tasks.CreateInput{Title: c.title, Due: day(c.due), Assignees: []string{fam.Member[c.who]}, Recurrence: &tasks.Recurrence{Rule: c.rule}, Audience: &everyone, ChangeID: fmt.Sprintf("demo-chore-%d", i)})
		skip("chore "+c.title, err)
		if err != nil {
			continue
		}
		_, err = choreSvc.Configure(ctx, rec, t.ID, chores.Settings{Mode: chores.ModeFixed, Members: []string{fam.Member[c.who]}, Zone: "UTC", Start: start, Rule: c.rule})
		skip("chore settings "+c.title, err)
		if err == nil {
			skip("chore turn "+c.title, choreSvc.MakeNow(ctx, fam.Group, t.ID, now().UTC().Add(-time.Hour)))
		}
	}
	for i, p := range []struct{ who, emoji, color string }{{"Jules", "\U0001F9D1", "#6f5aa8"}, {"Sam", "\U0001F3B8", "#2a7f62"}, {"Robin", "\U0001F98B", "#c2410c"}, {"Pat", "\U0001F33F", "#1d6fa5"}} {
		_, err := profileSvc.Create(ctx, rec, profiles.CreateInput{CardInput: profiles.CardInput{Name: p.who, Emoji: p.emoji, Color: p.color}, Member: fam.Member[p.who], ChangeID: fmt.Sprintf("demo-profile-%d", i)})
		skip("profile "+p.who, err)
	}
	// Made-up places on a made-up map, and three people sharing where they are with Jules.
	home := places.Point{Lat: 40.0, Lng: -100.0}
	school := places.Point{Lat: 40.012, Lng: -99.985}
	for _, pl := range []struct {
		name, icon string
		at         places.Point
	}{{"Home", "\U0001F3E0", home}, {"School", "\U0001F3EB", school}} {
		_, err := placeSvc.Create(ctx, rec, places.Input{Name: pl.name, Icon: pl.icon, Shape: "circle", Centre: pl.at, RadiusM: 150, Shared: true})
		skip("place "+pl.name, err)
	}
	for _, w := range []struct {
		who string
		at  places.Point
	}{{"Sam", school}, {"Robin", home}, {"Pat", places.Point{Lat: 40.004, Lng: -99.996}}} {
		a := records.Actor{AccountID: fam.Accounts[w.who], GroupID: fam.Group}
		_, err := locSvc.SetSettings(ctx, a, thereabouts.Settings{Enabled: true, Audience: thereabouts.Everyone, Precision: thereabouts.Exact, Mode: thereabouts.Indefinite})
		skip("sharing "+w.who, err)
		_, err = locSvc.Report(ctx, a, thereabouts.Position{Lat: w.at.Lat, Lng: w.at.Lng, AccuracyM: 20})
		skip("position "+w.who, err)
	}
	for i, l := range []struct {
		title string
		items []string
	}{
		{"Shopping", []string{"Milk", "Eggs", "Bread", "Apples", "Pasta", "Tomatoes"}},
		{"Picnic packing", []string{"Blanket", "Sandwiches", "Lemonade", "Frisbee"}},
	} {
		_, err := taskSvc.Create(ctx, actor, tasks.CreateInput{Title: l.title, Items: l.items, Audience: &everyone, ChangeID: fmt.Sprintf("demo-list-%d", i)})
		skip("list "+l.title, err)
	}
	today := now().UTC()
	for i, m := range []struct {
		days        int
		slot, title string
	}{{0, "Dinner", "Pasta night"}, {1, "Dinner", "Tacos"}, {2, "Dinner", "Soup and bread"}, {0, "Lunch", "Sandwiches"}} {
		_, err := mealSvc.Plan(ctx, rec, meals.Input{Day: today.AddDate(0, 0, m.days).Format("2006-01-02"), Slot: m.slot, Title: m.title, Servings: 4})
		skip(fmt.Sprintf("meal %d", i), err)
	}
	for i, t := range []string{"Picnic on Sunday if the weather holds. Bring something to share.", "Robin lost a tooth today!", "Pat is visiting on Tuesday. Dinner at six."} {
		_, err := feedSvc.CreatePost(ctx, rec, feed.PostInput{Text: t, ChangeID: fmt.Sprintf("demo-post-%d", i)})
		skip("post", err)
	}
	if b, err := boardSvc.CreateBoard(ctx, rec, board.BoardInput{Name: "Family", Audience: &everyone, ChangeID: "demo-board"}); err != nil {
		skip("board", err)
	} else {
		_, err := boardSvc.CreateNotice(ctx, rec, board.NoticeInput{BoardID: b.ID, Title: "Trash goes out Thursday night", Text: "Bins to the curb before bed.", Pinned: true, ChangeID: "demo-notice"})
		skip("notice", err)
	}
	return nil
}

// seedDemoLife gives the demo family a house, two vehicles and an appliance to look after, a
// summer trip, and a few family bills, so Maintenance, Trips and Budget are not empty. A step that
// fails is skipped, as in seedDemoMore.
func seedDemoLife(ctx context.Context, fam *demoFamily, maint *maintenance.Service, tripSvc *trips.Service, ledgerSvc *ledger.Service, toolSvc *tools.Service, now func() time.Time) {
	rec := records.Actor{AccountID: fam.Account, GroupID: fam.Group}
	skip := func(what string, err error) {
		if err != nil {
			fmt.Fprintf(os.Stderr, "demo: skipped %s: %s\n", what, err)
		}
	}
	date := func(n int) string { return now().UTC().AddDate(0, 0, n).Format("2006-01-02") }
	assetIDs := map[string]string{}
	for i, a := range []struct {
		kind, name, where string
		jobs              []struct {
			title string
			days  int
			state string
			cents int64
		}
	}{
		{"home", "Cedar Street house", "Home", []struct {
			title string
			days  int
			state string
			cents int64
		}{{"Clean the gutters", -40, maintenance.StateDone, 12000}}},
		{"vehicle", "Family minivan", "Garage", []struct {
			title string
			days  int
			state string
			cents int64
		}{{"Tyre rotation", -60, maintenance.StateDone, 4500}}},
		{"vehicle", "Pat's bicycle", "Shed", nil},
		{"appliance", "Dishwasher", "Kitchen", nil},
	} {
		as, err := maint.CreateAsset(ctx, rec, maintenance.AssetInput{Kind: a.kind, Name: a.name, Location: a.where, ChangeID: fmt.Sprintf("demo-asset-%d", i)})
		skip("asset "+a.name, err)
		if err != nil {
			continue
		}
		assetIDs[a.name] = as.ID
		for j, w := range a.jobs {
			in := maintenance.ServiceInput{Asset: as.ID, Title: w.title, On: date(w.days), State: w.state, ChangeID: fmt.Sprintf("demo-service-%d-%d", i, j)}
			if w.cents > 0 {
				in.Cost = &maintenance.CostInput{Cents: w.cents, Currency: "USD", Kind: maintenance.CostActual}
			}
			_, err := maint.LogService(ctx, rec, in)
			skip("service "+w.title, err)
		}
	}
	// Repeating upkeep: the last time it was done and how often, so the Coming up list has jobs soon due.
	for i, r := range []struct {
		asset, title   string
		every, doneAgo int
	}{{"Cedar Street house", "Replace furnace filter", 90, 80}, {"Cedar Street house", "Test smoke alarms", 180, 160}, {"Family minivan", "Oil change", 180, 170}, {"Dishwasher", "Clean the filter", 30, 24}} {
		id := assetIDs[r.asset]
		if id == "" {
			continue
		}
		rule, err := maint.SetRule(ctx, rec, maintenance.RuleInput{Asset: id, Title: r.title, EveryDays: r.every, LeadDays: 14, ChangeID: fmt.Sprintf("demo-rule-%d", i)})
		skip("rule "+r.title, err)
		if err != nil {
			continue
		}
		_, err = maint.LogService(ctx, rec, maintenance.ServiceInput{Asset: id, Rule: rule.ID, Title: r.title, On: date(-r.doneAgo), State: maintenance.StateDone, ChangeID: fmt.Sprintf("demo-last-%d", i)})
		skip("last "+r.title, err)
	}
	_, err := tripSvc.Create(ctx, rec, trips.TripInput{Name: "Lake weekend", Destination: "Cedar Lake", Start: date(30), End: date(33), Travelers: []string{fam.Member["Jules"], fam.Member["Sam"], fam.Member["Robin"], fam.Member["Pat"]}, Notes: "Cabin by the water. Bring bikes and board games.", ChangeID: "demo-trip-1"})
	skip("trip", err)
	_, err = tripSvc.Create(ctx, rec, trips.TripInput{Name: "Grandma's birthday", Destination: "Lakeside", Start: date(75), End: date(77), Travelers: []string{fam.Member["Jules"], fam.Member["Robin"]}, ChangeID: "demo-trip-2"})
	skip("second trip", err)
	skip("budget on", toolSvc.SetEnabled(ctx, rec, ledger.Tool, true))
	acc, err := ledgerSvc.CreateAccount(ctx, rec, ledger.AccountInput{Name: "Family checking", Kind: "checking", Currency: "USD", Opening: 340000, ChangeID: "demo-account"})
	skip("account", err)
	if err != nil {
		return
	}
	for i, b := range []struct {
		name, payee string
		cents       int64
		day         int
	}{{"Rent", "Cedar Street landlord", 145000, 3}, {"Electricity", "City Power", 11800, 8}, {"Internet", "FibreNet", 6500, 12}, {"Water", "City Water", 4200, 18}} {
		_, err := ledgerSvc.CreateBill(ctx, rec, ledger.BillInput{Name: b.name, Payee: b.payee, Currency: "USD", AccountID: acc.ID, Amount: b.cents, Start: date(b.day), Rule: "FREQ=MONTHLY", ChangeID: fmt.Sprintf("demo-bill-%d", i)})
		skip("bill "+b.name, err)
	}
}
