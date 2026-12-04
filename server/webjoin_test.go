package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

// Accepting an invite in a browser: an account with no phone signed in; a parent lands in the console.
func TestWebJoin(t *testing.T) {
	e := newEnv(t)
	e.do("POST", "/api/admin/login", "", map[string]string{"password": "correct horse"})
	_, parent := e.do("POST", "/api/admin/invites", "", map[string]string{"name": "Alex", "access": "parent"})
	_, grandma := e.do("POST", "/api/admin/invites", "", map[string]string{"name": "Nan", "access": "grandparent"})
	_, little := e.do("POST", "/api/admin/invites", "", map[string]string{"name": "Pip", "access": "younger_child"})
	e.cookie = nil

	// The invite page offers the form for a parent, not for a younger child's code.
	page := func(code string) string {
		res, err := http.Get(e.srv.URL + "/join/" + code)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	if !strings.Contains(page(parent["code"].(string)), `id="web-join"`) || strings.Contains(page(little["code"].(string)), `id="web-join"`) {
		t.Fatal("the join form shows for the wrong invites")
	}

	if res, _ := e.do("POST", "/api/join", "", map[string]any{"code": little["code"], "web": true}); res.StatusCode != 400 {
		t.Fatalf("a younger child's code in a browser: %d", res.StatusCode)
	}
	if res, _ := e.do("POST", "/api/join", "", map[string]any{"code": parent["code"], "web": true}); res.StatusCode != 400 {
		t.Fatalf("no username or password: %d", res.StatusCode)
	}
	res, out := e.do("POST", "/api/join", "", map[string]any{"code": parent["code"], "web": true, "username": "alex", "password": "a fine long passphrase 42"})
	if res.StatusCode != 200 || out["console"] != true || out["token"] != nil || e.cookie == nil {
		t.Fatalf("parent joining on the web: %d %v", res.StatusCode, out)
	}
	m, _ := e.app.store.MemberByUsername("alex")
	if m == nil || len(m.Devices) != 0 {
		t.Fatalf("no phone should be signed in: %+v", m)
	}
	// The session works: they're in the console as themselves.
	if res, s := e.do("GET", "/api/admin/session", "", nil); res.StatusCode != 200 || s == nil {
		t.Fatalf("session: %d", res.StatusCode)
	}
	// A grandparent gets an account (for the app) but no console session.
	e.cookie = nil
	res, out = e.do("POST", "/api/join", "", map[string]any{"code": grandma["code"], "web": true, "username": "nan", "password": "another long passphrase 7"})
	if res.StatusCode != 200 || out["console"] != false || e.cookie != nil {
		t.Fatalf("grandparent joining on the web: %d %v", res.StatusCode, out)
	}
	// And can sign in on a phone afterwards.
	if res, _ := e.do("POST", "/api/signin", "", map[string]string{"username": "nan", "password": "another long passphrase 7"}); res.StatusCode != 200 {
		t.Fatalf("signing in on a phone later: %d", res.StatusCode)
	}
}
