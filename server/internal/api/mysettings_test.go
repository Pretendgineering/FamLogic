package api

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/settings"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// A person reads and changes only their own settings in a group: the reminder
// switches, a value that does not fit is refused, a Group Admin's lock holds,
// and one person's choice never shows to another.
func TestMySettingsAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	jules, _ := svc.CreateAccount(ctx, "Jules", pw)
	robin, _ := svc.CreateAccount(ctx, "Robin", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
	rm, err := gs.Accept(ctx, robin.ID, inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	cat, err := settings.Load()
	if err != nil {
		t.Fatal(err)
	}
	ss := &settings.Service{DB: db, Cat: cat}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Settings: ss})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	base := "/v1/groups/" + cedar.GroupID + "/me/settings"

	if rec := do(h, "GET", base, "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	var list MySettingList
	rec := do(h, "GET", base, rt.Token, nil)
	if rec.Code != 200 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	keys := map[string]MySetting{}
	for _, s := range list.Settings {
		keys[s.Key] = s
	}
	for _, k := range []string{"profiles.size_reminders", "profiles.vaccine_reminders", "notice.mode"} {
		if _, ok := keys[k]; !ok {
			t.Fatalf("%s not listed: %s", k, rec.Body.String())
		}
	}
	if keys["profiles.vaccine_reminders"].Value != true || keys["profiles.vaccine_reminders"].Source != Default {
		t.Fatalf("default: %+v", keys["profiles.vaccine_reminders"])
	}

	// Turning one off sticks, and only for the person who did it.
	rec = do(h, "PUT", base+"/profiles.vaccine_reminders", rt.Token, map[string]any{"value": false})
	var one MySetting
	_ = json.Unmarshal(rec.Body.Bytes(), &one)
	if rec.Code != 200 || one.Value != false || one.Source != Choice {
		t.Fatalf("turn off: %d %s", rec.Code, rec.Body.String())
	}
	var jl MySettingList
	_ = json.Unmarshal(do(h, "GET", base, jt.Token, nil).Body.Bytes(), &jl)
	for _, x := range jl.Settings {
		if x.Key == "profiles.vaccine_reminders" && (x.Value != true || x.Source != Default) {
			t.Fatalf("Jules sees Robin's choice: %+v", x)
		}
	}

	// A value that does not fit, and a name that is not a setting.
	if rec := do(h, "PUT", base+"/profiles.vaccine_reminders", rt.Token, map[string]any{"value": "never"}); rec.Code != 400 {
		t.Fatalf("a string for a switch: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/notice.mode", rt.Token, map[string]any{"value": "loud"}); rec.Code != 400 {
		t.Fatalf("a choice that is not offered: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/nothing.here", rt.Token, map[string]any{"value": true}); rec.Code != 404 {
		t.Fatalf("an unknown setting: %d", rec.Code)
	}
	if rec := do(h, "PUT", base+"/profiles.size_reminders", rt.Token, map[string]any{}); rec.Code != 400 {
		t.Fatalf("no value: %d", rec.Code)
	}

	// Another group is not mine to read.
	if rec := do(h, "GET", "/v1/groups/grp_other/me/settings", rt.Token, nil); rec.Code != 404 {
		t.Fatalf("a group I am not in: %d", rec.Code)
	}

	// Back to the default.
	rec = do(h, "DELETE", base+"/profiles.vaccine_reminders", rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &one)
	if rec.Code != 200 || one.Value != true || one.Source != Default {
		t.Fatalf("reset: %d %s", rec.Code, rec.Body.String())
	}

	// A Group Admin's lock holds and shows as locked.
	if err := ss.Lock(ctx, "notice.preview", cedar.GroupID, jules.ID, "hidden"); err != nil {
		t.Fatal(err)
	}
	if rec := do(h, "PUT", base+"/notice.preview", rt.Token, map[string]any{"value": "full"}); rec.Code != 409 {
		t.Fatalf("a locked setting: %d", rec.Code)
	}
	rec = do(h, "GET", base, rt.Token, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	for _, s := range list.Settings {
		if s.Key == "notice.preview" && (!s.Locked || s.Value != "hidden" || s.Source != Lock) {
			t.Fatalf("lock not shown: %+v", s)
		}
	}

	// What the person chose here is what delivery follows: a mute and quiet hours
	// stop an ordinary notice but never an urgent one such as an SOS.
	noon := time.Date(2026, 12, 23, 3, 0, 0, 0, time.UTC)
	for _, c := range []struct{ key, val string }{{"notice.mode", "muted"}} {
		if rec := do(h, "PUT", base+"/"+c.key, rt.Token, map[string]any{"value": c.val}); rec.Code != 200 {
			t.Fatalf("%s: %d", c.key, rec.Code)
		}
	}
	prefs, err := notify.PrefsFor(ctx, ss, cedar.GroupID, rm.MembershipID)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := notify.Decide(prefs, notify.Normal, noon); got != notify.Nothing {
		t.Fatalf("a muted group let an ordinary notice through: %v", got)
	}
	if got, _ := notify.Decide(prefs, notify.Urgent, noon); got != notify.Alert {
		t.Fatalf("a muted group held an urgent notice: %v", got)
	}
	for _, c := range []struct {
		key string
		val any
	}{{"notice.mode", "all"}, {"notice.quiet.enabled", true}, {"notice.quiet.start", "22:00"}, {"notice.quiet.end", "07:00"}, {"notice.timezone", "Europe/London"}} {
		if rec := do(h, "PUT", base+"/"+c.key, rt.Token, map[string]any{"value": c.val}); rec.Code != 200 {
			t.Fatalf("%s: %d %s", c.key, rec.Code, rec.Body.String())
		}
	}
	prefs, _ = notify.PrefsFor(ctx, ss, cedar.GroupID, rm.MembershipID)
	if got, _ := notify.Decide(prefs, notify.Normal, noon); got != notify.CountOnly {
		t.Fatalf("quiet hours let an ordinary notice alert: %v", got)
	}
	if got, _ := notify.Decide(prefs, notify.Urgent, noon); got != notify.Alert {
		t.Fatalf("quiet hours held an urgent notice: %v", got)
	}

	// Values the delivery code could not read are refused, so a typo never stops notifications.
	for _, c := range []struct {
		key string
		val any
	}{{"notice.timezone", "Mars/Base"}, {"notice.quiet.start", "late"}, {"notice.mute_until", "tomorrow"}} {
		if rec := do(h, "PUT", base+"/"+c.key, rt.Token, map[string]any{"value": c.val}); rec.Code != 400 {
			t.Fatalf("%s %v: %d", c.key, c.val, rec.Code)
		}
	}
}
