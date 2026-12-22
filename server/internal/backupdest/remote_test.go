package backupdest

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/pretendgineering/famlogic/server/internal/backup"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
)

// memSealer stands in for the server's keyring.
type memSealer struct{ key crypto.Key }

func (memSealer) EnsureGroup(context.Context, string) error { return nil }
func (m memSealer) Seal(_ context.Context, g, c string, p, aad []byte) ([]byte, error) {
	return crypto.Seal(m.key, p, append([]byte(g+c), aad...))
}
func (m memSealer) Open(_ context.Context, g, c string, s, aad []byte) ([]byte, error) {
	return crypto.Open(m.key, s, append([]byte(g+c), aad...))
}

// fakeSFTP serves one folder over SFTP on a local port with a password.
type fakeSFTP struct {
	addr   string
	root   string
	finger string
	ln     net.Listener
}

func startSFTP(t *testing.T, root, user, pass string) *fakeSFTP {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	conf := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if c.User() == user && string(p) == pass {
			return nil, nil
		}
		return nil, fmt.Errorf("denied")
	}}
	conf.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSFTP{addr: ln.Addr().String(), root: root, finger: ssh.FingerprintSHA256(signer.PublicKey()), ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(c, conf)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for nc := range chans {
					if nc.ChannelType() != "session" {
						nc.Reject(ssh.UnknownChannelType, "no")
						continue
					}
					ch, creqs, _ := nc.Accept()
					go func() {
						for r := range creqs {
							ok := r.Type == "subsystem" && len(r.Payload) > 4 && string(r.Payload[4:]) == "sftp"
							r.Reply(ok, nil)
							if ok {
								srv, _ := sftp.NewServer(ch, sftp.WithServerWorkingDirectory(root))
								srv.Serve()
								ch.Close()
							}
						}
					}()
				}
			}()
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return f
}

func (f *fakeSFTP) hostPort() (string, int) {
	h, p, _ := net.SplitHostPort(f.addr)
	var port int
	fmt.Sscan(p, &port)
	return h, port
}

func TestSFTPDestinationPinsTheHostKeyAndKeepsCredentialsSealed(t *testing.T) {
	f := newFx(t)
	f.s.Seal = memSealer{key: f.s.Key}
	ctx := context.Background()
	remote := t.TempDir()
	srv := startSFTP(t, remote, "famlogic", "a made-up sftp password")
	host, port := srv.hostPort()
	os.MkdirAll(filepath.Join(remote, "backups"), 0o755)
	// A wrong password is refused when the destination is added.
	if _, err := f.s.Create(ctx, "a", Input{Name: "NAS", Kind: "sftp", Host: host, Port: port, Username: "famlogic", Password: "wrong", Path: remote + "/backups", Enabled: true}); err == nil {
		t.Fatal("added with a wrong password")
	}
	d, err := f.s.Create(ctx, "a", Input{Name: "NAS", Kind: "sftp", Host: host, Port: port, Username: "famlogic", Password: "a made-up sftp password", Path: remote + "/backups", Keep: 2, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if d.HostKey != srv.finger || !d.HasSecret {
		t.Fatalf("host key or secret flag: %+v", d)
	}
	var raw []byte
	f.s.DB.QueryRow(`SELECT secret FROM backup_destinations WHERE id=?`, d.ID).Scan(&raw)
	if strings.Contains(string(raw), "a made-up sftp password") {
		t.Fatal("the password is stored in the clear")
	}
	var cfg string
	f.s.DB.QueryRow(`SELECT config FROM backup_destinations WHERE id=?`, d.ID).Scan(&cfg)
	if strings.Contains(cfg, "a made-up sftp password") {
		t.Fatal("the password is in the settings column")
	}
	for i := 0; i < 3; i++ {
		at := f.now.Add(time.Duration(i) * time.Hour)
		f.backup(t, at)
		f.now = at.Add(time.Minute)
		got, err := f.s.Run(ctx, d.ID)
		if err != nil || got.LastState != StateOK || got.LastVerifyOK == nil || !*got.LastVerifyOK {
			t.Fatalf("run %d: %+v %v", i, got, err)
		}
	}
	if files, _ := backup.List(filepath.Join(remote, "backups")); len(files) != 2 {
		t.Fatalf("kept %d on the server, want 2", len(files))
	}
	// Another server answering at the same address is not trusted.
	srv.ln.Close()
	other := startSFTPOn(t, srv.addr, remote, "famlogic", "a made-up sftp password")
	_ = other
	f.now = f.now.Add(48 * time.Hour)
	got, _ := f.s.Run(ctx, d.ID)
	if got.LastState != StateUnavailable || !strings.Contains(got.LastError, "host key") {
		t.Fatalf("a changed host key was accepted: %+v", got)
	}
}

func startSFTPOn(t *testing.T, addr, root, user, pass string) *fakeSFTP {
	t.Helper()
	for i := 0; i < 50; i++ { // the old listener may take a moment to release the port
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			ln.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Reuse the single-server helper by listening on the same port.
	srv := startSFTP(t, root, user, pass)
	// startSFTP picks a free port; move this one onto addr by proxying.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Skipf("cannot reuse the port: %v", err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				u, err := net.Dial("tcp", srv.addr)
				if err != nil {
					c.Close()
					return
				}
				go io.Copy(u, c)
				io.Copy(c, u)
				c.Close()
				u.Close()
			}()
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return srv
}

func TestSFTPPrivateKeyAndMissingFolder(t *testing.T) {
	f := newFx(t)
	f.s.Seal = memSealer{key: f.s.Key}
	ctx := context.Background()
	remote := t.TempDir()
	srv := startSFTP(t, remote, "famlogic", "pw")
	host, port := srv.hostPort()
	// A key the server does not accept is refused at add time.
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	blk, _ := ssh.MarshalPrivateKey(priv, "")
	if _, err := f.s.Create(ctx, "a", Input{Name: "k", Kind: "sftp", Host: host, Port: port, Username: "famlogic", PrivateKey: string(pem.EncodeToMemory(blk)), Path: "/x"}); err == nil {
		t.Fatal("a key the server does not know was accepted")
	}
	f.backup(t, f.now)
	d, err := f.s.Create(ctx, "a", Input{Name: "NAS", Kind: "sftp", Host: host, Port: port, Username: "famlogic", Password: "pw", Path: "/not-there", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := f.s.Run(ctx, d.ID)
	if got.LastState != StateUnavailable || !strings.Contains(got.LastError, "does not exist") {
		t.Fatalf("%+v", got)
	}
}

// fakeS3 is a small in-memory bucket that checks every request is signed.
type fakeS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
	signed  int
	unsign  int
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/") || r.Header.Get("x-amz-date") == "" {
		f.unsign++
		w.WriteHeader(403)
		return
	}
	f.signed++
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 2)
	if parts[0] != "bucket" {
		w.WriteHeader(404)
		return
	}
	key := ""
	if len(parts) == 2 {
		key = parts[1]
	}
	switch {
	case r.Method == "HEAD":
		w.WriteHeader(200)
	case r.Method == "PUT":
		b, _ := io.ReadAll(r.Body)
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != r.Header.Get("x-amz-content-sha256") {
			w.WriteHeader(400)
			return
		}
		f.objects[key] = b
	case r.Method == "GET" && key == "":
		prefix := r.URL.Query().Get("prefix")
		var keys []string
		for k := range f.objects {
			if strings.HasPrefix(k, prefix) {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		type c struct {
			Key string `xml:"Key"`
		}
		var out struct {
			XMLName   xml.Name `xml:"ListBucketResult"`
			Contents  []c      `xml:"Contents"`
			Truncated bool     `xml:"IsTruncated"`
		}
		for _, k := range keys {
			out.Contents = append(out.Contents, c{k})
		}
		xml.NewEncoder(w).Encode(out)
	case r.Method == "GET":
		b, ok := f.objects[key]
		if !ok {
			w.WriteHeader(404)
			return
		}
		w.Write(b)
	case r.Method == "DELETE":
		delete(f.objects, key)
		w.WriteHeader(204)
	}
}

func TestS3DestinationSignsEveryRequestAndKeepsTheNewest(t *testing.T) {
	f := newFx(t)
	f.s.Seal = memSealer{key: f.s.Key}
	ctx := context.Background()
	fake := &fakeS3{objects: map[string][]byte{"other/unrelated.txt": []byte("keep me")}}
	ts := httptest.NewServer(fake)
	defer ts.Close()
	if _, err := f.s.Create(ctx, "a", Input{Name: "cloud", Kind: "s3", Endpoint: "http://203.0.113.9", Bucket: "bucket", AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "s3cret"}); err == nil {
		t.Fatal("plain http to a public address was accepted")
	}
	d, err := f.s.Create(ctx, "a", Input{Name: "cloud", Kind: "s3", Endpoint: ts.URL, Bucket: "bucket", Path: "famlogic", Keep: 2, AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "s3cret", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		at := f.now.Add(time.Duration(i) * time.Hour)
		f.backup(t, at)
		f.now = at.Add(time.Minute)
		got, err := f.s.Run(ctx, d.ID)
		if err != nil || got.LastState != StateOK {
			t.Fatalf("run %d: %+v %v", i, got, err)
		}
	}
	n := 0
	for k := range fake.objects {
		if strings.HasPrefix(k, "famlogic/famlogic-") {
			n++
		}
	}
	if n != 2 || string(fake.objects["other/unrelated.txt"]) != "keep me" {
		t.Fatalf("objects: %v", fake.objects)
	}
	if fake.unsign != 0 || fake.signed == 0 {
		t.Fatalf("unsigned requests: %d, signed: %d", fake.unsign, fake.signed)
	}
	// A wrong key is reported as unavailable, not as a transfer failure.
	d2, _ := f.s.Create(ctx, "a", Input{Name: "bad", Kind: "s3", Endpoint: ts.URL, Bucket: "bucket", AccessKeyID: "WRONG", SecretAccessKey: "x", Enabled: true})
	f.now = f.now.Add(time.Hour)
	if got, _ := f.s.Run(ctx, d2.ID); got.LastState != StateUnavailable {
		t.Fatalf("%+v", got)
	}
	// Changing the settings keeps the stored secret when none is sent.
	if _, err := f.s.Update(ctx, d.ID, Input{Name: "cloud 2", Endpoint: ts.URL, Bucket: "bucket", Path: "famlogic", Keep: 3, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(48 * time.Hour)
	if got, _ := f.s.Run(ctx, d.ID); got.LastState != StateOK {
		t.Fatalf("after a change: %+v", got)
	}
}
