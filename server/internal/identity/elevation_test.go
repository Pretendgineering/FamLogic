package identity

import (
	"context"
	"errors"
	"testing"
	"time"
)

type adminFx struct {
	s          *Service
	now        *time.Time
	admin, kid Principal
	adminSess  Session
	group      string
}

func newAdminFx(t *testing.T) *adminFx {
	t.Helper()
	s, ctx := testService(t), context.Background()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	r, err := s.Bootstrap(ctx, BootstrapInput{Username: "Jules", Password: goodPassword, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := s.Authenticate(ctx, r.Session.Token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(ctx, "Casey", goodPassword); err != nil {
		t.Fatal(err)
	}
	ks, _ := s.Login(ctx, "Casey", goodPassword, "Phone", "phone")
	kid, _ := s.Authenticate(ctx, ks.Token)
	return &adminFx{s: s, now: &now, admin: admin, kid: kid, adminSess: r.Session, group: r.Group.ID}
}

func TestElevateNeedsServerAdminAndPassword(t *testing.T) {
	f := newAdminFx(t)
	ctx := context.Background()
	if _, err := f.s.Elevate(ctx, f.kid, goodPassword, f.group, ""); !errors.Is(err, ErrNotServerAdmin) {
		t.Fatalf("a non-admin elevating: %v", err)
	}
	if _, err := f.s.Elevate(ctx, f.admin, "wrong password here", f.group, ""); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, ok, _ := f.s.Elevated(ctx, f.admin); ok {
		t.Fatal("must not be elevated yet")
	}
	e, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, "")
	if err != nil || e.GroupID != f.group {
		t.Fatalf("elevate: %+v %v", e, err)
	}
	if _, ok, _ := f.s.Elevated(ctx, f.admin); !ok {
		t.Fatal("should be elevated")
	}
}

func TestElevationRefusedFromDisplayAgentAndSteward(t *testing.T) {
	f := newAdminFx(t)
	ctx := context.Background()
	for _, kind := range []string{"display", "tv", "agent", "steward"} {
		sess, err := f.s.StartSession(ctx, f.admin.AccountID, "x", kind)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := f.s.Authenticate(ctx, sess.Token)
		if _, err := f.s.Elevate(ctx, p, goodPassword, f.group, ""); !errors.Is(err, ErrBadDevice) {
			t.Fatalf("%s elevating: %v", kind, err)
		}
	}
}

func TestElevationExpiresWhenIdleAndEndsOnLogout(t *testing.T) {
	f := newAdminFx(t)
	ctx := context.Background()
	f.s.Elevate(ctx, f.admin, goodPassword, f.group, "")
	*f.now = f.now.Add(14 * time.Minute)
	if _, ok, _ := f.s.Elevated(ctx, f.admin); !ok {
		t.Fatal("still inside 15 minutes")
	}
	*f.now = f.now.Add(2 * time.Minute)
	if _, ok, _ := f.s.Elevated(ctx, f.admin); ok {
		t.Fatal("expired after 15 idle minutes")
	}
	if err := f.s.AuditPrivateAccess(ctx, f.admin, f.group, "t_1", f.kid.AccountID, "checking"); !errors.Is(err, ErrNotElevated) {
		t.Fatalf("expired elevation must refuse: %v", err)
	}
	f.s.Elevate(ctx, f.admin, goodPassword, f.group, "")
	f.s.Logout(ctx, f.admin)
	if _, ok, _ := f.s.Elevated(ctx, f.admin); ok {
		t.Fatal("sign-out ends elevation")
	}
}

// ADM-03: enter Server Admin Mode with reauthentication, inspect a private
// task, let elevation expire.
func TestAuditedAccessRenewsAndIsDisclosed(t *testing.T) {
	f := newAdminFx(t)
	ctx := context.Background()
	if err := f.s.AuditPrivateAccess(ctx, f.admin, f.group, "t_1", f.kid.AccountID, "x"); !errors.Is(err, ErrNotElevated) {
		t.Fatalf("access before elevating: %v", err)
	}
	f.s.Elevate(ctx, f.admin, goodPassword, f.group, "")
	if err := f.s.AuditPrivateAccess(ctx, f.admin, f.group, "t_1", f.kid.AccountID, "  "); !errors.Is(err, ErrNeedReason) {
		t.Fatalf("no reason: %v", err)
	}
	if err := f.s.AuditPrivateAccess(ctx, f.admin, "grp_other", "t_1", f.kid.AccountID, "why"); !errors.Is(err, ErrNotElevated) {
		t.Fatalf("a different group: %v", err)
	}
	*f.now = f.now.Add(10 * time.Minute)
	if err := f.s.AuditPrivateAccess(ctx, f.admin, f.group, "t_1", f.kid.AccountID, "Casey asked me to recover a task"); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(10 * time.Minute) // 20 minutes since start, 10 since use
	if _, ok, _ := f.s.Elevated(ctx, f.admin); !ok {
		t.Fatal("an audited access renews the elevation")
	}
	log, err := f.s.PrivateAccessLog(ctx, f.kid.AccountID)
	if err != nil || len(log) != 1 || log[0].Actor != "Jules" || log[0].RecordID != "t_1" {
		t.Fatalf("the subject should see the access: %+v %v", log, err)
	}
	if other, _ := f.s.PrivateAccessLog(ctx, f.admin.AccountID); len(other) != 0 {
		t.Fatal("nobody else sees it")
	}
}

func TestGroupSwitchEndsElevation(t *testing.T) {
	f := newAdminFx(t)
	ctx := context.Background()
	f.s.Elevate(ctx, f.admin, goodPassword, f.group, "")
	if err := f.s.OnGroupSwitch(ctx, f.admin, f.group); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := f.s.Elevated(ctx, f.admin); !ok {
		t.Fatal("staying in the same group keeps it")
	}
	f.s.OnGroupSwitch(ctx, f.admin, "grp_lake")
	if _, ok, _ := f.s.Elevated(ctx, f.admin); ok {
		t.Fatal("switching group ends elevation")
	}
}

func TestWrongPasswordsAreThrottled(t *testing.T) {
	f := newAdminFx(t)
	ctx := context.Background()
	elevLimit = elevationLimiter{}
	for i := 0; i < 5; i++ {
		f.s.Elevate(ctx, f.admin, "wrong password here", f.group, "")
	}
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, ""); !errors.Is(err, ErrTooManyElevates) {
		t.Fatalf("after five failures: %v", err)
	}
	*f.now = f.now.Add(11 * time.Minute)
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, ""); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}
