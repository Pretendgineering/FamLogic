package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// Demo mode (spec 12.11, IDEA-344): a made-up family on a throwaway server.
// It never touches a real install, because it only wipes a folder that carries
// its own marker (or is empty), and it sends nothing out.

const demoMarker = ".famlogic-demo"

// DemoPassword is the made-up password every demo person signs in with. It
// protects nothing real, so it is written down in docs/Install.md.
const DemoPassword = "demo-password-cedar"

// demoReset wipes the demo data and key folders so every start begins at the
// baseline. It refuses any folder that has files in it but no demo marker, so
// turning demo mode on by mistake can never erase a real install.
func demoReset(dirs ...string) error {
	for _, d := range dirs {
		entries, err := os.ReadDir(d)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			if _, err := os.Stat(filepath.Join(d, demoMarker)); err != nil {
				return fmt.Errorf("%s has files in it and is not a demo folder (it has no %s marker), so demo mode will not wipe it. Use empty folders for the demo", d, demoMarker)
			}
		}
		for _, e := range entries {
			if err := os.RemoveAll(filepath.Join(d, e.Name())); err != nil {
				return err
			}
		}
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(d, demoMarker), []byte("This folder belongs to FamLogic demo mode. It is wiped at every start.\n"), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// seedDemo makes the Cedar demo family: one adult, a teenager, a child and a
// grandparent, with a few shared tasks. Everyone is made up.
func seedDemo(ctx context.Context, ids *identity.Service, db groups.DBTX, pol *policy.Service, taskSvc *tasks.Service, cal *calendar.Service, now func() time.Time) error {
	boot, err := ids.Bootstrap(ctx, identity.BootstrapInput{Username: "Jules", Password: DemoPassword, GroupName: "Cedar (demo)", DeviceName: "Demo", DeviceKind: "web"})
	if err != nil {
		return err
	}
	people := []struct{ name, preset string }{{"Sam", "teenager"}, {"Robin", "younger_child"}, {"Pat", "grandparent"}}
	member := map[string]string{"Jules": boot.Membership.ID}
	for _, p := range people {
		acc, err := ids.CreateAccount(ctx, p.name, DemoPassword)
		if err != nil {
			return err
		}
		m, err := groups.AddMembership(ctx, db, boot.Group.ID, acc.ID, p.name, false, now())
		if err != nil {
			return err
		}
		if err := pol.SetPreset(ctx, boot.Account.ID, boot.Group.ID, m.ID, p.preset); err != nil {
			return err
		}
		member[p.name] = m.ID
	}
	actor := tasks.Actor{AccountID: boot.Account.ID, GroupID: boot.Group.ID}
	day := func(n int) string { return now().UTC().Add(time.Duration(n) * 24 * time.Hour).Format(time.RFC3339) }
	for i, t := range []struct {
		title, who string
		due        int
	}{
		{"Put the recycling out", "Sam", 1},
		{"Feed the fish", "Robin", 0},
		{"Water the tomato plants", "Pat", 2},
		{"Plan the weekend picnic", "Jules", 3},
	} {
		if _, err := taskSvc.Create(ctx, actor, tasks.CreateInput{Title: t.title, Due: day(t.due), Assignees: []string{member[t.who]}, ChangeID: fmt.Sprintf("demo-seed-%d", i)}); err != nil {
			return fmt.Errorf("demo task %q: %w", t.title, err)
		}
	}
	// A shared family calendar with a few events, so the calendar is not empty on first look.
	everyone := policy.Audience{Kind: policy.AudienceEveryone}
	c, err := cal.CreateCalendar(ctx, actor, calendar.CalendarInput{Name: "Family", Color: calendar.Palette[0], Audience: &everyone, ChangeID: "demo-cal"})
	if err != nil {
		return fmt.Errorf("demo calendar: %w", err)
	}
	at := func(days, hour int) string {
		n := now()
		return time.Date(n.Year(), n.Month(), n.Day()+days, hour, 0, 0, 0, time.UTC).Format("2006-01-02T15:04:05")
	}
	for i, e := range []struct {
		title, rule string
		days, hour  int
	}{
		{"Picnic in the park", "", 3, 11},
		{"Soccer practice", "FREQ=WEEKLY", 1, 16},
		{"Pat's visit", "", 5, 14},
	} {
		if _, err := cal.CreateEvent(ctx, actor, calendar.EventInput{CalendarID: c.ID, Title: e.title, Start: at(e.days, e.hour), End: at(e.days, e.hour+2), Zone: "UTC", Rule: e.rule, Audience: &everyone, ChangeID: fmt.Sprintf("demo-event-%d", i)}); err != nil {
			return fmt.Errorf("demo event %q: %w", e.title, err)
		}
	}
	return nil
}
