package jobs

import (
	"context"
	"sync"
	"testing"
	"time"
)

// ledger stands in for anything a run awards or sounds (points, an alarm, a
// completion). It dedupes on Run.Key like a real handler must, and counts how
// often it was asked, so the test can tell a repeat call from a repeat effect.
type ledger struct {
	mu      sync.Mutex
	effects map[string]int
	calls   int
}

func (l *ledger) handler(_ context.Context, r Run) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.effects == nil {
		l.effects = map[string]int{}
	}
	l.calls++
	l.effects[r.Key()] = 1 // applying it again changes nothing
	return nil
}

// walk ticks every step from start to end. A new engine is created every
// restartEvery ticks (0 for never), as if the server restarted.
func walk(t *testing.T, c *clock, mk func() *Engine, from, to string, step time.Duration, restartEvery int) {
	t.Helper()
	ctx := context.Background()
	c.set(from)
	end, _ := time.Parse(time.RFC3339, to)
	e := mk()
	for i := 0; c.now().Before(end); i++ {
		if restartEvery > 0 && i%restartEvery == 0 {
			e = mk()
		}
		if _, err := e.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		c.add(step)
	}
}

func TestTIME01DaylightChangesRunExactlyOnce(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name, zone, start, from, to string
		days                        int
	}{
		{"spring forward, New York, time in the gap", "America/New_York", "2026-03-06T02:30:00", "2026-03-05T12:00:00Z", "2026-03-11T12:00:00Z", 5},
		{"fall back, New York, time repeated", "America/New_York", "2026-10-30T01:30:00", "2026-10-29T12:00:00Z", "2026-11-04T12:00:00Z", 5},
		{"spring forward, Berlin, the hour after the gap", "Europe/Berlin", "2026-03-27T03:00:00", "2026-03-26T12:00:00Z", "2026-03-31T12:00:00Z", 4},
		{"fall back, Sydney", "Australia/Sydney", "2026-04-03T02:30:00", "2026-04-02T12:00:00Z", "2026-04-08T12:00:00Z", 5},
		{"half-hour change, Lord Howe", "Australia/Lord_Howe", "2026-04-03T01:45:00", "2026-04-02T12:00:00Z", "2026-04-08T12:00:00Z", 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &clock{}
			db := openDB(t)
			led := &ledger{}
			mk := func() *Engine {
				e := &Engine{DB: db, Now: c.now}
				e.Register("k", led.handler)
				return e
			}
			c.set(tc.from)
			if err := mk().Put(ctx, Source{Key: "s", Kind: "k", Start: tc.start, Zone: tc.zone, Rule: "FREQ=DAILY"}); err != nil {
				t.Fatal(err)
			}
			// Tick every 40 minutes, and restart the server every 10 ticks: a restart or a
			// tick that straddles the change must never repeat or lose a day.
			walk(t, c, mk, tc.from, tc.to, 40*time.Minute, 10)
			if len(led.effects) < tc.days-1 {
				t.Fatalf("only %d runs: %v", len(led.effects), led.effects)
			}
			for k, n := range led.effects {
				if n != 1 {
					t.Errorf("%s took effect %d times", k, n)
				}
			}
			if led.calls != len(led.effects) {
				t.Errorf("%d handler calls for %d runs", led.calls, len(led.effects))
			}
		})
	}
}

// A device that reconnects in the middle of a block, or a server that was down
// through the change, still gets exactly one run for it.
func TestTIME01ReconnectAfterTheChange(t *testing.T) {
	ctx := context.Background()
	for _, policy := range []Policy{RunOnce, RunAll} {
		c := &clock{}
		db := openDB(t)
		led := &ledger{}
		e := &Engine{DB: db, Now: c.now}
		e.Register("k", led.handler)
		c.set("2026-03-07T12:00:00Z")
		_ = e.Put(ctx, Source{Key: "s", Kind: "k", Start: "2026-03-01T02:30:00", Zone: "America/New_York", Rule: "FREQ=DAILY", CatchUp: policy})
		// Offline from before the gap until after the shifted run time.
		c.set("2026-03-08T07:40:00Z") // 03:40 EDT, ten minutes after the shifted 03:30
		for i := 0; i < 3; i++ {
			if _, err := e.Tick(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if len(led.effects) != 1 {
			t.Fatalf("%s: got %v", policy, led.effects)
		}
		for k, n := range led.effects {
			if k != "s|2026-03-08T02:30:00" || n != 1 {
				t.Errorf("%s: %s x%d", policy, k, n)
			}
		}
	}
}

func TestTIME01LeapDayAndMonthEnds(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	db := openDB(t)
	led := &ledger{}
	e := &Engine{DB: db, Now: c.now}
	e.Register("k", led.handler)
	c.set("2028-01-01T00:00:00Z")
	_ = e.Put(ctx, Source{Key: "bday", Kind: "k", Start: "2024-02-29", Zone: "Pacific/Auckland", Rule: "FREQ=YEARLY"})
	_ = e.Put(ctx, Source{Key: "bills", Kind: "k", Start: "2027-01-31T09:00:00", Zone: "Europe/London", Rule: "FREQ=MONTHLY;BYMONTHDAY=-1"})
	for ; c.now().Before(time.Date(2028, 5, 1, 0, 0, 0, 0, time.UTC)); c.add(4 * time.Hour) {
		if _, err := e.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]bool{
		"bday|2028-02-29":           true,
		"bills|2028-01-31T09:00:00": true,
		"bills|2028-02-29T09:00:00": true, // leap February ends on the 29th
		"bills|2028-03-31T09:00:00": true,
		"bills|2028-04-30T09:00:00": true,
	}
	for k, n := range led.effects {
		if !want[k] || n != 1 {
			t.Errorf("unexpected or repeated: %s x%d", k, n)
		}
		delete(want, k)
	}
	for k := range want {
		t.Errorf("missing %s", k)
	}
}

// Redelivery after a crash may call a handler twice; the effect must still
// happen once. This is the property the chores slice relies on for points.
func TestTIME01CrashedHandlerIsRedeliveredButEffectsDedupe(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	db := openDB(t)
	led := &ledger{}
	crashed := false
	first := &Engine{DB: db, Now: c.now, Owner: "first", Lease: time.Minute}
	first.Register("k", func(ctx context.Context, r Run) error {
		_ = led.handler(ctx, r) // the effect lands...
		if !crashed {
			crashed = true
			panic("power cut before the run was recorded") // ...then the server dies
		}
		return nil
	})
	c.set("2026-09-10T07:00:00Z")
	_ = first.Put(ctx, Source{Key: "s", Kind: "k", Start: "2026-09-10T08:00:00", Zone: "UTC"})
	c.set("2026-09-10T08:00:10Z")
	_, _ = first.Tick(ctx) // the panic is recorded as a failed attempt, retry in a minute
	c.add(2 * time.Minute)
	_, _ = first.Tick(ctx)
	if led.calls != 2 || len(led.effects) != 1 {
		t.Fatalf("expected two deliveries and one effect, got %d calls and %v", led.calls, led.effects)
	}
	runs, _ := first.Runs(ctx, "s")
	if len(runs) != 1 || runs[0].Status != StatusDone || runs[0].Attempts != 2 {
		t.Fatalf("%+v", runs)
	}
}
