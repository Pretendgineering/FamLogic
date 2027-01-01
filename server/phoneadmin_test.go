package main

import "testing"

// A family admin manages people from their phone, but only in Admin Mode; nobody else can.
func TestPhoneAdmin(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	if st, _ := e.status("PUT", "/api/admin/members/"+f.momID+"/role", "", map[string]string{"role": "admin"}); st != 204 {
		t.Fatalf("making Mom an admin: %d", st)
	}
	_, inv := e.status("POST", "/api/admin/invites", "", map[string]any{"name": "Kitchen", "access": "display"})
	e.cookie = nil
	_, joined := e.status("POST", "/api/join", "", map[string]any{"code": inv["code"]})
	tv := joined["token"].(string)

	const on = "?adminMode=1"
	// Asking isn't enough: it takes her password.
	if st, _ := e.status("GET", "/api/admin/members"+on, f.mom, nil); st != 403 {
		t.Fatalf("an admin who hasn't given her password: %d", st)
	}
	e.inAdminMode(f.mom, f.momID)
	// Admin Mode off: refused, even for an admin.
	if st, _ := e.status("GET", "/api/admin/members", f.mom, nil); st != 403 {
		t.Fatalf("admin without Admin Mode: %d", st)
	}
	// Not an admin, a child, a display: refused, Admin Mode or not.
	for name, who := range map[string]string{"dad": f.dad, "kid": f.kid, "teen": f.teen, "display": tv} {
		if st, _ := e.status("GET", "/api/admin/members"+on, who, nil); st != 403 {
			t.Fatalf("%s listing people: %d", name, st)
		}
		if st, _ := e.status("POST", "/api/admin/invites"+on, who, map[string]string{"name": "X"}); st != 403 {
			t.Fatalf("%s inviting: %d", name, st)
		}
	}
	if st, _ := e.status("GET", "/api/admin/members"+on, "not-a-token", nil); st != 401 {
		t.Fatalf("unknown token: %d", st)
	}
	if st, _ := e.status("GET", "/api/admin/members"+on, keyPrefix+"made-up", nil); st != 403 {
		t.Fatalf("an agent key: %d", st)
	}

	// Mom, in Admin Mode: lists people, invites, renames, changes a child's access.
	if st, out := e.status("GET", "/api/admin/members"+on, f.mom, nil); st != 200 || len(out["members"].([]any)) < 4 {
		t.Fatalf("Mom listing: %d %v", st, out)
	}
	st, gran := e.status("POST", "/api/admin/invites"+on, f.mom, map[string]string{"name": "Gran"})
	if st != 200 || gran["link"] == nil {
		t.Fatalf("Mom inviting: %d %v", st, gran)
	}
	if st, _ := e.status("POST", "/api/admin/members/"+f.kidID+"/update"+on, f.mom, map[string]string{"name": "Kiddo"}); st != 200 {
		t.Fatalf("Mom renaming: %d", st)
	}
	if st, _ := e.status("PUT", "/api/admin/members/"+f.kidID+"/role"+on, f.mom, map[string]string{"role": "older_child"}); st != 204 {
		t.Fatalf("Mom changing a child's access: %d", st)
	}
	// But not who is an admin: that stays with the main admin.
	if st, _ := e.status("PUT", "/api/admin/members/"+f.dadID+"/role"+on, f.mom, map[string]string{"role": "admin"}); st != 403 {
		t.Fatalf("Mom making an admin: %d", st)
	}
	// Nor remove herself, or the main admin's account.
	if st, _ := e.status("DELETE", "/api/admin/members/"+f.momID+on, f.mom, nil); st != 403 {
		t.Fatalf("Mom removing herself: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/admin/invites/"+gran["code"].(string)+on, f.mom, nil); st/100 != 2 {
		t.Fatalf("Mom cancelling an invite: %d", st)
	}
	// Dad, not an admin, still can't remove anyone.
	if st, _ := e.status("DELETE", "/api/admin/members/"+f.kidID+on, f.dad, nil); st != 403 {
		t.Fatalf("Dad removing: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/admin/members/"+f.teenID+on, f.mom, nil); st != 204 {
		t.Fatalf("Mom removing the teen: %d", st)
	}
}
