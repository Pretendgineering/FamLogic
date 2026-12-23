package audit

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func newSvc(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	db, err := testdb.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	return &Service{DB: db, Now: func() time.Time { return now }}, &now
}

func TestEntriesChainAndATamperedRowShows(t *testing.T) {
	s, now := newSvc(t)
	ctx := context.Background()
	for i := 0; i < 4; i++ {
		*now = now.Add(time.Minute)
		if err := s.Record(ctx, Entry{Group: "grp_1", Actor: "acc_jules", Action: ServerRead, Detail: "GET /v1/server/status"}); err != nil {
			t.Fatal(err)
		}
	}
	if n, broken, err := s.Check(ctx); err != nil || n != 4 || broken != "" {
		t.Fatalf("a whole chain: %d %q %v", n, broken, err)
	}
	if _, err := s.DB.Exec(`UPDATE audit_log SET detail = 'something else' WHERE seq = 2`); err == nil || !strings.Contains(err.Error(), "append only") {
		t.Fatalf("an edit is refused: %v", err)
	}
	if _, err := s.DB.Exec(`DELETE FROM audit_log WHERE seq = 2`); err == nil || !strings.Contains(err.Error(), "append only") {
		t.Fatalf("a delete is refused: %v", err)
	}
	// Someone with the file who drops the triggers and edits a row is caught by the chain.
	s.DB.Exec(`DROP TRIGGER audit_log_no_update`)
	if _, err := s.DB.Exec(`UPDATE audit_log SET detail = 'something else' WHERE seq = 3`); err != nil {
		t.Fatal(err)
	}
	if _, broken, _ := s.Check(ctx); broken == "" {
		t.Fatal("the edit should show")
	}
}

func TestPurgeKeepsTheRestOfTheChainAndDeletedPeopleStayInTheLog(t *testing.T) {
	s, now := newSvc(t)
	ctx := context.Background()
	s.DB.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES ('acc_jules', 'jules', 'jules', 'x', '2026-01-01T00:00:00Z')`)
	old := *now
	for i := 0; i < 3; i++ {
		*now = old.AddDate(0, 0, -400).Add(time.Duration(i) * time.Minute)
		if err := s.Record(ctx, Entry{Actor: "acc_jules", Subject: "acc_gone", Action: PrivateOpened, Target: "rec_1", Detail: "checking a report"}); err != nil {
			t.Fatal(err)
		}
	}
	*now = old
	for i := 0; i < 2; i++ {
		s.Record(ctx, Entry{Actor: "acc_jules", Action: ServerChange})
	}
	if n, err := s.Purge(ctx, old, 365); err != nil || n != 3 {
		t.Fatalf("the old ones go: %d %v", n, err)
	}
	if n, broken, err := s.Check(ctx); err != nil || n != 2 || broken != "" {
		t.Fatalf("the rest still checks: %d %q %v", n, broken, err)
	}
	if err := s.Record(ctx, Entry{Actor: "acc_jules", Action: ServerRead}); err != nil {
		t.Fatal(err)
	}
	if _, broken, _ := s.Check(ctx); broken != "" {
		t.Fatal("new entries still link")
	}
	list, _ := s.List(ctx, Filter{})
	if len(list) != 3 || list[0].ActorName != "jules" {
		t.Fatalf("%+v", list)
	}
	s.Record(ctx, Entry{Actor: "acc_gone", Action: ServerRead})
	list, _ = s.List(ctx, Filter{Actor: "acc_gone"})
	if len(list) != 1 || list[0].ActorName != "Deleted user" {
		t.Fatalf("a deleted account stays, named plainly: %+v", list)
	}
}

func TestEarlierLogsAreCopiedOnceWithTheirOwnTimes(t *testing.T) {
	s, _ := newSvc(t)
	ctx := context.Background()
	s.DB.Exec(`INSERT INTO elevation_events (id, account_id, device_id, group_id, event, at) VALUES ('e1', 'acc_jules', 'dev_1', 'grp_1', 'started', '2026-12-01T09:00:00Z')`)
	s.DB.Exec(`INSERT INTO private_access_audit (id, actor_account_id, subject_account_id, group_id, record_id, reason, device_id, at) VALUES ('p1', 'acc_jules', 'acc_sam', 'grp_1', 'rec_9', 'a report', 'dev_1', '2026-12-02T09:00:00Z')`)
	for i := 0; i < 2; i++ {
		if err := s.ImportEarlier(ctx); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := s.List(ctx, Filter{})
	if len(list) != 2 {
		t.Fatalf("each copied once: %+v", list)
	}
	if list[0].Action != PrivateOpened || list[0].At.Day() != 2 || list[1].Action != "elevation.started" {
		t.Fatalf("kept with their own times: %+v", list)
	}
	if _, broken, _ := s.Check(ctx); broken != "" {
		t.Fatal("the copied rows chain")
	}
}

func TestSafetyNeverWaitsOnTheLog(t *testing.T) {
	s, _ := newSvc(t)
	ctx := context.Background()
	s.DB.Exec(`DROP TABLE audit_anchor`)
	s.RecordLater(ctx, Entry{Actor: "acc_sam", Action: "emergency.card.opened"})
	if left := s.Flush(ctx); left != 1 {
		t.Fatalf("kept while the log is unavailable: %d", left)
	}
	s.DB.Exec(`CREATE TABLE audit_anchor (one INTEGER PRIMARY KEY CHECK (one = 1), hash TEXT NOT NULL, purged_to TEXT NOT NULL) STRICT`)
	s.DB.Exec(`INSERT INTO audit_anchor (one, hash, purged_to) VALUES (1, '', '')`)
	if left := s.Flush(ctx); left != 0 {
		t.Fatalf("written later: %d", left)
	}
	list, _ := s.List(ctx, Filter{})
	if len(list) != 1 || !list[0].Late {
		t.Fatalf("marked late: %+v", list)
	}
}

func TestCommandsRunFromTheTerminalReachTheLogWithTheirOwnTimes(t *testing.T) {
	s, _ := newSvc(t)
	ctx := context.Background()
	dir := t.TempDir()
	when := time.Date(2026, 12, 20, 9, 30, 0, 0, time.UTC)
	if err := LeaveForServer(dir, "operator.restored", "a backup was put back", when); err != nil {
		t.Fatal(err)
	}
	if err := LeaveForServer(dir, "operator.kit.exported", "a recovery kit was written", when.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, err := s.ConsumePending(ctx, dir); err != nil || n != 2 {
		t.Fatalf("both are taken: %d %v", n, err)
	}
	if n, _ := s.ConsumePending(ctx, dir); n != 0 {
		t.Fatalf("never twice: %d", n)
	}
	list, _ := s.List(ctx, Filter{})
	if len(list) != 2 || list[1].Action != "operator.restored" || !list[1].At.Equal(when) {
		t.Fatalf("with the time the command ran: %+v", list)
	}
	if _, broken, _ := s.Check(ctx); broken != "" {
		t.Fatal("they chain")
	}
	if err := LeaveForServer("", "x", "y", when); err != nil {
		t.Fatalf("no folder, nothing to write: %v", err)
	}
}
