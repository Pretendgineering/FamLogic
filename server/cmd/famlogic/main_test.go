package main

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/store"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestVersionFlag(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(context.Background(), &out, &errOut, []string{"--version"}, env(nil)); code != 0 {
		t.Fatalf("exit code %d, want 0", code)
	}
	if !strings.HasPrefix(out.String(), "famlogic ") {
		t.Fatalf("output %q", out.String())
	}
}

func TestCleanStartAndRestart(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	for i := 0; i < 2; i++ {
		var out, errOut bytes.Buffer
		if code := run(context.Background(), &out, &errOut, []string{"--check"}, env(map[string]string{"FAMLOGIC_DATA_DIR": root})); code != 0 {
			t.Fatalf("run %d: exit %d: %s", i, code, errOut.String())
		}
		if !strings.Contains(out.String(), root) {
			t.Fatalf("banner does not name the data directory: %q", out.String())
		}
	}
}

func TestMissingConfigExitsWithAPlainMessage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(context.Background(), &out, &errOut, nil, env(nil)); code != 2 {
		t.Fatalf("exit code %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "FAMLOGIC_DATA_DIR") {
		t.Fatalf("message %q", errOut.String())
	}
}

func TestRefusesADatabaseNewerThanTheBinary(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data")
	e := env(map[string]string{"FAMLOGIC_DATA_DIR": root})
	var out, errOut bytes.Buffer
	if code := run(context.Background(), &out, &errOut, []string{"--check"}, e); code != 0 {
		t.Fatalf("first start failed: %s", errOut.String())
	}
	db, err := store.Open(filepath.Join(root, "db", "famlogic.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (9999, 'x')`)
	db.Close()
	errOut.Reset()
	if code := run(context.Background(), &out, &errOut, nil, e); code != 1 {
		t.Fatalf("exit code %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "newer") {
		t.Fatalf("message %q", errOut.String())
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestServesHealthAndStopsGracefully(t *testing.T) {
	port := freePort(t)
	e := env(map[string]string{"FAMLOGIC_DATA_DIR": filepath.Join(t.TempDir(), "data"), "FAMLOGIC_PORT": fmt.Sprint(port)})
	ctx, cancel := context.WithCancel(context.Background())
	var out, errOut bytes.Buffer
	code := make(chan int, 1)
	go func() { code <- run(ctx, &out, &errOut, nil, e) }()

	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	deadline := time.Now().Add(10 * time.Second)
	for {
		resp, err := http.Get(base + "/healthz")
		if err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never answered: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	for _, path := range []string{"/healthz", "/readyz", "/v1/ping"} {
		resp, err := http.Get(base + path)
		if err != nil || resp.StatusCode != 200 {
			t.Fatalf("%s: %v %v", path, resp, err)
		}
		resp.Body.Close()
	}
	if c := run(context.Background(), &bytes.Buffer{}, &bytes.Buffer{}, []string{"--healthcheck"}, e); c != 0 {
		t.Fatalf("--healthcheck against a running server: exit %d", c)
	}
	cancel()
	select {
	case c := <-code:
		if c != 0 {
			t.Fatalf("exit %d: %s", c, errOut.String())
		}
	case <-time.After(15 * time.Second):
		t.Fatal("server did not stop")
	}
}

func TestHealthcheckFailsWhenNothingIsRunning(t *testing.T) {
	e := env(map[string]string{"FAMLOGIC_PORT": fmt.Sprint(freePort(t))})
	if c := run(context.Background(), &bytes.Buffer{}, &bytes.Buffer{}, []string{"--healthcheck"}, e); c != 1 {
		t.Fatalf("exit %d, want 1", c)
	}
}
