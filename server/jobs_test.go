package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

func jobNamed(t *testing.T, s *Server, name string) Job {
	t.Helper()
	for _, j := range s.jobs() {
		if j.Name == name {
			return j
		}
	}
	t.Fatalf("no job called %q", name)
	return Job{}
}

// Every job says what it is, whose, and how often.
func TestEveryJobHasAnOwner(t *testing.T) {
	e := newChatFamily(t).e
	e.app.cfg.SilenceAfter, e.app.cfg.BackupDays = time.Hour, 7
	e.app.vault = &Vault{dir: t.TempDir()}
	whose := map[string]string{"chore reminders": "chores", "chores' cutoffs": "chores", "to-dos' end times": "todos", "checklists that reset": "todos", "routines' ends": "routines",
		"check-in windows and arrivals": "thereabouts", "quiet phones": "thereabouts", "chat summaries": "chat", "outside calendars": "calendar",
		"weather alerts": "weatheralerts", "the day's wrap-up": "", "morning summaries": "", "snoozed alerts": "", "daily backup": "", "the vault's notes": ""}
	seen := map[string]bool{}
	for _, j := range e.app.jobs() {
		if j.Name == "" || seen[j.Name] || j.Every < time.Second || j.Run == nil {
			t.Errorf("%+v", j)
		}
		seen[j.Name] = true
		want, listed := whose[j.Name]
		if _, known := moduleCatalogByID(j.Module); !listed || j.Module != want || known == (want == "") {
			t.Errorf("%s belongs to %q", j.Name, j.Module)
		}
	}
	starts := []string{}
	for _, j := range e.app.jobs() {
		if j.Start {
			starts = append(starts, j.Name)
		}
	}
	if got, want := strings.Join(starts, ", "), "chores' cutoffs, to-dos' end times, checklists that reset, outside calendars, morning summaries, snoozed alerts, daily backup, the vault's notes"; got != want {
		t.Errorf("as the server starts: %s, want %s", got, want)
	}
	if len(seen) != len(whose) {
		t.Errorf("%d jobs: %v", len(seen), seen)
	}
	// Switched off by the server's own settings.
	e.app.cfg.SilenceAfter, e.app.cfg.BackupDays, e.app.vault = 0, 0, nil
	if n := len(e.app.jobs()); n != 12 {
		t.Errorf("%d jobs with quiet phones, backups and the vault off", n)
	}
}

// A timer of its own would run whether or not its module is on: use a Job.
func TestNothingElseKeepsTime(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	timer := regexp.MustCompile(`time\.(NewTicker|Tick)\(`)
	for _, f := range files {
		if n := f.Name(); strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") && n != "jobs.go" {
			b, _ := os.ReadFile(n)
			if timer.Match(b) {
				t.Errorf("%s keeps a timer: make it a Job (jobs.go)", n)
			}
		}
	}
}

// A job runs while its module is on, does only its Off part while it's off, and has nothing to
// catch up on afterwards.
func TestAJobFollowsItsModule(t *testing.T) {
	f := newChatFamily(t)
	s := f.e.app
	said := []string{}
	j := Job{Module: "meals", Run: func(_ context.Context, now time.Time) { said = append(said, "run") },
		Off: func(time.Time) { said = append(said, "off") }}
	plain := Job{Module: "meals", Run: func(context.Context, time.Time) { said = append(said, "plain") }}
	core := Job{Run: func(context.Context, time.Time) { said = append(said, "core") }}
	go3 := func() {
		for _, j := range []Job{j, plain, core} {
			s.turn(context.Background(), j, time.Now())
		}
	}
	allModulesOn(t, f.e)
	go3()
	allModulesOn(t, f.e, "meals")
	go3()
	go3()
	allModulesOn(t, f.e)
	go3()
	if got, want := fmt.Sprint(said), "[run plain core off core off core run plain core]"; got != want {
		t.Fatalf("%s, want %s", got, want)
	}
}

// The clock itself: at the start only if asked, then again and again, until the server stops.
func TestJobsKeepTime(t *testing.T) {
	s := newChatFamily(t).e.app
	ctx, stop := context.WithCancel(context.Background())
	ran := make(chan string, 100)
	done := make(chan bool)
	for _, j := range []Job{
		{Name: "now", Every: time.Hour, Start: true}, {Name: "later", Every: time.Hour}, {Name: "often", Every: 5 * time.Millisecond},
	} {
		j.Run = func(context.Context, time.Time) {
			select {
			case ran <- j.Name:
			default:
			}
		}
		go func() { s.keep(ctx, j); done <- true }()
	}
	got := map[string]int{}
	late := time.After(5 * time.Second)
	for got["now"] == 0 || got["often"] < 3 {
		select {
		case n := <-ran:
			got[n]++
		case <-late:
			t.Fatalf("only %v", got)
		}
	}
	stop()
	for range 3 {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("a job carried on after the server stopped")
		}
	}
	for len(ran) > 0 {
		got[<-ran]++
	}
	if got["now"] != 1 || got["later"] != 0 {
		t.Fatalf("%v", got)
	}
}

// What a job lets go of while its module is off.
func TestJobsLetGoWhileOff(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	s := e.app
	ctx := context.Background()
	allModulesOn(t, e)
	// Messages held for a summary aren't sent days later.
	for i := range 6 {
		e.status("POST", "/api/chat/family/messages", f.kid, map[string]any{"text": fmt.Sprint("hello ", i)})
	}
	later := time.Now().Add(burstCoolDown + time.Minute)
	chat := jobNamed(t, s, "chat summaries")
	allModulesOn(t, e, "chat")
	s.turn(ctx, chat, later)
	allModulesOn(t, e)
	s.turn(ctx, chat, later)
	evs, _ := s.store.EventsFor(f.dadID, 0)
	for _, ev := range evs {
		if strings.Contains(ev.Note, "more message") {
			t.Errorf("an old summary was sent: %+v", ev)
		}
	}
	// Routines that were on are forgotten.
	s.store.SetRoutinesOn(map[string]map[string]time.Time{f.kidID: {"gone": time.Now()}})
	routines := jobNamed(t, s, "routines' ends")
	allModulesOn(t, e, "tasks", "todos", "chores", "routines")
	s.turn(ctx, routines, time.Now())
	if on := s.store.RoutinesOn(); len(on) != 0 {
		t.Errorf("still on: %v", on)
	}
	// Places someone has been still go when their time is up.
	allModulesOn(t, e, "thereabouts")
	s.store.mu.Lock()
	s.store.d.Trails[f.dadID] = []TrailPoint{{Time: time.Now().AddDate(-5, 0, 0).UnixMilli()}}
	s.store.mu.Unlock()
	s.turn(ctx, jobNamed(t, s, "check-in windows and arrivals"), time.Now())
	s.store.mu.RLock()
	defer s.store.mu.RUnlock()
	if n := len(s.store.d.Trails[f.dadID]); n != 0 {
		t.Errorf("%d old points kept", n)
	}
}
