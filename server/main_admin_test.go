package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Main admins: several people can be one, each with their own sign-in. Only they decide who is an
// admin, and an ordinary admin has no way round that.
func TestMainAdmins(t *testing.T) {
	f := newChatFamily(t)
	e, s := f.e, f.e.app.store
	allModulesOn(t, e)
	e.cookie = nil
	if err := s.LinkOwner(f.momID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAccess(f.dadID, AccessAdmin, true); err != nil {
		t.Fatal(err)
	}
	e.inAdminMode(f.mom, f.momID)
	e.inAdminMode(f.dad, f.dadID)
	const on = "?adminMode=1"
	do := func(what, token, method, path string, body any, want int) map[string]any {
		t.Helper()
		st, out := e.status(method, path+on, token, body)
		if st != want {
			t.Errorf("%s: %d %v, want %d", what, st, out, want)
		}
		return out
	}
	member := func(id string) string { return "/api/admin/members/" + id }
	yes, no := map[string]bool{"on": true}, map[string]bool{"on": false}

	// Dad is an ordinary admin.
	do("Dad makes himself one", f.dad, "PUT", member(f.dadID)+"/main", yes, 403)
	do("Dad gets a sign-in link for Mom", f.dad, "POST", member(f.momID)+"/reset", nil, 403)
	do("Dad gets one for the kid", f.dad, "POST", member(f.kidID)+"/reset", nil, 200)
	do("Dad signs Mom's phone out", f.dad, "DELETE", member(f.momID)+"/devices/x", nil, 403)
	link := do("Mom gets one for herself", f.mom, "POST", member(f.momID)+"/reset", nil, 200)["code"].(string)
	seen := func(token string) bool {
		return strings.Contains(e.raw("/api/admin/invites"+on, token), link)
	}
	if seen(f.dad) || !seen(f.mom) {
		t.Errorf("Mom's sign-in link: Dad sees it %v, Mom %v", seen(f.dad), seen(f.mom))
	}

	// Mom makes him one; he needs a password of his own for it to be any use.
	do("without a password", f.mom, "PUT", member(f.dadID)+"/main", yes, 400)
	if _, err := s.SetCredentials(f.dadID, "dad", "x"); err != nil {
		t.Fatal(err)
	}
	do("a child", f.mom, "PUT", member(f.teenID)+"/main", yes, 400)
	do("nobody", f.mom, "PUT", member("none")+"/main", yes, 404)
	do("Mom makes Dad one", f.mom, "PUT", member(f.dadID)+"/main", yes, 204)
	do("Dad takes it from himself", f.dad, "PUT", member(f.dadID)+"/main", no, 400)
	do("Dad helps Mom back in", f.dad, "POST", member(f.momID)+"/reset", nil, 200)
	// Mom is who the admin password signs in as, so she stays one.
	do("Dad takes it from Mom", f.dad, "PUT", member(f.momID)+"/main", no, 400)
	// Mom takes it back, and it goes with being an admin.
	do("Mom takes it back", f.mom, "PUT", member(f.dadID)+"/main", no, 204)
	do("Dad after that", f.dad, "POST", member(f.momID)+"/reset", nil, 403)
	do("again", f.mom, "PUT", member(f.dadID)+"/main", yes, 204)
	if err := s.SetAccess(f.dadID, AccessParent, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAccess(f.dadID, AccessAdmin, true); err != nil {
		t.Fatal(err)
	}
	if s.IsMainAdmin(f.dadID) {
		t.Error("made an admin again, Dad is a main admin without being asked")
	}
}

// The admin password reads grown-ups' chats, for recovery; an admin signed in as themselves, main
// or not, reads only what they'd read in the app.
func TestAdminsDontReadGrownUpsChats(t *testing.T) {
	f := newChatFamily(t)
	e, s := f.e, f.e.app.store
	allModulesOn(t, e)
	e.cookie = f.owner
	_, inv := e.do("POST", "/api/admin/invites", "", map[string]string{"name": "Gran"})
	e.cookie = nil
	_, g := e.do("POST", "/api/join", "", map[string]string{"code": inv["code"].(string), "name": "Gran"})
	gran := g["member"].(map[string]any)["id"].(string)
	for _, id := range []string{f.momID, f.dadID, gran} {
		if _, err := s.SetCredentials(id, strings.ToLower(id)+"x", "x"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetAccess(gran, AccessAdmin, true); err != nil {
		t.Fatal(err)
	}
	st, conv := e.status("POST", "/api/chat/direct", f.mom, map[string]any{"to": f.dadID})
	if st != 200 {
		t.Fatalf("starting a chat: %d %v", st, conv)
	}
	id := conv["id"].(string)
	_, m := e.status("POST", "/api/chat/"+id+"/messages", f.mom, map[string]string{"text": "Anniversary surprise"})
	mid := itoa(int64(m["id"].(float64)))
	reads := func(what string, want bool) {
		t.Helper()
		if strings.Contains(e.raw("/api/admin/chat", ""), id) != want {
			t.Errorf("%s: listed %v", what, !want)
		}
		if strings.Contains(e.raw("/api/admin/chat/"+id+"/messages", ""), "Anniversary") != want {
			t.Errorf("%s: read %v", what, !want)
		}
	}
	for _, main := range []bool{false, true} {
		if main {
			if err := s.SetMainAdmin(gran, true); err != nil {
				t.Fatal(err)
			}
		}
		e.cookie = e.webSignIn(gran)
		reads("Gran", false)
		if st, _ := e.status("DELETE", "/api/admin/chat/"+id+"/messages/"+mid, "", nil); st/100 == 2 {
			t.Error("Gran deleted their message")
		}
		if st, _ := e.status("POST", "/api/admin/chat/"+id+"/moderate", "", map[string]string{"action": "delete"}); st/100 == 2 {
			t.Error("Gran deleted their chat")
		}
	}
	e.cookie = f.owner
	reads("the admin password", true)
}

// raw is a page's whole reply, lists included.
func (e *testEnv) raw(path, token string) string {
	e.t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	} else if e.cookie != nil {
		r.AddCookie(e.cookie)
	}
	w := httptest.NewRecorder()
	e.app.Routes().ServeHTTP(w, r)
	return w.Body.String()
}

// webSignIn is the console's cookie for someone signed in as themselves.
func (e *testEnv) webSignIn(member string) *http.Cookie {
	w := httptest.NewRecorder()
	e.app.setSession(w, httptest.NewRequest("POST", "/", nil), "m-"+member)
	return w.Result().Cookies()[0]
}
