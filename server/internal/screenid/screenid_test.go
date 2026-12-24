package screenid

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type env struct {
	s         *Service
	now       *time.Time
	group     string
	jules, mo string
	other     string
	ctx       context.Context
}

func setup(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	for _, id := range []string{"acc_jules", "acc_mo", "acc_lee"} {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	g := groups.NewService(db, clock)
	ctx := context.Background()
	cedar, err := g.Create(ctx, "acc_jules", "Cedar", "Jules Hartwell")
	if err != nil {
		t.Fatal(err)
	}
	inv, _ := g.Invite(ctx, "acc_jules", cedar.GroupID)
	mo, err := g.Accept(ctx, "acc_mo", inv.Token, "Mo")
	if err != nil {
		t.Fatal(err)
	}
	lake, err := g.Create(ctx, "acc_lee", "Lake", "Lee")
	if err != nil {
		t.Fatal(err)
	}
	return &env{s: &Service{DB: db, Now: clock}, now: &now, group: cedar.GroupID, jules: cedar.MembershipID, mo: mo.MembershipID, other: lake.MembershipID, ctx: ctx}
}

func TestPINsAreValidatedAndNeverListedUntilSet(t *testing.T) {
	e := setup(t)
	for _, bad := range []string{"", "123", "123456789", "12a4", "1234", "0000", "1111"} {
		if err := e.s.SetPIN(e.ctx, e.jules, bad); !errors.Is(err, ErrBad) {
			t.Fatalf("accepted %q: %v", bad, err)
		}
	}
	if p, _ := e.s.People(e.ctx, e.group); len(p) != 0 {
		t.Fatalf("someone with no PIN is offered: %+v", p)
	}
	if err := e.s.SetPIN(e.ctx, e.jules, "2580"); err != nil {
		t.Fatal(err)
	}
	p, _ := e.s.People(e.ctx, e.group)
	if len(p) != 1 || p[0].FirstName != "Jules" {
		t.Fatalf("first names only: %+v", p)
	}
	if p, _ := e.s.People(e.ctx, "grp_other"); len(p) != 0 {
		t.Fatal("another group's people")
	}
}

func TestIdentifyThenBackToSharedAfterIdle(t *testing.T) {
	e := setup(t)
	e.s.SetPIN(e.ctx, e.jules, "2580")
	id, err := e.s.Identify(e.ctx, e.group, "ds1", e.jules, "2580", 30*time.Second)
	if err != nil || id.FirstName != "Jules" || id.AccountID != "acc_jules" {
		t.Fatalf("%+v %v", id, err)
	}
	if _, ok, _ := e.s.Current(e.ctx, e.group, "ds1", false); !ok {
		t.Fatal("not identified right after")
	}
	// Using the screen keeps it going; leaving it does not.
	*e.now = e.now.Add(20 * time.Second)
	if _, ok, _ := e.s.Current(e.ctx, e.group, "ds1", true); !ok {
		t.Fatal("identified while in use")
	}
	*e.now = e.now.Add(20 * time.Second)
	if _, ok, _ := e.s.Current(e.ctx, e.group, "ds1", true); !ok {
		t.Fatal("touch should have extended it")
	}
	*e.now = e.now.Add(31 * time.Second)
	if _, ok, _ := e.s.Current(e.ctx, e.group, "ds1", true); ok {
		t.Fatal("still identified after the idle time")
	}
	// Once expired it stays expired: a later touch does not bring it back.
	if _, ok, _ := e.s.Current(e.ctx, e.group, "ds1", true); ok {
		t.Fatal("came back")
	}
}

func TestNoOneStaysIdentifiedForever(t *testing.T) {
	e := setup(t)
	e.s.SetPIN(e.ctx, e.jules, "2580")
	e.s.Identify(e.ctx, e.group, "ds1", e.jules, "2580", MaxIdle)
	for i := 0; i < 12; i++ {
		*e.now = e.now.Add(MaxIdle - time.Second)
		e.s.Current(e.ctx, e.group, "ds1", true)
	}
	if _, ok, _ := e.s.Current(e.ctx, e.group, "ds1", true); ok {
		t.Fatal("busy use kept someone identified past the longest session")
	}
}

func TestWrongTriesLockAndFailuresLookTheSame(t *testing.T) {
	e := setup(t)
	e.s.SetPIN(e.ctx, e.jules, "2580")
	if _, err := e.s.Identify(e.ctx, e.group, "ds1", e.jules, "0001", 0); !errors.Is(err, ErrWrong) {
		t.Fatalf("%v", err)
	}
	// Unknown person, someone with no PIN and a person in another group all fail the same way.
	for _, m := range []string{"mem_nobody", e.mo, e.other} {
		if _, err := e.s.Identify(e.ctx, e.group, "ds1", m, "2580", 0); !errors.Is(err, ErrWrong) {
			t.Fatalf("%s: %v", m, err)
		}
	}
	for i := 0; i < MaxWrong-2; i++ {
		e.s.Identify(e.ctx, e.group, "ds1", e.jules, "0002", 0)
	}
	if _, err := e.s.Identify(e.ctx, e.group, "ds1", e.jules, "0003", 0); !errors.Is(err, ErrLocked) {
		t.Fatalf("want locked, got %v", err)
	}
	// Locked even for the right PIN, from any screen, until the time passes.
	if _, err := e.s.Identify(e.ctx, e.group, "ds2", e.jules, "2580", 0); !errors.Is(err, ErrLocked) {
		t.Fatalf("right PIN while locked: %v", err)
	}
	*e.now = e.now.Add(LockFor + time.Second)
	if _, err := e.s.Identify(e.ctx, e.group, "ds2", e.jules, "2580", 0); err != nil {
		t.Fatalf("after the lock: %v", err)
	}
}

func TestChangingOrClearingThePINEndsIdentification(t *testing.T) {
	e := setup(t)
	e.s.SetPIN(e.ctx, e.jules, "2580")
	e.s.Identify(e.ctx, e.group, "ds1", e.jules, "2580", 0)
	e.s.ClearPIN(e.ctx, e.jules)
	if _, ok, _ := e.s.Current(e.ctx, e.group, "ds1", false); ok {
		t.Fatal("still identified after the PIN was removed")
	}
	if _, err := e.s.Identify(e.ctx, e.group, "ds1", e.jules, "2580", 0); !errors.Is(err, ErrWrong) {
		t.Fatalf("%v", err)
	}
}

func TestAMemberWhoLeavesIsNoLongerAtTheScreen(t *testing.T) {
	e := setup(t)
	e.s.SetPIN(e.ctx, e.mo, "2580")
	e.s.Identify(e.ctx, e.group, "ds1", e.mo, "2580", 0)
	e.s.DB.Exec(`UPDATE memberships SET removed_at = ? WHERE id = ?`, e.now.Format(time.RFC3339), e.mo)
	if _, ok, _ := e.s.Current(e.ctx, e.group, "ds1", false); ok {
		t.Fatal("a removed member is still identified")
	}
	// Another group's screen never sees this identity.
	e.s.SetPIN(e.ctx, e.jules, "2580")
	e.s.Identify(e.ctx, e.group, "ds1", e.jules, "2580", 0)
	if _, ok, _ := e.s.Current(e.ctx, "grp_other", "ds1", false); ok {
		t.Fatal("identity crossed groups")
	}
}

func TestPicturePINsWorkLikeDigitPINsAndKeepTheirKeypad(t *testing.T) {
	e := setup(t)
	for _, bad := range []string{"", "123", "1111", "1239", "1230", "1234567", "12a4"} {
		if err := e.s.SetPicturePIN(e.ctx, e.jules, bad); !errors.Is(err, ErrBadPictures) {
			t.Fatalf("accepted pictures %q: %v", bad, err)
		}
	}
	if st, _ := e.s.PINStyle(e.ctx, e.jules); st != "" {
		t.Fatalf("a style with no PIN: %q", st)
	}
	// An obvious run of pictures is fine for a child; only all-the-same is refused.
	if err := e.s.SetPicturePIN(e.ctx, e.jules, "1234"); err != nil {
		t.Fatal(err)
	}
	p, _ := e.s.People(e.ctx, e.group)
	if len(p) != 1 || p[0].Style != StylePictures {
		t.Fatalf("the screen should offer the picture keypad: %+v", p)
	}
	if _, err := e.s.Identify(e.ctx, e.group, "ds1", e.jules, "1243", time.Minute); !errors.Is(err, ErrWrong) {
		t.Fatalf("wrong pictures: %v", err)
	}
	if id, err := e.s.Identify(e.ctx, e.group, "ds1", e.jules, "1234", time.Minute); err != nil || id.FirstName != "Jules" {
		t.Fatalf("right pictures: %+v %v", id, err)
	}
	// Wrong tries lock it the same way as a digit PIN.
	for i := 0; i < MaxWrong; i++ {
		e.s.Identify(e.ctx, e.group, "ds1", e.jules, "5678", time.Minute)
	}
	if _, err := e.s.Identify(e.ctx, e.group, "ds1", e.jules, "1234", time.Minute); !errors.Is(err, ErrLocked) {
		t.Fatalf("picture PINs lock after wrong tries: %v", err)
	}
	// Setting a digit PIN again goes back to the number keypad.
	if err := e.s.SetPIN(e.ctx, e.jules, "2580"); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.s.PINStyle(e.ctx, e.jules); st != StyleDigits {
		t.Fatalf("style %q", st)
	}
}
