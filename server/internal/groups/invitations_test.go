package groups

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type env struct {
	s                   *Service
	now                 *time.Time
	jules, robin, casey string
	group               string
}

func newEnv(t *testing.T) *env {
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
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	e := &env{now: &now}
	e.s = NewService(db, func() time.Time { return *e.now })
	ctx := context.Background()
	acc := func(id string) string {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, stamp(now)); err != nil {
			t.Fatal(err)
		}
		return id
	}
	e.jules, e.robin, e.casey = acc("acc_jules"), acc("acc_robin"), acc("acc_casey")
	g, err := e.s.Create(ctx, e.jules, "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	e.group = g.GroupID
	return e
}

func TestInviteAcceptOnceOnly(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	inv, err := e.s.Invite(ctx, e.jules, e.group)
	if err != nil {
		t.Fatal(err)
	}
	p, err := e.s.Preview(ctx, inv.Token)
	if err != nil || p.GroupName != "Cedar" {
		t.Fatalf("preview: %+v %v", p, err)
	}
	if _, err := e.s.Preview(ctx, inv.Token); err != nil {
		t.Fatal("preview must not use the invitation up")
	}
	m, err := e.s.Accept(ctx, e.robin, inv.Token, "Robin")
	if err != nil || m.IsGroupAdmin || m.GroupName != "Cedar" {
		t.Fatalf("accept: %+v %v", m, err)
	}
	if _, err := e.s.Accept(ctx, e.casey, inv.Token, "Casey"); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("reuse: %v", err)
	}
}

func TestInviteRules(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.s.Invite(ctx, e.robin, e.group); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("non-member inviting: %v", err)
	}
	inv, _ := e.s.Invite(ctx, e.jules, e.group)
	if _, err := e.s.Accept(ctx, e.jules, inv.Token, "Jules"); !errors.Is(err, ErrAlreadyMember) {
		t.Fatalf("existing member: %v", err)
	}
	if _, err := e.s.Preview(ctx, inv.Token); err != nil {
		t.Fatal("a refused accept must leave the invitation usable")
	}
	if err := e.s.RevokeInvitation(ctx, e.robin, inv.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("outsider revoking: %v", err)
	}
	if err := e.s.RevokeInvitation(ctx, e.jules, inv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.Accept(ctx, e.robin, inv.Token, "Robin"); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("revoked: %v", err)
	}
	if _, err := e.s.Preview(ctx, "fli_bogus"); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestInviteExpires(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	inv, _ := e.s.Invite(ctx, e.jules, e.group)
	*e.now = e.now.Add(InvitationLifetime + time.Minute)
	if _, err := e.s.Accept(ctx, e.robin, inv.Token, "Robin"); !errors.Is(err, ErrInvalidInvitation) {
		t.Fatalf("expired: %v", err)
	}
	list, err := e.s.Invitations(ctx, e.jules, e.group)
	if err != nil || len(list) != 1 || list[0].Status != "expired" {
		t.Fatalf("status: %+v %v", list, err)
	}
	if _, err := e.s.Invitations(ctx, e.robin, e.group); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("non-admin list: %v", err)
	}
}

func TestInviteRace(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	inv, _ := e.s.Invite(ctx, e.jules, e.group)
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	for _, a := range []string{e.robin, e.casey} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.s.Accept(ctx, a, inv.Token, "Guest"); err == nil {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("exactly one should win, got %d", wins)
	}
}
