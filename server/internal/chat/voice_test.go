package chat

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/blobs"
)

// A short recording as a browser makes it: a WebM container opens with these four bytes.
func recording(n int) []byte {
	return append([]byte{0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42, 0x86, 0x81, 0x01}, bytes.Repeat([]byte{0x11}, n)...)
}

func TestAVoiceMessageIsOneRecordingTheSenderMayBeAllowedToSend(t *testing.T) {
	f, ctx := newFx(t)
	withFiles(t, f)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	id := upload(t, f, f.pat, recording(2000))
	m, err := f.c.SendWith(ctx, f.pat, dm.ID, "", []string{id})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Attachments) != 1 || m.Attachments[0].ContentType != "audio/webm" {
		t.Fatalf("a recording should arrive as one audio file: %+v", m.Attachments)
	}
	// The other person can open it; someone outside the conversation cannot.
	if _, rc, err := f.c.OpenAttachment(ctx, f.sam, m.ID, id); err != nil {
		t.Fatalf("the other person could not play it: %v", err)
	} else {
		rc.Close()
	}
	// A recording sits alone: not together with a picture.
	a := upload(t, f, f.pat, recording(500))
	b := upload(t, f, f.pat, jpegWithLocation())
	if _, err := f.c.SendWith(ctx, f.pat, dm.ID, "", []string{a, b}); !errors.Is(err, ErrBad) {
		t.Fatalf("a recording with another file should be refused: %v", err)
	}
}

func TestVoiceMessagesCanBeSwitchedOffForOnePersonAndAreCapped(t *testing.T) {
	f, ctx := newFx(t)
	withFiles(t, f)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	if err := f.c.SetVoice(ctx, f.pat, f.samM, false); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("only a Group Admin may switch voice off: %v", err)
	}
	if err := f.c.SetVoice(ctx, f.jules, f.patM, false); err != nil {
		t.Fatal(err)
	}
	id := upload(t, f, f.pat, recording(300))
	if _, err := f.c.SendWith(ctx, f.pat, dm.ID, "", []string{id}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("voice switched off for Pat should refuse: %v", err)
	}
	l, _ := f.c.FileKindsList(ctx, f.jules)
	for _, k := range l {
		if k.MembershipID == f.patM && (k.Voice || !k.Images || !k.PDFs) {
			t.Fatalf("switching voice off should leave pictures and PDFs alone: %+v", k)
		}
	}
	if err := f.c.SetVoice(ctx, f.jules, f.patM, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.SendWith(ctx, f.pat, dm.ID, "", []string{id}); err != nil {
		t.Fatalf("voice back on should send: %v", err)
	}
	// Too long a recording is refused.
	big := upload(t, f, f.pat, recording(MaxVoiceBytes+10))
	if _, err := f.c.SendWith(ctx, f.pat, dm.ID, "", []string{big}); !errors.Is(err, ErrBad) {
		t.Fatalf("an over-long recording should be refused: %v", err)
	}
}

func TestOnlyChatTakesRecordingsTheRestOfTheAppStillRefusesThem(t *testing.T) {
	f, ctx := newFx(t)
	withFiles(t, f)
	bs := f.c.Files.(*blobs.Service)
	if _, err := bs.Put(context.Background(), f.pat, "document", "x.webm", bytes.NewReader(recording(200))); !errors.Is(err, blobs.ErrType) {
		t.Fatalf("a recording uploaded for anything but chat should still be refused: %v", err)
	}
	_ = ctx
}
