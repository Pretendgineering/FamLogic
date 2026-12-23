package tasks

import (
	"context"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
)

type noticeLog struct{ got []notify.Notice }

func (n *noticeLog) Notify(_ context.Context, x notify.Notice) (notify.Outcome, int, error) {
	n.got = append(n.got, x)
	return notify.Alert, 1, nil
}

func TestATaskReminderGoesOnceAndIsHeldForADayThatDoesNotFit(t *testing.T) {
	f, ctx := newFx(t)
	log := &noticeLog{}
	f.t.Notify = log
	f.t.Kind = func(_ context.Context, _, member, _ string) (string, string, error) {
		if member == f.caseyMem {
			return "kind_school", "", nil
		}
		return "", "", nil
	}
	tk, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Pack the swim bag", Due: "2026-12-28T15:00:00Z", Assignees: []string{f.robinMem, f.caseyMem},
		Reminders: []int{60}, ExceptKinds: []string{"kind_school"}, ChangeID: "r1"})
	if err != nil || len(tk.Reminders) != 1 || len(tk.ExceptKinds) != 1 {
		t.Fatalf("%+v %v", tk, err)
	}
	at := func(s string) time.Time { x, _ := time.Parse(time.RFC3339, s); return x }
	if n, err := f.t.SweepReminders(ctx, at("2026-12-28T13:00:00Z")); err != nil || n != 0 {
		t.Fatalf("too early: %d %v", n, err)
	}
	if n, err := f.t.SweepReminders(ctx, at("2026-12-28T14:05:00Z")); err != nil || n != 1 || log.got[0].AccountID != "acc_robin" {
		t.Fatalf("only Robin is reminded: %d %v %+v", n, err, log.got)
	}
	if n, err := f.t.SweepReminders(ctx, at("2026-12-28T14:10:00Z")); err != nil || n != 0 {
		t.Fatalf("never twice: %d %v", n, err)
	}
	if held, err := f.t.HeldReminders(ctx, f.casey, tk.ID); err != nil || len(held) != 1 || held[0] != "2026-12-28T15:00:00Z" {
		t.Fatalf("Casey sees it was held: %v %v", held, err)
	}
	if held, _ := f.t.HeldReminders(ctx, f.robin, tk.ID); len(held) != 0 {
		t.Fatalf("Robin had none held: %v", held)
	}
	if _, err := f.t.Create(ctx, f.robin, CreateInput{Title: "Too many", Reminders: []int{1, 2, 3, 4, 5, 6}, ChangeID: "r2"}); err == nil {
		t.Fatal("six reminders should be refused")
	}
}
