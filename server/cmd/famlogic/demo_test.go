package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func startDemo(t *testing.T, data, keys string) (base string, stop func()) {
	t.Helper()
	port := freePort(t)
	e := env(map[string]string{"FAMLOGIC_DATA_DIR": data, "FAMLOGIC_KEY_DIR": keys, "FAMLOGIC_PORT": fmt.Sprint(port), "FAMLOGIC_DEMO": "1"})
	ctx, cancel := context.WithCancel(context.Background())
	var out, errOut bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- run(ctx, &out, &errOut, nil, e) }()
	base = fmt.Sprintf("http://127.0.0.1:%d", port)
	deadline := time.Now().Add(15 * time.Second)
	for {
		if resp, err := http.Get(base + "/healthz"); err == nil {
			resp.Body.Close()
			break
		}
		select {
		case c := <-done:
			t.Fatalf("demo stopped with %d: %s", c, errOut.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("demo never answered: %s", errOut.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	return base, func() {
		cancel()
		select {
		case <-done:
		case <-time.After(15 * time.Second):
			t.Fatal("demo did not stop")
		}
	}
}

func call(t *testing.T, method, url, token string, body any) (int, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, url, r)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func TestDemoModeIsAMadeUpFamilyThatResetsAndSendsNothing(t *testing.T) {
	root := t.TempDir()
	data, keys := filepath.Join(root, "data"), filepath.Join(root, "keys")
	base, stop := startDemo(t, data, keys)

	// The server says it is a demo, and the made-up family can sign in.
	_, b := call(t, "GET", base+"/v1/setup", "", nil)
	var st struct {
		NeedsSetup bool `json:"needsSetup"`
		Demo       bool `json:"demo"`
	}
	json.Unmarshal(b, &st)
	if st.NeedsSetup || !st.Demo {
		t.Fatalf("setup status: %s", b)
	}
	login := func(name string) string {
		code, b := call(t, "POST", base+"/v1/session", "", map[string]string{"username": name, "password": DemoPassword})
		if code != 200 {
			t.Fatalf("%s: %d %s", name, code, b)
		}
		var l struct{ Token string }
		json.Unmarshal(b, &l)
		return l.Token
	}
	sam := login("Sam")
	for _, n := range []string{"Jules", "Robin", "Pat"} {
		login(n)
	}
	// Sam has a shared task assigned to them.
	_, b = call(t, "GET", base+"/v1/groups", sam, nil)
	var gl struct {
		Groups []struct{ GroupId string }
	}
	json.Unmarshal(b, &gl)
	if len(gl.Groups) != 1 {
		t.Fatalf("groups: %s", b)
	}
	_, b = call(t, "GET", base+"/v1/groups/"+gl.Groups[0].GroupId+"/tasks?tab=tasks", sam, nil)
	if !strings.Contains(string(b), "Put the recycling out") {
		t.Fatalf("Sam's task missing: %s", b)
	}
	// Nothing can release the hold, and the demo says why.
	jules := login("Jules")
	if code, _ := call(t, "POST", base+"/v1/session/elevate", jules, map[string]string{"password": DemoPassword, "groupId": gl.Groups[0].GroupId}); code != 200 {
		t.Fatalf("elevate: %d", code)
	}
	if code, b := call(t, "POST", base+"/v1/server/outbound/release", jules, nil); code != 409 || !strings.Contains(string(b), "demo") {
		t.Fatalf("release in a demo: %d %s", code, b)
	}
	// Change something, then restart: the baseline is back.
	call(t, "POST", base+"/v1/groups/"+gl.Groups[0].GroupId+"/tasks", jules, map[string]any{"title": "Added during the demo", "changeId": "x1"})
	stop()
	base2, stop2 := startDemo(t, data, keys)
	defer stop2()
	_, b = call(t, "POST", base2+"/v1/session", "", map[string]string{"username": "Jules", "password": DemoPassword})
	var l struct{ Token string }
	json.Unmarshal(b, &l)
	_, b = call(t, "GET", base2+"/v1/groups", l.Token, nil)
	json.Unmarshal(b, &gl)
	_, b = call(t, "GET", base2+"/v1/groups/"+gl.Groups[0].GroupId+"/tasks?tab=tasks", l.Token, nil)
	if strings.Contains(string(b), "Added during the demo") || !strings.Contains(string(b), "Feed the fish") {
		t.Fatalf("not back at the baseline: %s", b)
	}
}

func TestDemoModeNeverWipesARealFolder(t *testing.T) {
	root := t.TempDir()
	data, keys := filepath.Join(root, "data"), filepath.Join(root, "keys")
	os.MkdirAll(filepath.Join(data, "db"), 0o700)
	os.MkdirAll(keys, 0o700)
	precious := filepath.Join(data, "db", "famlogic.db")
	os.WriteFile(precious, []byte("a real family"), 0o600)
	var out, errOut bytes.Buffer
	e := env(map[string]string{"FAMLOGIC_DATA_DIR": data, "FAMLOGIC_KEY_DIR": keys, "FAMLOGIC_PORT": fmt.Sprint(freePort(t)), "FAMLOGIC_DEMO": "1"})
	if code := run(context.Background(), &out, &errOut, nil, e); code == 0 {
		t.Fatal("demo mode started on a real folder")
	}
	if !strings.Contains(errOut.String(), "not a demo folder") {
		t.Fatalf("message: %s", errOut.String())
	}
	if b, err := os.ReadFile(precious); err != nil || string(b) != "a real family" {
		t.Fatalf("the real data was touched: %q %v", b, err)
	}
}
