package groups

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSuspendBlocksOnlyThisGroupAndKeepsPlace(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	inv, _ := e.s.Invite(ctx, e.jules, e.group)
	r, _ := e.s.Accept(ctx, e.robin, inv.Token, "Robin")
	lake, err := e.s.Create(ctx, e.robin, "Lake", "Robin")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.s.Suspend(ctx, e.robin, e.group, r.MembershipID, "x", nil, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("member suspending: %v", err)
	}
	if err := e.s.Suspend(ctx, e.jules, e.group, r.MembershipID, "grounded", nil, false); !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("unconfirmed: %v", err)
	}
	if err := e.s.Suspend(ctx, e.jules, e.group, r.MembershipID, "grounded", nil, true); err != nil {
		t.Fatal(err)
	}
	if x, _ := e.s.Switch(ctx, e.robin, e.group); !x.Suspended {
		t.Fatal("Robin should see the suspension")
	}
	if _, err := e.s.Members(ctx, e.robin, e.group); !errors.Is(err, ErrSuspended) {
		t.Fatalf("suspended member listing members: %v", err)
	}
	// Lake is unaffected, and Robin is still a member of Cedar.
	if x, err := e.s.Switch(ctx, e.robin, lake.GroupID); err != nil || x.Suspended {
		t.Fatalf("Lake: %+v %v", x, err)
	}
	ms, _ := e.s.Members(ctx, e.jules, e.group)
	seen := false
	for _, m := range ms {
		if m.MembershipID == r.MembershipID && m.Suspended {
			seen = true
		}
	}
	if !seen {
		t.Fatal("admins should see who is suspended")
	}
	if err := e.s.Reinstate(ctx, e.jules, e.group, r.MembershipID, true); err != nil {
		t.Fatal(err)
	}
	x, _ := e.s.Switch(ctx, e.robin, e.group)
	if x.Suspended || x.MembershipID != r.MembershipID || x.DisplayName != "Robin" {
		t.Fatalf("same place after reinstating: %+v", x)
	}
	if err := e.s.Reinstate(ctx, e.jules, e.group, r.MembershipID, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("reinstate twice: %v", err)
	}
}

func TestSuspensionRulesAndExpiry(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	jm, _ := e.s.Switch(ctx, e.jules, e.group)
	if err := e.s.Suspend(ctx, e.jules, e.group, jm.MembershipID, "", nil, true); !errors.Is(err, ErrWrongState) {
		t.Fatalf("suspend self or an admin: %v", err)
	}
	inv, _ := e.s.Invite(ctx, e.jules, e.group)
	r, _ := e.s.Accept(ctx, e.robin, inv.Token, "Robin")
	past := e.now.Add(-time.Hour)
	if err := e.s.Suspend(ctx, e.jules, e.group, r.MembershipID, "", &past, true); err == nil {
		t.Fatal("an end in the past should be refused")
	}
	until := e.now.Add(48 * time.Hour)
	if err := e.s.Suspend(ctx, e.jules, e.group, r.MembershipID, "weekend", &until, true); err != nil {
		t.Fatal(err)
	}
	*e.now = e.now.Add(49 * time.Hour)
	if x, _ := e.s.Switch(ctx, e.robin, e.group); x.Suspended {
		t.Fatal("suspension should end by itself at its expiry")
	}
}

func TestSuspendedAdminCannotActAndRemovalStillSeparate(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	inv, _ := e.s.Invite(ctx, e.jules, e.group)
	r, _ := e.s.Accept(ctx, e.robin, inv.Token, "Robin")
	e.s.Suspend(ctx, e.jules, e.group, r.MembershipID, "", nil, true)
	if _, err := e.s.Invite(ctx, e.robin, e.group); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("suspended member inviting: %v", err)
	}
	if err := e.s.Remove(ctx, e.jules, e.group, r.MembershipID); err != nil {
		t.Fatalf("a suspended member can still be removed: %v", err)
	}
}
