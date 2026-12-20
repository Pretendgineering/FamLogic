package identity

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
)

// family sets up Cedar (Jules admin; Robin member) and Lake (Casey admin),
// and signs each person in on one device.
type family struct {
	s                            *Service
	jules, robin, casey          Principal
	julesTok, robinTok, caseyTok string
}

func newFamily(t *testing.T) *family {
	t.Helper()
	s, ctx := testService(t), context.Background()
	boot, err := s.Bootstrap(ctx, input("Jules"))
	if err != nil {
		t.Fatal(err)
	}
	robin, _ := s.CreateAccount(ctx, "Robin", goodPassword)
	casey, _ := s.CreateAccount(ctx, "Casey", goodPassword)
	groups.AddMembership(ctx, s.DB, boot.Group.ID, robin.ID, "Robin", false, s.Now())
	lake, _ := groups.CreateGroup(ctx, s.DB, "Lake", s.Now())
	groups.AddMembership(ctx, s.DB, lake.ID, casey.ID, "Casey", true, s.Now())

	f := &family{s: s, julesTok: boot.Session.Token}
	f.jules, _ = s.Authenticate(ctx, f.julesTok)
	rs := mustLogin(t, s, "Robin", "Old tablet")
	f.robinTok = rs.Token
	f.robin, _ = s.Authenticate(ctx, rs.Token)
	cs := mustLogin(t, s, "Casey", "Casey phone")
	f.caseyTok = cs.Token
	f.casey, _ = s.Authenticate(ctx, cs.Token)
	return f
}

func TestParentPairsAReplacementTablet(t *testing.T) {
	f := newFamily(t)
	ctx := context.Background()
	accountsBefore, membersBefore := count(t, f.s, "accounts"), count(t, f.s, "memberships")

	pc, err := f.s.CreatePairingCode(ctx, f.jules, f.robin.AccountID) // an admin pairs Robin's tablet
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.ReplaceAll(pc.Code, " ", "")) != 8 {
		t.Fatalf("code %q", pc.Code)
	}
	sess, err := f.s.RedeemPairingCode(ctx, pc.Code, "New tablet", "tablet")
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.s.Authenticate(ctx, sess.Token)
	if err != nil || p.AccountID != f.robin.AccountID || p.Username != "Robin" {
		t.Fatalf("the new device is not Robin's: %+v %v", p, err)
	}
	if count(t, f.s, "accounts") != accountsBefore || count(t, f.s, "memberships") != membersBefore {
		t.Fatal("pairing created an account or a membership")
	}
	// The code cannot be used again.
	if _, err := f.s.RedeemPairingCode(ctx, pc.Code, "Second", "tablet"); err != ErrInvalidCode {
		t.Fatalf("reused code: %v", err)
	}
	// Signing out Robin's other devices leaves unrelated family sessions alone.
	if n, err := f.s.LogoutOthers(ctx, p); err != nil || n != 1 {
		t.Fatalf("signed out %d, err %v", n, err)
	}
	if _, err := f.s.Authenticate(ctx, f.robinTok); err != ErrNotSignedIn {
		t.Fatal("Robin's old tablet still works")
	}
	for name, tok := range map[string]string{"Jules": f.julesTok, "Casey": f.caseyTok, "Robin's new tablet": sess.Token} {
		if _, err := f.s.Authenticate(ctx, tok); err != nil {
			t.Fatalf("%s was signed out: %v", name, err)
		}
	}
}

func TestWhoMayMakeACode(t *testing.T) {
	f := newFamily(t)
	ctx := context.Background()
	if _, err := f.s.CreatePairingCode(ctx, f.robin, ""); err != nil {
		t.Fatalf("pairing for yourself: %v", err)
	}
	cases := map[string]struct {
		by     Principal
		target string
	}{
		"a member for another member":          {f.robin, f.jules.AccountID},
		"an admin of another group":            {f.casey, f.robin.AccountID},
		"an admin for a stranger to the group": {f.jules, f.casey.AccountID},
	}
	for name, c := range cases {
		if _, err := f.s.CreatePairingCode(ctx, c.by, c.target); err != ErrNotAllowed {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.s.CreatePairingCode(ctx, f.jules, "acc_does_not_exist"); err != ErrNotAllowed {
		t.Errorf("unknown account: %v", err)
	}
}

func TestCodesExpireAfterFifteenMinutes(t *testing.T) {
	f := newFamily(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	f.s.Now = func() time.Time { return now }
	pc, _ := f.s.CreatePairingCode(ctx, f.robin, "")
	now = now.Add(PairingCodeLifetime - time.Second)
	if _, err := f.s.RedeemPairingCode(ctx, pc.Code, "On time", "phone"); err != nil {
		t.Fatalf("a code just before expiry: %v", err)
	}
	pc2, _ := f.s.CreatePairingCode(ctx, f.robin, "")
	sessionsBefore := count(t, f.s, "sessions")
	now = now.Add(PairingCodeLifetime + time.Second)
	if _, err := f.s.RedeemPairingCode(ctx, pc2.Code, "Late", "phone"); err != ErrInvalidCode {
		t.Fatalf("an expired code: %v", err)
	}
	if count(t, f.s, "sessions") != sessionsBefore {
		t.Fatal("an expired code enrolled a device")
	}
	if _, err := f.s.Authenticate(ctx, f.julesTok); err != nil {
		t.Fatalf("an expired code destroyed a session: %v", err)
	}
}

func TestRevokedCodeEnrollsNothing(t *testing.T) {
	f := newFamily(t)
	ctx := context.Background()
	pc, _ := f.s.CreatePairingCode(ctx, f.robin, "")
	if err := f.s.RevokePairingCode(ctx, f.jules, pc.ID); err == nil {
		t.Fatal("someone else revoked a code")
	}
	if err := f.s.RevokePairingCode(ctx, f.robin, pc.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.RedeemPairingCode(ctx, pc.Code, "Late", "phone"); err != ErrInvalidCode {
		t.Fatalf("a revoked code: %v", err)
	}
}

func TestOnlyOneOfTwoRacingRedemptionsWins(t *testing.T) {
	f := newFamily(t)
	ctx := context.Background()
	pc, _ := f.s.CreatePairingCode(ctx, f.robin, "")
	var wg sync.WaitGroup
	results := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.s.RedeemPairingCode(ctx, pc.Code, "Racer", "phone")
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("%d redemptions succeeded, want 1", wins)
	}
}

func TestGuessingIsThrottled(t *testing.T) {
	f := newFamily(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	f.s.Now = func() time.Time { return now }
	for i := 0; i < maxFailures; i++ {
		if _, err := f.s.RedeemPairingCode(ctx, "00000000", "Guesser", "phone"); err != ErrInvalidCode {
			t.Fatalf("guess %d: %v", i, err)
		}
	}
	pc, _ := f.s.CreatePairingCode(ctx, f.robin, "")
	if _, err := f.s.RedeemPairingCode(ctx, pc.Code, "Real", "phone"); err != ErrTooManyTries {
		t.Fatalf("after many wrong guesses: %v", err)
	}
	now = now.Add(failureWindow + time.Second)
	if _, err := f.s.RedeemPairingCode(ctx, pc.Code, "Real", "phone"); err != nil {
		t.Fatalf("after the wait: %v", err)
	}
}

func TestCodeIsStoredOnlyAsAHashAndAcceptsSeparators(t *testing.T) {
	f := newFamily(t)
	ctx := context.Background()
	pc, _ := f.s.CreatePairingCode(ctx, f.robin, "")
	plain := strings.ReplaceAll(pc.Code, " ", "")
	var stored string
	f.s.DB.QueryRow(`SELECT code_hash FROM pairing_codes WHERE id = ?`, pc.ID).Scan(&stored)
	if strings.Contains(stored, plain) {
		t.Fatal("the code is stored in plain text")
	}
	if _, err := f.s.RedeemPairingCode(ctx, plain[:4]+"-"+plain[4:], "Dashed", "phone"); err != nil {
		t.Fatalf("a code typed with a dash: %v", err)
	}
	for _, bad := range []string{"", "1234", "abcd efgh", "123456789"} {
		if _, err := f.s.RedeemPairingCode(ctx, bad, "x", "phone"); err != ErrInvalidCode {
			t.Errorf("code %q: %v", bad, err)
		}
	}
}
