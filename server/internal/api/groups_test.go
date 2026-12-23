package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func groupsSetup(t *testing.T) (http.Handler, *groups.Service, map[string]string, map[string]string) {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	gs := groups.NewService(db, nil)
	cat, err := policy.Load()
	if err != nil {
		t.Fatal(err)
	}
	ids, tokens := map[string]string{}, map[string]string{}
	for _, u := range []string{"Jules", "Robin"} {
		a, err := svc.CreateAccount(context.Background(), u, pw)
		if err != nil {
			t.Fatal(err)
		}
		s, err := svc.Login(context.Background(), u, pw, "phone", "phone")
		if err != nil {
			t.Fatal(err)
		}
		ids[u], tokens[u] = a.ID, s.Token
	}
	return Handler(Deps{Version: "v", Identity: svc, Groups: gs, Policy: policy.NewService(db, cat, nil)}), gs, ids, tokens
}

func TestGroupsCreateListSwitch(t *testing.T) {
	h, _, _, tok := groupsSetup(t)
	rec := do(h, "POST", "/v1/groups", tok["Jules"], map[string]string{"name": "Cedar", "displayName": "Jules"})
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var m GroupMembership
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	if !m.IsGroupAdmin || m.GroupName != "Cedar" {
		t.Fatalf("creator should be a Group Admin: %+v", m)
	}
	if rec := do(h, "GET", "/v1/groups", tok["Jules"], nil); rec.Code != 200 || !json.Valid(rec.Body.Bytes()) {
		t.Fatalf("list: %d", rec.Code)
	}
	var l GroupList
	_ = json.Unmarshal(do(h, "GET", "/v1/groups", tok["Jules"], nil).Body.Bytes(), &l)
	if len(l.Groups) != 1 {
		t.Fatalf("Jules should see 1 group, got %d", len(l.Groups))
	}
	_ = json.Unmarshal(do(h, "GET", "/v1/groups", tok["Robin"], nil).Body.Bytes(), &l)
	if len(l.Groups) != 0 {
		t.Fatal("Robin must not see Cedar")
	}
	if rec := do(h, "GET", "/v1/groups/"+m.GroupId, tok["Jules"], nil); rec.Code != 200 {
		t.Fatalf("switch: %d", rec.Code)
	}
	// A non-member gets the same answer as a group that doesn't exist.
	if rec := do(h, "GET", "/v1/groups/"+m.GroupId, tok["Robin"], nil); rec.Code != 404 {
		t.Fatalf("non-member switch: %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/groups/grp_nope", tok["Robin"], nil); rec.Code != 404 {
		t.Fatalf("missing switch: %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/groups", "", nil); rec.Code != 401 {
		t.Fatalf("unauthenticated: %d", rec.Code)
	}
}

func TestCreateGroupsPermission(t *testing.T) {
	h, gs, ids, tok := groupsSetup(t)
	if err := gs.SetCanCreateGroups(context.Background(), ids["Robin"], false); err != nil {
		t.Fatal(err)
	}
	rec := do(h, "POST", "/v1/groups", tok["Robin"], map[string]string{"name": "Lake", "displayName": "Robin"})
	if rec.Code != 403 {
		t.Fatalf("Robin without permission: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/groups", tok["Jules"], map[string]string{"name": " ", "displayName": "Jules"}); rec.Code != 400 {
		t.Fatalf("blank name: %d", rec.Code)
	}
}

func TestInvitationFlow(t *testing.T) {
	h, _, _, tok := groupsSetup(t)
	var m GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/groups", tok["Jules"], map[string]string{"name": "Cedar", "displayName": "Jules"}).Body.Bytes(), &m)
	base := "/v1/groups/" + m.GroupId + "/invitations"
	if rec := do(h, "POST", base, tok["Robin"], nil); rec.Code != 403 {
		t.Fatalf("non-admin invite: %d", rec.Code)
	}
	rec := do(h, "POST", base, tok["Jules"], nil)
	if rec.Code != 201 {
		t.Fatalf("invite: %d %s", rec.Code, rec.Body)
	}
	var inv Invitation
	_ = json.Unmarshal(rec.Body.Bytes(), &inv)
	var pv InvitationPreview
	rec = do(h, "POST", "/v1/invitations/preview", "", map[string]string{"token": inv.Token})
	_ = json.Unmarshal(rec.Body.Bytes(), &pv)
	if rec.Code != 200 || pv.GroupName != "Cedar" {
		t.Fatalf("preview signed out: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/v1/invitations/preview", "", map[string]string{"token": "fli_nope"}); rec.Code != 404 {
		t.Fatalf("preview of a wrong token: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/invitations/accept", tok["Robin"], map[string]string{"token": inv.Token, "displayName": "Robin"}); rec.Code != 200 {
		t.Fatalf("accept: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/v1/invitations/accept", tok["Robin"], map[string]string{"token": inv.Token, "displayName": "Robin"}); rec.Code != 404 {
		t.Fatalf("reuse: %d", rec.Code)
	}
	var l InvitationList
	_ = json.Unmarshal(do(h, "GET", base, tok["Jules"], nil).Body.Bytes(), &l)
	if len(l.Invitations) != 1 || l.Invitations[0].Status != InvitationAccepted {
		t.Fatalf("list: %+v", l)
	}
}

func TestGroupAdminAppointmentAPI(t *testing.T) {
	h, _, _, tok := groupsSetup(t)
	var m GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/groups", tok["Jules"], map[string]string{"name": "Cedar", "displayName": "Jules"}).Body.Bytes(), &m)
	var inv Invitation
	_ = json.Unmarshal(do(h, "POST", "/v1/groups/"+m.GroupId+"/invitations", tok["Jules"], nil).Body.Bytes(), &inv)
	var rm GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/invitations/accept", tok["Robin"], map[string]string{"token": inv.Token, "displayName": "Robin"}).Body.Bytes(), &rm)
	path := "/v1/groups/" + m.GroupId + "/members/" + rm.MembershipId + "/admin"
	if rec := do(h, "PUT", path, tok["Robin"], map[string]any{"isGroupAdmin": true, "confirmed": true}); rec.Code != 403 {
		t.Fatalf("member appointing self: %d", rec.Code)
	}
	if rec := do(h, "PUT", path, tok["Jules"], map[string]any{"isGroupAdmin": true, "confirmed": false}); rec.Code != 400 {
		t.Fatalf("unconfirmed: %d", rec.Code)
	}
	if rec := do(h, "PUT", path, tok["Jules"], map[string]any{"isGroupAdmin": true, "confirmed": true}); rec.Code != 200 {
		t.Fatalf("appoint: %d %s", rec.Code, rec.Body)
	}
	jpath := "/v1/groups/" + m.GroupId + "/members/" + m.MembershipId + "/admin"
	if rec := do(h, "PUT", jpath, tok["Robin"], map[string]any{"isGroupAdmin": false, "confirmed": true}); rec.Code != 200 {
		t.Fatalf("founder steps down after appointing: %d %s", rec.Code, rec.Body)
	}
	// Robin is now the only admin and cannot step down (spec 03B acceptance example).
	if rec := do(h, "PUT", path, tok["Robin"], map[string]any{"isGroupAdmin": false, "confirmed": true}); rec.Code != 409 {
		t.Fatalf("last admin stepping down: %d", rec.Code)
	}
	var l MemberList
	_ = json.Unmarshal(do(h, "GET", "/v1/groups/"+m.GroupId+"/members", tok["Jules"], nil).Body.Bytes(), &l)
	if len(l.Members) != 2 {
		t.Fatalf("members: %+v", l)
	}
}

func TestClosingAPI(t *testing.T) {
	h, _, _, tok := groupsSetup(t)
	var m GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/groups", tok["Jules"], map[string]string{"name": "Cedar", "displayName": "Jules"}).Body.Bytes(), &m)
	base := "/v1/groups/" + m.GroupId
	yes := map[string]bool{"confirmed": true}
	if rec := do(h, "POST", base+"/archive", tok["Jules"], map[string]bool{"confirmed": false}); rec.Code != 400 {
		t.Fatalf("unconfirmed: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/archive", tok["Robin"], yes); rec.Code != 403 {
		t.Fatalf("outsider: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/archive", tok["Jules"], yes); rec.Code != 204 {
		t.Fatalf("archive: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/archive", tok["Jules"], yes); rec.Code != 409 {
		t.Fatalf("archive twice: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/reactivate", tok["Jules"], yes); rec.Code != 204 {
		t.Fatalf("reactivate: %d", rec.Code)
	}
	if rec := do(h, "POST", base+"/deletion", tok["Jules"], yes); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	var got GroupMembership
	_ = json.Unmarshal(do(h, "GET", base, tok["Jules"], nil).Body.Bytes(), &got)
	if got.DeletionState != DeletionRecovering {
		t.Fatalf("state: %q", got.DeletionState)
	}
	if rec := do(h, "POST", base+"/deletion/cancel", tok["Jules"], yes); rec.Code != 204 {
		t.Fatalf("restore: %d", rec.Code)
	}
}

func TestLeaveAndRemoveAPI(t *testing.T) {
	h, _, _, tok := groupsSetup(t)
	var m GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/groups", tok["Jules"], map[string]string{"name": "Cedar", "displayName": "Jules"}).Body.Bytes(), &m)
	base := "/v1/groups/" + m.GroupId
	var inv Invitation
	_ = json.Unmarshal(do(h, "POST", base+"/invitations", tok["Jules"], nil).Body.Bytes(), &inv)
	var rm GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/invitations/accept", tok["Robin"], map[string]string{"token": inv.Token, "displayName": "Robin"}).Body.Bytes(), &rm)
	if rec := do(h, "DELETE", base+"/members/"+m.MembershipId, tok["Robin"], nil); rec.Code != 403 {
		t.Fatalf("member removing admin: %d", rec.Code)
	}
	if rec := do(h, "DELETE", base+"/membership", tok["Jules"], nil); rec.Code != 409 {
		t.Fatalf("last admin leaving: %d", rec.Code)
	}
	if rec := do(h, "DELETE", base+"/members/"+m.MembershipId, tok["Jules"], nil); rec.Code != 409 {
		t.Fatalf("remove self: %d", rec.Code)
	}
	if rec := do(h, "DELETE", base+"/membership", tok["Robin"], nil); rec.Code != 204 {
		t.Fatalf("leave: %d", rec.Code)
	}
	if rec := do(h, "GET", base, tok["Robin"], nil); rec.Code != 404 {
		t.Fatalf("after leaving: %d", rec.Code)
	}
}

func TestSuspensionAPI(t *testing.T) {
	h, _, _, tok := groupsSetup(t)
	var m GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/groups", tok["Jules"], map[string]string{"name": "Cedar", "displayName": "Jules"}).Body.Bytes(), &m)
	base := "/v1/groups/" + m.GroupId
	var inv Invitation
	_ = json.Unmarshal(do(h, "POST", base+"/invitations", tok["Jules"], nil).Body.Bytes(), &inv)
	var rm GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/invitations/accept", tok["Robin"], map[string]string{"token": inv.Token, "displayName": "Robin"}).Body.Bytes(), &rm)
	path := base + "/members/" + rm.MembershipId + "/suspension"
	on := map[string]any{"suspended": true, "reason": "grounded", "confirmed": true}
	if rec := do(h, "PUT", path, tok["Robin"], on); rec.Code != 403 {
		t.Fatalf("member suspending: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/members/"+m.MembershipId+"/suspension", tok["Jules"], on); rec.Code != 409 {
		t.Fatalf("suspending an admin: %d", rec.Code)
	}
	if rec := do(h, "PUT", path, tok["Jules"], on); rec.Code != 204 {
		t.Fatalf("suspend: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", base, tok["Robin"], nil); rec.Code != 403 {
		t.Fatalf("suspended switch: %d", rec.Code)
	}
	if rec := do(h, "GET", base+"/members", tok["Robin"], nil); rec.Code != 403 {
		t.Fatalf("suspended members: %d", rec.Code)
	}
	var l GroupList
	_ = json.Unmarshal(do(h, "GET", "/v1/groups", tok["Robin"], nil).Body.Bytes(), &l)
	if len(l.Groups) != 1 || !l.Groups[0].Suspended {
		t.Fatalf("list should show the suspension: %+v", l)
	}
	if rec := do(h, "PUT", path, tok["Jules"], map[string]any{"suspended": false, "confirmed": true}); rec.Code != 204 {
		t.Fatalf("reinstate: %d", rec.Code)
	}
	if rec := do(h, "GET", base, tok["Robin"], nil); rec.Code != 200 {
		t.Fatalf("after reinstating: %d", rec.Code)
	}
}

func TestJoinWithInvitationCreatesAccountAndMembership(t *testing.T) {
	h, _, _, tok := groupsSetup(t)
	var m GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/groups", tok["Jules"], map[string]string{"name": "Cedar", "displayName": "Jules"}).Body.Bytes(), &m)
	invite := func() Invitation {
		var inv Invitation
		_ = json.Unmarshal(do(h, "POST", "/v1/groups/"+m.GroupId+"/invitations", tok["Jules"], nil).Body.Bytes(), &inv)
		return inv
	}
	inv := invite()
	join := func(token, user, password string) *httptest.ResponseRecorder {
		return do(h, "POST", "/v1/invitations/join", "", map[string]string{"token": token, "username": user, "password": password, "displayName": "Sam", "deviceName": "Kitchen laptop", "deviceKind": "web"})
	}
	// Problems leave nothing behind and the invitation still works.
	if rec := join("fli_nope", "Sam", pw); rec.Code != 404 {
		t.Fatalf("wrong token: %d", rec.Code)
	}
	if rec := join(inv.Token, "Jules", pw); rec.Code != 409 {
		t.Fatalf("taken username: %d %s", rec.Code, rec.Body)
	}
	if rec := join(inv.Token, "Sam", "short"); rec.Code != 400 {
		t.Fatalf("weak password: %d", rec.Code)
	}
	rec := join(inv.Token, "Sam", pw)
	if rec.Code != 201 {
		t.Fatalf("join: %d %s", rec.Code, rec.Body)
	}
	var out JoinWithInvitationResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Token == "" || out.Membership.GroupId != m.GroupId || out.Membership.DisplayName != "Sam" || out.Membership.IsGroupAdmin {
		t.Fatalf("response: %+v", out)
	}
	// The new session works, and Sam sees only Cedar.
	var l GroupList
	_ = json.Unmarshal(do(h, "GET", "/v1/groups", out.Token, nil).Body.Bytes(), &l)
	if len(l.Groups) != 1 || l.Groups[0].GroupName != "Cedar" {
		t.Fatalf("Sam's groups: %+v", l)
	}
	// Sam is a plain member: cannot invite.
	if rec := do(h, "POST", "/v1/groups/"+m.GroupId+"/invitations", out.Token, nil); rec.Code != 403 {
		t.Fatalf("member invite: %d", rec.Code)
	}
	// Sam starts on the narrowest preset; only a Group Admin sees that.
	var ml MemberList
	_ = json.Unmarshal(do(h, "GET", "/v1/groups/"+m.GroupId+"/members", tok["Jules"], nil).Body.Bytes(), &ml)
	if len(ml.Members) != 2 || ml.Members[1].Preset == nil || *ml.Members[1].Preset != "friend" {
		t.Fatalf("admin view of members: %+v", ml)
	}
	var ml2 MemberList
	_ = json.Unmarshal(do(h, "GET", "/v1/groups/"+m.GroupId+"/members", out.Token, nil).Body.Bytes(), &ml2)
	if len(ml2.Members) != 2 || ml2.Members[0].Preset != nil || ml2.Members[1].Preset != nil {
		t.Fatalf("member view of members: %+v", ml2)
	}
	// The invitation is used up, and Sam can sign in with the password.
	if rec := join(inv.Token, "Pat", pw); rec.Code != 404 {
		t.Fatalf("reuse: %d", rec.Code)
	}
	if rec := do(h, "POST", "/v1/session", "", map[string]string{"username": "sam", "password": pw}); rec.Code != 200 {
		t.Fatalf("sign in: %d", rec.Code)
	}
	// A revoked invitation does not work either.
	inv2 := invite()
	var list InvitationList
	_ = json.Unmarshal(do(h, "GET", "/v1/groups/"+m.GroupId+"/invitations", tok["Jules"], nil).Body.Bytes(), &list)
	if rec := do(h, "DELETE", "/v1/invitations/"+list.Invitations[len(list.Invitations)-1].Id, tok["Jules"], nil); rec.Code != 204 {
		t.Fatalf("revoke: %d", rec.Code)
	}
	if rec := join(inv2.Token, "Pat", pw); rec.Code != 404 {
		t.Fatalf("revoked: %d", rec.Code)
	}
}

func TestInvitationStartingRoleAndApproval(t *testing.T) {
	h, _, _, tok := groupsSetup(t)
	var m GroupMembership
	_ = json.Unmarshal(do(h, "POST", "/v1/groups", tok["Jules"], map[string]string{"name": "Cedar", "displayName": "Jules"}).Body.Bytes(), &m)
	base := "/v1/groups/" + m.GroupId
	if rec := do(h, "POST", base+"/invitations", tok["Jules"], map[string]any{"preset": "wizard"}); rec.Code != 400 {
		t.Fatalf("unknown role: %d", rec.Code)
	}
	// A starting role is applied on joining.
	var inv Invitation
	_ = json.Unmarshal(do(h, "POST", base+"/invitations", tok["Jules"], map[string]any{"preset": "adult"}).Body.Bytes(), &inv)
	join := func(token, user string) JoinWithInvitationResponse {
		var out JoinWithInvitationResponse
		rec := do(h, "POST", "/v1/invitations/join", "", map[string]string{"token": token, "username": user, "password": pw})
		if rec.Code != 201 {
			t.Fatalf("join %s: %d %s", user, rec.Code, rec.Body)
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out
	}
	sam := join(inv.Token, "Sam")
	var ml MemberList
	_ = json.Unmarshal(do(h, "GET", base+"/members", tok["Jules"], nil).Body.Bytes(), &ml)
	if *ml.Members[1].Preset != "adult" || *ml.Members[1].AwaitingApproval || sam.Membership.Suspended {
		t.Fatalf("starting role: %+v", ml.Members[1])
	}
	// An invitation that needs approval lets the person in, with no access, until approved.
	_ = json.Unmarshal(do(h, "POST", base+"/invitations", tok["Jules"], map[string]any{"preset": "teenager", "needsApproval": true}).Body.Bytes(), &inv)
	pat := join(inv.Token, "Pat")
	if !pat.Membership.Suspended {
		t.Fatalf("Pat should be waiting: %+v", pat.Membership)
	}
	if rec := do(h, "GET", base+"/members", pat.Token, nil); rec.Code != 403 {
		t.Fatalf("waiting person reads members: %d", rec.Code)
	}
	var adminView, samView MemberList
	_ = json.Unmarshal(do(h, "GET", base+"/members", tok["Jules"], nil).Body.Bytes(), &adminView)
	_ = json.Unmarshal(do(h, "GET", base+"/members", sam.Token, nil).Body.Bytes(), &samView)
	if len(adminView.Members) != 3 || !*adminView.Members[2].AwaitingApproval || *adminView.Members[2].Preset != "teenager" {
		t.Fatalf("admin view: %+v", adminView.Members)
	}
	if len(samView.Members) != 2 {
		t.Fatalf("other members must not see someone waiting: %+v", samView.Members)
	}
	var pending InvitationList
	_ = json.Unmarshal(do(h, "GET", base+"/invitations", tok["Jules"], nil).Body.Bytes(), &pending)
	if last := pending.Invitations[len(pending.Invitations)-1]; !last.NeedsApproval || last.Preset != "teenager" {
		t.Fatalf("invitation list: %+v", last)
	}
	// Approving lets Pat in.
	id := adminView.Members[2].MembershipId
	if rec := do(h, "PUT", base+"/members/"+id+"/suspension", tok["Jules"], map[string]any{"suspended": false, "confirmed": true}); rec.Code != 204 {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", base+"/members", pat.Token, nil); rec.Code != 200 {
		t.Fatalf("approved person reads members: %d", rec.Code)
	}
}
