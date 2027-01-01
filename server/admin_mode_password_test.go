package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Admin Mode takes the admin's password, on that phone or browser only, and ends by itself.
func TestAdminModePassword(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	allModulesOn(t, e)
	e.cookie = nil
	if err := e.app.store.SetAccess(f.momID, AccessAdmin, true); err != nil {
		t.Fatal(err)
	}
	const pass, next = "three blue kettles", "nine green ladders"
	enter := func(token, password string, want int) map[string]any {
		t.Helper()
		st, out := e.status("POST", "/api/me/admin-mode", token, map[string]string{"password": password})
		if st != want {
			t.Fatalf("entering with %q: %d %v, want %d", password, st, out, want)
		}
		return out
	}
	// The people pages and children's own lists both go by it.
	acts := func(what, token string, want bool) {
		t.Helper()
		for _, path := range []string{"/api/admin/members", "/api/lists"} {
			if st, _ := e.status("GET", path+"?adminMode=1", token, nil); (st == 200) != want {
				t.Errorf("%s: %s gave %d", what, path, st)
			}
		}
	}

	enter(f.mom, pass, 400) // she has no password yet
	if st, out := e.status("POST", "/api/me/password", f.mom, map[string]string{"newPassword": pass, "username": "mom"}); st != 200 {
		t.Fatalf("setting a password: %d %v", st, out)
	}
	acts("before her password", f.mom, false)
	enter(f.mom, "wrong", 403)
	acts("after a wrong password", f.mom, false)
	if out := enter(f.mom, pass, 200); out["seconds"] != adminModeTime.Seconds() {
		t.Errorf("lasts %v", out["seconds"])
	}
	acts("in Admin Mode", f.mom, true)
	// Still only when a request asks for it.
	if st, _ := e.status("GET", "/api/admin/members", f.mom, nil); st != 403 {
		t.Errorf("without asking: %d", st)
	}

	// Her other phone isn't in it.
	_, in := e.status("POST", "/api/signin", "", map[string]string{"username": "mom", "password": pass, "device": "tablet"})
	if other, _ := in["token"].(string); other == "" {
		t.Fatalf("signing in on another phone: %v", in)
	} else {
		if other == f.mom {
			t.Fatal("the same sign-in")
		}
		if e.app.adminModes.has("phone:"+hashToken(other), f.momID) {
			t.Error("a new sign-in starts out in Admin Mode")
		}
		f.mom = other
	}
	enter(f.mom, pass, 200)
	acts("on the phone she's using", f.mom, true)

	// Out of it, run out of time, no longer an admin, a new password: each ends it.
	if st, _ := e.status("DELETE", "/api/me/admin-mode", f.mom, nil); st != 204 {
		t.Errorf("leaving: %d", st)
	}
	acts("after leaving", f.mom, false)
	e.app.adminModes.start("phone:"+hashToken(f.mom), f.momID, time.Now().Add(-time.Second))
	acts("after its time", f.mom, false)
	enter(f.mom, pass, 200)
	if err := e.app.store.SetAccess(f.momID, AccessParent, true); err != nil {
		t.Fatal(err)
	}
	acts("no longer an admin", f.mom, false)
	if err := e.app.store.SetAccess(f.momID, AccessAdmin, true); err != nil {
		t.Fatal(err)
	}
	enter(f.mom, pass, 200)
	if st, _ := e.status("POST", "/api/me/password", f.mom, map[string]string{"currentPassword": pass, "newPassword": next}); st != 200 {
		t.Fatalf("changing her password: %d", st)
	}
	acts("after a new password", f.mom, false)

	// It's theirs: the same browser as someone else now isn't in it.
	e.app.adminModes.start("web:x", f.dadID, time.Now().Add(time.Minute))
	if e.app.adminModes.has("web:x", f.momID) || !e.app.adminModes.has("web:x", f.dadID) {
		t.Error("one person's Admin Mode counted for another")
	}

	// A reply says when it has ended, on pages that would otherwise just act as usual.
	r := httptest.NewRequest("GET", "/api/members", nil)
	r.Header.Set("Authorization", "Bearer "+f.mom)
	r.Header.Set("X-Admin-Mode", "1")
	w := httptest.NewRecorder()
	e.app.device(e.app.handleMembers)(w, r)
	if w.Code != 200 || w.Header().Get(adminModeEnded) != "ended" {
		t.Errorf("an ended Admin Mode: %d %q", w.Code, w.Header().Get(adminModeEnded))
	}

	// Nobody else gets in, whatever they type, and guessing is stopped.
	for _, who := range []string{f.dad, f.teen, f.kid} {
		enter(who, pass, 403)
	}
	for range maxFailures {
		e.app.limiter.Fail("mom")
	}
	enter(f.mom, next, 429)
}

// In the console: the admin password works for the browser logged in with it, and logging out ends it.
func TestAdminModeInTheConsole(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	allModulesOn(t, e)
	if err := e.app.store.LinkOwner(f.momID); err != nil {
		t.Fatal(err)
	}
	e.cookie = f.owner
	lists := func(want int) {
		t.Helper()
		if st, out := e.status("GET", "/api/lists?adminMode=1", "", nil); st != want {
			t.Fatalf("lists in Admin Mode: %d %v, want %d", st, out, want)
		}
	}
	lists(403)
	if st, _ := e.status("POST", "/api/me/admin-mode", "", map[string]string{"password": "not it"}); st != 403 {
		t.Fatalf("a wrong password: %d", st)
	}
	if st, out := e.status("POST", "/api/me/admin-mode", "", map[string]string{"password": "correct horse"}); st != 200 {
		t.Fatalf("the admin password: %d %v", st, out)
	}
	lists(200)
	// Not on her phone: that one takes her own password.
	e.cookie = nil
	if st, _ := e.status("POST", "/api/me/admin-mode", f.mom, map[string]string{"password": "correct horse"}); st != 400 {
		t.Fatalf("the admin password on a phone: %d", st)
	}
	e.cookie = f.owner
	r := httptest.NewRequest("POST", "/api/admin/logout", strings.NewReader(""))
	r.AddCookie(f.owner)
	e.app.handleLogout(httptest.NewRecorder(), r)
	lists(http.StatusForbidden)
}
