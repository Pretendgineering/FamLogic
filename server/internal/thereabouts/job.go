package thereabouts

import (
	"context"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/jobs"
)

// Job names for the history purge.
const (
	PurgeKind = "location.purge"
	PurgeKey  = "location:purge"
)

// Register adds the handler that applies every person's history retention (06G), so old points go
// even for someone who has stopped sharing. Call it before the engine's loop starts.
func (s *Service) Register(e *jobs.Engine) {
	e.Register(PurgeKind, func(ctx context.Context, r jobs.Run) error { return s.Purge(ctx) })
}

// EnsureSource keeps the purge running once a day at 03:30 UTC. Missed runs collapse into one.
func (s *Service) EnsureSource(ctx context.Context, e *jobs.Engine) error {
	return e.Put(ctx, jobs.Source{Key: PurgeKey, Kind: PurgeKind, Start: "2026-01-01T03:30:00", Zone: "UTC", Rule: "FREQ=DAILY", CatchUp: jobs.RunOnce, Grace: 6 * time.Hour})
}
