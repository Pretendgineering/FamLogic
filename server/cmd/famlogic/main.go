// Command famlogic is the FamLogic server. It reads its configuration,
// prepares the data directory, opens the database, applies migrations and
// serves HTTP until it is asked to stop. With --check it stops after startup; with --healthcheck it asks a running
// server on this machine whether it is up.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/pretendgineering/famlogic/server/internal/audit"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/agents"
	"github.com/pretendgineering/famlogic/server/internal/albums"
	"github.com/pretendgineering/famlogic/server/internal/api"
	"github.com/pretendgineering/famlogic/server/internal/appupdate"
	"github.com/pretendgineering/famlogic/server/internal/away"
	"github.com/pretendgineering/famlogic/server/internal/backup"
	"github.com/pretendgineering/famlogic/server/internal/backupdest"
	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/board"
	"github.com/pretendgineering/famlogic/server/internal/caldav"
	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/cameras"
	"github.com/pretendgineering/famlogic/server/internal/chat"
	"github.com/pretendgineering/famlogic/server/internal/chores"
	"github.com/pretendgineering/famlogic/server/internal/config"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/dayprofiles"
	"github.com/pretendgineering/famlogic/server/internal/dietary"
	"github.com/pretendgineering/famlogic/server/internal/displays"
	"github.com/pretendgineering/famlogic/server/internal/export"
	"github.com/pretendgineering/famlogic/server/internal/feed"
	"github.com/pretendgineering/famlogic/server/internal/fences"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/health"
	"github.com/pretendgineering/famlogic/server/internal/homelayout"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/immich"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/journeys"
	"github.com/pretendgineering/famlogic/server/internal/kudos"
	"github.com/pretendgineering/famlogic/server/internal/launcher"
	"github.com/pretendgineering/famlogic/server/internal/ledger"
	"github.com/pretendgineering/famlogic/server/internal/live"
	"github.com/pretendgineering/famlogic/server/internal/maintenance"
	"github.com/pretendgineering/famlogic/server/internal/mapservices"
	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/meetings"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/pantry"
	"github.com/pretendgineering/famlogic/server/internal/places"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/polls"
	"github.com/pretendgineering/famlogic/server/internal/privacyzones"
	"github.com/pretendgineering/famlogic/server/internal/profiles"
	"github.com/pretendgineering/famlogic/server/internal/progress"
	"github.com/pretendgineering/famlogic/server/internal/push"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/recoverykit"
	"github.com/pretendgineering/famlogic/server/internal/retention"
	"github.com/pretendgineering/famlogic/server/internal/rewards"
	"github.com/pretendgineering/famlogic/server/internal/routines"
	"github.com/pretendgineering/famlogic/server/internal/safefetch"
	"github.com/pretendgineering/famlogic/server/internal/safety"
	"github.com/pretendgineering/famlogic/server/internal/screenid"
	"github.com/pretendgineering/famlogic/server/internal/search"
	"github.com/pretendgineering/famlogic/server/internal/serverlog"
	"github.com/pretendgineering/famlogic/server/internal/serverstatus"
	"github.com/pretendgineering/famlogic/server/internal/settings"
	"github.com/pretendgineering/famlogic/server/internal/snooze"
	"github.com/pretendgineering/famlogic/server/internal/store"
	"github.com/pretendgineering/famlogic/server/internal/stores"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/thereabouts"
	"github.com/pretendgineering/famlogic/server/internal/tiles"
	"github.com/pretendgineering/famlogic/server/internal/timelines"
	"github.com/pretendgineering/famlogic/server/internal/timers"
	"github.com/pretendgineering/famlogic/server/internal/tools"
	"github.com/pretendgineering/famlogic/server/internal/trips"
	"github.com/pretendgineering/famlogic/server/internal/vault"
	"github.com/pretendgineering/famlogic/server/internal/version"
	"github.com/pretendgineering/famlogic/server/internal/wakeclock"
	"github.com/pretendgineering/famlogic/server/internal/webhooks"
	"github.com/pretendgineering/famlogic/server/internal/webui"
)

func run(ctx context.Context, out, errOut io.Writer, args []string, getenv func(string) string) int {
	errOut = &syncWriter{w: errOut}
	if code, ok := backupCommand(ctx, os.Stdin, out, errOut, args, getenv); ok {
		return code
	}
	check, healthcheck := false, false
	for _, a := range args {
		switch a {
		case "--healthcheck":
			healthcheck = true
		case "--version":
			fmt.Fprintln(out, version.String())
			return 0
		case "--check":
			check = true
		}
	}
	if healthcheck {
		return probe(ctx, errOut, getenv)
	}
	fail := func(code int, format string, a ...any) int {
		fmt.Fprintf(errOut, "FamLogic cannot start: "+format+"\n", a...)
		return code
	}
	cfg, err := config.Load(getenv)
	if err != nil {
		return fail(2, "\n%s", err)
	}
	if cfg.Demo {
		// Every demo start begins at the baseline; only folders that carry the demo marker (or are empty) are wiped.
		if err := demoReset(cfg.DataDir, cfg.KeyDir); err != nil {
			return fail(1, "demo mode: %s", err)
		}
	}
	layout, err := datadir.Prepare(cfg.DataDir)
	if err != nil {
		return fail(1, "%s", err)
	}
	// From here on the server's own log also goes to a file for the day, with passwords and keys taken out.
	logw := &serverlog.Writer{Out: errOut, Dir: layout.Logs, Now: time.Now}
	defer logw.Close()
	errOut = logw
	dbPath := filepath.Join(layout.DB, "famlogic.db")
	_, statErr := os.Stat(dbPath)
	firstRun := errors.Is(statErr, os.ErrNotExist)
	master, err := crypto.OpenMaster(cfg.KeyDir, cfg.DataDir, firstRun)
	if err != nil {
		return fail(1, "%s", err)
	}
	db, err := store.Open(dbPath)
	if err != nil {
		return fail(1, "%s", err)
	}
	defer db.Close()
	migrations, err := migrate.Embedded()
	if err != nil {
		return fail(1, "%s", err)
	}
	schema, err := migrate.Up(db, migrations, filepath.Join(layout.DB, "recovery"), time.Now)
	if err != nil {
		return fail(1, "%s", err)
	}
	backupKey, backupKeyMade, err := crypto.OpenBackupKey(cfg.KeyDir)
	if err != nil {
		return fail(1, "%s", err)
	}
	if backupKeyMade && !cfg.Demo {
		fmt.Fprintln(out, "a new backup key was created; export the recovery kit again so it holds it")
	}
	previous, err := crypto.LoadPrevious(cfg.KeyDir)
	if err != nil {
		return fail(1, "%s", err)
	}
	// Opening the keyring proves the master key fits this database and
	// finishes any master rotation that was interrupted.
	keyring, err := crypto.NewKeyring(ctx, db, master, previous, time.Now)
	if err != nil {
		return fail(1, "%s", err)
	}
	if previous != nil {
		if err := crypto.FinishRotation(cfg.KeyDir); err != nil {
			return fail(1, "%s", err)
		}
	}
	fmt.Fprintf(out, "%s\ndata directory %s\ndatabase schema %d\nmaster key %s\n", version.String(), layout.Root, schema, master.ID())
	if check {
		return 0
	}

	auditSvc := &audit.Service{DB: db}
	ids, err := identity.NewService(db, identity.Params{}, time.Now)
	if err != nil {
		return fail(1, "%s", err)
	}
	ids.Sealer = keyring
	ids.Audit = auditSvc
	if err := auditSvc.ImportEarlier(ctx); err != nil {
		return fail(1, "audit log: %s", err)
	}
	// Commands run from the terminal leave a line; the log takes them now and again every minute while the server runs.
	if _, err := auditSvc.ConsumePending(ctx, layout.Root); err != nil {
		fmt.Fprintf(errOut, "audit log: %s\n", err)
	}
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if _, err := auditSvc.ConsumePending(ctx, layout.Root); err != nil && ctx.Err() == nil {
					fmt.Fprintf(errOut, "audit log: %s\n", err)
				}
				auditSvc.Flush(ctx)
			}
		}
	}()
	if need, err := ids.SetupNeeded(ctx); err == nil && need {
		if cfg.Demo {
			// the demo builds its own family below
		} else if cfg.SetupPassword == "" {
			fmt.Fprintf(out, "first-run setup is turned off: set %s (at least %d characters) and restart to set this server up\n", config.EnvSetupPassword, config.MinSetupPasswordLength)
		} else {
			fmt.Fprintln(out, "first-run setup is waiting; it asks for the setup password once")
		}
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
	if err != nil {
		return fail(1, "cannot listen on port %d: %s", cfg.Port, err)
	}
	groupSvc := groups.NewService(db, time.Now)
	cat, err := policy.Load()
	if err != nil {
		return fail(1, "%s", err)
	}
	policySvc := policy.NewService(db, cat, time.Now)
	tileCatalog, err := tiles.Load()
	if err != nil {
		fmt.Fprintln(errOut, "tile catalog:", err)
		return 1
	}
	homeSvc := &homelayout.Service{DB: db, Tiles: tileCatalog}
	recordsSvc := &records.Service{DB: db, Seal: keyring, Allow: func(ctx context.Context, account, group, area, action string) (bool, error) {
		d, err := policySvc.Check(ctx, account, group, area, action)
		return d.Allowed, err
	}}
	taskSvc := &tasks.Service{DB: db, Records: recordsSvc, Allow: recordsSvc.Allow}
	blobSvc := &blobs.Service{DB: db, Dir: layout.Blobs, Seal: keyring, Records: recordsSvc}
	maintSvc := &maintenance.Service{Records: recordsSvc, Allow: recordsSvc.Allow, Files: blobSvc}
	profileSvc := &profiles.Service{DB: db, Records: recordsSvc, Allow: recordsSvc.Allow, Files: blobSvc}
	var fetcher *safefetch.Fetcher
	if !cfg.Demo { // the demo never reads outside calendars
		fetcher = &safefetch.Fetcher{}
	}
	var demoMade *demoFamily
	calendarSvc := &calendar.Service{DB: db, Records: recordsSvc, Fetch: fetcher} // Notify and Kind are set below, once the outbox exists
	if cfg.Demo {
		// Reminders, jobs and the vault stay paused for the life of the demo, and a fresh family is made.
		if _, err := db.ExecContext(ctx, `INSERT INTO instance_state (key, value, changed_at) VALUES ('outbound_hold', 'demo', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return fail(1, "demo mode: %s", err)
		}
		if need, err := ids.SetupNeeded(ctx); err == nil && need {
			fam, err := seedDemo(ctx, ids, db, policySvc, taskSvc, calendarSvc, time.Now)
			if err != nil {
				return fail(1, "demo mode: %s", err)
			}
			demoMade = fam
		}
		fmt.Fprintf(out, "DEMO MODE: a made-up family, wiped at every start, nothing sent out. Sign in as Jules, Sam, Robin or Pat with the demo password (see docs/Install.md)\n")
	}
	feedSvc := &feed.Service{Records: recordsSvc, DB: db}
	boardSvc := &board.Service{Records: recordsSvc, DB: db, Allow: recordsSvc.Allow} // Notify is set below, once the outbox exists
	albumSvc := &albums.Service{Records: recordsSvc, Files: blobSvc}
	pollSvc := &polls.Service{Records: recordsSvc, DB: db}
	calendarSvc.Polls = pollSvc
	calendarSvc.Dates = birthdayDates{profileSvc}
	maintSvc.Events = binEvents{calendarSvc}
	profileSvc.Events = binEvents{calendarSvc} // a vet visit's next appointment
	pushSvc := &push.Service{DB: db, Seal: keyring}
	settingsCat, err := settings.Load()
	if err != nil {
		return fail(1, "%s", err)
	}
	awaySvc := &away.Service{DB: db}
	outbox := &notify.Service{DB: db, Away: awaySvc.At, Settings: &settings.Service{DB: db, Cat: settingsCat}, Allow: func(ctx context.Context, account, group, area, action string) (bool, error) {
		d, err := policySvc.Check(ctx, account, group, area, action)
		return d.Allowed, err
	}}
	if !cfg.Demo { // the demo sends no notification to anyone
		go push.Loop(ctx, outbox, pushSvc, 5*time.Second, func(err error) { fmt.Fprintf(errOut, "web push: %s\n", err) })
	}
	// The jobs engine runs recurring work (S13). Modules register their handlers
	// and add sources; nothing is registered yet. After a restore it stays paused
	// with the outbound channels until a Server Admin has reviewed the data.
	jobEngine := &jobs.Engine{DB: db, Hold: func(ctx context.Context) (bool, error) { return backup.OutboundHeld(ctx, db) }}
	rewardSvc := &rewards.Service{DB: db, Allow: taskSvc.Allow}
	toolSvc := &tools.Service{DB: db, Allow: taskSvc.Allow}
	homeSvc.ToolOn = toolSvc.Enabled
	homeSvc.Silenced = func(ctx context.Context, group, membership string) (bool, error) {
		prefs, err := notify.PrefsFor(ctx, &settings.Service{DB: db, Cat: settingsCat}, group, membership)
		if err != nil {
			return false, err
		}
		out, err := notify.Decide(prefs, "normal", time.Now())
		return out == notify.Nothing, err
	}
	homeSvc.CanView = func(ctx context.Context, account, group, area string) (bool, error) {
		if !cat.HasGrant(area, "view") {
			return true, nil // an area the catalog does not have has no view to lack
		}
		d, err := policySvc.Check(ctx, account, group, area, "view")
		return d.Allowed, err
	}
	dietarySvc := &dietary.Service{Records: recordsSvc, Allow: recordsSvc.Allow, Events: calendarSvc, DB: db}
	meetingSvc := &meetings.Service{Records: recordsSvc, Allow: recordsSvc.Allow, Enabled: toolSvc.Enabled, Tasks: maintenance.TaskCreator{DB: db, Tasks: taskSvc}}
	dayProfileSvc := &dayprofiles.Service{DB: db, Allow: recordsSvc.Allow}
	taskSvc.Kind = dayProfileSvc.KindOn
	calendarSvc.Kind = dayProfileSvc.KindOn
	exportSvc := &export.Service{Tasks: taskSvc, Calendars: calendarSvc, Contacts: profileSvc, Albums: albumSvc, Files: blobSvc, Meetings: meetingSvc, Member: recordsSvc.MembershipOf}
	dayProfileKinds := (&dayprofiles.Service{DB: db, Allow: taskSvc.Allow}).KindsFor
	timelineSvc := &timelines.Service{DB: db, Allow: taskSvc.Allow, Enabled: toolSvc.Enabled, Kinds: dayProfileKinds}
	wakeSvc := &wakeclock.Service{DB: db, Allow: taskSvc.Allow, Enabled: toolSvc.Enabled, Kinds: dayProfileSvc.KindsFor}
	displaySvc := &displays.Service{DB: db, Allow: taskSvc.Allow, Tiles: tileCatalog}
	recipeSvc := &recipes.Service{DB: db, Allow: taskSvc.Allow}
	exportSvc.Recipes = recipeSvc
	// Universal Search: each module reads as the person with its own rules.
	searchSvc := &search.Service{Groups: groupSvc, Adapters: []search.Adapter{
		tasks.SearchAdapter{S: taskSvc},
		calendar.SearchAdapter{S: calendarSvc},
		recipes.SearchAdapter{S: recipeSvc},
		profiles.ContactsSearch{S: profileSvc},
		profiles.ProfilesSearch{S: profileSvc},
		board.SearchAdapter{S: boardSvc},
		feed.SearchAdapter{S: feedSvc},
	}}
	searchHistory := &search.History{DB: db}
	pantrySvc := &pantry.Service{DB: db, Allow: taskSvc.Allow}
	storeSvc := &stores.Service{DB: db, Allow: taskSvc.Allow, Lists: taskSvc}
	agentSvc := &agents.Service{DB: db, Allow: agents.Allow(recordsSvc.Allow)}
	hookSvc := &webhooks.Service{DB: db, Seal: keyring, Gate: hookGate{agentSvc, taskSvc}}
	taskSvc.Events = hookSvc
	tripSvc := &trips.Service{Records: recordsSvc, Allow: recordsSvc.Allow, Lists: tripLists{taskSvc}, Events: tripEvents{calendarSvc}, Polls: pollSvc, DB: db}
	exportSvc.Trips = tripSvc
	exportSvc.Prefs = exportPrefs{Settings: &settings.Service{DB: db, Cat: settingsCat}, Homes: homeSvc}
	mealSvc := &meals.Service{DB: db, Allow: taskSvc.Allow, Recipes: recipeSvc, Lists: taskSvc, Stock: pantrySvc}
	placeSvc := &places.Service{DB: db, Allow: taskSvc.Allow}
	taskSvc.Zone, calendarSvc.Zone = placeSvc.HomeZone, placeSvc.HomeZone
	fenceSvc := &fences.Service{DB: db, Places: placeSvc, Notify: outbox}
	mapSvc := &mapservices.Service{DB: db, Allow: taskSvc.Allow, TileURL: getenv("FAMLOGIC_TILE_URL"), Attribution: getenv("FAMLOGIC_TILE_ATTRIBUTION"), SearchURL: getenv("FAMLOGIC_SEARCH_URL")}
	appUpdateSvc := &appupdate.Service{DB: db, Dir: getenv("FAMLOGIC_APPS_DIR")}
	chatSvc := &chat.Service{DB: db, Allow: taskSvc.Allow, Seal: keyring, Notify: outbox, Files: blobSvc, Audit: auditSvc}
	// Chat alerts are gathered per conversation and dropped once read; the count carries no message text.
	outbox.ChatUnread = func(ctx context.Context, group, account, conversation string) (int, error) {
		u, err := chatSvc.UnreadFor(ctx, group, account, conversation)
		return u.Count, err
	}
	safetySvc := &safety.Service{DB: db, Allow: taskSvc.Allow, Notify: outbox, Seal: keyring}
	journeySvc := &journeys.Service{DB: db, Allow: taskSvc.Allow, Places: placeSvc, Notify: outbox}
	// Leave-by reminders may copy the minutes of one of the person's own saved trips.
	calendarSvc.Trips = func(ctx context.Context, act records.Actor, id string) (int, error) {
		saved, err := journeySvc.Saved(ctx, act)
		if err != nil {
			return 0, err
		}
		for _, x := range saved {
			if x.ID == id && x.Minutes > 0 {
				return x.Minutes, nil
			}
		}
		return 0, calendar.ErrNotFound
	}
	zoneSvc := &privacyzones.Service{DB: db, Allow: taskSvc.Allow, Seal: keyring}
	safetySvc.Zones = zoneInside{zoneSvc}
	locationSvc := &thereabouts.Service{DB: db, Allow: taskSvc.Allow, Seal: keyring, Observer: fenceSvc, Zones: zoneSvc, Near: journeySvc, Places: placeSvc}
	// A settled arrival is kept as a stay, and ends a Safe Journey headed there, and only from a reading outside every private zone.
	var routineDeparted, routineArrived func(ctx context.Context, group, member, place string) error // set once the routines service exists
	fenceSvc.OnVisit = func(ctx context.Context, a records.Actor, member, place, dir string, pt places.Point) error {
		if err := locationSvc.RecordVisit(ctx, a, member, place, dir, pt); err != nil {
			return err
		}
		if dir == fences.Leave {
			// A routine set to end when its person leaves this place closes now.
			if routineDeparted == nil {
				return nil
			}
			return routineDeparted(ctx, a.GroupID, member, place)
		}
		if dir != fences.Arrive {
			return nil
		}
		if _, err := safetySvc.ArrivedAt(ctx, a.GroupID, member, place, pt.Lat, pt.Lng); err != nil {
			return err
		}
		// A routine set to start when its person arrives here begins now.
		if routineArrived == nil {
			return nil
		}
		return routineArrived(ctx, a.GroupID, member, place)
	}
	safetySvc.PlaceName = func(ctx context.Context, a records.Actor, place string) (string, bool) {
		pl, err := placeSvc.Get(ctx, a, place)
		return pl.Name, err == nil
	}
	// An SOS sender sees roughly how far a contact is, only as the map would already show that contact to them:
	// their own sharing choices and private zones apply, and a contact who is not sharing gives no distance.
	safetySvc.Nearby = func(ctx context.Context, group, reader, member string) (float64, float64, bool) {
		var account string
		if err := db.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, reader, group).Scan(&account); err != nil {
			return 0, 0, false
		}
		people, err := locationSvc.People(ctx, records.Actor{AccountID: account, GroupID: group})
		if err != nil {
			return 0, 0, false
		}
		for _, p := range people {
			if p.MembershipID == member && p.Position != nil {
				return p.Position.Lat, p.Position.Lng, true
			}
		}
		return 0, 0, false
	}
	healthSvc := &health.Service{Records: recordsSvc, Allow: recordsSvc.Allow}
	ledgerSvc := &ledger.Service{Records: recordsSvc, Allow: taskSvc.Allow, Enabled: toolSvc.Enabled, DB: db}
	householdBillsSvc := &ledger.Service{Records: recordsSvc, Allow: taskSvc.Allow, Enabled: toolSvc.Enabled, Household: true, DB: db}
	progressSvc := &progress.Service{DB: db, Allow: taskSvc.Allow, Enabled: toolSvc.Enabled, Away: awaySvc.At, Zone: placeSvc.HomeZone}
	timerSvc := &timers.Service{DB: db, Allow: taskSvc.Allow, Enabled: toolSvc.Enabled}
	toolSvc.OnChange = func(ctx context.Context, groupID, toolID string, on bool) error {
		if toolID == timers.Tool {
			return timerSvc.ToolChanged(ctx, groupID, on)
		}
		return nil
	}
	routineSvc := &routines.Service{DB: db, Jobs: jobEngine, Allow: taskSvc.Allow, Away: awaySvc.At, Kind: dayProfileSvc.KindOn}
	routineDeparted = routineSvc.Departed
	routineArrived = routineSvc.Arrived
	launcherSvc := &launcher.Service{DB: db, Allow: taskSvc.Allow, Enabled: toolSvc.Enabled, Day: dayProfileSvc.KindOn, Sources: &launcher.Live{DB: db, Timelines: timelineSvc, WakeClock: wakeSvc, Routines: routineSvc}}
	routineSvc.Done = progressSvc.RoutineDone
	routineSvc.Register()
	calendarSvc.Routines = routineSvc
	calendarSvc.Days = calendarDays{dayProfileSvc}
	choreSvc := &chores.Service{DB: db, Tasks: taskSvc, Jobs: jobEngine, Allow: taskSvc.Allow, Rewards: rewardSvc, Kind: dayProfileSvc.KindOn, Zone: placeSvc.HomeZone}
	choreSvc.Done, choreSvc.Undone = progressSvc.ChoreDone, progressSvc.ChoreUndone
	meetingSvc.Rotation = choreSvc // the chair follows a chore's rotation
	meetingSvc.Stars = meetingStars{rewardSvc}
	kudosSvc := &kudos.Service{DB: db, Allow: recordsSvc.Allow, Stars: kudosStars{rewardSvc}, Feed: kudosFeed{feedSvc}}
	calendarSvc.Notify = outbox
	taskSvc.Notify = outbox
	snoozeSvc := &snooze.Service{DB: db, Notify: outbox, Resolve: func(ctx context.Context, a records.Actor, ref string) (string, error) {
		// Only a task or an event the person can read; nothing in Safety or anywhere else.
		switch {
		case strings.HasPrefix(ref, "task_"):
			if _, err := taskSvc.Get(ctx, a, ref); err != nil {
				return "", snooze.ErrNotFound
			}
			return tasks.Family, nil
		case strings.HasPrefix(ref, "cale_"):
			if _, err := calendarSvc.GetEvent(ctx, a, ref); err != nil {
				return "", snooze.ErrNotFound
			}
			return calendar.Family, nil
		}
		return "", snooze.ErrNotFound
	}, Place: func(ctx context.Context, a records.Actor, placeID string) error {
		_, err := placeSvc.Get(ctx, a, placeID)
		return err
	}}
	fenceSvc.OnArrive = func(ctx context.Context, group, account, place string) error {
		if _, err := snoozeSvc.Arrived(ctx, group, account, place); err != nil {
			return err
		}
		_, err := taskSvc.Arrived(ctx, group, account, place)
		return err
	}
	taskSvc.ChoreFor = choreSvc.OpenFor
	taskSvc.PlaceKnown = func(ctx context.Context, a records.Actor, place string) bool {
		_, err := placeSvc.Get(ctx, a, place)
		return err == nil
	}
	boardSvc.Notify = outbox
	boardSvc.Events = calendarSvc // a notice linked to an event expires with it
	boardSvc.Register(jobEngine)  // acknowledgement reminders; before the loop starts
	if err := boardSvc.EnsureSource(ctx, jobEngine); err != nil {
		return fail(1, "board reminders: %s", err)
	}
	profileSvc.Notify, profileSvc.Settings = outbox, outbox.Settings
	healthSvc.DB, healthSvc.Notify, healthSvc.Settings, healthSvc.Audit = db, outbox, outbox.Settings, auditSvc
	healthSvc.Register(jobEngine) // refill reminders; before the loop starts
	dayProfileSvc.Notify = outbox
	dayProfileSvc.Register(jobEngine) // handover reminders; before the loop starts
	profileSvc.Register(jobEngine)    // size reminders; before the loop starts
	if err := profileSvc.EnsureSizeSource(ctx, jobEngine); err != nil {
		return fail(1, "profile size reminders: %s", err)
	}
	if err := dayProfileSvc.EnsureHandoverSource(ctx, jobEngine); err != nil {
		return fail(1, "handover reminders: %s", err)
	}
	if err := profileSvc.EnsureVaccineSource(ctx, jobEngine); err != nil {
		return fail(1, "vaccine reminders: %s", err)
	}
	if err := healthSvc.EnsureRefillSource(ctx, jobEngine); err != nil {
		return fail(1, "refill reminders: %s", err)
	}
	tripSvc.Notify = outbox
	// Subscription reminders (trial, cancel-by, renewal, review), for the personal ledger and the family's bills.
	ledgerSvc.Notify, householdBillsSvc.Notify = outbox, outbox
	ledgerSvc.Tasks, householdBillsSvc.Tasks = billTasks{DB: db, Tasks: taskSvc}, billTasks{DB: db, Tasks: taskSvc}
	ledgerSvc.Register(jobEngine)
	householdBillsSvc.Register(jobEngine)
	if err := ledgerSvc.EnsureSource(ctx, jobEngine); err != nil {
		return fail(1, "subscription reminders: %s", err)
	}
	if err := householdBillsSvc.EnsureSource(ctx, jobEngine); err != nil {
		return fail(1, "family subscription reminders: %s", err)
	}
	tripSvc.Register(jobEngine) // pre-trip reminders; before the loop starts
	if err := trips.EnsureSource(ctx, jobEngine); err != nil {
		return fail(1, "trip reminders: %s", err)
	}
	pantrySvc.Register(jobEngine, outbox)
	maintSvc.Register(jobEngine, db, maintenance.TaskCreator{DB: db, Tasks: taskSvc}) // reminder tasks; before the loop starts
	if err := pantry.EnsureReminderSource(ctx, jobEngine); err != nil {
		return fail(1, "pantry reminders: %s", err)
	}
	if err := maintenance.EnsureSource(ctx, jobEngine); err != nil {
		return fail(1, "maintenance reminders: %s", err)
	}
	safetySvc.Register(jobEngine) // arrival windows: nudges, missed-arrival alerts and escalation
	chatSvc.Register(jobEngine)   // empties deleted messages once their 30 day hold has passed
	if err := safetySvc.EnsureSource(ctx, jobEngine); err != nil {
		return fail(1, "safety sweep: %s", err)
	}
	if err := chatSvc.EnsureSource(ctx, jobEngine); err != nil {
		return fail(1, "chat sweep: %s", err)
	}
	locationSvc.Register(jobEngine) // history older than each person's retention is deleted daily
	if err := locationSvc.EnsureSource(ctx, jobEngine); err != nil {
		return fail(1, "location history purge: %s", err)
	}
	journeySvc.Register(jobEngine) // timed-out journeys end and recipients are told; before the loop starts
	if err := journeySvc.EnsureSource(ctx, jobEngine); err != nil {
		return fail(1, "journey expiry: %s", err)
	}
	taskSvc.Register(jobEngine)
	snoozeSvc.Register(jobEngine)
	calendarSvc.Register(jobEngine) // reminders; before the loop starts, like chores
	if err := calendarSvc.EnsureSourceSweep(ctx, jobEngine); err != nil {
		return fail(1, "calendar sources: %s", err)
	}
	if err := snoozeSvc.EnsureSource(ctx, jobEngine); err != nil {
		return fail(1, "snoozed reminders: %s", err)
	}
	if err := taskSvc.EnsureReminderSource(ctx, jobEngine); err != nil {
		return fail(1, "task reminders: %s", err)
	}
	if err := calendarSvc.EnsureReminderSource(ctx, jobEngine); err != nil {
		return fail(1, "calendar reminders: %s", err)
	}
	mealSvc.Rotation = choreSvc
	pollSvc.Hosts = map[string]polls.HostResolver{"meal": mealSvc, chat.HostKind: chatSvc}
	chatSvc.Polls = pollSvc
	pollSvc.Notify = outbox
	pollSvc.Destinations = map[string]polls.Destination{"meal": mealDestination{mealSvc}, "meal_servings": servingsDestination{mealSvc}, "calendar": calendarDestination{calendarSvc}}
	if demoMade != nil {
		_ = seedDemoMore(ctx, demoMade, taskSvc, mealSvc, feedSvc, boardSvc, choreSvc, profileSvc, placeSvc, locationSvc, time.Now)
		seedDemoLife(ctx, demoMade, maintSvc, tripSvc, ledgerSvc, toolSvc, time.Now)
	}
	choreSvc.Register() // before the loop starts, so no run is ever handed to an unknown kind
	go choreSvc.Loop(ctx, time.Minute, func(err error) { fmt.Fprintf(errOut, "chores: %s\n", err) })
	go pollSvc.Loop(ctx, time.Minute, func(err error) { fmt.Fprintf(errOut, "polls: %s\n", err) })
	go jobEngine.Loop(ctx, 15*time.Second, func(err error) { fmt.Fprintf(errOut, "jobs: %s\n", err) })
	destSvc := &backupdest.Service{DB: db, Layout: layout, KeyDir: cfg.KeyDir, Key: backupKey, Seal: keyring}
	if cfg.BackupKeep > 0 {
		go backup.Loop(ctx, db, backupKey, layout.Backups, cfg.BackupKeep, backup.Sources{Vault: layout.Vault, Blobs: layout.Blobs}, func(err error) { fmt.Fprintf(errOut, "daily backup: %s\n", err) })
	}
	// Immich sources for picture frames. The demo never reads outside, so it has none.
	screenIDSvc := &screenid.Service{DB: db}
	var immichAPI api.ImmichService
	if !cfg.Demo {
		immichAPI = &immich.Service{DB: db, Seal: keyring, Albums: albumSvc}
	}
	// Cameras read from addresses the server admin allowed, so the demo, which calls nothing outside, has none.
	var cameraAPI api.CameraService
	if !cfg.Demo {
		cameraSvc := &cameras.Service{DB: db, Seal: keyring, Allow: recordsSvc.Allow, Notify: outbox}
		cameraAPI = cameraSvc
		go cameraSvc.Loop(ctx, cameras.PollEvery, func(err error) { fmt.Fprintf(errOut, "camera alerts: %s\n", err) })
	}
	console := &serverstatus.Service{Extra: destSvc.Problems, DB: db, Layout: layout, Backup: backupKey, Keep: cfg.BackupKeep, Version: version.Version, Started: time.Now(), Demo: cfg.Demo}
	go console.AutoVerify(ctx, func(err error) { fmt.Fprintf(errOut, "backup check: %s\n", err) })
	if !cfg.Demo {
		go destSvc.Loop(ctx, func(err error) { fmt.Fprintf(errOut, "backup destinations: %s\n", err) })
	}
	// The vault bridge keeps readable Markdown notes of shared tasks in the vault
	// folder and takes validated edits back (S12). It waits out a restore hold.
	vaultEngine := &vault.Engine{DB: db, Root: layout.Vault, Families: []vault.Family{&vault.Tasks{Records: recordsSvc, Service: taskSvc}, &vault.Meetings{Records: recordsSvc, Service: meetingSvc}, &vault.Recipes{Service: recipeSvc}, &vault.MealWeeks{Service: mealSvc}, &vault.Maintenance{Records: recordsSvc}, &vault.Profiles{Records: recordsSvc}}}
	vaultRunner := &vault.Runner{Engine: vaultEngine, Hold: func(ctx context.Context) (bool, error) { return backup.OutboundHeld(ctx, db) }, Logf: func(f string, a ...any) { fmt.Fprintf(errOut, f+"\n", a...) }}
	go vaultRunner.Run(ctx)
	go hookSvc.Run(ctx)
	go purgeLoop(ctx, groupSvc, &retention.Service{DB: db, Audit: auditSvc}, blobSvc, errOut)
	srv := &http.Server{
		Handler: api.Handler(api.Deps{
			Version:        version.Version,
			Checks:         checks(db, layout),
			Identity:       ids,
			Audit:          auditSvc,
			Groups:         groupSvc,
			Policy:         policySvc,
			Live:           live.Source{DB: db},
			Outbox:         outbox,
			Push:           pushSvc,
			Unread:         outbox,
			Changes:        recordsSvc,
			Home:           homeSvc,
			Tasks:          taskSvc,
			Profiles:       profileSvc,
			Maintenance:    maintSvc,
			Meetings:       meetingSvc,
			Dietary:        dietarySvc,
			Blobs:          blobSvc,
			Vault:          vaultEngine,
			Chores:         choreSvc,
			Rewards:        rewardSvc,
			Snoozes:        snoozeSvc,
			Timers:         timerSvc,
			Recipes:        recipeSvc,
			Meals:          mealSvc,
			Trips:          tripSvc,
			Progress:       progressSvc,
			Health:         healthSvc,
			Ledger:         ledgerSvc,
			HouseholdBills: householdBillsSvc,
			Export:         exportSvc,
			DayProfiles:    dayProfileSvc,
			Places:         placeSvc,
			Location:       locationSvc,
			PrivacyZones:   zoneSvc,
			Settings:       &settings.Service{DB: db, Cat: settingsCat},
			AwayShared: func(ctx context.Context, group string, members []string, at time.Time) map[string]string {
				st := &settings.Service{DB: db, Cat: settingsCat}
				return awaySvc.Shared(ctx, group, members, at, func(ctx context.Context, group, member string) bool {
					v, err := st.Get(ctx, "away.share", group, member)
					on, _ := v.Value.(bool)
					return err == nil && on
				})
			},
			Agents:             agentSvc,
			Webhooks:           hookSvc,
			AgentAuth:          agentSvc,
			MCP:                agentSvc,
			PlaceReminders:     fenceSvc,
			Journeys:           journeySvc,
			Chat:               chatSvc,
			Safety:             safetySvc,
			MapServices:        mapSvc,
			AppUpdates:         appUpdateSvc,
			Pantry:             pantrySvc,
			Stores:             storeSvc,
			MealHandoff:        mealSvc,
			Timelines:          timelineSvc,
			WakeClock:          wakeSvc,
			Displays:           displaySvc,
			Launcher:           launcherSvc,
			Routines:           routineSvc,
			Tools:              toolSvc,
			Calendar:           calendarSvc,
			Feed:               feedSvc,
			Kudos:              kudosSvc,
			Board:              boardSvc,
			Search:             searchSvc,
			SearchHistory:      searchHistory,
			Albums:             albumSvc,
			Immich:             immichAPI,
			Cameras:            cameraAPI,
			ScreenIdentity:     screenIDSvc,
			Polls:              pollSvc,
			RecoveryKit:        &recoverykit.Service{DB: db, Master: master, Backup: backupKey},
			CalDAV:             &caldav.Handler{Cal: calendarSvc, Auth: ids},
			BackupDestinations: destSvc,
			Console:            console,
			Web:                webui.Handler(),
			SetupPassword:      cfg.SetupPassword.Reveal(),
			Demo:               cfg.Demo,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	fmt.Fprintf(out, "listening on port %d\n", cfg.Port)

	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err := <-done:
		return fail(1, "%s", err)
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		fmt.Fprintf(errOut, "FamLogic did not stop cleanly: %s\n", err)
		return 1
	}
	if err := <-done; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return 1
	}
	fmt.Fprintln(out, "stopped")
	return 0
}

// probe asks the running server on this machine whether it is up. The image
// uses it as its container health check, because the image has no curl.
func probe(ctx context.Context, errOut io.Writer, getenv func(string) string) int {
	port := config.DefaultPort
	if cfg, err := config.Load(func(k string) string {
		if k == config.EnvDataDir || k == config.EnvKeyDir {
			return "unused"
		}
		return getenv(k)
	}); err == nil {
		port = cfg.Port
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/healthz", port), nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintf(errOut, "not healthy: %s\n", err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(errOut, "not healthy: status %d\n", resp.StatusCode)
		return 1
	}
	return 0
}

// checks are the readiness checks: the database answers and the vault folder
// is writable. Keys and jobs join with the slices that own them.
func checks(db *sql.DB, l datadir.Layout) []api.Check {
	return []api.Check{
		func(ctx context.Context) string {
			if err := db.PingContext(ctx); err != nil {
				return "the database is not answering"
			}
			return ""
		},
		func(ctx context.Context) string {
			f, err := os.CreateTemp(l.Vault, ".ready-*")
			if err != nil {
				return "the vault folder is not writable"
			}
			f.Close()
			os.Remove(f.Name())
			return ""
		},
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Stdout, os.Stderr, os.Args[1:], os.Getenv))
}

// purgeLoop removes groups whose deletion recovery period has passed (06A) and
// applies the retention settings (02N).
// It runs once at start and then hourly, and stops with the server.
func purgeLoop(ctx context.Context, g *groups.Service, r *retention.Service, b *blobs.Service, errOut io.Writer) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if _, err := g.PurgeExpired(ctx); err != nil && ctx.Err() == nil {
			fmt.Fprintf(errOut, "group purge: %s\n", err)
		}
		if _, err := r.Purge(ctx); err != nil && ctx.Err() == nil {
			fmt.Fprintf(errOut, "retention purge: %s\n", err)
		}
		if _, err := b.Sweep(ctx); err != nil && ctx.Err() == nil {
			fmt.Fprintf(errOut, "file sweep: %s\n", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// hookGate answers, at the moment a webhook would be sent, whether its credential is still live
// and its maker may still see the task, using the same checks as the routes.
type hookGate struct {
	a *agents.Service
	t *tasks.Service
}

func (g hookGate) Active(ctx context.Context, credentialID, area, action string) (bool, error) {
	d, err := g.a.AuthorizeByID(ctx, credentialID, area, action)
	return d.Allowed, err
}

func (g hookGate) Visible(ctx context.Context, accountID, groupID, recordID string) (bool, error) {
	_, err := g.t.Get(ctx, records.Actor{AccountID: accountID, GroupID: groupID}, recordID)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, tasks.ErrNotFound) || errors.Is(err, tasks.ErrNotAllowed) {
		return false, nil
	}
	return false, err
}

// binEvents lets maintenance put a repeating collection day on a calendar as the
// person asking, so neither package imports the other.
type binEvents struct{ c *calendar.Service }

func (b binEvents) MakeEvent(ctx context.Context, a records.Actor, calendarID, title, notes, start, zone, rule string, reminders []int, changeID string) (string, error) {
	ev, err := b.c.CreateEvent(ctx, a, calendar.EventInput{CalendarID: calendarID, Title: title, Notes: notes, Start: start, Zone: zone, Rule: rule, Reminders: reminders, ChangeID: changeID})
	return ev.ID, err
}

func (b binEvents) RemoveEvent(ctx context.Context, a records.Actor, eventID string) error {
	return b.c.DeleteEvent(ctx, a, eventID)
}

// tripLists lets a trip make packing checklists in Tasks as the person asking, so neither
// package imports the other.
type tripLists struct{ t *tasks.Service }

func (l tripLists) Template(ctx context.Context, a records.Actor, id string) (string, []string, error) {
	all, err := l.t.Templates(ctx, a)
	if err != nil {
		return "", nil, err
	}
	for _, t := range all {
		if t.ID == id {
			return t.Name, t.Items, nil
		}
	}
	return "", nil, trips.ErrNotFound
}

func (l tripLists) Create(ctx context.Context, a records.Actor, title string, items, assignees []string, changeID string) (string, error) {
	t, err := l.t.Create(ctx, a, tasks.CreateInput{Title: title, Items: items, Assignees: assignees, ChangeID: changeID})
	return t.ID, err
}

func (l tripLists) Title(ctx context.Context, a records.Actor, id string) (string, bool) {
	t, err := l.t.Get(ctx, a, id)
	return t.Title, err == nil
}

// tripEvents lets a trip put one all-day entry on a calendar as the person asking.
type tripEvents struct{ c *calendar.Service }

func (e tripEvents) Make(ctx context.Context, a records.Actor, calendarID, title, start, end, zone string, aud policy.Audience, changeID string) (string, error) {
	ev, err := e.c.CreateEvent(ctx, a, calendar.EventInput{CalendarID: calendarID, Title: title, Category: "trip", Start: start, End: end, Zone: zone, Audience: &aud, ChangeID: changeID})
	return ev.ID, err
}

func (e tripEvents) Remove(ctx context.Context, a records.Actor, eventID string) error {
	return e.c.DeleteEvent(ctx, a, eventID)
}

// birthdayDates adapts the profiles service to the calendar's Birthdays layer,
// so neither package imports the other.
type birthdayDates struct{ p *profiles.Service }

func (b birthdayDates) SignificantDates(ctx context.Context, groupID, viewer string) ([]calendar.SignificantDate, error) {
	ds, err := b.p.SignificantDates(ctx, groupID, viewer)
	if err != nil {
		return nil, err
	}
	out := make([]calendar.SignificantDate, 0, len(ds))
	for _, d := range ds {
		out = append(out, calendar.SignificantDate{Key: d.Key, Title: d.Title, Kind: d.Kind, Month: d.Month, Day: d.Day, Year: d.Year, SubjectRef: d.SubjectRef})
	}
	return out, nil
}

// kudosStars lets a kudos credit and correct stars through the rewards service's own manual
// adjustment, so the right to adjust, the audit entry and the never-edit-history rule stay with rewards.
type kudosStars struct{ r *rewards.Service }

func (k kudosStars) Award(ctx context.Context, a records.Actor, member string, amount int, reason, changeID string) (string, error) {
	e, err := k.r.Adjust(ctx, a, member, amount, reason, changeID)
	return e.ID, err
}

func (k kudosStars) Reverse(ctx context.Context, a records.Actor, entryID, reason string) (string, error) {
	e, err := k.r.Reverse(ctx, a, entryID, reason)
	return e.ID, err
}

// kudosFeed puts a public kudos in the Family Feed as its giver.
type kudosFeed struct{ f *feed.Service }

func (k kudosFeed) CanPost(ctx context.Context, a records.Actor) (bool, error) {
	return k.f.CanPost(ctx, a)
}

func (k kudosFeed) Post(ctx context.Context, a records.Actor, text, changeID string) (string, error) {
	p, err := k.f.CreatePost(ctx, a, feed.PostInput{Text: text, ChangeID: changeID})
	return p.ID, err
}

// meetingStars lets a meeting give stars through the rewards service's own manual
// adjustment, so the right to give stars and the audit entry stay with rewards.
type meetingStars struct{ r *rewards.Service }

func (m meetingStars) Award(ctx context.Context, a records.Actor, member string, amount int, reason, changeID string) (string, error) {
	e, err := m.r.Adjust(ctx, a, member, amount, reason, changeID)
	return e.ID, err
}

// calendarDays shows days with a kind set on the calendar, for the people the viewer may read.
type calendarDays struct{ d *dayprofiles.Service }

func (c calendarDays) DaysShown(ctx context.Context, a calendar.Actor, from, to time.Time) ([]calendar.DayShown, error) {
	list, err := c.d.ShownKinds(ctx, a, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]calendar.DayShown, 0, len(list))
	for _, x := range list {
		out = append(out, calendar.DayShown{Date: x.Date, Title: x.Person + ": " + x.Kind, SubjectRef: x.Subject})
	}
	return out, nil
}

// zoneInside tells the Safety service whether a reading falls in any of a person's private zones, whatever the
// zone's mode: an SOS or a journey never shares a position from inside one.
type zoneInside struct{ z *privacyzones.Service }

func (a zoneInside) Inside(ctx context.Context, group, member string, lat, lng float64) (bool, error) {
	r, err := a.z.Restrict(ctx, group, member, lat, lng)
	return r.Mode != "", err
}

// exportPrefs gives Export My Data the person's own choices and saved Homes.
type exportPrefs struct {
	Settings *settings.Service
	Homes    *homelayout.Service
}

func (e exportPrefs) Mine(ctx context.Context, groupID, membershipID string) ([]settings.Entry, error) {
	return e.Settings.Mine(ctx, groupID, membershipID)
}

func (e exportPrefs) Saved(ctx context.Context, membershipID string) ([]homelayout.Saved, error) {
	return e.Homes.Saved(ctx, membershipID)
}
