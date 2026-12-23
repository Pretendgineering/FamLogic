package immich

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/albums"
	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

const key = "ceDaRkEy_12345678"

type noAlbums struct{}

func (noAlbums) ScreenAlbums(context.Context, string, []string) ([]albums.Album, error) {
	return nil, nil
}
func (noAlbums) ScreenPhotos(context.Context, string, []string) ([]albums.Photo, error) {
	return nil, nil
}
func (noAlbums) ScreenPhotoFile(context.Context, string, []string, string) (blobs.Blob, io.ReadCloser, error) {
	return blobs.Blob{}, nil, ErrNotFound
}

type env struct {
	s     *Service
	group string
	ctx   context.Context
}

func setup(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(context.Background(), db, master, nil, clock)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES ('acc_jules','jules','jules','x',?)`, now.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	cedar, err := groups.NewService(db, clock).Create(context.Background(), "acc_jules", "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	if err := kr.EnsureGroup(context.Background(), cedar.GroupID); err != nil {
		t.Fatal(err)
	}
	return &env{s: &Service{DB: db, Seal: kr, Albums: noAlbums{}, Now: clock}, group: cedar.GroupID, ctx: context.Background()}
}

// fakeImmich answers the two calls we make, and counts requests that carry the key.
func fakeImmich(t *testing.T, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != key {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		hits.Add(1)
		switch {
		case r.URL.Path == "/api/shared-links/me":
			fmt.Fprint(w, `{"type":"ALBUM","assets":[
			 {"id":"aaaaaaaa-0001","type":"IMAGE","localDateTime":"2026-12-01T10:00:00Z"},
			 {"id":"aaaaaaaa-0002","type":"VIDEO","localDateTime":"2026-12-02T10:00:00Z"},
			 {"id":"aaaaaaaa-0003","type":"IMAGE","localDateTime":"2026-12-03T10:00:00Z"}]}`)
		case strings.HasPrefix(r.URL.Path, "/api/assets/") && strings.HasSuffix(r.URL.Path, "/thumbnail"):
			w.Header().Set("Content-Type", "image/jpeg")
			w.Write([]byte("jpegbytes"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func linkTo(srv *httptest.Server) string { return srv.URL + "/share/" + key }

func hostOf(srv *httptest.Server) string {
	h := strings.TrimPrefix(srv.URL, "http://")
	return h[:strings.LastIndex(h, ":")]
}

func TestOffUntilAnAdminAllowsTheAddress(t *testing.T) {
	e := setup(t)
	var hits atomic.Int32
	srv := fakeImmich(t, &hits)
	if _, err := e.s.AddSource(e.ctx, e.group, "m", "Wall", linkTo(srv)); !errors.Is(err, ErrHostNotListed) {
		t.Fatalf("want not listed, got %v", err)
	}
	if hits.Load() != 0 {
		t.Fatal("the server called an address that was never allowed")
	}
}

func TestShowsImagesThroughTheServerAndKeepsTheKeySealed(t *testing.T) {
	e := setup(t)
	var hits atomic.Int32
	srv := fakeImmich(t, &hits)
	if _, err := e.s.AllowHost(e.ctx, "acc_jules", hostOf(srv)); err != nil {
		t.Fatal(err)
	}
	src, err := e.s.AddSource(e.ctx, e.group, "m", "Wall", linkTo(srv))
	if err != nil {
		t.Fatal(err)
	}
	var stored []byte
	e.s.DB.QueryRow(`SELECT sealed_key FROM immich_sources WHERE id = ?`, src.ID).Scan(&stored)
	if strings.Contains(string(stored), key) {
		t.Fatal("the key is stored in plain text")
	}
	ids := []string{src.ID}
	list, err := e.s.ScreenAlbums(e.ctx, e.group, ids)
	if err != nil || len(list) != 1 || list[0].Photos != 2 || list[0].Name != "Wall" {
		t.Fatalf("albums %+v %v", list, err)
	}
	photos, err := e.s.ScreenPhotos(e.ctx, e.group, ids)
	if err != nil || len(photos) != 2 || photos[0].BlobID != src.ID+".aaaaaaaa-0003" {
		t.Fatalf("photos %+v %v (videos are left out, newest first)", photos, err)
	}
	for _, p := range photos {
		if strings.Contains(fmt.Sprint(p), key) || strings.Contains(fmt.Sprint(p), srv.URL) {
			t.Fatalf("a picture entry leaks the key or the address: %+v", p)
		}
	}
	b, rc, err := e.s.ScreenPhotoFile(e.ctx, e.group, ids, photos[0].BlobID)
	if err != nil || b.ContentType != "image/jpeg" {
		t.Fatalf("file %v %v", b, err)
	}
	data, _ := io.ReadAll(rc)
	if string(data) != "jpegbytes" {
		t.Fatal("wrong bytes")
	}
	// A second read comes from the cache.
	before := hits.Load()
	if _, rc, err := e.s.ScreenPhotoFile(e.ctx, e.group, ids, photos[0].BlobID); err != nil {
		t.Fatal(err)
	} else {
		rc.Close()
	}
	if hits.Load() != before {
		t.Fatal("a cached picture was fetched again")
	}
}

func TestOnlyAuthorisedSourcesAndListedPicturesAreServed(t *testing.T) {
	e := setup(t)
	var hits atomic.Int32
	srv := fakeImmich(t, &hits)
	e.s.AllowHost(e.ctx, "acc_jules", hostOf(srv))
	src, _ := e.s.AddSource(e.ctx, e.group, "m", "Wall", linkTo(srv))
	for name, c := range map[string]struct {
		ids  []string
		blob string
	}{
		"not authorised":     {nil, src.ID + ".aaaaaaaa-0001"},
		"other source":       {[]string{"im_other"}, src.ID + ".aaaaaaaa-0001"},
		"not in the listing": {[]string{src.ID}, src.ID + ".aaaaaaaa-9999"},
		"a video":            {[]string{src.ID}, src.ID + ".aaaaaaaa-0002"},
		"path tricks":        {[]string{src.ID}, src.ID + ".../../../etc"},
		"another group":      {[]string{src.ID}, src.ID + ".aaaaaaaa-0001"},
	} {
		group := e.group
		if name == "another group" {
			group = "grp_other"
		}
		if _, _, err := e.s.ScreenPhotoFile(e.ctx, group, c.ids, c.blob); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s: got %v", name, err)
		}
	}
}

func TestRevokingStopsPicturesAtOnceAndDropsTheCache(t *testing.T) {
	e := setup(t)
	var hits atomic.Int32
	srv := fakeImmich(t, &hits)
	e.s.AllowHost(e.ctx, "acc_jules", hostOf(srv))
	src, _ := e.s.AddSource(e.ctx, e.group, "m", "Wall", linkTo(srv))
	blob := src.ID + ".aaaaaaaa-0001"
	if _, rc, err := e.s.ScreenPhotoFile(e.ctx, e.group, []string{src.ID}, blob); err != nil {
		t.Fatal(err)
	} else {
		rc.Close()
	}
	// Taking the source off the screen's list is enough.
	if _, _, err := e.s.ScreenPhotoFile(e.ctx, e.group, nil, blob); !errors.Is(err, ErrNotFound) {
		t.Fatal("served after the screen's list dropped it")
	}
	// Taking the address off the admin's list stops it and empties the cache.
	if err := e.s.RemoveHost(e.ctx, hostOf(srv)); err != nil {
		t.Fatal(err)
	}
	if len(e.s.pics) != 0 || e.s.bytes != 0 {
		t.Fatal("cached copies remain after the address was removed")
	}
	if _, _, err := e.s.ScreenPhotoFile(e.ctx, e.group, []string{src.ID}, blob); !errors.Is(err, ErrNotFound) {
		t.Fatal("served after the address was removed")
	}
	// Deleting a source drops its copies too.
	e.s.AllowHost(e.ctx, "acc_jules", hostOf(srv))
	if _, rc, err := e.s.ScreenPhotoFile(e.ctx, e.group, []string{src.ID}, blob); err != nil {
		t.Fatal(err)
	} else {
		rc.Close()
	}
	if err := e.s.DeleteSource(e.ctx, e.group, src.ID); err != nil {
		t.Fatal(err)
	}
	if len(e.s.pics) != 0 || len(e.s.lists) != 0 {
		t.Fatal("cached copies remain after the source was deleted")
	}
	if err := e.s.DeleteSource(e.ctx, "grp_other", src.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("another group deleted it")
	}
}

// A listed Immich that answers with a redirect to another address must not get the
// server to call an address that is not on the list, and the key must not follow.
func TestRedirectCannotLeaveTheList(t *testing.T) {
	e := setup(t)
	var seen atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.Add(1)
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write([]byte("secret"))
	}))
	defer target.Close()
	var hits atomic.Int32
	redirecting := false
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if redirecting && strings.HasSuffix(r.URL.Path, "/thumbnail") {
			// Same machine under a name the admin has not listed.
			http.Redirect(w, r, strings.Replace(target.URL, "127.0.0.1", "localhost", 1)+"/x?key="+r.URL.Query().Get("key"), http.StatusFound)
			return
		}
		fmt.Fprint(w, `{"assets":[{"id":"aaaaaaaa-0001","type":"IMAGE","localDateTime":"2026-12-01T10:00:00Z"}]}`)
	}))
	defer front.Close()
	e.s.AllowHost(e.ctx, "acc_jules", hostOf(front))
	src, err := e.s.AddSource(e.ctx, e.group, "m", "Wall", front.URL+"/share/"+key)
	if err != nil {
		t.Fatal(err)
	}
	redirecting = true
	if _, _, err := e.s.ScreenPhotoFile(e.ctx, e.group, []string{src.ID}, src.ID+".aaaaaaaa-0001"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a redirect off the list was followed: %v", err)
	}
	if seen.Load() != 0 {
		t.Fatal("the server called an address that is not on the list")
	}
}

func TestAddressesTheAdminCannotList(t *testing.T) {
	for _, bad := range []string{"", "photos.example/path", "user@photos.example", "http://photos.example", "photos example", "-x.example", "photos.example:2283"} {
		if h, err := CleanHost(bad); err == nil {
			t.Fatalf("accepted %q as %q", bad, h)
		}
	}
	for in, want := range map[string]string{" Photos.Example. ": "photos.example", "192.168.1.20": "192.168.1.20", "[fd00::5]": "fd00::5"} {
		if got, err := CleanHost(in); err != nil || got != want {
			t.Fatalf("%q: %q %v", in, got, err)
		}
	}
}

func TestLinkMustCarryAKeyAndAKnownShape(t *testing.T) {
	for _, bad := range []string{"", "ftp://x/share/abcdefgh12", "https://u:p@x/share/abcdefgh12", "https://x/share/short", "https://x/", "not a link"} {
		if _, _, err := parseLink(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	base, k, err := parseLink("https://photos.example/immich/share/abc_DEF-12345")
	if err != nil || base.String() != "https://photos.example/immich" || k != "abc_DEF-12345" {
		t.Fatalf("%v %q %v", base, k, err)
	}
}
