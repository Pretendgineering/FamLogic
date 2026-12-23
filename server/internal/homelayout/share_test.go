package homelayout

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
	"github.com/pretendgineering/famlogic/server/internal/tiles"
)

type shareFx struct {
	s                *Service
	group            string
	jules, robin, mo string // memberships; mo is in no group with them
	otherGroupMember string
}

func newShareFx(t *testing.T) (*shareFx, context.Context) {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	for _, id := range []string{"acc_jules", "acc_robin", "acc_mo"} {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	gs := groups.NewService(db, func() time.Time { return now })
	cedar, err := gs.Create(ctx, "acc_jules", "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	inv, _ := gs.Invite(ctx, "acc_jules", cedar.GroupID)
	rm, err := gs.Accept(ctx, "acc_robin", inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	lake, err := gs.Create(ctx, "acc_mo", "Lake", "Mo")
	if err != nil {
		t.Fatal(err)
	}
	cat, _ := tiles.Load()
	return &shareFx{s: &Service{DB: db, Tiles: cat, Now: func() time.Time { return now }}, group: cedar.GroupID, jules: cedar.MembershipID, robin: rm.MembershipID, otherGroupMember: lake.MembershipID}, ctx
}

func pkg(items ...PackageItem) Package {
	return Package{Format: PackageFormat, Version: PackageVersion, Columns: 4, PageRows: 6, Pages: []PackagePage{{Name: "Morning", Items: items}}}
}

var clock = PackageItem{Tile: "clock", W: 2, H: 1, Col: 0, Row: 0}

func TestPackageIsCleanedAndChecked(t *testing.T) {
	f, _ := newShareFx(t)
	got, err := f.s.CleanPackage(pkg(PackageItem{Tile: "note", W: 2, H: 1, Col: 0, Row: 1, Settings: map[string]any{"text": "Pin is 1234", "notice": "n1"}}, PackageItem{Tile: "checklists", W: 2, H: 2, Col: 2, Row: 0, Settings: map[string]any{"list": "secret"}}))
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range got.Pages[0].Items {
		if len(it.Settings) != 0 {
			t.Fatalf("a private setting stayed: %+v", it)
		}
	}
	for name, p := range map[string]Package{
		"unknown tile": pkg(PackageItem{Tile: "mystery", W: 1, H: 1}),
		"bad size":     pkg(PackageItem{Tile: "clock", W: 3, H: 3}),
		"overlap":      pkg(clock, clock),
		"off the grid": pkg(PackageItem{Tile: "clock", W: 2, H: 1, Col: 3, Row: 0}),
		"no pages":     {Format: PackageFormat, Version: PackageVersion, Columns: 4, PageRows: 6},
		"wrong format": {Format: "other", Version: 1, Columns: 4, PageRows: 6, Pages: []PackagePage{{}}},
		"newer":        {Format: PackageFormat, Version: 9, Columns: 4, PageRows: 6, Pages: []PackagePage{{}}},
	} {
		if _, err := f.s.CleanPackage(p); !errors.Is(err, ErrBadPackage) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	long := pkg(clock)
	long.Pages[0].Name = strings.Repeat("x", 41)
	if _, err := f.s.CleanPackage(long); !errors.Is(err, ErrBadPackage) {
		t.Fatalf("a long page name: %v", err)
	}
}

func TestPersonalTemplatesAreOwnAndLimited(t *testing.T) {
	f, ctx := newShareFx(t)
	tpl, err := f.s.SaveTemplate(ctx, f.group, f.jules, " Weekday ", pkg(clock))
	if err != nil || tpl.Name != "Weekday" || tpl.Pages != 1 || tpl.Tiles != 1 {
		t.Fatalf("%+v %v", tpl, err)
	}
	if _, err := f.s.SaveTemplate(ctx, f.group, f.jules, " ", pkg(clock)); !errors.Is(err, ErrBadPackage) {
		t.Fatalf("a blank name: %v", err)
	}
	if list, _ := f.s.Templates(ctx, f.robin); len(list) != 0 {
		t.Fatalf("someone else's template listed: %+v", list)
	}
	if _, _, err := f.s.Template(ctx, f.robin, tpl.ID); !errors.Is(err, ErrNoSuch) {
		t.Fatalf("someone else read it: %v", err)
	}
	if err := f.s.DeleteTemplate(ctx, f.robin, tpl.ID); !errors.Is(err, ErrNoSuch) {
		t.Fatalf("someone else deleted it: %v", err)
	}
	if _, p, err := f.s.Template(ctx, f.jules, tpl.ID); err != nil || p.Pages[0].Name != "Morning" {
		t.Fatalf("%+v %v", p, err)
	}
	for i := 1; i < MaxTemplates; i++ {
		if _, err := f.s.SaveTemplate(ctx, f.group, f.jules, "T", pkg(clock)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.SaveTemplate(ctx, f.group, f.jules, "One more", pkg(clock)); !errors.Is(err, ErrTooMany) {
		t.Fatalf("%v", err)
	}
	if err := f.s.DeleteTemplate(ctx, f.jules, tpl.ID); err != nil {
		t.Fatal(err)
	}
}

func TestAnOfferChangesNothingUntilTheRecipientAnswers(t *testing.T) {
	f, ctx := newShareFx(t)
	if _, err := f.s.Offer(ctx, f.group, f.jules, f.jules, "Mine", pkg(clock)); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("to self: %v", err)
	}
	if _, err := f.s.Offer(ctx, f.group, f.jules, f.otherGroupMember, "Hello", pkg(clock)); !errors.Is(err, ErrNoSuch) {
		t.Fatalf("to someone in another group: %v", err)
	}
	if _, err := f.s.Offer(ctx, f.group, f.jules, f.robin, "Hello", pkg(PackageItem{Tile: "mystery", W: 1, H: 1})); !errors.Is(err, ErrBadPackage) {
		t.Fatalf("a bad package: %v", err)
	}
	o, err := f.s.Offer(ctx, f.group, f.jules, f.robin, "School week", pkg(clock))
	if err != nil || o.State != "pending" {
		t.Fatalf("%+v %v", o, err)
	}
	// Robin sees it with its package; Jules sees it as sent; nobody else can open it.
	in, _ := f.s.Offers(ctx, f.robin, "in")
	if len(in) != 1 || in[0].FromName != "Jules" || in[0].Tiles != 1 {
		t.Fatalf("%+v", in)
	}
	if out, _ := f.s.Offers(ctx, f.jules, "out"); len(out) != 1 {
		t.Fatalf("%+v", out)
	}
	if mine, _ := f.s.Offers(ctx, f.jules, "in"); len(mine) != 0 {
		t.Fatalf("the sender sees it as received: %+v", mine)
	}
	if _, _, err := f.s.OfferPackage(ctx, f.otherGroupMember, o.ID); !errors.Is(err, ErrNoSuch) {
		t.Fatalf("a stranger opened it: %v", err)
	}
	// Only the recipient accepts or declines; only the sender withdraws.
	if err := f.s.Answer(ctx, f.jules, o.ID, "accept"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("the sender accepted: %v", err)
	}
	if err := f.s.Answer(ctx, f.robin, o.ID, "withdraw"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("the recipient withdrew: %v", err)
	}
	if err := f.s.Answer(ctx, f.otherGroupMember, o.ID, "decline"); !errors.Is(err, ErrNoSuch) {
		t.Fatalf("a stranger answered: %v", err)
	}
	if err := f.s.Answer(ctx, f.robin, o.ID, "decline"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Answer(ctx, f.robin, o.ID, "accept"); !errors.Is(err, ErrAlreadyShown) {
		t.Fatalf("answered twice: %v", err)
	}
	if in, _ := f.s.Offers(ctx, f.robin, "in"); len(in) != 0 {
		t.Fatalf("an answered offer is still waiting: %+v", in)
	}
	if out, _ := f.s.Offers(ctx, f.jules, "out"); len(out) != 1 || out[0].State != "declined" {
		t.Fatalf("%+v", out)
	}
	// Withdrawing a pending one.
	o2, _ := f.s.Offer(ctx, f.group, f.jules, f.robin, "Again", pkg(clock))
	if err := f.s.Answer(ctx, f.jules, o2.ID, "withdraw"); err != nil {
		t.Fatal(err)
	}
	if in, _ := f.s.Offers(ctx, f.robin, "in"); len(in) != 0 {
		t.Fatalf("%+v", in)
	}
}

func TestOffersAreLimitedPerSenderAndPerRecipient(t *testing.T) {
	f, ctx := newShareFx(t)
	for i := 0; i < MaxPendingPair; i++ {
		if _, err := f.s.Offer(ctx, f.group, f.jules, f.robin, "L", pkg(clock)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.Offer(ctx, f.group, f.jules, f.robin, "L", pkg(clock)); !errors.Is(err, ErrTooMany) {
		t.Fatalf("a third from the same person: %v", err)
	}
	// Answering makes room.
	in, _ := f.s.Offers(ctx, f.robin, "in")
	_ = f.s.Answer(ctx, f.robin, in[0].ID, "decline")
	if _, err := f.s.Offer(ctx, f.group, f.jules, f.robin, "L", pkg(clock)); err != nil {
		t.Fatalf("after answering: %v", err)
	}
}
