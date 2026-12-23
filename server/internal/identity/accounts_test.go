package identity

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// Cheap parameters keep the tests fast; production uses DefaultParams.
var testParams = Params{Memory: 8, Time: 1, Threads: 1}

func testService(t *testing.T) *Service {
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
	s, err := NewService(db, testParams, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const goodPassword = "correct horse battery"

func TestCreateAndVerify(t *testing.T) {
	s, ctx := testService(t), context.Background()
	a, err := s.CreateAccount(ctx, "Jules", goodPassword)
	if err != nil || !strings.HasPrefix(a.ID, "acc_") {
		t.Fatalf("create: %+v, %v", a, err)
	}
	got, err := s.Verify(ctx, "jules", goodPassword) // case-insensitive username
	if err != nil || got.ID != a.ID || got.Username != "Jules" {
		t.Fatalf("verify: %+v, %v", got, err)
	}
}

func TestWrongPasswordAndUnknownUserLookTheSame(t *testing.T) {
	s, ctx := testService(t), context.Background()
	s.CreateAccount(ctx, "Robin", goodPassword)
	_, e1 := s.Verify(ctx, "Robin", "not the password")
	_, e2 := s.Verify(ctx, "Nobody", goodPassword)
	if e1 != ErrBadCredentials || e2 != ErrBadCredentials {
		t.Fatalf("errors %v, %v", e1, e2)
	}
}

func TestUsernamesDifferingByCaseCollide(t *testing.T) {
	s, ctx := testService(t), context.Background()
	if _, err := s.CreateAccount(ctx, "Casey", goodPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAccount(ctx, "CASEY", goodPassword); err != ErrUsernameTaken {
		t.Fatalf("got %v, want ErrUsernameTaken", err)
	}
}

func TestInvalidInputIsRejected(t *testing.T) {
	s, ctx := testService(t), context.Background()
	for _, u := range []string{"", "ab", "has space", "-leading", strings.Repeat("x", 33), "naïve"} {
		if _, err := s.CreateAccount(ctx, u, goodPassword); err != ErrInvalidUsername {
			t.Errorf("username %q: %v", u, err)
		}
	}
	if _, err := s.CreateAccount(ctx, "Sam", "short"); err != ErrWeakPassword {
		t.Errorf("short password: %v", err)
	}
}

func TestOldParametersVerifyAndAreUpgraded(t *testing.T) {
	s, ctx := testService(t), context.Background()
	if _, err := s.CreateAccount(ctx, "Morgan", goodPassword); err != nil {
		t.Fatal(err)
	}
	s.Params = Params{Memory: 16, Time: 2, Threads: 1} // the operator raised the cost
	if _, err := s.Verify(ctx, "Morgan", goodPassword); err != nil {
		t.Fatalf("old hash no longer verifies: %v", err)
	}
	var hash string
	s.DB.QueryRow(`SELECT password_hash FROM accounts`).Scan(&hash)
	if !strings.Contains(hash, "m=16,t=2,p=1") {
		t.Fatalf("hash was not upgraded: %s", hash)
	}
	if _, err := s.Verify(ctx, "Morgan", goodPassword); err != nil {
		t.Fatalf("upgraded hash does not verify: %v", err)
	}
}

func TestStoredHashIsNeverThePassword(t *testing.T) {
	s, ctx := testService(t), context.Background()
	s.CreateAccount(ctx, "Avery", goodPassword)
	var hash string
	s.DB.QueryRow(`SELECT password_hash FROM accounts`).Scan(&hash)
	if strings.Contains(hash, goodPassword) || !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("unexpected stored value %q", hash)
	}
}

func TestMalformedHashFailsClosed(t *testing.T) {
	for _, h := range []string{"", "plain", "$argon2id$v=19$m=1,t=1,p=1$!!$!!", "$bcrypt$x$y$z$w"} {
		if ok, _, _ := verifyPassword("x", h); ok {
			t.Errorf("hash %q verified", h)
		}
	}
}
