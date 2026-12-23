package journeys

import (
	"context"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
)

// Job names for the expiry sweep.
const (
	JobKind = "journeys.expire"
	JobKey  = "journeys:expire"
)

// Register adds the handler that ends journeys whose time ran out, so recipients are told even when
// nobody opens the app. Call it before the engine's loop starts.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(JobKind, func(ctx context.Context, r jobs.Run) error { return s.Sweep(ctx) })
}

// EnsureSource keeps the sweep running every five minutes. Missed runs collapse into one.
func (s *Service) EnsureSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: JobKey, Kind: JobKind, Start: "2026-01-01T00:00:00", Zone: "UTC",
		Rule: "FREQ=DAILY;BYHOUR=0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23;BYMINUTE=0,5,10,15,20,25,30,35,40,45,50,55", CatchUp: jobs.RunOnce, Grace: time.Hour})
}
