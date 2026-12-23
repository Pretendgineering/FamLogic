package chat

import (
	"errors"
	"testing"
	"time"
)

func TestReportingNeedsAReasonReachesReviewersOnlyAndCannotBeDuplicated(t *testing.T) {
	f, ctx := newFx(t)
	f.c.SetModerator(ctx, f.jules, f.julesM, true)
	ch := channelOf(t, f)
	m, _ := f.c.Send(ctx, f.pat, ch, "something unkind")
	f.sent = nil
	if _, err := f.c.ReportMessage(ctx, f.sam, m.ID, "  "); !errors.Is(err, ErrBad) {
		t.Fatalf("a reason is needed: %v", err)
	}
	own, _ := f.c.Send(ctx, f.sam, ch, "mine")
	if _, err := f.c.ReportMessage(ctx, f.sam, own.ID, "x"); !errors.Is(err, ErrBad) {
		t.Fatalf("not my own message: %v", err)
	}
	f.sent = nil
	r, err := f.c.ReportMessage(ctx, f.sam, m.ID, "It was cruel")
	if err != nil || r.State != ReportOpen || r.Reporter != "Sam" || r.Reason != "It was cruel" || r.Conversation != KindChannel {
		t.Fatalf("report: %v %+v", err, r)
	}
	if len(f.sent) != 1 || f.sent[0].account != "acc_jules" {
		t.Fatalf("only reviewers other than the reporter and the sender are told, with no text: %v", f.sent)
	}
	if _, err := f.c.ReportMessage(ctx, f.sam, m.ID, "again"); !errors.Is(err, ErrBad) {
		t.Fatalf("one open report each: %v", err)
	}
	var blob []byte
	f.db.QueryRow(`SELECT reason_sealed FROM chat_reports`).Scan(&blob)
	if len(blob) == 0 || string(blob) == "It was cruel" {
		t.Fatal("the reason is sealed")
	}
	// a conversation I cannot read cannot be reported into
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	pm, _ := f.c.Send(ctx, f.pat, dm.ID, "private")
	if _, err := f.c.ReportMessage(ctx, f.sam, pm.ID, "nosy"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a message I cannot read: %v", err)
	}
}

func TestOnlyReviewersListAndOpenReportsAndTheyAreLogged(t *testing.T) {
	f, ctx := newFx(t)
	f.c.SetModerator(ctx, f.jules, f.julesM, true)
	ch := channelOf(t, f)
	m, _ := f.c.Send(ctx, f.pat, ch, "first words")
	f.c.Edit(ctx, f.pat, m.ID, "second words")
	r, _ := f.c.ReportMessage(ctx, f.sam, m.ID, "rude")
	if _, err := f.c.Reports(ctx, f.sam); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a teenager reviews nothing: %v", err)
	}
	if _, err := f.c.Review(ctx, f.robin, r.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("nor a child: %v", err)
	}
	l, err := f.c.Reports(ctx, f.jules)
	if err != nil || len(l) != 1 || l[0].Reason != "rude" {
		t.Fatalf("list: %v %+v", err, l)
	}
	rv, err := f.c.Review(ctx, f.jules, r.ID)
	if err != nil || rv.Text != "second words" || len(rv.Versions) != 1 || rv.Versions[0].Text != "first words" || !rv.Held || rv.Sender != "Pat" {
		t.Fatalf("a reviewer sees the message and its earlier text: %v %+v", err, rv)
	}
	if len(rv.Reads) != 1 || rv.Reads[0].Reviewer != "Jules" {
		t.Fatalf("the read is recorded: %+v", rv.Reads)
	}
	if _, err := f.c.Review(ctx, f.pat, r.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("not about my own message: %v", err)
	}
	if _, err := f.c.Review(ctx, f.jules, "rep_missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	rv, _ = f.c.Review(ctx, f.jules, r.ID)
	if len(rv.Reads) != 2 {
		t.Fatalf("every look is recorded: %+v", rv.Reads)
	}
}

func TestAReportedMessageIsHeldPastThirtyDaysUntilTheReportIsClosed(t *testing.T) {
	f, ctx := newFx(t)
	f.c.SetModerator(ctx, f.jules, f.julesM, true)
	ch := channelOf(t, f)
	m, _ := f.c.Send(ctx, f.pat, ch, "reported then deleted")
	r, _ := f.c.ReportMessage(ctx, f.sam, m.ID, "rude")
	if err := f.c.Delete(ctx, f.pat, m.ID, true); err != nil {
		t.Fatal(err)
	}
	f.tick(40 * 24 * time.Hour)
	if err := f.c.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	rv, err := f.c.Review(ctx, f.jules, r.ID)
	if err != nil || !rv.Held || rv.Text != "reported then deleted" || !rv.Deleted {
		t.Fatalf("the reported content is still there for review: %v %+v", err, rv)
	}
	got, _ := f.c.Messages(ctx, f.robin, ch, 0)
	if len(got) != 1 || !got[0].Deleted || got[0].Text != "" {
		t.Fatalf("while everyone else sees only the placeholder: %+v", got)
	}
	if _, err := f.c.Resolve(ctx, f.jules, r.ID, false); err != nil {
		t.Fatal(err)
	}
	f.c.Sweep(ctx)
	rv, _ = f.c.Review(ctx, f.jules, r.ID)
	if rv.Held || rv.Text != "" {
		t.Fatalf("once the report is closed the ordinary hold applies and it is emptied: %+v", rv)
	}
}

func TestAReviewerCanRemoveAMessageForEveryoneAndOnlyOnce(t *testing.T) {
	f, ctx := newFx(t)
	f.c.SetModerator(ctx, f.jules, f.julesM, true)
	ch := channelOf(t, f)
	f.tick(48 * time.Hour) // far outside the sender's own window
	m, _ := f.c.Send(ctx, f.pat, ch, "bad old message")
	f.tick(48 * time.Hour)
	r, _ := f.c.ReportMessage(ctx, f.sam, m.ID, "rude")
	if _, err := f.c.Resolve(ctx, f.sam, r.ID, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("not without the moderate action: %v", err)
	}
	if _, err := f.c.Resolve(ctx, f.pat, r.ID, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("not the sender: %v", err)
	}
	out, err := f.c.Resolve(ctx, f.jules, r.ID, true)
	if err != nil || out.State != ReportRemoved || out.ResolvedBy != "Jules" {
		t.Fatalf("removed: %v %+v", err, out)
	}
	got, _ := f.c.Messages(ctx, f.robin, ch, 0)
	if len(got) != 1 || !got[0].Deleted {
		t.Fatalf("everyone sees a placeholder: %+v", got)
	}
	if _, err := f.c.Resolve(ctx, f.jules, r.ID, false); !errors.Is(err, ErrBad) {
		t.Fatalf("a closed report stays closed: %v", err)
	}
	// the hold starts from the removal
	f.tick(30*24*time.Hour - time.Second)
	f.c.Sweep(ctx)
	var n int
	f.db.QueryRow(`SELECT length(sealed) FROM chat_messages WHERE id = ?`, m.ID).Scan(&n)
	if n == 0 {
		t.Fatal("still held one second before the 30 days end")
	}
	f.tick(time.Second)
	f.c.Sweep(ctx)
	f.db.QueryRow(`SELECT length(sealed) FROM chat_messages WHERE id = ?`, m.ID).Scan(&n)
	if n != 0 {
		t.Fatal("emptied when they do")
	}
}

func TestAReportWithNobodyToReviewItSaysSoAndNamesWhoElseToTalkTo(t *testing.T) {
	f, ctx := newFx(t)
	ch := channelOf(t, f)
	m, _ := f.c.Send(ctx, f.jules, ch, "a message")
	// nobody has been named to review reports; Sam is made a Group Admin to talk to
	if _, err := f.db.Exec(`UPDATE memberships SET is_group_admin = 1 WHERE id = ?`, f.samM); err != nil {
		t.Fatal(err)
	}
	r, err := f.c.ReportMessage(ctx, f.robin, m.ID, "it frightened me")
	if err != nil || r.Reviewers == nil || *r.Reviewers != 0 {
		t.Fatalf("nobody can review it, and the reporter is told so: %v %+v n=%d", err, r, *r.Reviewers)
	}
	if len(r.TalkTo) != 1 || r.TalkTo[0] != "Sam" {
		t.Fatalf("the Group Admins the reporter could talk to instead (not the sender, not the reporter): %v", r.TalkTo)
	}
	if err := f.c.SetModerator(ctx, f.jules, f.patM, true); err != nil {
		t.Fatal(err)
	}
	l, _ := f.c.Reports(ctx, f.pat)
	if len(l) != 1 || l[0].Reviewers != nil {
		t.Fatalf("the saved report is still there for when a reviewer exists: %+v", l)
	}
	// with a reviewer available the count says so and nobody else is suggested
	m2, _ := f.c.Send(ctx, f.jules, ch, "another")
	r2, _ := f.c.ReportMessage(ctx, f.robin, m2.ID, "again")
	if r2.Reviewers == nil || *r2.Reviewers != 1 || len(r2.TalkTo) != 0 {
		t.Fatalf("one reviewer, no suggestion: %+v", r2)
	}
}

func TestOnlyANamedPersonReviewsAndBeingAGroupAdminIsNotEnough(t *testing.T) {
	f, ctx := newFx(t)
	ch := channelOf(t, f)
	m, _ := f.c.Send(ctx, f.pat, ch, "words")
	r, _ := f.c.ReportMessage(ctx, f.sam, m.ID, "rude")
	if _, err := f.c.Reports(ctx, f.jules); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("Jules is a Group Admin and holds every grant, yet reviews nothing until named: %v", err)
	}
	if _, err := f.c.Review(ctx, f.jules, r.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("not even to open one: %v", err)
	}
	if _, err := f.c.Resolve(ctx, f.jules, r.ID, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("or to remove a message: %v", err)
	}
	if err := f.c.SetModerator(ctx, f.pat, f.patM, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an adult who is not a Group Admin names nobody: %v", err)
	}
	if err := f.c.SetModerator(ctx, f.jules, "mem_nobody", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone no longer in the group: %v", err)
	}
	if err := f.c.SetModerator(ctx, f.jules, f.patM, true); err != nil {
		t.Fatal(err)
	}
	ms, _ := f.c.Moderators(ctx, f.robin)
	if len(ms) != 1 || ms[0].Name != "Pat" {
		t.Fatalf("everyone in the group can see who reviews: %+v", ms)
	}
	if err := f.c.SetModerator(ctx, f.jules, f.patM, true); err != nil {
		t.Fatalf("naming twice is harmless: %v", err)
	}
	if _, err := f.c.Review(ctx, f.pat, r.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a named reviewer still cannot review a report about their own message: %v", err)
	}
	m2, _ := f.c.Send(ctx, f.jules, ch, "other words")
	r2, _ := f.c.ReportMessage(ctx, f.sam, m2.ID, "rude too")
	if _, err := f.c.Review(ctx, f.pat, r2.ID); err != nil {
		t.Fatalf("the named reviewer reviews: %v", err)
	}
	f.db.Exec(`UPDATE memberships SET removed_at = ? WHERE id = ?`, stamp(*f.now), f.patM)
	if _, err := f.c.Reports(ctx, f.pat); err == nil {
		t.Fatal("a reviewer who has left the group reviews nothing")
	}
	f.db.Exec(`UPDATE memberships SET removed_at = NULL WHERE id = ?`, f.patM)
	if err := f.c.SetModerator(ctx, f.jules, f.patM, false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Reports(ctx, f.pat); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("un-named: %v", err)
	}
}
