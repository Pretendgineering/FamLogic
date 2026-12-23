package agents

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type fx struct {
	s                   *Service
	jules, robin, casey string
	group               string
	revoked             map[string]bool // "area action" the person no longer holds
	now                 *time.Time
}

func setup(t *testing.T) *fx {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ids, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	jules, _ := ids.CreateAccount(ctx, "Jules", "correct horse battery")
	robin, _ := ids.CreateAccount(ctx, "Robin", "correct horse battery")
	casey, _ := ids.CreateAccount(ctx, "Casey", "correct horse battery")
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	pol := policy.NewService(db, cat, time.Now)
	for _, w := range []struct{ id, name, preset string }{{robin.ID, "Robin", "adult"}, {casey.ID, "Casey", "younger_child"}} {
		inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
		m, err := gs.Accept(ctx, w.id, inv.Token, w.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := pol.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, w.preset); err != nil {
			t.Fatal(err)
		}
	}
	f := &fx{jules: jules.ID, robin: robin.ID, casey: casey.ID, group: cedar.GroupID, revoked: map[string]bool{}}
	now := time.Now()
	f.now = &now
	f.s = &Service{DB: db, Now: func() time.Time { return *f.now }, Allow: func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		if f.revoked[area+" "+action] {
			return false, nil
		}
		d, err := pol.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}}
	return f
}

func (f *fx) in(name string, g ...Grant) CreateInput {
	return CreateInput{GroupID: f.group, Name: name, Grants: g, ExpiresAt: f.now.Add(30 * 24 * time.Hour)}
}

// An agent is read-only unless chosen otherwise, never has more than its maker, always expires,
// and stops the moment its maker loses a right or revokes it. The secret is shown once.
func TestCredentialLife(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	c, secret, err := f.s.Create(ctx, f.robin, f.in("Shopping helper", Grant{"shopping", "view"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(secret, SecretPrefix) || len(secret) < 40 {
		t.Fatalf("secret %q", secret)
	}
	var stored int
	if err := f.s.DB.QueryRow(`SELECT COUNT(*) FROM agent_credentials WHERE secret_hash = ? OR secret_hash LIKE ? OR name LIKE ?`, secret, "%"+secret+"%", "%"+secret+"%").Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("the secret itself was stored: %d %v", stored, err)
	}
	list, _ := f.s.List(ctx, f.robin, f.group)
	if len(list) != 1 || list[0].Status != "active" || len(list[0].Effective) != 1 || !list[0].Effective[0].Holds || len(list[0].Events) != 1 {
		t.Fatalf("list %+v", list)
	}

	// Losing the right switches the grant off for the credential, at once.
	f.revoked["shopping view"] = true
	list, _ = f.s.List(ctx, f.robin, f.group)
	if list[0].Effective[0].Holds {
		t.Fatal("the credential kept a right its maker lost")
	}
	delete(f.revoked, "shopping view")

	// Nobody else sees or touches it.
	if other, _ := f.s.List(ctx, f.jules, f.group); len(other) != 0 {
		t.Fatalf("another person sees it: %+v", other)
	}
	if err := f.s.Revoke(ctx, f.jules, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another person revoking: %v", err)
	}

	// Suspend, resume, rotate, revoke.
	if err := f.s.Suspend(ctx, f.robin, c.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.s.List(ctx, f.robin, f.group); l[0].Status != "suspended" {
		t.Fatalf("status %s", l[0].Status)
	}
	if err := f.s.Resume(ctx, f.robin, c.ID); err != nil {
		t.Fatal(err)
	}
	s2, err := f.s.Rotate(ctx, f.robin, c.ID)
	if err != nil || s2 == secret {
		t.Fatalf("rotate: %v", err)
	}
	if err := f.s.Revoke(ctx, f.robin, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Resume(ctx, f.robin, c.ID); !errors.Is(err, ErrState) {
		t.Fatalf("resuming a revoked one: %v", err)
	}
	if _, err := f.s.Rotate(ctx, f.robin, c.ID); !errors.Is(err, ErrState) {
		t.Fatalf("rotating a revoked one: %v", err)
	}
	l, _ := f.s.List(ctx, f.robin, f.group)
	if l[0].Status != "revoked" || len(l[0].Events) != 5 {
		t.Fatalf("history %+v", l[0].Events)
	}

	// It expires by itself.
	c2, _, _ := f.s.Create(ctx, f.robin, f.in("Short", Grant{"tasks", "view"}))
	*f.now = f.now.Add(31 * 24 * time.Hour)
	if l, _ := f.s.List(ctx, f.robin, f.group); l[0].ID != c2.ID || l[0].Status != "expired" {
		t.Fatalf("expiry: %+v", l[0])
	}
	if err := f.s.Resume(ctx, f.robin, c2.ID); !errors.Is(err, ErrState) {
		t.Fatalf("resuming an expired one: %v", err)
	}
}

// What an agent can be given is capped by the person, by an allow-list that leaves out sensitive
// areas and destructive actions, and by a mandatory expiry.
func TestCreateRefusals(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for _, g := range []Grant{{"health", "view"}, {"budget", "view"}, {"map", "view"}, {"vault", "view"}, {"profiles", "view"}, {"api", "interact"}, {"steward", "interact"},
		{"tasks", "delete_shared"}, {"tasks", "share"}, {"tasks", "export"}, {"tasks", "manage_area"}, {"tasks", "restore"}} {
		if _, _, err := f.s.Create(ctx, f.robin, f.in("x", g)); !errors.Is(err, ErrBad) {
			t.Fatalf("%v was allowed: %v", g, err)
		}
	}
	if _, _, err := f.s.Create(ctx, f.robin, CreateInput{GroupID: f.group, Name: "no grants", ExpiresAt: f.now.Add(48 * time.Hour)}); !errors.Is(err, ErrBad) {
		t.Fatalf("no grants: %v", err)
	}
	for _, d := range []time.Duration{-time.Hour, 10 * time.Minute, 400 * 24 * time.Hour} {
		in := f.in("x", Grant{"tasks", "view"})
		in.ExpiresAt = f.now.Add(d)
		if _, _, err := f.s.Create(ctx, f.robin, in); !errors.Is(err, ErrBad) {
			t.Fatalf("expiry %v: %v", d, err)
		}
	}
	if _, _, err := f.s.Create(ctx, f.robin, f.in("", Grant{"tasks", "view"})); !errors.Is(err, ErrBad) {
		t.Fatalf("no name: %v", err)
	}
	// A right the person lacks cannot be handed on.
	f.revoked["tasks edit_shared"] = true
	if _, _, err := f.s.Create(ctx, f.robin, f.in("x", Grant{"tasks", "edit_shared"})); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a right the maker lacks: %v", err)
	}
	// A child, and someone not in the group, cannot make any.
	if _, _, err := f.s.Create(ctx, f.casey, f.in("x", Grant{"tasks", "view"})); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child making one: %v", err)
	}
	// The limit on live credentials.
	for i := 0; i < MaxLive; i++ {
		if _, _, err := f.s.Create(ctx, f.robin, f.in("n", Grant{"tasks", "view"})); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
	if _, _, err := f.s.Create(ctx, f.robin, f.in("one too many", Grant{"tasks", "view"})); !errors.Is(err, ErrBad) {
		t.Fatalf("over the limit: %v", err)
	}
}

// The screen offers only what the person holds now, from the allow-list.
func TestScopesFollowThePerson(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	sc, err := f.s.Scopes(ctx, f.robin, f.group)
	if err != nil || len(sc) == 0 {
		t.Fatalf("scopes: %v %v", sc, err)
	}
	for _, s := range sc {
		for _, a := range s.Actions {
			if a == "delete_shared" || a == "manage_area" {
				t.Fatalf("%s offered %s", s.Area, a)
			}
		}
		if s.Area == "health" || s.Area == "vault" {
			t.Fatalf("offered %s", s.Area)
		}
	}
	f.revoked["tasks edit_shared"] = true
	sc, _ = f.s.Scopes(ctx, f.robin, f.group)
	for _, s := range sc {
		if s.Area == "tasks" {
			for _, a := range s.Actions {
				if a == "edit_shared" {
					t.Fatal("offered a right the person lost")
				}
			}
		}
	}
}

// The per-use check: every condition is checked each time, a lost right or a stopped
// credential ends access on the next use, and nothing broader than what was given is allowed.
func TestAuthorizeEveryUse(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	c, secret, err := f.s.Create(ctx, f.robin, f.in("Helper", Grant{"shopping", "view"}, Grant{"tasks", "view"}))
	cur := c.ID
	if err != nil {
		t.Fatal(err)
	}
	want := func(group, area, action string, allowed bool, reason string) {
		t.Helper()
		d, err := f.s.Authorize(ctx, secret, group, area, action)
		if err != nil || d.Allowed != allowed || d.Reason != reason {
			t.Fatalf("%s %s %s: %+v %v", group, area, action, d, err)
		}
		if allowed && (d.AccountID != f.robin || d.CredentialID != cur) {
			t.Fatalf("who it acts for: %+v", d)
		}
	}
	want(f.group, "shopping", "view", true, "")
	want(f.group, "tasks", "view", true, "")
	// Never more than it was given: another action, another area, a sensitive area.
	want(f.group, "shopping", "create_shared", false, DenyScope)
	want(f.group, "calendar", "view", false, DenyScope)
	want(f.group, "budget", "view", false, DenyScope)
	want(f.group, "shopping", "delete_shared", false, DenyScope)
	// Another group, a wrong secret.
	want("grp_other", "shopping", "view", false, DenyGroup)
	if d, _ := f.s.Authorize(ctx, secret+"x", f.group, "shopping", "view"); d.Allowed || d.Reason != DenyUnknown {
		t.Fatalf("a wrong secret: %+v", d)
	}
	// Its maker losing the right ends it on the very next use; getting it back restores it.
	f.revoked["shopping view"] = true
	want(f.group, "shopping", "view", false, DenyMaker)
	want(f.group, "tasks", "view", true, "")
	delete(f.revoked, "shopping view")
	want(f.group, "shopping", "view", true, "")
	// An admin elevation is not part of the check: only the ordinary answer counts.
	// Pause, resume, new secret, revoke.
	if err := f.s.Suspend(ctx, f.robin, c.ID); err != nil {
		t.Fatal(err)
	}
	want(f.group, "shopping", "view", false, DenySuspended)
	if err := f.s.Resume(ctx, f.robin, c.ID); err != nil {
		t.Fatal(err)
	}
	want(f.group, "shopping", "view", true, "")
	old := secret
	secret, err = f.s.Rotate(ctx, f.robin, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d, _ := f.s.Authorize(ctx, old, f.group, "shopping", "view"); d.Allowed {
		t.Fatal("the old secret still worked after a rotate")
	}
	want(f.group, "shopping", "view", true, "")
	// Expiry, then revoke.
	if err := f.s.Touch(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.s.List(ctx, f.robin, f.group); l[0].LastUsedAt == nil {
		t.Fatal("last use was not kept")
	}
	if err := f.s.Revoke(ctx, f.robin, c.ID); err != nil {
		t.Fatal(err)
	}
	want(f.group, "shopping", "view", false, DenyRevoked)
	c2, s2, _ := f.s.Create(ctx, f.robin, f.in("Short", Grant{"tasks", "view"}))
	secret, cur = s2, c2.ID
	want(f.group, "tasks", "view", true, "")
	*f.now = f.now.Add(31 * 24 * time.Hour)
	want(f.group, "tasks", "view", false, DenyExpired)
}

// A maker whose account is turned off, or who left the group, takes their credentials with them.
func TestAuthorizeFollowsTheMaker(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	_, secret, err := f.s.Create(ctx, f.robin, f.in("Helper", Grant{"tasks", "view"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.DB.Exec(`UPDATE accounts SET disabled_at = ? WHERE id = ?`, stamp(*f.now), f.robin); err != nil {
		t.Fatal(err)
	}
	if d, _ := f.s.Authorize(ctx, secret, f.group, "tasks", "view"); d.Allowed || d.Reason != DenyAccount {
		t.Fatalf("a turned-off account: %+v", d)
	}
}

// A credential belongs to its maker alone. A Group Admin who did not make it cannot see it, pause it,
// revoke it, give it a new secret or turn it back on, because stopping or changing a key is the
// maker's act and Group Admin status is not a way around that.
func TestAGroupAdminWhoDidNotMakeACredentialCannotSeeOrChangeIt(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	c, secret, err := f.s.Create(ctx, f.robin, f.in("Shopping helper", Grant{"shopping", "view"}))
	if err != nil {
		t.Fatal(err)
	}
	if l, err := f.s.List(ctx, f.jules, f.group); err != nil || len(l) != 0 {
		t.Fatalf("a Group Admin who is not the maker listed %v %v", l, err)
	}
	for name, do := range map[string]func() error{
		"suspend": func() error { return f.s.Suspend(ctx, f.jules, c.ID) },
		"resume":  func() error { return f.s.Resume(ctx, f.jules, c.ID) },
		"revoke":  func() error { return f.s.Revoke(ctx, f.jules, c.ID) },
		"rotate":  func() error { _, err := f.s.Rotate(ctx, f.jules, c.ID); return err },
	} {
		if err := do(); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s by a Group Admin who is not the maker: %v", name, err)
		}
	}
	if d, err := f.s.Authorize(ctx, secret, f.group, "shopping", "view"); err != nil || !d.Allowed {
		t.Fatalf("the credential was changed by someone else: %+v %v", d, err)
	}
}
