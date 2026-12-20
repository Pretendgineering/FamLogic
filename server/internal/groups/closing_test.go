package groups

import (
	"context"
	"errors"
	"testing"
	"time"
)

func twoAdmins(t *testing.T) (*env, string) {
	t.Helper()
	e := newEnv(t)
	ctx := context.Background()
	inv, _ := e.s.Invite(ctx, e.jules, e.group)
	r, err := e.s.Accept(ctx, e.robin, inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.SetAdmin(ctx, e.jules, e.group, r.MembershipID, true, true); err != nil {
		t.Fatal(err)
	}
	return e, r.MembershipID
}

func state(t *testing.T, e *env, acc string) Summary {
	t.Helper()
	x, err := e.s.Switch(context.Background(), acc, e.group)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func TestArchiveAndReactivate(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if err := e.s.Archive(ctx, e.jules, e.group, false); !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("unconfirmed: %v", err)
	}
	if err := e.s.Archive(ctx, e.robin, e.group, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("outsider: %v", err)
	}
	if err := e.s.Archive(ctx, e.jules, e.group, true); err != nil {
		t.Fatal(err)
	}
	if !state(t, e, e.jules).Archived {
		t.Fatal("archived group stays readable and flagged")
	}
	if _, err := e.s.Invite(ctx, e.jules, e.group); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("archived group takes no invitations: %v", err)
	}
	if err := e.s.Reactivate(ctx, e.jules, e.group, true); err != nil {
		t.Fatal(err)
	}
	if state(t, e, e.jules).Archived {
		t.Fatal("reactivated")
	}
	if err := e.s.Reactivate(ctx, e.jules, e.group, true); !errors.Is(err, ErrWrongState) {
		t.Fatalf("reactivate active: %v", err)
	}
}

func TestDeletionNeedsSecondAdmin(t *testing.T) {
	e, _ := twoAdmins(t)
	ctx := context.Background()
	if err := e.s.RequestDeletion(ctx, e.jules, e.group, true); err != nil {
		t.Fatal(err)
	}
	if s := state(t, e, e.jules).DeletionState; s != "requested" {
		t.Fatalf("one admin alone must not finalize: %q", s)
	}
	if err := e.s.ApproveDeletion(ctx, e.jules, e.group, true); !errors.Is(err, ErrNeedsSecondAdmin) {
		t.Fatalf("self approval: %v", err)
	}
	if err := e.s.ApproveDeletion(ctx, e.robin, e.group, true); err != nil {
		t.Fatal(err)
	}
	if s := state(t, e, e.robin).DeletionState; s != "recovering" {
		t.Fatalf("after approval: %q", s)
	}
}

func TestSingleAdminDeletesAtOnceAndRecovers(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if err := e.s.RequestDeletion(ctx, e.jules, e.group, true); err != nil {
		t.Fatal(err)
	}
	if s := state(t, e, e.jules).DeletionState; s != "recovering" {
		t.Fatalf("%q", s)
	}
	*e.now = e.now.Add(29 * 24 * time.Hour)
	if n, _ := e.s.PurgeExpired(ctx); n != 0 {
		t.Fatal("purged inside the recovery period")
	}
	if err := e.s.CancelDeletion(ctx, e.jules, e.group, true); err != nil {
		t.Fatalf("restore inside recovery: %v", err)
	}
	if s := state(t, e, e.jules).DeletionState; s != "" {
		t.Fatalf("restored: %q", s)
	}
}

func TestPurgeAfterRecoveryKeepsAccounts(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.s.RequestDeletion(ctx, e.jules, e.group, true)
	*e.now = e.now.Add(31 * 24 * time.Hour)
	if err := e.s.CancelDeletion(ctx, e.jules, e.group, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("restore after recovery: %v", err)
	}
	n, err := e.s.PurgeExpired(ctx)
	if err != nil || n != 1 {
		t.Fatalf("purge: %d %v", n, err)
	}
	if _, err := e.s.Switch(ctx, e.jules, e.group); !errors.Is(err, ErrNotFound) {
		t.Fatalf("group gone: %v", err)
	}
	var accounts int
	e.s.DB.QueryRow(`SELECT COUNT(*) FROM accounts`).Scan(&accounts)
	if accounts != 3 {
		t.Fatalf("accounts must survive, have %d", accounts)
	}
}

func TestCustomRecoveryPeriod(t *testing.T) {
	e := newEnv(t)
	e.s.RecoveryPeriod = 24 * time.Hour
	ctx := context.Background()
	e.s.RequestDeletion(ctx, e.jules, e.group, true)
	*e.now = e.now.Add(25 * time.Hour)
	if n, _ := e.s.PurgeExpired(ctx); n != 1 {
		t.Fatal("configured period not used")
	}
}
