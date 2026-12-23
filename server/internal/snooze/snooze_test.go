package snooze

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type log struct{ got []notify.Notice }

func (l *log) Notify(_ context.Context, n notify.Notice) (notify.Outcome, int, error) {
	l.got = append(l.got, n)
	return notify.Alert, 1, nil
}

func TestASnoozedReminderComesBackOnceAndOnlyForThatPerson(t *testing.T) {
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
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	l := &log{}
	s := &Service{DB: db, Notify: l, Now: func() time.Time { return now },
		Resolve: func(_ context.Context, _ records.Actor, ref string) (string, error) {
			if ref == "task_1" {
				return "tasks", nil
			}
			return "", ErrNotFound
		}}
	robin := records.Actor{AccountID: "acc_robin", GroupID: "grp_1"}
	casey := records.Actor{AccountID: "acc_casey", GroupID: "grp_1"}
	if _, err := s.Add(ctx(), robin, "task_1", now.Add(-time.Minute)); !errors.Is(err, ErrBad) {
		t.Fatalf("the past is refused: %v", err)
	}
	if _, err := s.Add(ctx(), robin, "task_1", now.Add(31*24*time.Hour)); !errors.Is(err, ErrBad) {
		t.Fatalf("more than 30 days is refused: %v", err)
	}
	if _, err := s.Add(ctx(), robin, "chk_9", now.Add(time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("only what the person can read: %v", err)
	}
	x, err := s.Add(ctx(), robin, "task_1", now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(ctx(), casey); len(list) != 0 {
		t.Fatalf("Casey sees none of Robin's: %v", list)
	}
	if err := s.Cancel(ctx(), casey, x.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Casey cannot cancel Robin's: %v", err)
	}
	if n, _ := s.Sweep(ctx(), now.Add(30*time.Minute)); n != 0 {
		t.Fatalf("too early: %d", n)
	}
	if n, err := s.Sweep(ctx(), now.Add(61*time.Minute)); err != nil || n != 1 || l.got[0].AccountID != "acc_robin" || l.got[0].RecordRef != "task_1" || l.got[0].Category != "tasks" {
		t.Fatalf("it returns for Robin: %d %v %+v", n, err, l.got)
	}
	if n, _ := s.Sweep(ctx(), now.Add(2*time.Hour)); n != 0 {
		t.Fatalf("never twice: %d", n)
	}
	y, _ := s.Add(ctx(), robin, "task_1", now.Add(3*time.Hour))
	if err := s.Cancel(ctx(), robin, y.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Sweep(ctx(), now.Add(4*time.Hour)); n != 0 {
		t.Fatalf("a cancelled one stays quiet: %d", n)
	}
}

func ctx() context.Context { return context.Background() }
