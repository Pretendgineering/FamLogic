package settings

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func svc(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	cat, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return &Service{DB: db, Cat: cat}
}

func TestDefaultsAndNotSetVersusFalse(t *testing.T) {
	s, ctx := svc(t), context.Background()
	r, err := s.Get(ctx, "notice.quiet.enabled", "g", "m")
	if err != nil || r.Value != false || r.IsSet || r.Source != FromDefault {
		t.Fatalf("default: %+v %v", r, err)
	}
	if r, _ := s.Get(ctx, "notice.mute_until", "g", "m"); r.Value != nil || r.IsSet {
		t.Fatalf("mute_until has no default: %+v", r)
	}
	// An explicit false is a choice, not "not set".
	if err := s.Set(ctx, "notice.quiet.enabled", "g", "m", "a", false); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.Get(ctx, "notice.quiet.enabled", "g", "m"); r.Value != false || !r.IsSet || r.Source != FromChoice {
		t.Fatalf("explicit false: %+v", r)
	}
	if err := s.Reset(ctx, "notice.quiet.enabled", "m"); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.Get(ctx, "notice.quiet.enabled", "g", "m"); r.IsSet {
		t.Fatalf("after reset: %+v", r)
	}
}

func TestValidation(t *testing.T) {
	s, ctx := svc(t), context.Background()
	if err := s.Set(ctx, "notice.mode", "g", "m", "a", "loud"); !errors.Is(err, ErrBadValue) {
		t.Fatalf("enum: %v", err)
	}
	if err := s.Set(ctx, "notice.quiet.enabled", "g", "m", "a", "yes"); !errors.Is(err, ErrBadValue) {
		t.Fatalf("bool: %v", err)
	}
	if err := s.Set(ctx, "no.such", "g", "m", "a", true); !errors.Is(err, ErrUnknown) {
		t.Fatalf("unknown: %v", err)
	}
}

func TestLockWinsAndMemberChoiceSurvives(t *testing.T) {
	s, ctx := svc(t), context.Background()
	if err := s.Set(ctx, "notice.preview", "g", "m", "a", "sender"); err != nil {
		t.Fatal(err)
	}
	if err := s.Lock(ctx, "notice.mode", "g", "admin", "all"); !errors.Is(err, ErrScope) {
		t.Fatalf("not lockable: %v", err)
	}
	if err := s.Lock(ctx, "notice.preview", "g", "admin", "hidden"); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.Get(ctx, "notice.preview", "g", "m"); r.Value != "hidden" || r.Source != FromLock {
		t.Fatalf("lock: %+v", r)
	}
	if err := s.Set(ctx, "notice.preview", "g", "m", "a", "full"); !errors.Is(err, ErrLocked) {
		t.Fatalf("locked set: %v", err)
	}
	// Another group is unaffected.
	if r, _ := s.Get(ctx, "notice.preview", "other", "m2"); r.Source != FromDefault {
		t.Fatalf("other group: %+v", r)
	}
	if err := s.Unlock(ctx, "notice.preview", "g"); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.Get(ctx, "notice.preview", "g", "m"); r.Value != "sender" {
		t.Fatalf("member choice kept: %+v", r)
	}
}

func TestMineListsOnlyThePersonsOwnChoices(t *testing.T) {
	s, ctx := svc(t), context.Background()
	if got, err := s.Mine(ctx, "g", "m"); err != nil || len(got) != 0 {
		t.Fatalf("nothing chosen yet: %v %v", got, err)
	}
	if err := s.Set(ctx, "notice.preview", "g", "m", "a", "sender"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Mine(ctx, "g", "m")
	if err != nil || len(got) != 1 || got[0].Key != "notice.preview" || got[0].Value != "sender" {
		t.Fatalf("own choice: %+v %v", got, err)
	}
	// A Group Admin's lock replaces the value and is not the person's choice.
	if err := s.Lock(ctx, "notice.preview", "g", "admin", "hidden"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Mine(ctx, "g", "m"); len(got) != 0 {
		t.Fatalf("a lock is not their choice: %+v", got)
	}
	// Someone else's choice never shows.
	_ = s.Unlock(ctx, "notice.preview", "g")
	if got, _ := s.Mine(ctx, "g", "other"); len(got) != 0 {
		t.Fatalf("another person: %+v", got)
	}
}
