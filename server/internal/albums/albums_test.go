package albums

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/policy"
)

var png = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0x42}, 2000)...)

func everyone() *policy.Audience { return &policy.Audience{Kind: policy.AudienceEveryone} }

func upload(t *testing.T, f *fx, purpose string) blobs.Blob {
	t.Helper()
	b, err := f.blobs.Put(t.Context(), f.robin, purpose, "x.png", bytes.NewReader(png))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAlbumsFollowPermissionsAndPhotosFollowTheirAlbum(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.t.CreateAlbum(ctx, f.casey, AlbumInput{Name: "Mine", Audience: everyone(), ChangeID: "x"}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a young child cannot make an album: %v", err)
	}
	al, err := f.t.CreateAlbum(ctx, f.robin, AlbumInput{Name: "  Holiday  ", Audience: everyone(), ChangeID: "a1"})
	if err != nil || al.Name != "Holiday" || al.Private {
		t.Fatalf("%+v %v", al, err)
	}
	mine, _ := f.t.CreateAlbum(ctx, f.robin, AlbumInput{Name: "Private", ChangeID: "a2"})
	if _, err := f.t.AddPhoto(ctx, f.robin, PhotoInput{AlbumID: al.ID, BlobID: upload(t, f, "other_purpose").ID, ChangeID: "p0"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a file for another purpose is refused: %v", err)
	}
	b := upload(t, f, "album_photo")
	p, err := f.t.AddPhoto(ctx, f.robin, PhotoInput{AlbumID: al.ID, BlobID: b.ID, Caption: "Beach", Taken: "2026-08-02", ChangeID: "p1"})
	if err != nil || p.Caption != "Beach" || !p.CanRemove {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := f.t.AddPhoto(ctx, f.robin, PhotoInput{AlbumID: al.ID, BlobID: b.ID, ChangeID: "p2"}); err == nil {
		t.Fatal("the same file cannot be added twice")
	}
	if _, err := f.t.AddPhoto(ctx, f.robin, PhotoInput{AlbumID: al.ID, BlobID: upload(t, f, "album_photo").ID, Taken: "last week", ChangeID: "p3"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a bad date: %v", err)
	}
	list, _ := f.t.Albums(ctx, f.casey)
	if len(list) != 1 || list[0].ID != al.ID || list[0].Photos != 1 || list[0].CanAdd || list[0].CanRemove {
		t.Fatalf("a child sees the shared album only, and cannot act: %+v", list)
	}
	if _, err := f.t.Photos(ctx, f.casey, mine.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a private album is hidden: %v", err)
	}
	// Whoever may read the album may read the picture file.
	if _, err := f.blobs.Info(ctx, f.casey, b.ID); err != nil {
		t.Fatalf("the picture follows its album: %v", err)
	}
	if err := f.t.DeletePhoto(ctx, f.casey, p.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot remove: %v", err)
	}
}

func TestAScreenSeesOnlyAuthorisedSharedAlbumsAndStopsAtOnceOnRevoke(t *testing.T) {
	f, ctx := newFx(t)
	mk := func(name string, aud *policy.Audience, id string) Album {
		al, err := f.t.CreateAlbum(ctx, f.robin, AlbumInput{Name: name, Audience: aud, ChangeID: id})
		if err != nil {
			t.Fatal(err)
		}
		return al
	}
	add := func(al Album, caption, id string) Photo {
		p, err := f.t.AddPhoto(ctx, f.robin, PhotoInput{AlbumID: al.ID, BlobID: upload(t, f, "album_photo").ID, Caption: caption, ChangeID: id})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	holiday, kitchen := mk("Holiday", everyone(), "a1"), mk("Kitchen", everyone(), "a2")
	secret := mk("Private", nil, "a3")
	narrow := mk("Some people", &policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.caseyMem}}, "a4")
	ph := add(holiday, "Beach", "p1")
	add(kitchen, "Pancakes", "p2")
	ps := add(secret, "Gift", "p3")
	pn := add(narrow, "Some", "p4")
	all := []string{holiday.ID, kitchen.ID, secret.ID, narrow.ID, "alb_gone"}
	albs, err := f.t.ScreenAlbums(ctx, f.group, all)
	if err != nil || len(albs) != 2 || albs[0].ID != holiday.ID || albs[1].ID != kitchen.ID || albs[0].Owner != "" || albs[0].Photos != 1 {
		t.Fatalf("only the shared albums on its list, in order, with no maker: %+v %v", albs, err)
	}
	photos, err := f.t.ScreenPhotos(ctx, f.group, all)
	if err != nil || len(photos) != 2 || photos[0].Caption != "Beach" || photos[1].Caption != "Pancakes" || photos[0].Author != "" {
		t.Fatalf("pictures from those albums only, with no author: %+v %v", photos, err)
	}
	// Files: only one on the list opens; a private or narrow one never does.
	b, rc, err := f.t.ScreenPhotoFile(ctx, f.group, all, ph.BlobID)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if b.ContentType != "image/png" || !bytes.Equal(got, png) {
		t.Fatalf("the picture comes back whole: %s %d", b.ContentType, len(got))
	}
	for _, blob := range []string{ps.BlobID, pn.BlobID, "blob_nope000000000000000000"} {
		if _, _, err := f.t.ScreenPhotoFile(ctx, f.group, all, blob); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s must not open: %v", blob, err)
		}
	}
	// Taking the album off the screen's list stops it at once.
	if _, _, err := f.t.ScreenPhotoFile(ctx, f.group, []string{kitchen.ID}, ph.BlobID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an unlisted album's picture is gone: %v", err)
	}
	if list, _ := f.t.ScreenPhotos(ctx, f.group, nil); len(list) != 0 {
		t.Fatalf("a screen with no list sees nothing: %+v", list)
	}
	// Removing the photo stops it too, and another group never sees it.
	if err := f.t.DeletePhoto(ctx, f.robin, ph.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.t.ScreenPhotoFile(ctx, f.group, all, ph.BlobID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a removed photo stops at once: %v", err)
	}
	if other, _ := f.t.ScreenPhotos(ctx, "grp_other", all); len(other) != 0 {
		t.Fatalf("another group sees nothing: %+v", other)
	}
}
