package maintenance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

func fl(v float64) *float64 { return &v }

type taskLog struct{ keys map[string]string }

func (l *taskLog) MakeTask(_ context.Context, _, as, title, _, _ string, _ []string, changeID string) error {
	if l.keys == nil {
		l.keys = map[string]string{}
	}
	l.keys[changeID] = title + " as " + as
	return nil
}

// QA-MAINT and QA-VEH: a car by distance, a generator by hours, one meter
// history, a decrease that is a baseline and never negative use.
func TestMetersRulesAndDue(t *testing.T) {
	f, ctx := newFx(t)
	car, err := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "vehicle", Name: "Cedar wagon", Meters: []Meter{{Name: "Odometer", Unit: "km"}}, ChangeID: "a1"})
	if err != nil {
		t.Fatal(err)
	}
	gen, err := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "appliance", Name: "Generator", Meters: []Meter{{Name: "Engine hours", Unit: "h"}}, ChangeID: "a2"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.CreateAsset(ctx, f.casey, AssetInput{Kind: "other", Name: "Bike", ChangeID: "a3"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("child creates: %v", err)
	}
	oil, err := f.t.SetRule(ctx, f.robin, RuleInput{Asset: car.ID, Title: "Oil change", EveryMeter: 10000, Meter: car.Meters[0].ID, EveryDays: 365, ChangeID: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	hrs, err := f.t.SetRule(ctx, f.robin, RuleInput{Asset: gen.ID, Title: "Change generator oil", EveryMeter: 100, Meter: gen.Meters[0].ID, ChangeID: "r2"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.SetRule(ctx, f.robin, RuleInput{Asset: car.ID, Title: "x", ChangeID: "r3"}); !errors.Is(err, ErrBad) {
		t.Fatalf("rule with no interval: %v", err)
	}
	// Service the car at 50,000 km, then drive to 59,600: inside the lead time.
	if _, err := f.t.LogService(ctx, f.robin, ServiceInput{Asset: car.ID, Rule: oil.ID, Title: "Oil change", Meter: car.Meters[0].ID, Reading: fl(50000), ChangeID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.AddReading(ctx, f.robin, ReadingInput{Asset: car.ID, Meter: car.Meters[0].ID, Value: 59600, ChangeID: "m1"}); err != nil {
		t.Fatal(err)
	}
	d, _ := f.t.DueFor(ctx, f.robin, car.ID)
	if len(d) != 1 || d[0].DueAtTotal != 60000 || d[0].Remaining != 400 || !d[0].Soon || d[0].Overdue {
		t.Fatalf("due = %+v", d)
	}
	// A lower reading is refused; as a baseline it adds no distance.
	if _, err := f.t.AddReading(ctx, f.robin, ReadingInput{Asset: car.ID, Meter: car.Meters[0].ID, Value: 100, ChangeID: "m2"}); !errors.Is(err, ErrBad) {
		t.Fatalf("decrease: %v", err)
	}
	if _, err := f.t.AddReading(ctx, f.robin, ReadingInput{Asset: car.ID, Meter: car.Meters[0].ID, Value: 100, Baseline: true, ChangeID: "m3"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.AddReading(ctx, f.robin, ReadingInput{Asset: car.ID, Meter: car.Meters[0].ID, Value: 500, ChangeID: "m4"}); err != nil {
		t.Fatal(err)
	}
	d, _ = f.t.DueFor(ctx, f.robin, car.ID)
	if d[0].Remaining != 0 || !d[0].Soon || d[0].Overdue { // 59,600 + 400 driven = 60,000 used, due exactly now
		t.Fatalf("after baseline: %+v", d[0])
	}
	// The generator counts hours only: no distance is ever calculated for it.
	if _, err := f.t.AddReading(ctx, f.robin, ReadingInput{Asset: gen.ID, Meter: car.Meters[0].ID, Value: 5, ChangeID: "m5"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a car meter on a generator: %v", err)
	}
	if _, err := f.t.AddReading(ctx, f.robin, ReadingInput{Asset: gen.ID, Meter: gen.Meters[0].ID, Value: 40, ChangeID: "m6"}); err != nil {
		t.Fatal(err)
	}
	d, _ = f.t.DueFor(ctx, f.robin, gen.ID)
	if len(d) != 1 || d[0].Rule.ID != hrs.ID || d[0].Remaining != 100 || d[0].Soon {
		t.Fatalf("generator due = %+v", d)
	}
}

// Reminders: one task per rule and due occurrence, however often they run, and
// switching a rule off stops new ones without touching history.
func TestRemindersAreKeyedAndRuleOffStopsThem(t *testing.T) {
	f, ctx := newFx(t)
	home, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "home", Name: "Cedar house", ChangeID: "a1"})
	rule, err := f.t.SetRule(ctx, f.robin, RuleInput{Asset: home.ID, Title: "Replace furnace filter", EveryDays: 90, LeadDays: 7, ChangeID: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	tl := &taskLog{}
	if n, _ := f.t.SweepGroup(ctx, f.group, tl); n != 0 {
		t.Fatalf("reminded too early: %d", n)
	}
	*f.now = f.now.AddDate(0, 0, 85)
	for i := 0; i < 3; i++ {
		if _, err := f.t.SweepGroup(ctx, f.group, tl); err != nil {
			t.Fatal(err)
		}
	}
	if len(tl.keys) != 1 {
		t.Fatalf("keys = %v", tl.keys)
	}
	for _, v := range tl.keys {
		if v != "Replace furnace filter: Cedar house as "+f.robinMem {
			t.Fatalf("task made as the wrong person: %q", v)
		}
	}
	// Servicing moves the next due date; the old key is never reused.
	if _, err := f.t.LogService(ctx, f.robin, ServiceInput{Asset: home.ID, Rule: rule.ID, Title: "Filter replaced", ChangeID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.t.SweepGroup(ctx, f.group, tl); n != 0 || len(tl.keys) != 1 {
		t.Fatalf("after service: %d %v", n, tl.keys)
	}
	*f.now = f.now.AddDate(0, 0, 90)
	f.t.SweepGroup(ctx, f.group, tl)
	if len(tl.keys) != 2 {
		t.Fatalf("second round: %v", tl.keys)
	}
	cur, _ := f.rs.Get(ctx, f.robin, rule.ID)
	if _, err := f.t.EnableRule(ctx, f.robin, rule.ID, cur.Revision, false, "e1"); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.AddDate(0, 0, 400)
	f.t.SweepGroup(ctx, f.group, tl)
	if len(tl.keys) != 2 {
		t.Fatalf("a rule that is off still reminded: %v", tl.keys)
	}
	if h, _ := f.t.History(ctx, f.robin, home.ID); len(h) != 1 {
		t.Fatalf("history = %v", h)
	}
}

// QA-MAINT: costs are their own permission. Without it the service history stays
// and no amount survives in history or totals.
func TestCostsFollowTheirOwnPermission(t *testing.T) {
	f, ctx := newFx(t)
	car, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "vehicle", Name: "Wagon", ChangeID: "a1"})
	if _, err := f.t.LogService(ctx, f.robin, ServiceInput{Asset: car.ID, Title: "New tyres", Cost: &CostInput{Cents: 62000, Currency: "USD", Kind: CostActual}, ChangeID: "s1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.LogService(ctx, f.robin, ServiceInput{Asset: car.ID, Title: "Quote for brakes", State: StatePlanned, Cost: &CostInput{Cents: 40000, Currency: "USD", Kind: CostEstimate}, ChangeID: "s2"}); err != nil {
		t.Fatal(err)
	}
	sp, _ := f.t.Spend(ctx, f.robin, car.ID)
	if !sp.Visible || sp.ByCurrency["USD"] != 62000 {
		t.Fatalf("spend = %+v (an estimate must not count)", sp)
	}
	// A teenager sees the history, never an amount, in lists or totals.
	h, err := f.t.History(ctx, f.mo, car.ID)
	if err != nil || len(h) != 2 {
		t.Fatalf("teen history = %v %v", h, err)
	}
	for _, e := range h {
		if e.Cost != nil {
			t.Fatalf("a cost leaked: %+v", e)
		}
	}
	if sp, _ := f.t.Spend(ctx, f.mo, car.ID); sp.Visible || len(sp.ByCurrency) != 0 {
		t.Fatalf("teen spend = %+v", sp)
	}
	// Recording a cost without the permission is refused, not dropped.
	if _, err := f.t.LogService(ctx, f.mo, ServiceInput{Asset: car.ID, Title: "x", Cost: &CostInput{Cents: 1, Currency: "USD", Kind: CostActual}, ChangeID: "s3"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("teen cost: %v", err)
	}
	// Taking cost access from an adult hides the amounts while history stays.
	if err := f.p.SetOverride(ctx, "acc_jules", f.group, f.robinMem, CostsFamily, "view", "deny"); err != nil {
		t.Fatal(err)
	}
	h, _ = f.t.History(ctx, f.robin, car.ID)
	if len(h) != 2 || h[0].Cost != nil || h[1].Cost != nil {
		t.Fatalf("after removing cost access: %+v", h)
	}
}

// QA-ASSET: renaming and moving never break history; archiving keeps it.
func TestRenameMoveAndArchiveKeepHistory(t *testing.T) {
	f, ctx := newFx(t)
	room, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "home", Name: "Cedar house", ChangeID: "a1"})
	fridge, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "appliance", Name: "Fridge", Location: "Kitchen", ChangeID: "a2"})
	f.t.LogService(ctx, f.robin, ServiceInput{Asset: fridge.ID, Title: "Coils cleaned", ChangeID: "s1"})
	n, loc, par := "Garage fridge", "Garage", room.ID
	got, err := f.t.EditAsset(ctx, f.robin, fridge.ID, 1, AssetEdit{Name: &n, Location: &loc, Parent: &par}, "e1")
	if err != nil || got.Name != "Garage fridge" || got.Parent != room.ID {
		t.Fatalf("edit: %+v %v", got, err)
	}
	self := fridge.ID
	if _, err := f.t.EditAsset(ctx, f.robin, fridge.ID, got.Revision, AssetEdit{Parent: &self}, "e2"); !errors.Is(err, ErrBad) {
		t.Fatalf("parent is itself: %v", err)
	}
	yes := true
	if _, err := f.t.EditAsset(ctx, f.robin, fridge.ID, got.Revision, AssetEdit{Archived: &yes}, "e3"); err != nil {
		t.Fatal(err)
	}
	if h, _ := f.t.History(ctx, f.robin, fridge.ID); len(h) != 1 || h[0].Title != "Coils cleaned" {
		t.Fatalf("history after rename and archive = %v", h)
	}
	_ = time.Now
}

// The daily sweep makes a real task for the person it is assigned to, once.
func TestSweepMakesOneRealTask(t *testing.T) {
	f, ctx := newFx(t)
	home, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "home", Name: "Cedar house", ChangeID: "a1"})
	if _, err := f.t.SetRule(ctx, f.robin, RuleInput{Asset: home.ID, Title: "Clean gutters", EveryDays: 30, LeadDays: 7, Assignees: []string{f.moMem}, ChangeID: "r1"}); err != nil {
		t.Fatal(err)
	}
	ts := &tasks.Service{DB: f.t.Records.DB, Records: f.rs, Allow: f.t.Allow, Now: func() time.Time { return *f.now }}
	tc := TaskCreator{DB: f.t.Records.DB, Tasks: ts}
	*f.now = f.now.AddDate(0, 0, 27)
	for i := 0; i < 2; i++ {
		if n, err := f.t.SweepGroup(ctx, f.group, tc); err != nil || n != 1 {
			t.Fatalf("sweep %d: %d %v", i, n, err)
		}
	}
	list, err := ts.List(ctx, f.mo, "tasks")
	if err != nil || len(list) != 1 || list[0].Title != "Clean gutters: Cedar house" {
		t.Fatalf("Mo's tasks = %+v %v", list, err)
	}
}

// QA-HOUSE: ticking the same feature again never makes a second series;
// unticking stops new reminders and leaves a hand-made rule and history alone.
func TestHomeFeaturesPlanOnceAndUntickKeepsHistory(t *testing.T) {
	f, ctx := newFx(t)
	home, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "home", Name: "Cedar house", ChangeID: "a1"})
	car, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "vehicle", Name: "Wagon", ChangeID: "a2"})
	if err := f.t.SetHomeFeature(ctx, f.robin, car.ID, "furnace", true, "h0"); !errors.Is(err, ErrBad) {
		t.Fatalf("home care on a car: %v", err)
	}
	if err := f.t.SetHomeFeature(ctx, f.robin, home.ID, "nonsense", true, "h0"); !errors.Is(err, ErrBad) {
		t.Fatalf("unknown feature: %v", err)
	}
	mine, _ := f.t.SetRule(ctx, f.robin, RuleInput{Asset: home.ID, Title: "Check the shed roof", EveryDays: 180, ChangeID: "r1"})
	for i := 0; i < 3; i++ {
		if err := f.t.SetHomeFeature(ctx, f.robin, home.ID, "furnace", true, "h"+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	rules, _ := f.t.rows(ctx, f.robin, typeRule)
	if len(rules) != 3 { // two furnace jobs and the hand-made rule
		t.Fatalf("rules after ticking three times = %d", len(rules))
	}
	st, _ := f.t.HomeFeatures(ctx, f.robin, home.ID)
	for _, x := range st {
		if x.On != (x.ID == "furnace") {
			t.Fatalf("ticked state wrong: %+v", x)
		}
	}
	// A done service is history; unticking must not touch it or the other rule.
	d, _ := f.t.DueFor(ctx, f.robin, home.ID)
	var filter Rule
	for _, x := range d {
		if x.Rule.Title == "Replace furnace filter" {
			filter = x.Rule
		}
	}
	f.t.LogService(ctx, f.robin, ServiceInput{Asset: home.ID, Rule: filter.ID, Title: "Filter replaced", ChangeID: "s1"})
	if err := f.t.SetHomeFeature(ctx, f.robin, home.ID, "furnace", false, "hz"); err != nil {
		t.Fatal(err)
	}
	d, _ = f.t.DueFor(ctx, f.robin, home.ID)
	if len(d) != 1 || d[0].Rule.ID != mine.ID {
		t.Fatalf("after unticking: %+v", d)
	}
	if h, _ := f.t.History(ctx, f.robin, home.ID); len(h) != 1 {
		t.Fatalf("history lost: %v", h)
	}
	// Ticking again brings back the same rules.
	if err := f.t.SetHomeFeature(ctx, f.robin, home.ID, "furnace", true, "hy"); err != nil {
		t.Fatal(err)
	}
	if rules, _ = f.t.rows(ctx, f.robin, typeRule); len(rules) != 3 {
		t.Fatalf("a second series appeared: %d", len(rules))
	}
}

// QA-VEH (IDEA-203): insurance with a renewal reminder, and renewing keeps the old date.
func TestRenewalsRemindOnceAndKeepHistory(t *testing.T) {
	f, ctx := newFx(t)
	car, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "vehicle", Name: "Wagon", ChangeID: "a1"})
	if _, err := f.t.AddRenewal(ctx, f.robin, RenewalInput{Asset: car.ID, Kind: "insurance", Title: "Car insurance", Expires: "not a date", ChangeID: "n0"}); !errors.Is(err, ErrBad) {
		t.Fatalf("bad date: %v", err)
	}
	if _, err := f.t.AddRenewal(ctx, f.casey, RenewalInput{Asset: car.ID, Kind: "insurance", Title: "x", Expires: "2027-01-31", ChangeID: "n1"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("child adds: %v", err)
	}
	rn, err := f.t.AddRenewal(ctx, f.robin, RenewalInput{Asset: car.ID, Kind: "insurance", Title: "Car insurance", Expires: "2027-01-31", Responsible: f.moMem, ChangeID: "n2"})
	if err != nil {
		t.Fatal(err)
	}
	tl := &taskLog{}
	f.t.SweepGroup(ctx, f.group, tl)
	if len(tl.keys) != 0 {
		t.Fatalf("reminded 42 days ahead: %v", tl.keys)
	}
	*f.now = f.now.AddDate(0, 0, 20) // 2027-01-09: 22 days out, inside 30
	f.t.SweepGroup(ctx, f.group, tl)
	f.t.SweepGroup(ctx, f.group, tl)
	if len(tl.keys) != 1 {
		t.Fatalf("keys = %v", tl.keys)
	}
	if _, err := f.t.Renew(ctx, f.robin, rn.ID, 1, "2027-01-15", "n3"); !errors.Is(err, ErrBad) {
		t.Fatalf("earlier expiry: %v", err)
	}
	got, err := f.t.Renew(ctx, f.robin, rn.ID, 1, "2028-01-31", "n4")
	if err != nil || got.Expires != "2028-01-31" || len(got.History) != 1 || got.History[0] != "2027-01-31" {
		t.Fatalf("renew: %+v %v", got, err)
	}
	f.t.SweepGroup(ctx, f.group, tl)
	if len(tl.keys) != 1 {
		t.Fatalf("reminded again after renewing: %v", tl.keys)
	}
}

type fakeFiles struct{ attached map[string]string }

func (f *fakeFiles) Attach(_ context.Context, _ records.Actor, blobID, recordID string) error {
	if blobID == "bad" {
		return errors.New("not yours")
	}
	f.attached[blobID] = recordID
	return nil
}

// QA-MAINT (IDEA-201): one manual serves two assets, is found by tag, and a
// receipt is hidden from anyone without the cost permission.
func TestDocumentsLinkSearchAndReceiptsFollowCosts(t *testing.T) {
	f, ctx := newFx(t)
	files := &fakeFiles{attached: map[string]string{}}
	f.t.Files = files
	a1, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "appliance", Name: "Washer", ChangeID: "a1"})
	a2, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "appliance", Name: "Dryer", ChangeID: "a2"})
	man, err := f.t.AddDocument(ctx, f.robin, DocumentInput{Assets: []string{a1.ID}, Title: "Washer manual", Category: "manual", Tags: []string{"Laundry", " "}, BlobID: "blob1", ChangeID: "d1"})
	if err != nil || files.attached["blob1"] != man.ID {
		t.Fatalf("manual: %+v %v %v", man, err, files.attached)
	}
	if _, err := f.t.AddDocument(ctx, f.robin, DocumentInput{Assets: []string{a1.ID}, Title: "x", BlobID: "bad", ChangeID: "d2"}); !errors.Is(err, ErrBad) {
		t.Fatalf("bad file: %v", err)
	}
	if _, err := f.t.AddDocument(ctx, f.robin, DocumentInput{Assets: []string{a1.ID}, Title: "both", URL: "https://x.example", BlobID: "b", ChangeID: "d3"}); !errors.Is(err, ErrBad) {
		t.Fatalf("file and link: %v", err)
	}
	if _, err := f.t.AddDocument(ctx, f.robin, DocumentInput{Assets: []string{a1.ID}, Title: "js", URL: "javascript:alert(1)", ChangeID: "d4"}); !errors.Is(err, ErrBad) {
		t.Fatalf("script link: %v", err)
	}
	if _, err := f.t.LinkDocument(ctx, f.robin, man.ID, a2.ID, man.Revision, "l1"); err != nil {
		t.Fatal(err)
	}
	if again, err := f.t.LinkDocument(ctx, f.robin, man.ID, a2.ID, man.Revision+1, "l2"); err != nil || len(again.Assets) != 2 {
		t.Fatalf("link twice: %+v %v", again, err)
	}
	for _, id := range []string{a1.ID, a2.ID} {
		if ds, _ := f.t.Documents(ctx, f.robin, id, "laundry"); len(ds) != 1 || ds[0].ID != man.ID {
			t.Fatalf("asset %s search by tag: %+v", id, ds)
		}
	}
	rc, err := f.t.AddDocument(ctx, f.robin, DocumentInput{Assets: []string{a1.ID}, Title: "Washer receipt", Category: "receipt", URL: "https://shop.example/r/1", ChangeID: "d5"})
	if err != nil || !rc.Receipt {
		t.Fatalf("receipt: %+v %v", rc, err)
	}
	if ds, _ := f.t.Documents(ctx, f.robin, a1.ID, ""); len(ds) != 2 {
		t.Fatalf("adult sees %d documents", len(ds))
	}
	ds, err := f.t.Documents(ctx, f.mo, a1.ID, "")
	if err != nil || len(ds) != 1 || ds[0].Receipt {
		t.Fatalf("teen sees %+v %v", ds, err)
	}
	// Removing: the adult may, the teen may not; it leaves the list.
	if err := f.t.RemoveDocument(ctx, f.mo, man.ID); err == nil {
		t.Fatal("a teen removed a document")
	}
	if err := f.t.RemoveDocument(ctx, f.robin, man.ID); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if ds, _ := f.t.Documents(ctx, f.robin, a1.ID, ""); len(ds) != 1 {
		t.Fatalf("after removing: %d documents", len(ds))
	}
	if err := f.t.RemoveDocument(ctx, f.robin, a1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removing an asset as a document: %v", err)
	}
}

// QA-VEH (IDEA-203): the card is sealed, a teen sees it but cannot change it, a
// younger child sees nothing, lines are on neither card nor sheet until chosen,
// and the card cannot be made for a non-vehicle.
func TestVehicleCardIsSeparateSealedAndChosenFieldByField(t *testing.T) {
	f, ctx := newFx(t)
	car, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "vehicle", Name: "Wagon", ChangeID: "v1"})
	home, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "home", Name: "House", ChangeID: "v2"})
	lines := []CardField{
		{Label: "Plate", Value: "CDR 123", OnCard: true, OnSheet: true},
		{Label: "VIN", Value: "1HGBH41JXMN109186", Sensitive: true},
		{Label: "Roadside", Value: "555 0100", OnCard: true, OnSheet: true},
		{Label: "Front tyres", Value: "36 psi", OnSheet: true},
	}
	if _, err := f.t.SaveCard(ctx, f.robin, home.ID, lines, 0, "k0"); !errors.Is(err, ErrBad) {
		t.Fatalf("card for a house: %v", err)
	}
	c, err := f.t.SaveCard(ctx, f.robin, car.ID, lines, 0, "k1")
	if err != nil || len(c.Fields) != 4 || c.Fields[0].ID != "f1" {
		t.Fatalf("save: %+v %v", c, err)
	}
	if got := c.OfflineLines(); len(got) != 2 || got[0].Label != "Plate" {
		t.Fatalf("offline lines: %+v", got)
	}
	if got := c.SheetLines(); len(got) != 3 {
		t.Fatalf("sheet lines: %+v", got)
	}
	for _, l := range append(c.OfflineLines(), c.SheetLines()...) {
		if l.Sensitive {
			t.Fatalf("a sensitive line reached a card unchosen: %+v", l)
		}
	}
	// The teen can read it but not change it; the younger child sees nothing at all.
	if tc, err := f.t.Card(ctx, f.mo, car.ID); err != nil || len(tc.Fields) != 4 {
		t.Fatalf("teen reads: %+v %v", tc, err)
	}
	if _, err := f.t.SaveCard(ctx, f.mo, car.ID, lines[:1], c.Revision, "k2"); err == nil {
		t.Fatal("a teen changed the card")
	}
	if kc, err := f.t.Card(ctx, f.casey, car.ID); err != nil || len(kc.Fields) != 0 {
		t.Fatalf("young child reads: %+v %v", kc, err)
	}
	// Replacing needs the right revision (sealing at rest is the records service's job and is tested there).
	if _, err := f.t.SaveCard(ctx, f.robin, car.ID, lines[:2], 0, "k3"); err == nil {
		t.Fatal("stale base accepted")
	}
	c2, err := f.t.SaveCard(ctx, f.robin, car.ID, lines[:2], c.Revision, "k4")
	if err != nil || len(c2.Fields) != 2 || c2.Revision != c.Revision+1 {
		t.Fatalf("replace: %+v %v", c2, err)
	}
}

// QA-FUEL (06AI): a partial fill alone gives no figure; two full fills with a
// partial between them count that partial once, in litres whatever unit it was
// entered in, and the reading joins the one meter history.
func TestFuelEconomyFullToFullWithPartialAndMixedUnits(t *testing.T) {
	f, ctx := newFx(t)
	car, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "vehicle", Name: "Wagon", Meters: []Meter{{Name: "Odometer", Unit: "km"}}, ChangeID: "fa"})
	odo := car.Meters[0].ID
	in := func(date string, reading, qty float64, unit string, full bool, id string) FillInput {
		return FillInput{Asset: car.ID, Date: date, Meter: odo, Reading: reading, Quantity: qty, Unit: unit, TotalCents: 5600, Currency: "USD", Full: full, ChangeID: id}
	}
	if _, err := f.t.LogFill(ctx, f.robin, in("2026-12-01", 10000, 20, "l", false, "p1")); err != nil {
		t.Fatal(err)
	}
	e, err := f.t.FuelEconomy(ctx, f.robin, car.ID)
	if err != nil || len(e.Intervals) != 0 || e.Note == "" {
		t.Fatalf("a partial alone: %+v %v", e, err)
	}
	for i, x := range []FillInput{in("2026-12-02", 10000, 40, "l", true, "p2"), in("2026-12-09", 10200, 10/3.785411784, "gal_us", false, "p3"), in("2026-12-16", 10500, 30, "l", true, "p4")} {
		if _, err := f.t.LogFill(ctx, f.robin, x); err != nil {
			t.Fatalf("fill %d: %v", i, err)
		}
	}
	e, _ = f.t.FuelEconomy(ctx, f.robin, car.ID)
	if len(e.Intervals) != 1 {
		t.Fatalf("intervals: %+v", e)
	}
	iv := e.Intervals[0]
	if iv.Distance != 500 || iv.Fills != 2 || iv.Litres < 39.99 || iv.Litres > 40.01 || iv.Rate < 7.99 || iv.Rate > 8.01 {
		t.Fatalf("interval: %+v", iv)
	}
	// One meter history: the odometer already holds 10500, so a lower reading is refused there.
	if _, err := f.t.AddReading(ctx, f.robin, ReadingInput{Asset: car.ID, Meter: odo, Value: 10400, ChangeID: "r1"}); !errors.Is(err, ErrBad) {
		t.Fatalf("lower reading after a fill-up: %v", err)
	}
	if _, err := f.t.LogFill(ctx, f.robin, in("2026-12-20", 10300, 20, "l", true, "p5")); !errors.Is(err, ErrBad) {
		t.Fatalf("a fill with a lower reading: %v", err)
	}
	// A teen logs a fill (the reading stays in the fuel log); a younger child cannot.
	if _, err := f.t.LogFill(ctx, f.mo, in("2026-12-21", 10600, 15, "l", false, "p6")); err != nil {
		t.Fatalf("teen fill: %v", err)
	}
	if _, err := f.t.LogFill(ctx, f.casey, in("2026-12-22", 10700, 15, "l", false, "p7")); err == nil {
		t.Fatal("a younger child logged a fill")
	}
	if fs, err := f.t.Fills(ctx, f.casey, car.ID); err != nil || len(fs) != 0 {
		t.Fatalf("a younger child sees %d fills: %v", len(fs), err)
	}
	if _, err := f.t.LogFill(ctx, f.robin, FillInput{Asset: car.ID, Quantity: 5, Unit: "stone", ChangeID: "bad"}); !errors.Is(err, ErrBad) {
		t.Fatalf("bad unit: %v", err)
	}
	// Removing the second full fill leaves no interval; a wrong asset or a non-fill is not found.
	fills, _ := f.t.Fills(ctx, f.robin, car.ID)
	var last string
	for _, x := range fills {
		if x.Date == "2026-12-16" {
			last = x.ID
		}
	}
	if err := f.t.RemoveFill(ctx, f.robin, "other", last); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong asset: %v", err)
	}
	if err := f.t.RemoveFill(ctx, f.robin, car.ID, car.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not a fill: %v", err)
	}
	if err := f.t.RemoveFill(ctx, f.robin, car.ID, last); err != nil {
		t.Fatal(err)
	}
	if e, _ := f.t.FuelEconomy(ctx, f.robin, car.ID); len(e.Intervals) != 0 {
		t.Fatalf("economy kept a removed fill: %+v", e)
	}
}

type fakeEvents struct {
	made    map[string]string // event id -> rule
	removed []string
}

func (f *fakeEvents) MakeEvent(_ context.Context, _ records.Actor, cal, title, notes, start, zone, rule string, reminders []int, changeID string) (string, error) {
	if _, err := jobs.ParseRule(rule); err != nil {
		return "", err
	}
	id := fmt.Sprintf("ev%d", len(f.made)+1)
	f.made[id] = rule + "|" + start + "|" + title
	return id, nil
}

func (f *fakeEvents) RemoveEvent(_ context.Context, _ records.Actor, id string) error {
	f.removed = append(f.removed, id)
	delete(f.made, id)
	return nil
}

// QA-HOUSE: a fortnightly collection day is a repeating calendar entry on the
// right fortnight; retiring it takes the entry off and keeps the record.
func TestBinDaysMakeAndRetireTheCalendarEntry(t *testing.T) {
	f, ctx := newFx(t)
	ev := &fakeEvents{made: map[string]string{}}
	f.t.Events = ev
	house, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "home", Name: "Cedar house", ChangeID: "b0"})
	car, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "vehicle", Name: "Wagon", ChangeID: "b1"})
	add := func(asset, name, start string, every int, id string) (BinDay, error) {
		return f.t.AddBinDay(ctx, f.robin, BinDayInput{Asset: asset, Name: name, Start: start, EveryWeeks: every, Calendar: "cal1", Zone: "Europe/London", ReminderMinutes: 720, ChangeID: id})
	}
	trash, err := add(house.ID, "Trash", "2026-12-22", 1, "b2")
	if err != nil || ev.made[trash.Event] != "FREQ=WEEKLY;BYDAY=TU|2026-12-22|Trash collection" {
		t.Fatalf("trash: %+v %v %v", trash, err, ev.made)
	}
	rec, err := add(house.ID, "Recycling", "2026-12-29", 2, "b3")
	if err != nil || !strings.HasPrefix(ev.made[rec.Event], "FREQ=WEEKLY;INTERVAL=2;BYDAY=TU|") {
		t.Fatalf("recycling: %+v %v %v", rec, err, ev.made)
	}
	if _, err := add(car.ID, "Trash", "2026-12-22", 1, "b4"); !errors.Is(err, ErrBad) {
		t.Fatalf("a car has no bin day: %v", err)
	}
	if _, err := add(house.ID, "Trash", "not a date", 1, "b5"); !errors.Is(err, ErrBad) {
		t.Fatalf("bad date: %v", err)
	}
	if _, err := f.t.AddBinDay(ctx, f.mo, BinDayInput{Asset: house.ID, Name: "x", Start: "2026-12-22", Calendar: "cal1", Zone: "Europe/London", ChangeID: "b6"}); err == nil {
		t.Fatal("a teen added a bin day")
	}
	if len(ev.made) != 2 {
		t.Fatalf("a refused request left a calendar entry: %v", ev.made)
	}
	days, _ := f.t.BinDays(ctx, f.casey, house.ID)
	if len(days) != 2 {
		t.Fatalf("a child sees %d bin days", len(days))
	}
	if err := f.t.RetireBinDay(ctx, f.casey, house.ID, trash.ID, trash.Revision, "b7"); err == nil {
		t.Fatal("a child retired a bin day")
	}
	if err := f.t.RetireBinDay(ctx, f.robin, house.ID, trash.ID, trash.Revision, "b8"); err != nil {
		t.Fatal(err)
	}
	if _, still := ev.made[trash.Event]; still || len(ev.removed) != 1 {
		t.Fatalf("calendar entry kept: %v %v", ev.made, ev.removed)
	}
	if days, _ := f.t.BinDays(ctx, f.robin, house.ID); len(days) != 1 || days[0].Name != "Recycling" {
		t.Fatalf("after retiring: %+v", days)
	}
}

// A schedule change is prospective: the reminder already made stays, the old rule
// stops the day before, the new one counts from its own start date, and the past
// is never rewritten.
func TestScheduleChangeIsProspective(t *testing.T) {
	f, ctx := newFx(t)
	home, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "home", Name: "Cedar house", ChangeID: "a1"})
	old, err := f.t.SetRule(ctx, f.robin, RuleInput{Asset: home.ID, Title: "Clean gutters", EveryDays: 30, LeadDays: 7, ChangeID: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	day0 := *f.now
	iso := func(n int) string { return day0.AddDate(0, 0, n).Format("2006-01-02") }
	log := &taskLog{}
	*f.now = day0.AddDate(0, 0, 24)
	if n, err := f.t.SweepGroup(ctx, f.group, log); err != nil || n != 1 || len(log.keys) != 1 {
		t.Fatalf("first sweep: %d %v %v", n, err, log.keys)
	}
	if _, err := f.t.ReplaceRule(ctx, f.robin, old.ID, old.Revision, RuleChange{EveryDays: 90, EffectiveFrom: iso(23), ChangeID: "c0"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a change in the past: %v", err)
	}
	nr, err := f.t.ReplaceRule(ctx, f.robin, old.ID, old.Revision, RuleChange{EveryDays: 90, EffectiveFrom: iso(26), ChangeID: "c1"})
	if err != nil || nr.Replaces != old.ID || nr.EffectiveFrom != iso(26) || nr.EveryDays != 90 {
		t.Fatalf("replace: %+v %v", nr, err)
	}
	// A retry with the same change id never makes a third rule.
	_, _ = f.t.ReplaceRule(ctx, f.robin, old.ID, old.Revision, RuleChange{EveryDays: 90, EffectiveFrom: iso(26), ChangeID: "c1"})
	if rules, _ := f.t.rows(ctx, f.robin, typeRule); len(rules) != 2 {
		t.Fatalf("rules = %d", len(rules))
	}
	got, _ := f.t.Records.Get(ctx, f.robin, old.ID)
	if r := ruleOf(got); r.EffectiveUntil != iso(25) || !r.Enabled {
		t.Fatalf("old rule = %+v", r)
	}
	if _, err := f.t.ReplaceRule(ctx, f.robin, old.ID, got.Revision, RuleChange{EveryDays: 60, EffectiveFrom: iso(40), ChangeID: "c2"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("changing an ended schedule: %v", err)
	}
	// Still before the start: the old rule counts and shows; after, only the new one.
	if due, _ := f.t.DueFor(ctx, f.robin, home.ID); len(due) != 2 {
		t.Fatalf("due before the start = %d", len(due))
	}
	*f.now = day0.AddDate(0, 0, 29)
	due, _ := f.t.DueFor(ctx, f.robin, home.ID)
	if len(due) != 1 || due[0].Rule.ID != nr.ID || due[0].DueOn != iso(26+90) {
		t.Fatalf("due after the start = %+v", due)
	}
	if n, _ := f.t.SweepGroup(ctx, f.group, log); n != 0 || len(log.keys) != 1 {
		t.Fatalf("sweep after the change made %d, tasks %v", n, log.keys)
	}
}

// One read of what is due across assets: overdue first, then by date; an archived
// asset and a job that is not near yet are left out.
func TestDueAcrossAssets(t *testing.T) {
	f, ctx := newFx(t)
	home, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "home", Name: "Cedar house", ChangeID: "a1"})
	car, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "vehicle", Name: "Wagon", ChangeID: "a2"})
	old, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "other", Name: "Old mower", ChangeID: "a3"})
	for i, r := range []struct {
		asset, title string
		days         int
	}{{home.ID, "Clean gutters", 30}, {car.ID, "MOT", 24}, {car.ID, "Wash", 400}, {old.ID, "Sharpen", 10}} {
		if _, err := f.t.SetRule(ctx, f.robin, RuleInput{Asset: r.asset, Title: r.title, EveryDays: r.days, LeadDays: 7, ChangeID: fmt.Sprintf("r%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	yes := true
	if _, err := f.t.EditAsset(ctx, f.robin, old.ID, 1, AssetEdit{Archived: &yes}, "arch"); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.AddDate(0, 0, 26) // MOT was due 2 days ago, gutters due in 4
	got, err := f.t.DueAll(ctx, f.casey)
	if err != nil || len(got) != 2 || got[0].Due.Rule.Title != "MOT" || !got[0].Due.Overdue || got[0].AssetName != "Wagon" || got[1].Due.Rule.Title != "Clean gutters" || got[1].Due.Overdue {
		t.Fatalf("due across assets = %+v %v", got, err)
	}
}

func TestAScreenSeesDueJobsOnSharedAssetsWithoutWhoMadeThem(t *testing.T) {
	f, ctx := newFx(t)
	car, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "vehicle", Name: "Wagon", ChangeID: "a2"})
	if _, err := f.t.SetRule(ctx, f.robin, RuleInput{Asset: car.ID, Title: "MOT", EveryDays: 24, LeadDays: 7, Assignees: []string{f.robinMem}, ChangeID: "r1"}); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.AddDate(0, 0, 26)
	got, err := f.t.ScreenDue(ctx, f.group)
	if err != nil {
		t.Fatal(err)
	}
	staff, _ := f.t.DueAll(ctx, f.robin)
	if len(staff) != 1 {
		t.Fatalf("setup: the job should be due: %+v", staff)
	}
	if len(got) != 1 || got[0].Due.Rule.Title != "MOT" || got[0].Due.Creator != "" || len(got[0].Due.Rule.Assignees) != 0 {
		t.Fatalf("who made a rule and who is reminded stay off the wall: %+v", got)
	}
	if other, _ := f.t.ScreenDue(ctx, "grp_other"); len(other) != 0 {
		t.Fatalf("another group's jobs are never shown: %+v", other)
	}
}

// A seasonal job (06AG, IDEA-111's range): out of season it is quiet, one that
// falls due out of season is due on the first day of the next season and is
// never called overdue before then, and a range may wrap the new year.
func TestSeasonalJobsMoveToTheNextSeason(t *testing.T) {
	f, ctx := newFx(t)
	home, _ := f.t.CreateAsset(ctx, f.robin, AssetInput{Kind: "home", Name: "Cedar house", ChangeID: "a1"})
	if _, err := f.t.SetRule(ctx, f.robin, RuleInput{Asset: home.ID, Title: "Clean gutters", EveryDays: 90, LeadDays: 7, SeasonFrom: "10-01", ChangeID: "r0"}); !errors.Is(err, ErrBad) {
		t.Fatalf("one end of a season: %v", err)
	}
	if _, err := f.t.SetRule(ctx, f.robin, RuleInput{Asset: home.ID, Title: "Clean gutters", EveryDays: 90, LeadDays: 7, SeasonFrom: "13-01", SeasonTo: "02-01", ChangeID: "r0b"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a bad month: %v", err)
	}
	if _, err := f.t.SetRule(ctx, f.robin, RuleInput{Asset: home.ID, Title: "Clean gutters", EveryDays: 90, LeadDays: 7, SeasonFrom: "10-01", SeasonTo: "11-30", ChangeID: "r1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.t.SetRule(ctx, f.robin, RuleInput{Asset: home.ID, Title: "Service the heating", EveryDays: 30, LeadDays: 7, ChangeID: "r2"}); err != nil {
		t.Fatal(err)
	}
	tl := &taskLog{}
	due := func() map[string]Due {
		ds, err := f.t.DueFor(ctx, f.robin, home.ID)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]Due{}
		for _, d := range ds {
			m[d.Rule.Title] = d
		}
		return m
	}
	// 20 December 2026 plus 90 days is 20 March 2027: out of season, so it moves to 1 October 2027.
	if g := due()["Clean gutters"]; g.DueOn != "2027-10-01" || g.Overdue || g.Soon {
		t.Fatalf("a job due out of season: %+v", g)
	}
	// Well past the old date, still out of season: not overdue, no reminder, while the year-round job is.
	*f.now = time.Date(2027, 6, 1, 12, 0, 0, 0, time.UTC)
	if g := due()["Clean gutters"]; g.Overdue || g.Soon || g.DueOn != "2027-10-01" {
		t.Fatalf("out of season in June: %+v", g)
	}
	if h := due()["Service the heating"]; !h.Overdue {
		t.Fatalf("the year-round job: %+v", h)
	}
	if _, err := f.t.SweepGroup(ctx, f.group, tl); err != nil {
		t.Fatal(err)
	}
	for k := range tl.keys {
		if strings.Contains(k, "Clean gutters") {
			t.Fatalf("a reminder made out of season: %v", tl.keys)
		}
	}
	// The week before the season is still quiet; on its first day the job is due, not overdue.
	*f.now = time.Date(2027, 9, 28, 12, 0, 0, 0, time.UTC)
	if g := due()["Clean gutters"]; g.Soon || g.Overdue {
		t.Fatalf("the week before the season: %+v", g)
	}
	*f.now = time.Date(2027, 10, 1, 12, 0, 0, 0, time.UTC)
	if g := due()["Clean gutters"]; !g.Soon || g.Overdue {
		t.Fatalf("first day of the season: %+v", g)
	}
	// A schedule change keeps the season unless a new one is given, and the new one may wrap the year.
	gut := due()["Clean gutters"].Rule
	next, err := f.t.ReplaceRule(ctx, f.robin, gut.ID, gut.Revision, RuleChange{EveryDays: 100, EffectiveFrom: "2027-10-02", ChangeID: "c1"})
	if err != nil || next.SeasonFrom != "10-01" || next.SeasonTo != "11-30" {
		t.Fatalf("season after a change: %+v %v", next, err)
	}
	wrap, err := f.t.ReplaceRule(ctx, f.robin, next.ID, next.Revision, RuleChange{EveryDays: 100, EffectiveFrom: "2027-10-03", Season: &[2]string{"11-01", "02-29"}, ChangeID: "c2"})
	if err != nil || wrap.SeasonFrom != "11-01" || wrap.SeasonTo != "02-29" {
		t.Fatalf("a wrapping season: %+v %v", wrap, err)
	}
}
