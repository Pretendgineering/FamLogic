package notify

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/settings"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type fx struct {
	s     *Service
	g     *groups.Service
	p     *policy.Service
	now   *time.Time
	group string
	robin string // membership id
}

func newFx(t *testing.T) (*fx, context.Context) {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "n.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	for _, id := range []string{"acc_jules", "acc_robin"} {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []struct{ id, acc string }{{"dev_phone", "acc_robin"}, {"dev_tablet", "acc_robin"}} {
		if _, err := db.Exec(`INSERT INTO devices (id, account_id, name, kind, created_at) VALUES (?, ?, ?, 'web', ?)`, d.id, d.acc, d.id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	cat, _ := policy.Load()
	f := &fx{now: &now, g: groups.NewService(db, clock), p: policy.NewService(db, cat, clock)}
	ctx := context.Background()
	cedar, err := f.g.Create(ctx, "acc_jules", "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	f.group = cedar.GroupID
	inv, _ := f.g.Invite(ctx, "acc_jules", f.group)
	m, err := f.g.Accept(ctx, "acc_robin", inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	f.robin = m.MembershipID
	if err := f.p.SetPreset(ctx, "acc_jules", f.group, m.MembershipID, "adult"); err != nil {
		t.Fatal(err)
	}
	f.s = &Service{DB: db, Now: clock, Allow: func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := f.p.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}}
	return f, ctx
}

func notice(f *fx) Notice {
	return Notice{GroupID: f.group, AccountID: "acc_robin", Category: "chores", RecordRef: "rec_1", Priority: Normal}
}

func TestOneRowPerDeviceAndConfirmOnce(t *testing.T) {
	f, ctx := newFx(t)
	n, err := f.s.Enqueue(ctx, notice(f))
	if err != nil || n != 2 {
		t.Fatalf("enqueue: %d %v", n, err)
	}
	items, err := f.s.Next(ctx, "dev_phone", 10)
	if err != nil || len(items) != 1 || items[0].RecordRef != "rec_1" || items[0].GroupID != f.group {
		t.Fatalf("next: %+v %v", items, err)
	}
	if c, _ := f.s.Confirm(ctx, "dev_phone", []string{items[0].ID}); c != 1 {
		t.Fatalf("confirm: %d", c)
	}
	if c, _ := f.s.Confirm(ctx, "dev_phone", []string{items[0].ID}); c != 0 {
		t.Fatal("a row settles once")
	}
	if again, _ := f.s.Next(ctx, "dev_phone", 10); len(again) != 0 {
		t.Fatalf("delivered rows do not come back: %+v", again)
	}
	// The tablet still has its own row, and cannot confirm the phone's.
	tab, _ := f.s.Next(ctx, "dev_tablet", 10)
	if len(tab) != 1 {
		t.Fatalf("tablet: %+v", tab)
	}
	if c, _ := f.s.Confirm(ctx, "dev_phone", []string{tab[0].ID}); c != 0 {
		t.Fatal("a device cannot confirm another device's row")
	}
}

func TestRevokedDeviceReceivesNothing(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.s.Enqueue(ctx, notice(f)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.DB.Exec(`UPDATE devices SET revoked_at = ? WHERE id = 'dev_phone'`, stamp(*f.now)); err != nil {
		t.Fatal(err)
	}
	if items, _ := f.s.Next(ctx, "dev_phone", 10); len(items) != 0 {
		t.Fatalf("revoked device got %+v", items)
	}
	// Queued after revocation: no row for it at all.
	n, _ := f.s.Enqueue(ctx, notice(f))
	if n != 1 {
		t.Fatalf("only the live device gets a row: %d", n)
	}
	var state string
	f.s.DB.QueryRow(`SELECT state FROM outbox WHERE device_id = 'dev_phone' ORDER BY created_at LIMIT 1`).Scan(&state)
	if state != "suppressed" {
		t.Fatalf("revoked device's row: %s", state)
	}
}

func TestRecheckAtSendTime(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.s.Enqueue(ctx, notice(f)); err != nil {
		t.Fatal(err)
	}
	// Suspended after queueing: nothing is delivered.
	if _, err := f.s.DB.Exec(`UPDATE memberships SET suspended_at = ? WHERE id = ?`, stamp(*f.now), f.robin); err != nil {
		t.Fatal(err)
	}
	if items, _ := f.s.Next(ctx, "dev_phone", 10); len(items) != 0 {
		t.Fatalf("suspended member got %+v", items)
	}
	// Removed member is not even queued for.
	if _, err := f.s.DB.Exec(`UPDATE memberships SET suspended_at = NULL, removed_at = ? WHERE id = ?`, stamp(*f.now), f.robin); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.s.Enqueue(ctx, notice(f)); n != 0 {
		t.Fatalf("removed member queued: %d", n)
	}
}

func TestPermissionTakenAwayAfterQueueing(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.s.Enqueue(ctx, notice(f)); err != nil {
		t.Fatal(err)
	}
	f.s.Allow = func(context.Context, string, string, string, string) (bool, error) { return false, nil }
	if items, _ := f.s.Next(ctx, "dev_tablet", 10); len(items) != 0 {
		t.Fatalf("no longer allowed: %+v", items)
	}
	var reason string
	f.s.DB.QueryRow(`SELECT reason FROM outbox WHERE device_id = 'dev_tablet'`).Scan(&reason)
	if reason == "" {
		t.Fatal("the reason is kept")
	}
}

func TestExpiryAndBadInput(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.s.Enqueue(ctx, notice(f)); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(49 * time.Hour)
	if items, _ := f.s.Next(ctx, "dev_phone", 10); len(items) != 0 {
		t.Fatalf("expired: %+v", items)
	}
	bad := notice(f)
	bad.Priority = "shout"
	if _, err := f.s.Enqueue(ctx, bad); err != ErrBadInput {
		t.Fatalf("bad priority: %v", err)
	}
	if _, err := f.s.Enqueue(ctx, Notice{}); err != ErrBadInput {
		t.Fatalf("empty: %v", err)
	}
}

func TestNotifyAppliesGroupModesAndCounters(t *testing.T) {
	f, ctx := newFx(t)
	cat, _ := settings.Load()
	st := &settings.Service{DB: f.s.DB, Cat: cat, Now: f.s.Now}
	f.s.Settings = st
	// All activity: alert on both devices.
	if out, n, err := f.s.Notify(ctx, notice(f)); err != nil || out != Alert || n != 2 {
		t.Fatalf("all: %v %d %v", out, n, err)
	}
	// Silent: a counter and no rows.
	if err := st.Set(ctx, "notice.mode", f.group, f.robin, "acc_robin", "silent"); err != nil {
		t.Fatal(err)
	}
	if out, n, _ := f.s.Notify(ctx, notice(f)); out != CountOnly || n != 0 {
		t.Fatalf("silent: %v %d", out, n)
	}
	if u, _ := f.s.Unread(ctx, "acc_robin"); u[f.group] != 1 {
		t.Fatalf("unread: %v", u)
	}
	// Muted: no counter either.
	if err := st.Set(ctx, "notice.mode", f.group, f.robin, "acc_robin", "muted"); err != nil {
		t.Fatal(err)
	}
	if out, _, _ := f.s.Notify(ctx, notice(f)); out != Nothing {
		t.Fatalf("muted: %v", out)
	}
	if u, _ := f.s.Unread(ctx, "acc_robin"); u[f.group] != 1 {
		t.Fatalf("a muted group keeps no new count: %v", u)
	}
	if err := f.s.MarkOpened(ctx, f.group, "acc_robin"); err != nil {
		t.Fatal(err)
	}
	if u, _ := f.s.Unread(ctx, "acc_robin"); len(u) != 0 {
		t.Fatalf("opened: %v", u)
	}
	// Someone who is not a member gets nothing.
	nm := notice(f)
	nm.AccountID = "acc_stranger"
	if out, n, err := f.s.Notify(ctx, nm); err != nil || out != Nothing || n != 0 {
		t.Fatalf("stranger: %v %d %v", out, n, err)
	}
}

func TestSomeoneAwayIsCountedNotAlertedExceptForAnUrgentNotice(t *testing.T) {
	f, ctx := newFx(t)
	f.s.Away = func(context.Context, string, string, time.Time) bool { return true }
	if out, n, err := f.s.Notify(ctx, notice(f)); err != nil || out != CountOnly || n != 0 {
		t.Fatalf("an ordinary notice is held and counted: %v %d %v", out, n, err)
	}
	imp := notice(f)
	imp.Priority = Important
	if out, n, _ := f.s.Notify(ctx, imp); out != CountOnly || n != 0 {
		t.Fatalf("an important one too: %v %d", out, n)
	}
	urgent := notice(f)
	urgent.Priority = Urgent
	if out, n, _ := f.s.Notify(ctx, urgent); out != Alert || n == 0 {
		t.Fatalf("an SOS still comes through: %v %d", out, n)
	}
	ess := notice(f)
	ess.Essential = true
	if out, n, _ := f.s.Notify(ctx, ess); out != Alert || n == 0 {
		t.Fatalf("an essential one still alerts: %v %d", out, n)
	}
	f.s.Away = nil
	if out, _, _ := f.s.Notify(ctx, notice(f)); out != Alert {
		t.Fatalf("not away, alerted as before: %v", out)
	}
}

func chatNotice(f *fx, conv string) Notice {
	return Notice{GroupID: f.group, AccountID: "acc_robin", Category: "chat", RecordRef: conv, Priority: Normal}
}

func TestChatAlertsJoinThePendingOneAndCarryTheUnreadCount(t *testing.T) {
	f, ctx := newFx(t)
	unread := 1
	f.s.ChatUnread = func(ctx context.Context, group, account, conv string) (int, error) { return unread, nil }
	for i := 0; i < 3; i++ {
		unread = i + 1
		if _, err := f.s.Enqueue(ctx, chatNotice(f, "conv_1")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.Enqueue(ctx, chatNotice(f, "conv_2")); err != nil {
		t.Fatal(err)
	}
	items, _ := f.s.Next(ctx, "dev_phone", 10)
	if len(items) != 2 {
		t.Fatalf("one alert per conversation, got %+v", items)
	}
	if items[0].RecordRef != "conv_1" || items[0].Count != 3 {
		t.Fatalf("the first conversation's count is read when the device asks: %+v", items[0])
	}
}

func TestChatAlertForMessagesAlreadyReadIsDropped(t *testing.T) {
	f, ctx := newFx(t)
	unread := 1
	f.s.ChatUnread = func(ctx context.Context, group, account, conv string) (int, error) { return unread, nil }
	if _, err := f.s.Enqueue(ctx, chatNotice(f, "conv_1")); err != nil {
		t.Fatal(err)
	}
	unread = 0 // the person read them on another device
	if items, _ := f.s.Next(ctx, "dev_phone", 10); len(items) != 0 {
		t.Fatalf("an alert for messages already read: %+v", items)
	}
}

func TestAChatBurstGoesQuietAfterFiveUnreadUntilThePause(t *testing.T) {
	f, ctx := newFx(t)
	unread := 1
	f.s.ChatUnread = func(ctx context.Context, group, account, conv string) (int, error) { return unread, nil }
	if _, err := f.s.Enqueue(ctx, chatNotice(f, "conv_1")); err != nil {
		t.Fatal(err)
	}
	items, _ := f.s.Next(ctx, "dev_phone", 10)
	if _, err := f.s.Confirm(ctx, "dev_phone", []string{items[0].ID}); err != nil {
		t.Fatal(err)
	}
	// Six unread now, and the phone was alerted a moment ago: stay quiet.
	unread = 6
	*f.now = f.now.Add(time.Minute)
	if _, err := f.s.Enqueue(ctx, chatNotice(f, "conv_1")); err != nil {
		t.Fatal(err)
	}
	if again, _ := f.s.Next(ctx, "dev_phone", 10); len(again) != 0 {
		t.Fatalf("a burst should be quiet: %+v", again)
	}
	// After the pause, the next message alerts again.
	*f.now = f.now.Add(BurstQuiet + time.Minute)
	unread = 7
	if _, err := f.s.Enqueue(ctx, chatNotice(f, "conv_1")); err != nil {
		t.Fatal(err)
	}
	again, _ := f.s.Next(ctx, "dev_phone", 10)
	if len(again) != 1 || again[0].Count != 7 {
		t.Fatalf("after the pause: %+v", again)
	}
}

func TestUrgentAndImportantNoticesAreNeverGatheredOrHeld(t *testing.T) {
	f, ctx := newFx(t)
	f.s.ChatUnread = func(ctx context.Context, group, account, conv string) (int, error) { return 50, nil }
	for _, p := range []string{Urgent, Important, Urgent} {
		n := chatNotice(f, "conv_1")
		n.Priority = p
		if _, err := f.s.Enqueue(ctx, n); err != nil {
			t.Fatal(err)
		}
	}
	items, _ := f.s.Next(ctx, "dev_phone", 10)
	if len(items) != 3 {
		t.Fatalf("each urgent or important notice stands alone: %+v", items)
	}
	for _, it := range items {
		if it.Count != 0 {
			t.Fatalf("only a normal chat alert carries a count: %+v", it)
		}
	}
}
