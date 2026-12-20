package groups

import (
	"context"
	"errors"
	"sync"
	"testing"
)

func TestAppointAndFloor(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	inv, _ := e.s.Invite(ctx, e.jules, e.group)
	r, err := e.s.Accept(ctx, e.robin, inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	jm, _ := e.s.Switch(ctx, e.jules, e.group)
	if _, err := e.s.SetAdmin(ctx, e.robin, e.group, r.MembershipID, true, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("non-admin appointing: %v", err)
	}
	if _, err := e.s.SetAdmin(ctx, e.jules, e.group, r.MembershipID, true, false); !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("unconfirmed: %v", err)
	}
	if m, err := e.s.SetAdmin(ctx, e.jules, e.group, r.MembershipID, true, true); err != nil || !m.IsGroupAdmin {
		t.Fatalf("appoint: %+v %v", m, err)
	}
	// Equal authority: Robin can now remove Jules, but then Robin is the last one.
	if _, err := e.s.SetAdmin(ctx, e.robin, e.group, jm.MembershipID, false, true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.SetAdmin(ctx, e.robin, e.group, r.MembershipID, false, true); !errors.Is(err, ErrLastGroupAdmin) {
		t.Fatalf("last admin: %v", err)
	}
	var n int
	e.s.DB.QueryRow(`SELECT COUNT(*) FROM admin_appointments`).Scan(&n)
	if n != 2 {
		t.Fatalf("expected 2 logged changes (the refused one is not logged), got %d", n)
	}
}

func TestRacingDemotions(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	inv, _ := e.s.Invite(ctx, e.jules, e.group)
	r, _ := e.s.Accept(ctx, e.robin, inv.Token, "Robin")
	if _, err := e.s.SetAdmin(ctx, e.jules, e.group, r.MembershipID, true, true); err != nil {
		t.Fatal(err)
	}
	jm, _ := e.s.Switch(ctx, e.jules, e.group)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for _, c := range []struct{ actor, target string }{{e.jules, r.MembershipID}, {e.robin, jm.MembershipID}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.s.SetAdmin(ctx, c.actor, e.group, c.target, false, true); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("exactly one demotion should succeed, got %d", ok)
	}
	ms, _ := e.s.Members(ctx, e.jules, e.group)
	admins := 0
	for _, m := range ms {
		if m.IsGroupAdmin {
			admins++
		}
	}
	if admins != 1 {
		t.Fatalf("group must keep exactly one admin, has %d", admins)
	}
}

func TestMembersHiddenFromOutsiders(t *testing.T) {
	e := newEnv(t)
	if _, err := e.s.Members(context.Background(), e.robin, e.group); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outsider: %v", err)
	}
}
