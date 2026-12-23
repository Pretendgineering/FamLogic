// Package safefetch reads a web address a person typed in, for the server.
// A server that fetches addresses for people can be pointed at things only the
// server can reach (its own network, cloud metadata, other devices at home),
// so this refuses any address that resolves to a private, loopback,
// link-local or otherwise non-public place, at connect time, on every
// redirect, and never trusts a name it resolved earlier.
package safefetch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

var (
	// ErrRefused is any address the server will not fetch. The text is safe to
	// show to the person who typed it.
	ErrRefused = errors.New("that address cannot be used")
	// ErrTooLarge is a reply bigger than the limit.
	ErrTooLarge = errors.New("the file is too large")
)

// Fetcher reads public web addresses.
type Fetcher struct {
	// AllowPrivate lets tests, and an owner who runs everything at home, reach
	// private addresses. It is never set from a person's request.
	AllowPrivate bool
	// AllowHost, when set, says whether a host name or address the server's admin
	// has listed may be reached even though it is on the home network. A listed host
	// may be on a private, loopback or carrier-grade address and use any port, but
	// never a link-local address (where cloud metadata lives), a multicast or an
	// unspecified one. Everything else still has to be public. The list is checked
	// at connect time, on every redirect, and against the address actually
	// resolved, never against a name resolved earlier.
	AllowHost func(host string) bool
	// NoLoopback never connects to the server's own loopback address (127.0.0.0/8
	// or ::1), even for a listed host and even when AllowPrivate is set. Cameras
	// use it so a camera address can never point back at this server.
	NoLoopback bool
	// LanOnly lets a connection through only to a listed host on the home network (never a
	// public address), so plain http can be used there and nowhere else.
	LanOnly bool
	// NoRedirects treats any redirect as the final answer instead of following it.
	NoRedirects  bool
	Timeout      time.Duration
	MaxRedirects int
	// Resolver and Dialer exist for tests.
	Resolver *net.Resolver
	Dialer   *net.Dialer
}

// Normalize turns a webcal link into https and checks the scheme and shape.
func Normalize(raw string) (*url.URL, error) { return normalize(raw, false) }

// listed says whether the admin's allow-list names this host.
func (f *Fetcher) listed(host string) bool {
	return f.AllowHost != nil && f.AllowHost(strings.ToLower(strings.TrimSuffix(host, ".")))
}

// Lan reports whether an address is a place on a home network or a private overlay
// (Tailscale and the like): private, loopback or carrier-grade. Link-local,
// multicast and unspecified addresses are never Lan.
func Lan(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsValid() && !a.IsLinkLocalUnicast() && !a.IsLinkLocalMulticast() && !a.IsMulticast() && !a.IsUnspecified() &&
		(a.IsPrivate() || a.IsLoopback() || carrierGrade.Contains(a))
}

// mayConnect is the one decision about whether to connect to a resolved address.
func (f *Fetcher) mayConnect(host string, ip netip.Addr) bool {
	if f.NoLoopback && (ip.Unmap().IsLoopback() || ip.Unmap().IsUnspecified()) {
		return false
	}
	if f.LanOnly {
		return f.listed(host) && Lan(ip)
	}
	if f.AllowPrivate || Public(ip) {
		return true
	}
	return f.listed(host) && Lan(ip)
}

// normalizeFor checks a link the way Get does, letting any port through for a listed host.
func (f *Fetcher) normalizeFor(raw string) (*url.URL, error) {
	u, err := normalize(raw, true)
	if err != nil {
		return nil, err
	}
	if !f.AllowPrivate && !f.listed(u.Hostname()) {
		return normalize(raw, false)
	}
	return u, nil
}

func normalize(raw string, anyPort bool) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 2000 {
		return nil, ErrRefused
	}
	switch {
	case strings.HasPrefix(strings.ToLower(raw), "webcals://"):
		raw = "https://" + raw[len("webcals://"):]
	case strings.HasPrefix(strings.ToLower(raw), "webcal://"):
		raw = "https://" + raw[len("webcal://"):]
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return nil, fmt.Errorf("%w: use a full link that starts with https:// or webcal://", ErrRefused)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("%w: use a full link that starts with https:// or webcal://", ErrRefused)
	}
	if p := u.Port(); !anyPort && p != "" && p != "80" && p != "443" {
		return nil, fmt.Errorf("%w: only the standard web ports are allowed", ErrRefused)
	}
	return u, nil
}

// Public reports whether an address is a place on the open internet.
func Public(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsValid() && !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() &&
		!a.IsLinkLocalMulticast() && !a.IsMulticast() && !a.IsUnspecified() && !a.IsInterfaceLocalMulticast() &&
		!carrierGrade.Contains(a)
}

var carrierGrade = netip.MustParsePrefix("100.64.0.0/10")

func (f *Fetcher) client() *http.Client {
	d := f.Dialer
	if d == nil {
		d = &net.Dialer{Timeout: 10 * time.Second}
	}
	res := f.Resolver
	if res == nil {
		res = net.DefaultResolver
	}
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, ErrRefused
			}
			ips, err := res.LookupNetIP(ctx, "ip", host)
			if err != nil || len(ips) == 0 {
				return nil, fmt.Errorf("%w: the server could not find that address", ErrRefused)
			}
			for _, ip := range ips {
				if !f.mayConnect(host, ip) {
					return nil, ErrRefused
				}
			}
			// Connect to the address checked, not to the name again.
			var last error
			for _, ip := range ips {
				c, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if err == nil {
					return c, nil
				}
				last = err
			}
			return nil, last
		},
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		DisableKeepAlives:     true,
	}
	max := f.MaxRedirects
	if max == 0 {
		max = 4
	}
	to := f.Timeout
	if to == 0 {
		to = 30 * time.Second
	}
	return &http.Client{
		Transport: tr,
		Timeout:   to,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if f.NoRedirects {
				return http.ErrUseLastResponse
			}
			if len(via) > max {
				return ErrRefused
			}
			if _, err := f.normalizeFor(req.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}
}

// Get reads the address and returns at most max bytes of its body. A reply
// that is not 200, or is longer than max, is an error. etag and modified are
// passed when known so an unchanged file costs nothing; notModified is true on 304.
func (f *Fetcher) Get(ctx context.Context, raw string, max int64, etag, modified string) (body []byte, newETag, newModified string, notModified bool, err error) {
	u, err := f.normalizeFor(raw)
	if err != nil {
		return nil, "", "", false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", "", false, ErrRefused
	}
	req.Header.Set("User-Agent", "FamLogic calendar sync")
	req.Header.Set("Accept", "text/calendar, text/plain;q=0.5, */*;q=0.1")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	if modified != "" {
		req.Header.Set("If-Modified-Since", modified)
	}
	res, err := f.client().Do(req)
	if err != nil {
		if errors.Is(err, ErrRefused) {
			return nil, "", "", false, ErrRefused
		}
		var ue *url.Error
		if errors.As(err, &ue) && errors.Is(ue.Err, ErrRefused) {
			return nil, "", "", false, ErrRefused
		}
		return nil, "", "", false, fmt.Errorf("could not reach that address")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotModified {
		return nil, etag, modified, true, nil
	}
	if res.StatusCode != http.StatusOK {
		return nil, "", "", false, fmt.Errorf("the address answered with error %d", res.StatusCode)
	}
	lr := io.LimitReader(res.Body, max+1)
	b, err := io.ReadAll(lr)
	if err != nil {
		return nil, "", "", false, fmt.Errorf("the download was interrupted")
	}
	if int64(len(b)) > max {
		return nil, "", "", false, ErrTooLarge
	}
	return b, res.Header.Get("ETag"), res.Header.Get("Last-Modified"), false, nil
}

// Check validates an address the way Get will, so it can be refused early.
func (f *Fetcher) Check(raw string) (*url.URL, error) { return f.normalizeFor(raw) }

// Open sends a GET with the given headers and returns the response for the caller
// to read and close, with the same address rules as Get on every step, redirects
// included. A reply that is not 200 is an error. The caller limits what it reads.
func (f *Fetcher) Open(ctx context.Context, raw string, header http.Header) (*http.Response, error) {
	res, err := f.Do(ctx, raw, header)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("the address answered with error %d", res.StatusCode)
	}
	return res, nil
}

// Do is Open for a caller that wants to see any reply, such as a sign-in challenge, not only a
// 200. The address rules are the same on every step. The caller reads and closes the body.
func (f *Fetcher) Do(ctx context.Context, raw string, header http.Header) (*http.Response, error) {
	return f.send(ctx, http.MethodGet, raw, header, nil)
}

// PostJSON sends a JSON body under the same address rules as Do, for a sign-in call. The caller
// reads and closes the body.
func (f *Fetcher) PostJSON(ctx context.Context, raw string, header http.Header, body []byte) (*http.Response, error) {
	h := http.Header{}
	for k, v := range header {
		h[k] = v
	}
	h.Set("Content-Type", "application/json")
	return f.send(ctx, http.MethodPost, raw, h, body)
}

func (f *Fetcher) send(ctx context.Context, method, raw string, header http.Header, body []byte) (*http.Response, error) {
	u, err := f.normalizeFor(raw)
	if err != nil {
		return nil, err
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), rd)
	if err != nil {
		return nil, ErrRefused
	}
	for k, v := range header {
		req.Header[k] = v
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "FamLogic picture frame")
	}
	res, err := f.client().Do(req)
	if err != nil {
		var ue *url.Error
		if errors.Is(err, ErrRefused) || (errors.As(err, &ue) && errors.Is(ue.Err, ErrRefused)) {
			return nil, ErrRefused
		}
		return nil, fmt.Errorf("could not reach that address")
	}
	return res, nil
}
