package identity

import (
	"context"
	"errors"
	"testing"
	"time"
)

// fakeSealer is a stand-in for the key hierarchy: it only needs to round-trip.
type fakeSealer struct{}

func (fakeSealer) Seal(_ context.Context, _, _ string, p, aad []byte) ([]byte, error) {
	return append(append([]byte{}, aad...), p...), nil
}
func (fakeSealer) Open(_ context.Context, _, _ string, sealed, aad []byte) ([]byte, error) {
	return sealed[len(aad):], nil
}

// RFC 6238 appendix B: secret "12345678901234567890", SHA-1, T = 59 s gives
// 94287082; the six-digit code is its last six digits.
func TestTOTPMatchesRFC6238(t *testing.T) {
	secret := []byte("12345678901234567890")
	for _, c := range []struct {
		unix int64
		want string
	}{{59, "287082"}, {1111111109, "081804"}, {1111111111, "050471"}, {1234567890, "005924"}, {2000000000, "279037"}} {
		if got := totpCode(secret, c.unix/30); got != c.want {
			t.Errorf("T=%d: got %s, want %s", c.unix, got, c.want)
		}
	}
}

func codeNow(t *testing.T, f *adminFx, setup TOTPSetup) string {
	t.Helper()
	secret, err := b32.DecodeString(setup.Secret)
	if err != nil {
		t.Fatal(err)
	}
	return totpCode(secret, f.now.Unix()/30)
}

func TestOptionalSecondFactorFlow(t *testing.T) {
	f := newAdminFx(t)
	f.s.Sealer = fakeSealer{}
	ctx := context.Background()
	elevLimit = elevationLimiter{}

	// Never required: with it off, the password alone elevates.
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, ""); err != nil {
		t.Fatalf("password only: %v", err)
	}
	f.s.EndElevation(ctx, f.admin)

	if _, err := f.s.TOTPBegin(ctx, f.admin, "wrong password here"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("setup needs the password: %v", err)
	}
	setup, err := f.s.TOTPBegin(ctx, f.admin, goodPassword)
	if err != nil || setup.Secret == "" || setup.URL == "" {
		t.Fatalf("begin: %+v %v", setup, err)
	}
	if on, _ := f.s.TOTPEnabled(ctx, f.admin.AccountID); on {
		t.Fatal("nothing is on until a code is confirmed")
	}
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, ""); err != nil {
		t.Fatalf("a half-finished setup must not lock anyone out: %v", err)
	}
	f.s.EndElevation(ctx, f.admin)
	if _, err := f.s.TOTPConfirm(ctx, f.admin, "000000"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("wrong first code: %v", err)
	}
	codes, err := f.s.TOTPConfirm(ctx, f.admin, codeNow(t, f, setup))
	if err != nil || len(codes) != 10 {
		t.Fatalf("confirm: %v %v", codes, err)
	}

	// Now elevation needs a code.
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, ""); !errors.Is(err, ErrNeedCode) {
		t.Fatalf("no code: %v", err)
	}
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, "111111"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("wrong code: %v", err)
	}
	// The code used to confirm cannot be replayed within its step.
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, codeNow(t, f, setup)); !errors.Is(err, ErrBadCode) {
		t.Fatalf("replayed code: %v", err)
	}
	*f.now = f.now.Add(60 * time.Second)
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, codeNow(t, f, setup)); err != nil {
		t.Fatalf("fresh code: %v", err)
	}
	f.s.EndElevation(ctx, f.admin)
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, codeNow(t, f, setup)); !errors.Is(err, ErrBadCode) {
		t.Fatalf("the same code twice: %v", err)
	}

	// A recovery code covers a lost phone, once.
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, codes[0]); err != nil {
		t.Fatalf("recovery code: %v", err)
	}
	f.s.EndElevation(ctx, f.admin)
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, codes[0]); !errors.Is(err, ErrBadCode) {
		t.Fatalf("recovery code twice: %v", err)
	}

	// Turning it off needs the password and returns to password-only.
	if err := f.s.TOTPDisable(ctx, f.admin, "wrong password here"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("disable needs the password: %v", err)
	}
	if err := f.s.TOTPDisable(ctx, f.admin, goodPassword); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(11 * time.Minute)
	elevLimit = elevationLimiter{}
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, ""); err != nil {
		t.Fatalf("after turning it off: %v", err)
	}
}

func TestSecondFactorIsNeverRequiredToSignIn(t *testing.T) {
	f := newAdminFx(t)
	f.s.Sealer = fakeSealer{}
	ctx := context.Background()
	setup, _ := f.s.TOTPBegin(ctx, f.admin, goodPassword)
	f.s.TOTPConfirm(ctx, f.admin, codeNow(t, f, setup))
	if _, err := f.s.Login(ctx, "Jules", goodPassword, "Phone", "phone"); err != nil {
		t.Fatalf("signing in must not need the authenticator app: %v", err)
	}
}

func TestUnavailableWithoutASealer(t *testing.T) {
	f := newAdminFx(t)
	ctx := context.Background()
	if _, err := f.s.TOTPBegin(ctx, f.admin, goodPassword); !errors.Is(err, ErrTOTPUnavailable) {
		t.Fatalf("begin: %v", err)
	}
	if _, err := f.s.Elevate(ctx, f.admin, goodPassword, f.group, ""); err != nil {
		t.Fatalf("elevation still works: %v", err)
	}
}
