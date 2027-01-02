package main

import (
	"context"
	"time"
)

// What the server does by itself now and then. Every such job is in the list below, with the
// module it belongs to, and runs only while that module is on: the scheduler looks each time, so
// a job's own code doesn't have to. Nothing missed while a module is off is caught up on later.
// Nothing else in the server keeps a timer going (TestNothingElseKeepsTime).

// Job is one thing done again and again.
type Job struct {
	Name   string // for people reading the list, and tests
	Module string // "" for the server's own work, whatever is on
	Every  time.Duration
	Start  bool // also as the server starts, not only after the first wait
	Run    func(ctx context.Context, now time.Time)
	// Off is done instead of Run while the module is off, for a job that must let go of
	// something rather than only stop.
	Off func(now time.Time)
}

// jobs lists them all, each made beside the code it runs. Call it once: a job may remember what
// it did last time.
func (s *Server) jobs() []Job {
	list := []Job{
		s.choreReminderJob(),
		s.choreEndsJob(),
		s.todoEndsJob(),
		s.listResetJob(),
		s.routineEndsJob(),
		s.arrivalsJob(),
		s.chatSummaryJob(),
		s.calendarFeedsJob(),
		s.weatherJob(),
		s.wrapUpJob(),
		s.morningJob(),
		s.snoozeJob(),
	}
	if s.cfg.SilenceAfter > 0 {
		list = append(list, s.silenceJob())
	}
	if s.cfg.BackupDays > 0 {
		list = append(list, s.backupJob())
	}
	if s.vault != nil {
		list = append(list, s.vaultJob())
	}
	return list
}

// startJobs runs every job on its own clock until ctx ends, so a slow one doesn't hold up the rest.
func (s *Server) startJobs(ctx context.Context) {
	s.store.startContactGrace()
	for _, j := range s.jobs() {
		go s.keep(ctx, j)
	}
}

func (s *Server) keep(ctx context.Context, j Job) {
	t := time.NewTicker(j.Every)
	defer t.Stop()
	if j.Start {
		s.turn(ctx, j, time.Now())
	}
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.turn(ctx, j, now)
		}
	}
}

// turn is one go of a job: its work, or what it does instead while its module is off.
func (s *Server) turn(ctx context.Context, j Job, now time.Time) {
	switch {
	case j.Module == "" || s.store.ModuleOn(j.Module):
		j.Run(ctx, now)
	case j.Off != nil:
		j.Off(now)
	}
}
