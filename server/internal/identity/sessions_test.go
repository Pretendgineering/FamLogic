package identity

import (
	"context"
	"strings"
	"testing"
	"time"
)

func mustLogin(t *testing.T, s *Service, user, device string) Session {
	t.Helper()
	sess, err := s.Login(context.Background(), user, goodPassword, device, "phone")
	if err != nil {
		t.Fatalf("login %s: %v", user, err)
	}
	return sess
}

func TestLoginThenAuthenticate(t *testing.T) {
	s, ctx := testService(t), context.Background()
	s.CreateAccount(ctx, "Jules", goodPassword)
	sess := mustLogin(t, s, "Jules", "Kitchen tablet")
	if !strings.HasPrefix(sess.Token, "fls_") {
		t.Fatalf("token %q", sess.Token)
	}
	p, err := s.Authenticate(ctx, sess.Token)
	if err != nil || p.AccountID != sess.AccountID || p.DeviceID != sess.DeviceID || p.Username != "Jules" {
		t.Fatalf("principal %+v, err %v", p, err)
	}
}

func TestTokenIsStoredOnlyAsAHash(t *testing.T) {
	s, ctx := testService(t), context.Background()
	s.CreateAccount(ctx, "Robin", goodPassword)
	sess := mustLogin(t, s, "Robin", "Tablet")
	var stored string
	s.DB.QueryRow(`SELECT token_hash FROM sessions`).Scan(&stored)
	if stored == sess.Token || strings.Contains(stored, sess.Token[4:]) {
		t.Fatal("the token is stored in plain text")
	}
}

func TestBadTokensAreRefused(t *testing.T) {
	s, ctx := testService(t), context.Background()
	for _, tok := range []string{"", "nope", "fls_", "fls_AAAA", "Bearer fls_x"} {
		if _, err := s.Authenticate(ctx, tok); err != ErrNotSignedIn {
			t.Errorf("token %q: %v", tok, err)
		}
	}
}

func TestLogoutRevokesImmediately(t *testing.T) {
	s, ctx := testService(t), context.Background()
	s.CreateAccount(ctx, "Casey", goodPassword)
	sess := mustLogin(t, s, "Casey", "Phone")
	p, _ := s.Authenticate(ctx, sess.Token)
	if err := s.Logout(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, sess.Token); err != ErrNotSignedIn {
		t.Fatalf("revoked session still works: %v", err)
	}
}

func TestSessionsExpire(t *testing.T) {
	s, ctx := testService(t), context.Background()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	s.Now = func() time.Time { return now }
	s.CreateAccount(ctx, "Sam", goodPassword)
	sess := mustLogin(t, s, "Sam", "Phone")
	now = now.Add(SessionLifetime - time.Hour)
	if _, err := s.Authenticate(ctx, sess.Token); err != nil {
		t.Fatalf("still valid: %v", err)
	}
	now = now.Add(2 * time.Hour)
	if _, err := s.Authenticate(ctx, sess.Token); err != ErrNotSignedIn {
		t.Fatalf("expired session works: %v", err)
	}
}

func TestSigningOutOtherDevicesLeavesOtherAccountsAlone(t *testing.T) {
	s, ctx := testService(t), context.Background()
	s.CreateAccount(ctx, "Jules", goodPassword)
	s.CreateAccount(ctx, "Robin", goodPassword)
	old1 := mustLogin(t, s, "Robin", "Old tablet")
	old2 := mustLogin(t, s, "Robin", "Old phone")
	here := mustLogin(t, s, "Robin", "New tablet")
	other := mustLogin(t, s, "Jules", "Jules phone")

	p, _ := s.Authenticate(ctx, here.Token)
	n, err := s.LogoutOthers(ctx, p)
	if err != nil || n != 2 {
		t.Fatalf("revoked %d, err %v", n, err)
	}
	for _, old := range []Session{old1, old2} {
		if _, err := s.Authenticate(ctx, old.Token); err != ErrNotSignedIn {
			t.Fatalf("an old device still works: %v", err)
		}
	}
	for name, ok := range map[string]Session{"this device": here, "another account": other} {
		if _, err := s.Authenticate(ctx, ok.Token); err != nil {
			t.Fatalf("%s was signed out: %v", name, err)
		}
	}
}

func TestRevokedDeviceRefusesItsSessions(t *testing.T) {
	s, ctx := testService(t), context.Background()
	a, _ := s.CreateAccount(ctx, "Avery", goodPassword)
	sess := mustLogin(t, s, "Avery", "Phone")
	if err := s.RevokeDevice(ctx, a.ID, sess.DeviceID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, sess.Token); err != ErrNotSignedIn {
		t.Fatalf("session of a revoked device works: %v", err)
	}
	// An account can't revoke someone else's device.
	b, _ := s.CreateAccount(ctx, "Morgan", goodPassword)
	other := mustLogin(t, s, "Morgan", "Phone")
	if err := s.RevokeDevice(ctx, a.ID, other.DeviceID); err == nil {
		t.Fatal("revoked another account's device")
	}
	if _, err := s.Authenticate(ctx, other.Token); err != nil {
		t.Fatalf("other account was affected: %v (%s)", err, b.ID)
	}
}

func TestWrongPasswordStartsNoSession(t *testing.T) {
	s, ctx := testService(t), context.Background()
	s.CreateAccount(ctx, "Quinn", goodPassword)
	if _, err := s.Login(ctx, "Quinn", "wrong password!!", "Phone", "phone"); err != ErrBadCredentials {
		t.Fatalf("got %v", err)
	}
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d sessions after a failed login", n)
	}
}

func TestMyDevicesListsOnlyMyOwnAndSignsOneOut(t *testing.T) {
	s, ctx := testService(t), context.Background()
	s.CreateAccount(ctx, "Jules", goodPassword)
	robin, _ := s.CreateAccount(ctx, "Robin", goodPassword)
	mustLogin(t, s, "Robin", "Old tablet")
	here := mustLogin(t, s, "Robin", "New tablet")
	other := mustLogin(t, s, "Jules", "Jules phone")

	list, err := s.MyDevices(ctx, robin.ID)
	if err != nil || len(list) != 2 {
		t.Fatalf("%d devices, err %v", len(list), err)
	}
	for _, d := range list {
		if d.Name == "Jules phone" {
			t.Fatal("another account's device is listed")
		}
	}
	if err := s.RevokeDevice(ctx, robin.ID, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if list, _ = s.MyDevices(ctx, robin.ID); len(list) != 1 {
		t.Fatalf("%d devices after sign out", len(list))
	}
	jp, _ := s.Authenticate(ctx, other.Token)
	if err := s.RevokeDevice(ctx, robin.ID, jp.DeviceID); err == nil {
		t.Fatal("signed out another account's device")
	}
	_ = here
}

func TestADeviceReportsItsAppAndOnlyForItself(t *testing.T) {
	s, ctx := testService(t), context.Background()
	robin, _ := s.CreateAccount(ctx, "Robin", goodPassword)
	s.CreateAccount(ctx, "Jules", goodPassword)
	here := mustLogin(t, s, "Robin", "Phone")
	other := mustLogin(t, s, "Jules", "Jules phone")
	p, _ := s.Authenticate(ctx, here.Token)
	jp, _ := s.Authenticate(ctx, other.Token)

	if err := s.ReportApp(ctx, robin.ID, p.DeviceID, "android", "1.0.0-alpha.9"); err != nil {
		t.Fatal(err)
	}
	list, _ := s.MyDevices(ctx, robin.ID)
	if len(list) != 1 || list[0].App != "android" || list[0].Version != "1.0.0-alpha.9" {
		t.Fatalf("%+v", list)
	}
	if err := s.ReportApp(ctx, robin.ID, jp.DeviceID, "android", "9.9"); err == nil {
		t.Fatal("changed another account's device")
	}
	for _, bad := range [][2]string{{"", "1"}, {"android", ""}, {"android", "1.0\nroot"}, {"<b>", "1"}, {"android", strings.Repeat("1", 41)}} {
		if err := s.ReportApp(ctx, robin.ID, p.DeviceID, bad[0], bad[1]); err != ErrBadApp {
			t.Errorf("%q accepted: %v", bad, err)
		}
	}
}
