package chores

import (
	"context"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

type pingLog struct{ got []notify.Notice }

func (p *pingLog) Notify(_ context.Context, n notify.Notice) (notify.Outcome, int, error) {
	p.got = append(p.got, n)
	return notify.Alert, 1, nil
}

func TestAChoreTiedToAPlaceRemindsOnlyWhoseTurnItIsWhileItIsStillToDo(t *testing.T) {
	f, ctx := newFx(t)
	log := &pingLog{}
	f.t.Notify = log
	f.t.PlaceKnown = func(_ context.Context, _ records.Actor, p string) bool { return p == "pl_pharmacy" }
	f.t.ChoreFor = f.c.OpenFor
	task, err := f.t.Create(ctx, f.jules, tasks.CreateInput{Title: "Pick up the paper", Recurrence: &tasks.Recurrence{Rule: "FREQ=DAILY"}, PlaceID: "pl_pharmacy", ChangeID: "c-paper", Audience: &everyone})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Configure(ctx, f.jules, task.ID, Settings{Mode: ModeFixed, Members: []string{f.caseyMem}, Zone: "UTC", Start: "2026-12-20T09:00:00", Rule: "FREQ=DAILY"}); err != nil {
		t.Fatal(err)
	}
	// Before the occurrence has opened there is nothing to remind about.
	if n, _ := f.t.Arrived(ctx, f.group, "acc_casey", "pl_pharmacy"); n != 0 {
		t.Fatalf("nothing is due yet: %d", n)
	}
	f.tick(t, at(9, 1))
	if n, _ := f.t.Arrived(ctx, f.group, "acc_robin", "pl_pharmacy"); n != 0 {
		t.Fatalf("someone whose turn it is not is not reminded, even though the chore is theirs to create: %d", n)
	}
	if n, _ := f.t.Arrived(ctx, f.group, "acc_jules", "pl_pharmacy"); n != 0 {
		t.Fatalf("the person who made it is not reminded either: %d", n)
	}
	if n, err := f.t.Arrived(ctx, f.group, "acc_casey", "pl_pharmacy"); err != nil || n != 1 {
		t.Fatalf("the person whose turn it is is: %d %v", n, err)
	}
	f.tick(t, at(9, 11))
	if n, _ := f.t.Arrived(ctx, f.group, "acc_casey", "pl_pharmacy"); n != 0 {
		t.Fatalf("not twice in half an hour: %d", n)
	}
	f.tick(t, at(9, 40))
	occ := f.open(t, f.casey)
	if len(occ) != 1 {
		t.Fatalf("one open: %+v", occ)
	}
	if _, err := f.c.Complete(ctx, f.casey, occ[0].ID, CompleteInput{ChangeID: "paper-done"}); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.t.Arrived(ctx, f.group, "acc_casey", "pl_pharmacy"); n != 0 {
		t.Fatalf("once it is done, arriving reminds nobody: %d", n)
	}
}
