package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"
)

type route struct{ method, path string }

func (r route) String() string { return r.method + " " + r.path }

// contractRoutes reads every method and path from contracts/openapi.yaml.
func contractRoutes(t *testing.T) []route {
	t.Helper()
	f, err := os.Open("../../../contracts/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []route
	inPaths, path := false, ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case line == "paths:":
			inPaths = true
		case inPaths && len(line) > 0 && line[0] != ' ' && line[0] != '#':
			inPaths = false
		case inPaths && strings.HasPrefix(line, "  /") && strings.HasSuffix(line, ":"):
			path = strings.TrimSuffix(strings.TrimSpace(line), ":")
		case inPaths && path != "" && strings.HasPrefix(line, "    ") && !strings.HasPrefix(line, "     "):
			m := strings.TrimSuffix(strings.TrimSpace(line), ":")
			switch m {
			case "get", "post", "put", "patch", "delete":
				out = append(out, route{strings.ToUpper(m), path})
			}
		}
	}
	return out
}

// exceptions reads contracts/route-exceptions.txt, with the section it is in.
func exceptions(t *testing.T) (notServed, notInContract map[string]bool) {
	t.Helper()
	raw, err := os.ReadFile("../../../contracts/route-exceptions.txt")
	if err != nil {
		t.Fatal(err)
	}
	notServed, notInContract = map[string]bool{}, map[string]bool{}
	cur := notInContract
	for _, line := range strings.Split(string(raw), "\n") {
		switch {
		case strings.HasPrefix(line, "# In the contract but not served"):
			cur = notServed
		case strings.HasPrefix(line, "# Served but not in the contract"):
			cur = notInContract
		case line == "" || strings.HasPrefix(line, "#"):
		default:
			r, why, ok := strings.Cut(line, " # ")
			if !ok || strings.TrimSpace(why) == "" {
				t.Fatalf("an exception needs a reason after ' # ': %q", line)
			}
			cur[strings.TrimSpace(r)] = true
		}
	}
	return
}

var literalRoute = regexp.MustCompile(`"(GET|POST|PUT|PATCH|DELETE) (/[^"\s]*)"`)

// servedLiterals finds every route written out in full in the server's source.
// Routes built from a prefix and a suffix are not seen here; the probe below
// covers every contract route against the running server instead.
func servedLiterals(t *testing.T) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, dir := range []string{"../../internal/api", "../../internal/caldav"} {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") || strings.HasSuffix(f, ".gen.go") {
				continue
			}
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range literalRoute.FindAllStringSubmatch(string(raw), -1) {
				// "GET /" is the web app's catch-all, and a pattern ending in "/" is the start of one built
				// with a suffix, such as ".../trades/{tradeId}/"+action.
				if strings.HasSuffix(m[2], "/") {
					continue
				}
				out[m[1]+" "+m[2]] = true
			}
		}
	}
	return out
}

// Every path and method in the contract must be served, and every route the server writes out in full must be
// in the contract, unless contracts/route-exceptions.txt says why not. A web or Android client is generated
// from the contract, so a route that drifts from it breaks a screen that the mocked tests cannot see.
func TestContractAndServerRoutesAgree(t *testing.T) {
	contract := contractRoutes(t)
	if len(contract) < 100 {
		t.Fatalf("read only %d routes from the contract", len(contract))
	}
	notServed, notInContract := exceptions(t)

	port := freePort(t)
	e := env(map[string]string{"FAMLOGIC_DATA_DIR": filepath.Join(t.TempDir(), "data"), "FAMLOGIC_KEY_DIR": keyDir(t), "FAMLOGIC_PORT": fmt.Sprint(port)})
	ctx, cancel := context.WithCancel(context.Background())
	var out, errOut bytes.Buffer
	code := make(chan int, 1)
	go func() { code <- run(ctx, &out, &errOut, nil, e) }()
	defer func() { cancel(); <-code }()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	deadline := time.Now().Add(60 * time.Second)
	for {
		resp, err := http.Get(base + "/healthz")
		if err == nil {
			resp.Body.Close()
			break
		}
		select {
		case c := <-code:
			t.Fatalf("server stopped with exit %d: %s", c, errOut.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never answered: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}

	inContract := map[string]bool{}
	var missing []string
	for _, r := range contract {
		inContract[r.String()] = true
		url := base + regexp.MustCompile(`\{[^}]+\}`).ReplaceAllString(r.path, "x")
		req, _ := http.NewRequest(r.method, url, strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s: %v", r, err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		// The router's own answers: 404 for no such path, 405 for a path with no such method, and the web
		// app's page for a GET that no API route claimed.
		unrouted := resp.StatusCode == http.StatusMethodNotAllowed && strings.Contains(string(body), "Method Not Allowed") ||
			resp.StatusCode == http.StatusNotFound && strings.HasPrefix(string(body), "404 page not found") ||
			strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html")
		switch {
		case unrouted && !notServed[r.String()]:
			missing = append(missing, r.String())
		case !unrouted && notServed[r.String()]:
			t.Errorf("%s is listed as not served but it is served; remove it from contracts/route-exceptions.txt", r)
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Errorf("in the contract but not served: %s", m)
	}

	var extra []string
	for r := range servedLiterals(t) {
		if !inContract[r] && !notInContract[r] {
			extra = append(extra, r)
		}
	}
	sort.Strings(extra)
	for _, r := range extra {
		t.Errorf("served but not in the contract: %s", r)
	}
	for r := range notInContract {
		if inContract[r] {
			t.Errorf("%s is listed as not in the contract but it is; remove it from contracts/route-exceptions.txt", r)
		}
	}
}
