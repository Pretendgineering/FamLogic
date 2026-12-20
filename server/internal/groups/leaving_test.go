package groups

import (
	"context"
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/journal"
)

func TestFounderLeavesAfterAppointing(t *testing.T) {
	e, robinMem := twoAdmins(t)
	ctx := context.Background()
	jm, _ := e.s.Switch(ctx, e.jules, e.group)
	// 03B acceptance example: the founder leaves without transferring a title...
	if err := e.s.Leave(ctx, e.jules, e.group); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.Switch(ctx, e.jules, e.group); !errors.Is(err, ErrNotFound) {
		t.Fatalf("left member still sees the group: %v", err)
	}
	// ...and the remaining admin cannot leave while the group continues.
	if err := e.s.Leave(ctx, e.robin, e.group); !errors.Is(err, ErrLastGroupAdmin) {
		t.Fatalf("last admin leaving: %v", err)
	}
	if err := e.s.Remove(ctx, e.robin, e.group, jm.MembershipID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("removing someone already gone: %v", err)
	}
	if err := e.s.Remove(ctx, e.robin, e.group, robinMem); !errors.Is(err, ErrCannotRemoveSelf) {
		t.Fatalf("remove self: %v", err)
	}
}

func TestRemoveRules(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	inv, _ := e.s.Invite(ctx, e.jules, e.group)
	r, _ := e.s.Accept(ctx, e.robin, inv.Token, "Robin")
	if err := e.s.Remove(ctx, e.robin, e.group, r.MembershipID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("member removing: %v", err)
	}
	if err := e.s.Remove(ctx, e.casey, e.group, r.MembershipID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("outsider removing: %v", err)
	}
	if err := e.s.Remove(ctx, e.jules, e.group, r.MembershipID); err != nil {
		t.Fatal(err)
	}
	entries, err := journal.After(ctx, e.s.DB, e.group, 0, 10)
	if err != nil || len(entries) != 1 || entries[0].Kind != "membership.removed" {
		t.Fatalf("journal: %+v %v", entries, err)
	}
	// A removed member can be invited back (reinstated).
	inv2, _ := e.s.Invite(ctx, e.jules, e.group)
	if _, err := e.s.Accept(ctx, e.robin, inv2.Token, "Robin"); err != nil {
		t.Fatalf("reinstate: %v", err)
	}
}

func TestLastAdminMayLeaveADeletingGroup(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if err := e.s.RequestDeletion(ctx, e.jules, e.group, true); err != nil {
		t.Fatal(err)
	}
	if err := e.s.Leave(ctx, e.jules, e.group); err != nil {
		t.Fatalf("leaving a group being deleted: %v", err)
	}
}
