package identity

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestAppPasswordsAreOnePerAppShownOnceAndStoppable(t *testing.T) {
	s, ctx := testService(t), context.Background()
	a, err := s.CreateAccount(ctx, "Jules", goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.CreateAccount(ctx, "Robin", goodPassword)
	ap, secret, err := s.CreateAppPassword(ctx, a.ID, "Phone calendar")
	if err != nil || !strings.HasPrefix(secret, AppPasswordPrefix) || ap.Name != "Phone calendar" {
		t.Fatalf("%v %q", err, secret)
	}
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM app_passwords WHERE secret_hash = ?`, secret).Scan(&n)
	if n != 0 {
		t.Fatal("the secret itself was stored")
	}
	got, err := s.AuthenticateAppPassword(ctx, "jules", secret, ScopeCalendar)
	if err != nil || got.ID != a.ID {
		t.Fatalf("%v %+v", err, got)
	}
	for name, c := range map[string][3]string{
		"wrong user":    {"Robin", secret, ScopeCalendar},
		"wrong secret":  {"Jules", secret + "x", ScopeCalendar},
		"wrong scope":   {"Jules", secret, "everything"},
		"main password": {"Jules", goodPassword, ScopeCalendar},
	} {
		if _, err := s.AuthenticateAppPassword(ctx, c[0], c[1], c[2]); !errors.Is(err, ErrAppPassword) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// It is not a login: it cannot open the rest of the account.
	if _, err := s.Login(ctx, "Jules", secret, "x", "web"); err == nil {
		t.Fatal("an app password signed in")
	}
	if list, _ := s.AppPasswords(ctx, a.ID); len(list) != 1 || list[0].LastUsedAt == nil {
		t.Fatalf("%+v", list)
	}
	if list, _ := s.AppPasswords(ctx, b.ID); len(list) != 0 {
		t.Fatal("another person's list")
	}
	if err := s.RevokeAppPassword(ctx, b.ID, ap.ID); !errors.Is(err, ErrNoAppPassword) {
		t.Fatalf("someone else stopped it: %v", err)
	}
	if err := s.RevokeAppPassword(ctx, a.ID, ap.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AuthenticateAppPassword(ctx, "Jules", secret, ScopeCalendar); !errors.Is(err, ErrAppPassword) {
		t.Fatalf("%v", err)
	}
	for i := 0; i < MaxAppPasswords; i++ {
		if _, _, err := s.CreateAppPassword(ctx, a.ID, "app"); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.CreateAppPassword(ctx, a.ID, "one more"); !errors.Is(err, ErrBadAppPassword) {
		t.Fatalf("%v", err)
	}
	if _, _, err := s.CreateAppPassword(ctx, b.ID, "  "); !errors.Is(err, ErrBadAppPassword) {
		t.Fatalf("%v", err)
	}
}
