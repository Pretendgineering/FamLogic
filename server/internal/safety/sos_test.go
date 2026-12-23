package safety

import (
	"errors"
	"testing"
	"time"
)

func TestSOSTellsEveryContactUrgentlyAndKeepsSentApartFromAnswered(t *testing.T) {
	f, ctx := newFx(t)
	contactsOf(f, t, ContactInput{f.julesMem, RolePrimary}, ContactInput{f.patMem, RoleEscalation})
	x, err := f.c.StartSOS(ctx, f.robin, "Lost on the trail", false)
	if err != nil || x.State != SOSActive || len(x.Recipients) != 2 || len(f.sent) != 2 {
		t.Fatalf("start: %v %+v %v", err, x, f.sent)
	}
	for _, s := range f.sent {
		if s.priority != "urgent" {
			t.Fatalf("an SOS is urgent so it gets through quiet hours: %+v", s)
		}
	}
	for _, r := range x.Recipients {
		if r.State != Sent || r.Response != "" {
			t.Fatalf("sent is not answered: %+v", r)
		}
	}
	jx, _ := f.c.SOSList(ctx, f.jules)
	if len(jx) != 1 || len(jx[0].Recipients) != 1 || jx[0].Note != "Lost on the trail" {
		t.Fatalf("a contact sees the SOS and only their own row: %+v", jx)
	}
	got, err := f.c.RespondSOS(ctx, f.jules, x.ID, ResponseOnMyWay, 15)
	if err != nil || got.Recipients[0].Response != ResponseOnMyWay || got.Recipients[0].EtaMin != 15 {
		t.Fatalf("on my way with my own estimate: %v %+v", err, got)
	}
	if _, err := f.c.RespondSOS(ctx, f.jules, x.ID, ResponseOnMyWay, 0); !errors.Is(err, ErrBad) {
		t.Fatalf("on my way needs an estimate: %v", err)
	}
	mine, _ := f.c.SOSList(ctx, f.robin)
	answered := 0
	for _, r := range mine[0].Recipients {
		if r.Response != "" {
			answered++
		}
	}
	if answered != 1 {
		t.Fatalf("the person sees exactly who answered: %+v", mine[0].Recipients)
	}
	if _, err := f.c.RespondSOS(ctx, f.pat, "sfs_nope", ResponseSeen, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unknown SOS: %v", err)
	}
}

func TestSOSRetriesAreOneAndPressingAgainResendsOnlyToThoseWhoHaveNotAnswered(t *testing.T) {
	f, ctx := newFx(t)
	contactsOf(f, t, ContactInput{f.julesMem, RolePrimary}, ContactInput{f.patMem, RolePrimary})
	a, _ := f.c.StartSOS(ctx, f.robin, "", false)
	b2, _ := f.c.StartSOS(ctx, f.robin, "", false)
	if a.ID != b2.ID || len(f.sent) != 2 {
		t.Fatalf("a phone retry within a minute is the same SOS and sends nothing more: %v %v", b2.ID, f.sent)
	}
	f.c.RespondSOS(ctx, f.jules, a.ID, ResponseSeen, 0)
	*f.now = f.now.Add(61 * time.Second)
	f.sent = nil
	c, _ := f.c.StartSOS(ctx, f.robin, "", false)
	if c.ID != a.ID || len(f.sent) != 1 || f.sent[0].account != "acc_pat" {
		t.Fatalf("pressing again re-sends only to the one who has not answered: %v", f.sent)
	}
}

func TestPracticeSOSSendsNothingAndNeverCountsAsReal(t *testing.T) {
	f, ctx := newFx(t)
	contactsOf(f, t, ContactInput{f.julesMem, RolePrimary})
	p, err := f.c.StartSOS(ctx, f.robin, "", true)
	if err != nil || !p.Practice || len(f.sent) != 0 || p.Recipients[0].State != Simulated {
		t.Fatalf("practice is only recorded: %v %+v %v", err, p, f.sent)
	}
	r, err := f.c.StartSOS(ctx, f.robin, "", false)
	if err != nil || r.ID == p.ID || len(f.sent) != 1 {
		t.Fatalf("a real SOS is separate from an active practice one: %v %+v %v", err, r, f.sent)
	}
}

func TestSOSWithNoContactsSaysNobodyWasToldAndResolveTellsThemTheEnded(t *testing.T) {
	f, ctx := newFx(t)
	x, err := f.c.StartSOS(ctx, f.robin, "", false)
	if err != nil || len(x.Recipients) != 0 || len(f.sent) != 0 {
		t.Fatalf("with nobody chosen it is recorded and the answer shows nobody was told: %v %+v", err, x)
	}
	contactsOf(f, t, ContactInput{f.julesMem, RolePrimary})
	y, _ := f.c.StartSOS(ctx, f.robin, "", false) // same active SOS; re-send is held by the one-minute rule
	if y.ID != x.ID {
		t.Fatal("still the same SOS")
	}
	*f.now = f.now.Add(2 * time.Minute)
	f.c.StartSOS(ctx, f.robin, "", false)
	f.sent = nil
	if _, err := f.c.ResolveSOS(ctx, f.jules, x.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("only the person ends it: %v", err)
	}
	done, err := f.c.ResolveSOS(ctx, f.robin, x.ID)
	if err != nil || done.State != SOSResolved || len(f.sent) != 1 || f.sent[0].priority != "important" {
		t.Fatalf("resolved and the contact told it ended: %v %+v %v", err, done, f.sent)
	}
	if _, err := f.c.RespondSOS(ctx, f.jules, x.ID, ResponseSeen, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no answering an ended SOS: %v", err)
	}
}
