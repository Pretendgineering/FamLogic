package board

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
)

type sink struct{ got []notify.Notice }

func (k *sink) Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error) {
	k.got = append(k.got, n)
	var o notify.Outcome
	return o, 1, nil
}

func (k *sink) to(account string) []notify.Notice {
	var out []notify.Notice
	for _, n := range k.got {
		if n.AccountID == account {
			out = append(out, n)
		}
	}
	return out
}

// An acknowledgement deadline: a reminder in the last day, one more once it is overdue, the author
// told once with a count, nobody twice, and nobody who already acknowledged or cannot read it.
func TestAcknowledgementDeadlineReminders(t *testing.T) {
	f, ctx := newFx(t)
	k := &sink{}
	f.c.Notify = k
	fam, _ := f.c.CreateBoard(ctx, f.robin, BoardInput{Name: "Family", Audience: everyone(), ChangeID: "b1"})
	deadline := f.now.Add(48 * time.Hour).Format(time.RFC3339)
	if _, err := f.c.CreateNotice(ctx, f.robin, NoticeInput{BoardID: fam.ID, Title: "Pool rules", Text: "Walk", AckDeadline: deadline, ChangeID: "x"}); err == nil {
		t.Fatal("a deadline without required reading was accepted")
	}
	if _, err := f.c.CreateNotice(ctx, f.robin, NoticeInput{BoardID: fam.ID, Title: "Pool rules", Text: "Walk", Required: true, AckDeadline: f.now.Add(-time.Hour).Format(time.RFC3339), ChangeID: "y"}); err == nil {
		t.Fatal("a deadline in the past was accepted")
	}
	n, err := f.c.CreateNotice(ctx, f.robin, NoticeInput{BoardID: fam.ID, Title: "Pool rules", Text: "Walk", Required: true, AckDeadline: deadline, ChangeID: "n1"})
	if err != nil || n.AckDeadline != deadline {
		t.Fatalf("create: %+v %v", n, err)
	}
	// Two days out: too early for anything.
	if told, err := f.c.Sweep(ctx, *f.now); err != nil || told != 0 {
		t.Fatalf("too early: %d %v", told, err)
	}
	// Inside the last day: Jules is reminded, once. Casey (a child) cannot acknowledge, so is not asked.
	in := f.now.Add(30 * time.Hour)
	told, err := f.c.Sweep(ctx, in)
	if err != nil || told != 1 || len(k.to("acc_jules")) != 1 || len(k.to("acc_casey")) != 0 || len(k.to("acc_robin")) != 0 {
		t.Fatalf("reminders: %d %v %+v", told, err, k.got)
	}
	if again, _ := f.c.Sweep(ctx, in.Add(time.Hour)); again != 0 {
		t.Fatalf("a reminder was sent twice: %d", again)
	}
	if p := k.to("acc_jules")[0].Preview; !strings.Contains(p, "Pool rules") {
		t.Fatalf("the notice did not name the notice: %q", p)
	}
	// After the deadline Jules is told it is overdue and the author hears once.
	late := f.now.Add(50 * time.Hour)
	k.got = nil
	told, err = f.c.Sweep(ctx, late)
	if err != nil || told != 2 || len(k.to("acc_jules")) != 1 || len(k.to("acc_robin")) != 1 || len(k.to("acc_casey")) != 0 {
		t.Fatalf("overdue: %d %v %+v", told, err, k.got)
	}
	if again, _ := f.c.Sweep(ctx, late.Add(time.Hour)); again != 0 {
		t.Fatalf("overdue or escalation repeated: %d", again)
	}
	// Once Jules has acknowledged, nobody hears about it again, and a fresh notice with everyone
	// done never escalates.
	if err := f.c.Acknowledge(ctx, f.jules, n.ID); err != nil {
		t.Fatal(err)
	}
	k.got = nil
	done, err := f.c.CreateNotice(ctx, f.robin, NoticeInput{BoardID: fam.ID, Title: "Bins", Text: "Tuesday", Required: true, AckDeadline: f.now.Add(60 * time.Hour).Format(time.RFC3339), ChangeID: "n2"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.Acknowledge(ctx, f.jules, done.ID); err != nil {
		t.Fatal(err)
	}
	if again, _ := f.c.Sweep(ctx, f.now.Add(70*time.Hour)); again != 0 || len(k.got) != 0 {
		t.Fatalf("an acknowledged notice was chased: %d %+v", again, k.got)
	}
	// A long-overdue notice is left alone.
	if again, _ := f.c.Sweep(ctx, f.now.Add(30*24*time.Hour)); again != 0 {
		t.Fatalf("a very old notice was nudged: %d", again)
	}
}
