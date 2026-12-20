package identity

import (
	"context"
	"fmt"
	"sync"
	"testing"
)

func input(user string) BootstrapInput {
	return BootstrapInput{Username: user, Password: goodPassword, GroupName: "Cedar", DeviceName: "Setup laptop", DeviceKind: "web"}
}

func count(t *testing.T, s *Service, table string) int {
	t.Helper()
	var n int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestBootstrapCreatesEverythingOnce(t *testing.T) {
	s, ctx := testService(t), context.Background()
	if need, _ := s.SetupNeeded(ctx); !need {
		t.Fatal("a new server should need setup")
	}
	r, err := s.Bootstrap(ctx, input("Jules"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Account.Username != "Jules" || r.Group.Name != "Cedar" || !r.Membership.IsGroupAdmin || r.Membership.DisplayName != "Jules" || r.Session.Token == "" {
		t.Fatalf("unexpected result %+v", r)
	}
	if _, err := s.Authenticate(ctx, r.Session.Token); err != nil {
		t.Fatalf("the setup session does not work: %v", err)
	}
	for table, want := range map[string]int{"accounts": 1, "groups": 1, "memberships": 1, "server_admins": 1} {
		if got := count(t, s, table); got != want {
			t.Errorf("%s: %d rows, want %d", table, got, want)
		}
	}
	if need, _ := s.SetupNeeded(ctx); need {
		t.Fatal("setup should be closed")
	}
	if _, err := s.Bootstrap(ctx, input("Robin")); err != ErrAlreadySetUp {
		t.Fatalf("second setup: %v", err)
	}
	if got := count(t, s, "accounts"); got != 1 {
		t.Fatalf("second setup created an account: %d", got)
	}
}

func TestFailedSetupLeavesNothingAndStaysOpen(t *testing.T) {
	s, ctx := testService(t), context.Background()
	bad := input("x") // too short a username
	if _, err := s.Bootstrap(ctx, bad); err != ErrInvalidUsername {
		t.Fatalf("got %v", err)
	}
	for _, table := range []string{"accounts", "groups", "memberships", "server_admins", "sessions"} {
		if got := count(t, s, table); got != 0 {
			t.Errorf("%s kept %d rows after a failed setup", table, got)
		}
	}
	if need, _ := s.SetupNeeded(ctx); !need {
		t.Fatal("a failed setup closed setup")
	}
	if _, err := s.Bootstrap(ctx, input("Jules")); err != nil {
		t.Fatalf("setup after a failed attempt: %v", err)
	}
}

func TestConcurrentSetupHasExactlyOneOwner(t *testing.T) {
	s, ctx := testService(t), context.Background()
	const racers = 8
	var wg sync.WaitGroup
	results := make(chan error, racers)
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := s.Bootstrap(ctx, input(fmt.Sprintf("owner%d", i)))
			results <- err
		}(i)
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		switch err {
		case nil:
			wins++
		case ErrAlreadySetUp:
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if wins != 1 {
		t.Fatalf("%d setups succeeded, want exactly 1", wins)
	}
	for table, want := range map[string]int{"accounts": 1, "groups": 1, "memberships": 1, "server_admins": 1, "sessions": 1} {
		if got := count(t, s, table); got != want {
			t.Errorf("%s: %d rows, want %d", table, got, want)
		}
	}
}
