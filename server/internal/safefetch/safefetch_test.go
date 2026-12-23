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

func TestLan(t *testing.T) {
	for _, a := range []string{"127.0.0.1", "10.1.2.3", "192.168.1.9", "172.16.0.1", "100.64.0.1", "fd00::1", "::1"} {
		if !Lan(netip.MustParseAddr(a)) {
			t.Fatalf("%s is on a home network", a)
		}
	}
	for _, a := range []string{"169.254.169.254", "fe80::1", "0.0.0.0", "224.0.0.1", "8.8.8.8"} {
		if Lan(netip.MustParseAddr(a)) {
			t.Fatalf("%s is never a home-network address", a)
		}
	}
}

func TestListedHostReachesHomeNetworkButNothingElseDoes(t *testing.T) {
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("album")) }))
	defer inner.Close()
	host := strings.TrimPrefix(inner.URL, "http://")
	name := host[:strings.LastIndex(host, ":")] // 127.0.0.1
	ctx := context.Background()
	if res, err := (&Fetcher{}).Open(ctx, inner.URL, nil); err == nil {
		res.Body.Close()
		t.Fatal("an unlisted home address was reached")
	}
	listed := &Fetcher{AllowHost: func(h string) bool { return h == name }}
	res, err := listed.Open(ctx, inner.URL, nil)
	if err != nil {
		t.Fatalf("a listed host, on any port, is reachable: %v", err)
	}
	res.Body.Close()
	// The name is what is listed: the same machine by another name is not.
	other := strings.Replace(inner.URL, name, "localhost", 1)
	if res, err := listed.Open(ctx, other, nil); err == nil {
		res.Body.Close()
		t.Fatal("a different name for the same machine got through")
	}
	// Link-local (cloud metadata) stays out of reach even when listed.
	meta := &Fetcher{AllowHost: func(string) bool { return true }}
	if res, err := meta.Open(ctx, "http://169.254.169.254/latest/meta-data", nil); err == nil {
		res.Body.Close()
		t.Fatal("link-local was reached")
	}
}

func TestRedirectFromAListedHostToAnUnlistedOneIsRefused(t *testing.T) {
	secret := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("secret")) }))
	defer secret.Close()
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace(secret.URL, "127.0.0.1", "localhost", 1), http.StatusFound)
	}))
	defer front.Close()
	f := &Fetcher{AllowHost: func(h string) bool { return h == "127.0.0.1" }}
	if res, err := f.Open(context.Background(), front.URL, nil); err == nil {
		res.Body.Close()
		t.Fatal("a redirect to an unlisted host was followed")
	} else if !errors.Is(err, ErrRefused) {
		t.Fatalf("refused, not a network error: %v", err)
	}
	// A redirect to a link-local address is refused even if every host is listed.
	meta := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data", http.StatusFound)
	}))
	defer meta.Close()
	all := &Fetcher{AllowHost: func(string) bool { return true }}
	if res, err := all.Open(context.Background(), meta.URL, nil); err == nil {
		res.Body.Close()
		t.Fatal("a redirect to link-local was followed")
	}
}

func TestNoLoopbackRefusesTheServersOwnAddressEvenWhenListed(t *testing.T) {
	inner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("x")) }))
	defer inner.Close()
	ctx := context.Background()
	all := func(string) bool { return true }
	// Control: the same listed address is reachable when loopback is not refused.
	ok := &Fetcher{AllowHost: all}
	res, err := ok.Open(ctx, inner.URL, nil)
	if err != nil {
		t.Fatalf("control: %v", err)
	}
	res.Body.Close()
	for name, f := range map[string]*Fetcher{
		"listed":        {AllowHost: all, NoLoopback: true},
		"allow private": {AllowPrivate: true, NoLoopback: true},
	} {
		for _, u := range []string{inner.URL, strings.Replace(inner.URL, "127.0.0.1", "localhost", 1)} {
			if res, err := f.Open(ctx, u, nil); err == nil {
				res.Body.Close()
				t.Fatalf("%s: loopback was reached at %s", name, u)
			} else if !errors.Is(err, ErrRefused) {
				t.Fatalf("%s: refused, not a network error: %v", name, err)
			}
		}
	}
}
