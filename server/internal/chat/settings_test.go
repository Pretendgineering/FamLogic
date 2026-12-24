package chat

import (
	"errors"
	"testing"
	"time"
)

func TestAGroupChoosesHowLongPeopleCanEditAndDeleteForEveryoneAndOnlyAnAdminCan(t *testing.T) {
	f, ctx := newFx(t)
	w, _ := f.c.Windows(ctx, f.group)
	if w.EditMinutes != 30 || w.DeleteMinutes != 24*60 {
		t.Fatalf("defaults: %+v", w)
	}
	if _, err := f.c.SetWindows(ctx, f.pat, Settings{EditMinutes: 5, DeleteMinutes: 60}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("only a Group Admin: %v", err)
	}
	for _, bad := range []Settings{{0, 60}, {5, 0}, {MaxEditMinutes + 1, 60}, {5, MaxDeleteMinutes + 1}} {
		if _, err := f.c.SetWindows(ctx, f.jules, bad); !errors.Is(err, ErrBad) {
			t.Fatalf("%+v: %v", bad, err)
		}
	}
	ch, _ := f.c.Channel(ctx, f.pat)
	m, _ := f.c.Send(ctx, f.pat, ch.ID, "oops")
	if _, err := f.c.SetWindows(ctx, f.jules, Settings{EditMinutes: 5, DeleteMinutes: 60}); err != nil {
		t.Fatal(err)
	}
	f.tick(4 * time.Minute)
	if _, err := f.c.Edit(ctx, f.pat, m.ID, "fixed"); err != nil {
		t.Fatalf("inside five minutes: %v", err)
	}
	f.tick(2 * time.Minute)
	if _, err := f.c.Edit(ctx, f.pat, m.ID, "again"); !errors.Is(err, ErrTooLate) {
		t.Fatalf("after five minutes: %v", err)
	}
	f.tick(2 * time.Hour)
	if err := f.c.Delete(ctx, f.pat, m.ID, true); !errors.Is(err, ErrTooLate) {
		t.Fatalf("delete for everyone after an hour: %v", err)
	}
	if err := f.c.Delete(ctx, f.pat, m.ID, false); err != nil {
		t.Fatalf("deleting from my own view is always possible: %v", err)
	}
	f.c.SetWindows(ctx, f.jules, Settings{EditMinutes: 24 * 60, DeleteMinutes: 7 * 24 * 60})
	m2, _ := f.c.Send(ctx, f.pat, ch.ID, "later")
	f.tick(20 * time.Hour)
	if _, err := f.c.Edit(ctx, f.pat, m2.ID, "a day on"); err != nil {
		t.Fatalf("a longer window: %v", err)
	}
}

func TestAGroupAdminCanLimitWhichFilesAMemberSendsAndItOnlyNarrows(t *testing.T) {
	f, ctx := newFx(t)
	withFiles(t, f)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	if err := f.c.SetFileKinds(ctx, f.pat, f.samM, true, true); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("only a Group Admin: %v", err)
	}
	if l, err := f.c.FileKindsList(ctx, f.sam); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("nor the list: %v %v", l, err)
	}
	if err := f.c.SetFileKinds(ctx, f.jules, f.samM, true, false); err != nil {
		t.Fatal(err)
	}
	l, _ := f.c.FileKindsList(ctx, f.jules)
	var sam FileKinds
	for _, k := range l {
		if k.MembershipID == f.samM {
			sam = k
		}
	}
	if !sam.Images || sam.PDFs {
		t.Fatalf("the list: %+v", l)
	}
	img := upload(t, f, f.sam, jpegWithLocation())
	if _, err := f.c.SendWith(ctx, f.sam, dm.ID, "", []string{img}); err != nil {
		t.Fatalf("pictures are still allowed: %v", err)
	}
	f.c.SetFileKinds(ctx, f.jules, f.samM, false, false)
	img2 := upload(t, f, f.sam, jpegWithLocation())
	if _, err := f.c.SendWith(ctx, f.sam, dm.ID, "hi", []string{img2}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("no files at all: %v", err)
	}
	if _, err := f.c.Send(ctx, f.sam, dm.ID, "words are fine"); err != nil {
		t.Fatalf("words are never limited: %v", err)
	}
	if err := f.c.SetFileKinds(ctx, f.jules, "mem_nobody", true, true); !errors.Is(err, ErrBad) {
		t.Fatalf("not a member: %v", err)
	}
}
