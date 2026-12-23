package cameras

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

var jpeg = append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte{7}, 600)...)

// door is a made-up camera that wants a login and answers with a picture.
func door(t *testing.T, got *string) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		*got = fmt.Sprintf("%v %s %s", ok, u, p)
		if !ok || u != "viewer" || p != "s3cret-pass" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/plain") // a camera's label is not trusted
		w.Write(jpeg)
	}))
	t.Cleanup(s.Close)
	return s
}

func list(f *fx, host string) {
	f.db.Exec(`INSERT INTO outbound_allow (host, added_by, added_at) VALUES (?, 'acc_jules', 'x')`, host)
}

func TestOnlyAnAdminAddsACameraAndOnlyAtAnAddressTheServerAdminListed(t *testing.T) {
	f, ctx := newFx(t)
	var got string
	cam := door(t, &got)
	in := Input{Name: "Front door", SnapshotURL: cam.URL + "/snap.jpg", Username: "viewer", Password: "s3cret-pass"}
	if _, err := f.c.Add(ctx, f.jules, in); !errors.Is(err, ErrHostNotListed) {
		t.Fatalf("cameras are off until the server admin lists an address: %v", err)
	}
	list(f, "127.0.0.1")
	if _, err := f.c.Add(ctx, f.robin, in); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an adult who is not an admin cannot add a camera: %v", err)
	}
	if _, err := f.c.Add(ctx, f.casey, in); !errors.Is(err, ErrNotAllowed) {
		t.Fatal("a child cannot add a camera")
	}
	c, err := f.c.Add(ctx, f.jules, in)
	if err != nil || c.Name != "Front door" || c.Host != "127.0.0.1" || c.Status != StatusOK {
		t.Fatalf("%+v %v", c, err)
	}
	if got != "true viewer s3cret-pass" {
		t.Fatalf("the camera's login was not used: %q", got)
	}
	for _, bad := range []Input{
		{Name: "", SnapshotURL: cam.URL},
		{Name: "x", SnapshotURL: "rtsp://127.0.0.1/stream"},
		{Name: "x", SnapshotURL: "http://viewer:s3cret-pass" + "\x40" + "127.0.0.1/snap"},
		{Name: "x", SnapshotURL: cam.URL, Username: "viewer"},
	} {
		if _, err := f.c.Add(ctx, f.jules, bad); !errors.Is(err, ErrBad) {
			t.Fatalf("%+v: %v", bad, err)
		}
	}
}

func TestTheServersOwnLoopbackIsNeverReachedEvenWhenListed(t *testing.T) {
	f, ctx := newFx(t)
	var got string
	cam := door(t, &got)
	f.c.Fetch = nil // the real rules
	list(f, "127.0.0.1")
	_, err := f.c.Add(ctx, f.jules, Input{Name: "Self", SnapshotURL: cam.URL, Username: "viewer", Password: "s3cret-pass"})
	if err == nil {
		t.Fatal("a camera on the server's own loopback was added")
	}
	if got != "" {
		t.Fatalf("the server connected to its own loopback: %q", got)
	}
}

func TestSeeingACameraTakesAGrantMembershipAndAdminBadgeGrantNothing(t *testing.T) {
	f, ctx := newFx(t)
	var got string
	cam := door(t, &got)
	list(f, "127.0.0.1")
	c, _ := f.c.Add(ctx, f.jules, Input{Name: "Front door", SnapshotURL: cam.URL, Username: "viewer", Password: "s3cret-pass"})
	// Nobody has a grant yet: not the admin who added it, not an adult, not a child.
	for _, who := range []struct {
		name string
		do   func() (Snapshot, error)
	}{
		{"admin", func() (Snapshot, error) { return f.c.Snapshot(ctx, f.jules, c.ID) }},
		{"adult", func() (Snapshot, error) { return f.c.Snapshot(ctx, f.robin, c.ID) }},
		{"child", func() (Snapshot, error) { return f.c.Snapshot(ctx, f.casey, c.ID) }},
	} {
		if _, err := who.do(); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s saw a picture with no grant: %v", who.name, err)
		}
		*f.now = f.now.Add(2 * time.Second)
	}
	if l, _ := f.c.List(ctx, f.robin); len(l) != 0 {
		t.Fatalf("a camera nobody gave them is not even listed: %+v", l)
	}
	if l, _ := f.c.List(ctx, f.jules); len(l) != 1 || l[0].CanView {
		t.Fatalf("an admin lists every camera but may not view one without a grant: %+v", l)
	}
	if err := f.c.Grant(ctx, f.robin, c.ID, f.robinMem); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("only an admin gives grants: %v", err)
	}
	if err := f.c.Grant(ctx, f.jules, c.ID, f.robinMem); err != nil {
		t.Fatal(err)
	}
	if err := f.c.Grant(ctx, f.jules, c.ID, f.robinMem); err != nil {
		t.Fatalf("granting twice is fine: %v", err)
	}
	if err := f.c.Grant(ctx, f.jules, c.ID, "mem_nobody"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a grant needs a member of this group: %v", err)
	}
	snap, err := f.c.Snapshot(ctx, f.robin, c.ID)
	if err != nil || snap.ContentType != "image/jpeg" || !bytes.Equal(snap.Data, jpeg) {
		t.Fatalf("%v %v", snap.ContentType, err)
	}
	l, _ := f.c.List(ctx, f.robin)
	if len(l) != 1 || !l[0].CanView || l[0].Host != "" || l[0].Status != StatusOK {
		t.Fatalf("a viewer is shown the camera without its address: %+v", l)
	}
	if v, _ := f.c.Viewers(ctx, f.jules, c.ID); len(v) != 1 || v[0].MembershipID != f.robinMem {
		t.Fatalf("%+v", v)
	}
	if _, err := f.c.Viewers(ctx, f.robin, c.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatal("only an admin sees who may view")
	}
	// Taking the grant back stops the very next picture.
	*f.now = f.now.Add(2 * time.Second)
	if err := f.c.Revoke(ctx, f.jules, c.ID, f.robinMem); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Snapshot(ctx, f.robin, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a revoked grant still showed a picture: %v", err)
	}
}

func TestRemovingACameraRemovesItsGrantsAndAnotherGroupNeverSeesIt(t *testing.T) {
	f, ctx := newFx(t)
	var got string
	cam := door(t, &got)
	list(f, "127.0.0.1")
	c, _ := f.c.Add(ctx, f.jules, Input{Name: "Garage", SnapshotURL: cam.URL, Username: "viewer", Password: "s3cret-pass"})
	f.c.Grant(ctx, f.jules, c.ID, f.robinMem)
	if err := f.c.Delete(ctx, f.robin, c.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatal("only an admin removes a camera")
	}
	if err := f.c.Delete(ctx, f.jules, c.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM camera_grants`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d grants outlived the camera", n)
	}
	if _, err := f.c.Snapshot(ctx, f.robin, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := f.c.Delete(ctx, f.jules, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}

func TestAFailingCameraIsOfflineAndTheErrorSaysNothingAboutIt(t *testing.T) {
	f, ctx := newFx(t)
	var got string
	cam := door(t, &got)
	list(f, "127.0.0.1")
	c, _ := f.c.Add(ctx, f.jules, Input{Name: "Door", SnapshotURL: cam.URL + "/secret/path?token=abc123", Username: "viewer", Password: "s3cret-pass"})
	f.c.Grant(ctx, f.jules, c.ID, f.robinMem)
	// The camera now answers with a web page instead of a picture.
	f.db.Exec(`UPDATE cameras SET snapshot_url = ?`, cam.URL+"/secret/path?token=abc123&bad=1")
	cam.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>login</html>")) })
	*f.now = f.now.Add(time.Minute)
	_, err := f.c.Snapshot(ctx, f.robin, c.ID)
	if !errors.Is(err, ErrUnreachable) {
		t.Fatalf("%v", err)
	}
	for _, secret := range []string{"127.0.0.1", "secret/path", "abc123", "s3cret-pass", "viewer", "html"} {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("the error leaked %q: %v", secret, err)
		}
	}
	l, _ := f.c.List(ctx, f.robin)
	if l[0].Status != StatusOffline || l[0].CheckedAt == nil {
		t.Fatalf("%+v", l[0])
	}
	if s := fmt.Sprintf("%+v", l); strings.Contains(s, "abc123") || strings.Contains(s, "s3cret") {
		t.Fatalf("a listing carried the address or login: %s", s)
	}
}

func TestACameraIsNotHammered(t *testing.T) {
	f, ctx := newFx(t)
	var got string
	cam := door(t, &got)
	list(f, "127.0.0.1")
	c, _ := f.c.Add(ctx, f.jules, Input{Name: "Door", SnapshotURL: cam.URL, Username: "viewer", Password: "s3cret-pass"})
	f.c.Grant(ctx, f.jules, c.ID, f.robinMem)
	if _, err := f.c.Snapshot(ctx, f.robin, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.Snapshot(ctx, f.robin, c.ID); !errors.Is(err, ErrTooSoon) {
		t.Fatalf("a second read within the gap should wait: %v", err)
	}
	*f.now = f.now.Add(MinGap)
	if _, err := f.c.Snapshot(ctx, f.robin, c.ID); err != nil {
		t.Fatal(err)
	}
}

func TestTheLoginIsStoredSealed(t *testing.T) {
	f, ctx := newFx(t)
	var got string
	cam := door(t, &got)
	list(f, "127.0.0.1")
	f.c.Add(ctx, f.jules, Input{Name: "Door", SnapshotURL: cam.URL, Username: "viewer", Password: "s3cret-pass"})
	var sealed []byte
	var url string
	f.db.QueryRow(`SELECT sealed_login, snapshot_url FROM cameras`).Scan(&sealed, &url)
	if len(sealed) == 0 || bytes.Contains(sealed, []byte("s3cret-pass")) || strings.Contains(url, "s3cret") {
		t.Fatalf("the password is not sealed")
	}
}
