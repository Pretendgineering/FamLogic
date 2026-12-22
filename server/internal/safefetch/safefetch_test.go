package safefetch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"webcal://cal.example/a.ics":  "https://cal.example/a.ics",
		"webcals://cal.example/a.ics": "https://cal.example/a.ics",
		" https://cal.example/a.ics ": "https://cal.example/a.ics",
	} {
		u, err := Normalize(in)
		if err != nil || u.String() != want {
			t.Fatalf("%q: %v %v", in, u, err)
		}
	}
	for _, bad := range []string{"", "ftp://x/a", "file:///etc/passwd", "https://user:pw@x/a", "https://x:8080/a", "javascript:alert(1)", "https://" + strings.Repeat("a", 2100)} {
		if _, err := Normalize(bad); !errors.Is(err, ErrRefused) {
			t.Fatalf("accepted %q (%v)", bad, err)
		}
	}
}

func TestPublic(t *testing.T) {
	for _, a := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.9", "172.16.0.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "::1", "fe80::1", "fd00::1", "::ffff:127.0.0.1", "224.0.0.1"} {
		if Public(netip.MustParseAddr(a)) {
			t.Fatalf("%s should not be public", a)
		}
	}
	for _, a := range []string{"8.8.8.8", "93.184.216.34", "2606:4700:4700::1111"} {
		if !Public(netip.MustParseAddr(a)) {
			t.Fatalf("%s should be public", a)
		}
	}
}

func TestRefusesLocalAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("secret")) }))
	defer srv.Close()
	f := &Fetcher{}
	for _, raw := range []string{srv.URL, "http://localhost/a", "http://127.0.0.1/a", "http://[::1]/a", "http://169.254.169.254/latest/meta-data"} {
		if _, _, _, _, err := f.Get(context.Background(), raw, 1000, "", ""); err == nil {
			t.Fatalf("reached %s", raw)
		}
	}
}

func TestRefusesRedirectToLocal(t *testing.T) {
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("secret")) }))
	defer inner.Close()
	outer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, inner.URL, http.StatusFound)
	}))
	defer outer.Close()
	// The test server is local, so allow it for the first hop only by name.
	f := &Fetcher{AllowPrivate: true}
	if b, _, _, _, err := f.Get(context.Background(), outer.URL, 1000, "", ""); err != nil || string(b) != "secret" {
		t.Fatalf("permitted fetch failed: %v", err)
	}
	f = &Fetcher{}
	if _, _, _, _, err := f.Get(context.Background(), outer.URL, 1000, "", ""); err == nil {
		t.Fatal("local server reached")
	}
}

func TestLimitsAndNotModified(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		w.Write([]byte(strings.Repeat("x", 500)))
	}))
	defer srv.Close()
	f := &Fetcher{AllowPrivate: true}
	if _, _, _, _, err := f.Get(context.Background(), srv.URL, 100, "", ""); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("%v", err)
	}
	b, etag, _, nm, err := f.Get(context.Background(), srv.URL, 1000, "", "")
	if err != nil || nm || len(b) != 500 || etag != `"v1"` {
		t.Fatalf("%v %v %d %q", err, nm, len(b), etag)
	}
	_, _, _, nm, err = f.Get(context.Background(), srv.URL, 1000, etag, "")
	if err != nil || !nm {
		t.Fatalf("%v %v", err, nm)
	}
}

// The port rule alone would refuse the test server, so this checks the
// connect-time address rule directly.
func TestConnectRefusesLocalAddressEvenOnStandardPort(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	tr := (&Fetcher{}).client().Transport.(*http.Transport)
	addr := strings.TrimPrefix(srv.URL, "http://")
	if c, err := tr.DialContext(context.Background(), "tcp", addr); err == nil {
		c.Close()
		t.Fatal("connected to a loopback address")
	} else if !errors.Is(err, ErrRefused) {
		t.Fatalf("%v", err)
	}
	tr = (&Fetcher{AllowPrivate: true}).client().Transport.(*http.Transport)
	c, err := tr.DialContext(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}
