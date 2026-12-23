package chat

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

type noRecords struct{}

func (noRecords) Get(context.Context, records.Actor, string) (records.Record, error) {
	return records.Record{}, records.ErrNotFound
}

func withFiles(t *testing.T, f *fx) {
	t.Helper()
	f.c.Files = &blobs.Service{DB: f.db, Dir: t.TempDir(), Seal: f.c.Seal.(blobs.Sealer), Records: noRecords{}}
}

func jpegWithLocation() []byte {
	var buf bytes.Buffer
	jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil)
	raw := buf.Bytes()
	seg := []byte{0xFF, 0xE1, 0, 0}
	data := "Exif\x00\x00GPS 10.5 20.25"
	seg[2], seg[3] = byte((len(data)+2)>>8), byte(len(data)+2)
	return append(append(append([]byte{}, raw[:2]...), append(seg, data...)...), raw[2:]...)
}

func upload(t *testing.T, f *fx, who records.Actor, body []byte) string {
	t.Helper()
	b, err := f.c.Files.(*blobs.Service).Put(context.Background(), who, blobs.PurposeChat, "lake.jpg", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return b.ID
}

func TestAFileInAMessageIsOnlyOpenedByWhoMayReadTheMessageAndCarriesNoLocation(t *testing.T) {
	f, ctx := newFx(t)
	withFiles(t, f)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	id := upload(t, f, f.pat, jpegWithLocation())
	m, err := f.c.SendWith(ctx, f.pat, dm.ID, "", []string{id})
	if err != nil || len(m.Attachments) != 1 || m.Attachments[0].ContentType != "image/jpeg" {
		t.Fatalf("a message may be a file alone: %v %+v", err, m)
	}
	if _, err := f.c.SendWith(ctx, f.pat, dm.ID, "again", []string{id}); !errors.Is(err, ErrBad) {
		t.Fatalf("a file is used once: %v", err)
	}
	ms, _ := f.c.Messages(ctx, f.sam, dm.ID, 0)
	if len(ms) == 0 || len(ms[0].Attachments) != 1 {
		t.Fatalf("the other person sees the file on the message: %+v", ms)
	}
	_, rc, err := f.c.OpenAttachment(ctx, f.sam, m.ID, id)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	if bytes.Contains(got, []byte("GPS")) {
		t.Fatal("the stored picture has no location")
	}
	if _, _, err := f.c.OpenAttachment(ctx, f.jules, m.ID, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a Group Admin who is not in the conversation cannot open it: %v", err)
	}
	if _, _, err := f.c.OpenAttachment(ctx, f.sam, m.ID, "blob_nothing0000000000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a file that is not on the message: %v", err)
	}
	if _, err := f.c.Files.(*blobs.Service).Info(ctx, f.sam, id); !errors.Is(err, blobs.ErrNotFound) {
		t.Fatalf("the general file route cannot reach it: %v", err)
	}
}

func TestSomeoneElsesFileATooLongListAndGuardianReadingOfAFile(t *testing.T) {
	f, ctx := newFx(t)
	withFiles(t, f)
	f.c.ApproveContact(ctx, f.jules, f.robinM, f.patM, true)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.robinM}})
	other := upload(t, f, f.sam, jpegWithLocation())
	if _, err := f.c.SendWith(ctx, f.pat, dm.ID, "x", []string{other}); !errors.Is(err, ErrBad) {
		t.Fatalf("a file someone else uploaded cannot be used: %v", err)
	}
	many := []string{}
	for i := 0; i < MaxAttachments+1; i++ {
		many = append(many, upload(t, f, f.pat, jpegWithLocation()))
	}
	if _, err := f.c.SendWith(ctx, f.pat, dm.ID, "x", many); !errors.Is(err, ErrBad) {
		t.Fatalf("at most %d files: %v", MaxAttachments, err)
	}
	f.c.SetSupervision(ctx, f.jules, f.robinM, true)
	f.tick(time.Minute)
	during := upload(t, f, f.robin, jpegWithLocation())
	m, err := f.c.SendWith(ctx, f.robin, dm.ID, "look", []string{during})
	if err != nil {
		t.Fatal(err)
	}
	if _, rc, err := f.c.OpenAttachment(ctx, f.jules, m.ID, during); err != nil {
		t.Fatalf("a guardian reads a file sent during the supervised interval: %v", err)
	} else {
		rc.Close()
	}
}

func TestDeletingForEveryoneHidesTheFileAtOnceAndTheSweepDestroysIt(t *testing.T) {
	f, ctx := newFx(t)
	withFiles(t, f)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	id := upload(t, f, f.pat, jpegWithLocation())
	m, _ := f.c.SendWith(ctx, f.pat, dm.ID, "photo", []string{id})
	if err := f.c.Delete(ctx, f.pat, m.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.c.OpenAttachment(ctx, f.sam, m.ID, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a deleted message's file is gone for readers: %v", err)
	}
	ms, _ := f.c.Messages(ctx, f.sam, dm.ID, 0)
	if len(ms) == 0 || len(ms[0].Attachments) != 0 {
		t.Fatalf("and not listed: %+v", ms)
	}
	var state string
	f.db.QueryRow(`SELECT state FROM blobs WHERE id = ?`, id).Scan(&state)
	if state != "attached" {
		t.Fatalf("held with the message for reports: %s", state)
	}
	f.tick(HoldFor + time.Hour)
	if err := f.c.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	f.db.QueryRow(`SELECT state FROM blobs WHERE id = ?`, id).Scan(&state)
	if state != "deleted" {
		t.Fatalf("after the hold the file is destroyed: %s", state)
	}
}

func TestTheFileSweepNeverDestroysAFileOnALiveChatMessage(t *testing.T) {
	f, ctx := newFx(t)
	withFiles(t, f)
	dm, _ := f.c.Start(ctx, f.pat, StartInput{With: []string{f.samM}})
	id := upload(t, f, f.pat, jpegWithLocation())
	m, err := f.c.SendWith(ctx, f.pat, dm.ID, "photo", []string{id})
	if err != nil {
		t.Fatal(err)
	}
	f.tick(72 * time.Hour)
	if _, err := f.c.Files.(*blobs.Service).Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if _, rc, err := f.c.OpenAttachment(ctx, f.sam, m.ID, id); err != nil {
		t.Fatalf("a chat file survives the sweep that removes files of records that are gone: %v", err)
	} else {
		rc.Close()
	}
}
