package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/chat"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/feed"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/health"
	"github.com/pretendgineering/famlogic/server/internal/ledger"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/store"
)

// drillHost is the services that hold family data, opened on one host's database with that host's keys.
type drillHost struct {
	db     *sql.DB
	groups *groups.Service
	policy *policy.Service
	led    *ledger.Service
	feed   *feed.Service
	chat   *chat.Service
	health *health.Service
}

func openDrillHost(t *testing.T, keys, data string, now time.Time) *drillHost {
	t.Helper()
	ctx := context.Background()
	clock := func() time.Time { return now }
	db, err := store.Open(filepath.Join(data, "db", "famlogic.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	master, err := crypto.LoadMaster(keys)
	if err != nil {
		t.Fatal(err)
	}
	kr, err := crypto.NewKeyring(ctx, db, master, nil, clock)
	if err != nil {
		t.Fatal(err)
	}
	cat, _ := policy.Load()
	p := policy.NewService(db, cat, clock)
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := p.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	rs := &records.Service{DB: db, Seal: kr, Now: clock, Allow: allow}
	return &drillHost{db: db, groups: groups.NewService(db, clock), policy: p,
		led:    &ledger.Service{Records: rs, Allow: allow},
		feed:   &feed.Service{Records: rs, Now: clock, DB: db},
		chat:   &chat.Service{DB: db, Allow: allow, Seal: kr, Clock: clock},
		health: &health.Service{Records: rs, Allow: allow, Clock: clock, DB: db}}
}

// TestRestoreKeepsSealedFamilyData is the restore drill with real family data in it. The plain drill proves the database and the keys come
// back; this one proves what matters to a family: Budget, Feed, Chat and Health records written before the backup open and read the same
// on a new host that has only the recovery kit's keys, and a restore opens nothing for someone who had no access before (a teenager still
// gets nothing from an adult's personal ledger).
func TestRestoreKeepsSealedFamilyData(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	oldData, oldKeys := filepath.Join(t.TempDir(), "data"), keyDir(t)
	oldEnv := map[string]string{"FAMLOGIC_DATA_DIR": oldData, "FAMLOGIC_KEY_DIR": oldKeys, "FAMLOGIC_KIT_PASSPHRASE": "a long made-up passphrase"}
	var out, errOut bytes.Buffer
	if code := run(ctx, &out, &errOut, []string{"--check"}, env(oldEnv)); code != 0 {
		t.Fatalf("first start: %d %s", code, errOut.String())
	}

	// The Cedar household, written on the old host.
	old := openDrillHost(t, oldKeys, oldData, now)
	for _, id := range []string{"acc_jules", "acc_robin", "acc_mo"} {
		if _, err := old.db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	cedar, err := old.groups.Create(ctx, "acc_jules", "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	mem := map[string]string{"acc_jules": cedar.MembershipID}
	for _, who := range []struct{ acc, name, preset string }{{"acc_robin", "Robin", "adult"}, {"acc_mo", "Mo", "teenager"}} {
		inv, _ := old.groups.Invite(ctx, "acc_jules", cedar.GroupID)
		m, err := old.groups.Accept(ctx, who.acc, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		mem[who.acc] = m.MembershipID
		if err := old.policy.SetPreset(ctx, "acc_jules", cedar.GroupID, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	jules := records.Actor{AccountID: "acc_jules", GroupID: cedar.GroupID}
	robin := records.Actor{AccountID: "acc_robin", GroupID: cedar.GroupID}
	mo := records.Actor{AccountID: "acc_mo", GroupID: cedar.GroupID}

	acct, err := old.led.CreateAccount(ctx, jules, ledger.AccountInput{Name: "Cedar checking", Kind: "checking", Currency: "USD", Opening: 100000, ChangeID: "drill-acct"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.led.AddTransaction(ctx, jules, ledger.TxnInput{AccountID: acct.ID, Date: "2026-12-20", Amount: -4321, Payee: "Corner market", Status: ledger.Cleared, ChangeID: "drill-txn"}); err != nil {
		t.Fatal(err)
	}
	if _, err := old.feed.CreatePost(ctx, jules, feed.PostInput{Text: "Cedar potluck on Sunday", ChangeID: "drill-post"}); err != nil {
		t.Fatal(err)
	}
	conv, err := old.chat.Start(ctx, jules, chat.StartInput{Title: "Cedar plans", With: []string{mem["acc_robin"]}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.chat.Send(ctx, jules, conv.ID, "Bring the folding chairs"); err != nil {
		t.Fatal(err)
	}
	if _, err := old.health.Add(ctx, jules, health.Input{Kind: "measure", Metric: "weight", Value: "72.5", Unit: "kg", At: "2026-12-20T08:00:00Z", ChangeID: "drill-weight"}); err != nil {
		t.Fatal(err)
	}
	old.db.Close()

	// Back up, lose the host, bring the kit to a new one and restore.
	var archive, kit bytes.Buffer
	if code, _ := backupCommand(ctx, nil, &archive, &errOut, []string{"backup", "--stdout"}, env(oldEnv)); code != 0 || archive.Len() == 0 {
		t.Fatalf("backup: %d %s", code, errOut.String())
	}
	if code, _ := backupCommand(ctx, nil, &kit, &errOut, []string{"kit", "export"}, env(oldEnv)); code != 0 {
		t.Fatalf("kit export: %d %s", code, errOut.String())
	}
	newData, newKeys := filepath.Join(t.TempDir(), "data"), keyDir(t)
	newEnv := map[string]string{"FAMLOGIC_DATA_DIR": newData, "FAMLOGIC_KEY_DIR": newKeys, "FAMLOGIC_KIT_PASSPHRASE": "a long made-up passphrase"}
	if code, _ := backupCommand(ctx, bytes.NewReader(kit.Bytes()), &out, &errOut, []string{"kit", "import"}, env(newEnv)); code != 0 {
		t.Fatalf("kit import: %d %s", code, errOut.String())
	}
	if code, _ := backupCommand(ctx, bytes.NewReader(archive.Bytes()), &out, &errOut, []string{"restore", "-"}, env(newEnv)); code != 0 {
		t.Fatalf("restore: %d %s", code, errOut.String())
	}
	errOut.Reset()
	if code := run(ctx, &out, &errOut, []string{"--check"}, env(newEnv)); code != 0 {
		t.Fatalf("the restored host does not start: %d %s", code, errOut.String())
	}

	// Everything opens on the new host.
	nh := openDrillHost(t, newKeys, newData, now)
	accts, _, err := nh.led.Accounts(ctx, jules)
	if err != nil || len(accts) != 1 || accts[0].Name != "Cedar checking" || accts[0].Balance != 100000-4321 {
		t.Fatalf("budget after restore: %+v %v", accts, err)
	}
	posts, err := nh.feed.Posts(ctx, robin, time.Time{}, 10)
	if err != nil || len(posts) != 1 || posts[0].Text != "Cedar potluck on Sunday" {
		t.Fatalf("feed after restore: %+v %v", posts, err)
	}
	msgs, err := nh.chat.Messages(ctx, robin, conv.ID, 10)
	if err != nil || len(msgs) != 1 || msgs[0].Text != "Bring the folding chairs" {
		t.Fatalf("chat after restore: %+v %v", msgs, err)
	}
	entries, err := nh.health.List(ctx, jules, health.Filter{})
	if err != nil || len(entries) != 1 || entries[0].Value != "72.5" {
		t.Fatalf("health after restore: %+v %v", entries, err)
	}

	// And a restore opens nothing that was closed: the teenager gets nothing from Jules's personal ledger, not even that it exists.
	if a, _, err := nh.led.Accounts(ctx, mo); err == nil && len(a) != 0 {
		t.Fatalf("a teenager sees an adult's ledger after a restore: %+v", a)
	} else if err != nil && !errors.Is(err, ledger.ErrNotAllowed) && !errors.Is(err, records.ErrNotAllowed) {
		t.Logf("teenager's ledger call refused: %v", err)
	}
	if hs, err := nh.health.List(ctx, mo, health.Filter{}); err != nil || len(hs) != 0 {
		t.Fatalf("a teenager sees an adult's health entries after a restore: %+v %v", hs, err)
	}
}
