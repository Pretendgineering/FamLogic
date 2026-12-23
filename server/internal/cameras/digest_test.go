package cameras

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseChallenge(t *testing.T) {
	c, ok := parseChallenge(`Digest realm="cam, one", nonce="abc123", qop="auth,auth-int", algorithm=SHA-256, opaque="op"`)
	if !ok || c.realm != "cam, one" || c.nonce != "abc123" || !c.qopAuth || c.algorithm != "SHA-256" || c.opaque != "op" {
		t.Fatalf("%+v %v", c, ok)
	}
	for _, h := range []string{"", `Basic realm="x"`, `Digest realm="x"`, "Bearer abc"} {
		if _, ok := parseChallenge(h); ok {
			t.Fatalf("%q is not a usable Digest challenge", h)
		}
	}
}

// digestCamera is a made-up camera that asks for Digest sign-in and checks the answer the way a camera would.
func digestCamera(t *testing.T, alg string, qop bool, first *string) *httptest.Server {
	t.Helper()
	sum := func(s string) string {
		if alg == "SHA-256" {
			h := sha256.Sum256([]byte(s))
			return hex.EncodeToString(h[:])
		}
		h := md5.Sum([]byte(s))
		return hex.EncodeToString(h[:])
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth == "" {
			*first = "no login on the first request"
			ch := `Digest realm="cam", nonce="n0nce", opaque="oq"`
			if alg != "" {
				ch += ", algorithm=" + alg
			}
			if qop {
				ch += `, qop="auth"`
			}
			w.Header().Set("WWW-Authenticate", ch)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f := map[string]string{}
		for _, part := range strings.Split(strings.TrimPrefix(auth, "Digest "), ", ") {
			k, v, _ := strings.Cut(part, "=")
			f[k] = strings.Trim(v, `"`)
		}
		ha1 := sum("viewer:cam:s3cret-pass")
		ha2 := sum("GET:" + r.URL.RequestURI())
		want := sum(ha1 + ":n0nce:" + ha2)
		if qop {
			want = sum(ha1 + ":n0nce:" + f["nc"] + ":" + f["cnonce"] + ":auth:" + ha2)
		}
		if f["username"] != "viewer" || f["response"] != want || f["opaque"] != "oq" || f["uri"] != r.URL.RequestURI() {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write(jpeg)
	}))
	t.Cleanup(s.Close)
	return s
}

func TestDigestSignInIsAnsweredOnlyWhenTheCameraAsks(t *testing.T) {
	for _, tc := range []struct {
		alg string
		qop bool
	}{{"", false}, {"MD5", true}, {"SHA-256", true}} {
		t.Run(fmt.Sprintf("%s qop=%v", tc.alg, tc.qop), func(t *testing.T) {
			f, ctx := newFx(t)
			var first string
			cam := digestCamera(t, tc.alg, tc.qop, &first)
			list(f, "127.0.0.1")
			c, err := f.c.Add(ctx, f.jules, Input{Name: "Door", SnapshotURL: cam.URL + "/snap?ch=1", Username: "viewer", Password: "s3cret-pass"})
			if err != nil {
				t.Fatalf("a Digest camera was not added: %v", err)
			}
			if first != "no login on the first request" {
				t.Fatalf("the login was sent before the camera asked: %q", first)
			}
			f.c.Grant(ctx, f.jules, c.ID, f.robinMem)
			*f.now = f.now.Add(2 * time.Second)
			if s, err := f.c.Snapshot(ctx, f.robin, c.ID); err != nil || len(s.Data) == 0 {
				t.Fatalf("%v", err)
			}
		})
	}
}

func TestADigestCameraWithAWrongPasswordIsRefusedWithoutDetail(t *testing.T) {
	f, ctx := newFx(t)
	var first string
	cam := digestCamera(t, "MD5", true, &first)
	list(f, "127.0.0.1")
	_, err := f.c.Add(ctx, f.jules, Input{Name: "Door", SnapshotURL: cam.URL, Username: "viewer", Password: "wrong-pass"})
	if !errors.Is(err, ErrUnreachable) || strings.Contains(err.Error(), "wrong-pass") || strings.Contains(err.Error(), "Digest") {
		t.Fatalf("%v", err)
	}
}
