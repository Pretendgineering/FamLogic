package jobs

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "j.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	return db
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) set(s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	c.t = t
}
func (c *clock) add(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

type recorder struct {
	mu   sync.Mutex
	keys []string
}

func (r *recorder) handler(ctx context.Context, run Run) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keys = append(r.keys, run.OccurrenceKey)
	return nil
}

func (r *recorder) got() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.keys...)
}

func newEngine(db *sql.DB, c *clock, owner string) *Engine {
	return &Engine{DB: db, Now: c.now, Owner: owner}
}

func statuses(t *testing.T, e *Engine, key string) map[string]string {
	t.Helper()
	runs, err := e.Runs(context.Background(), key)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, r := range runs {
		m[r.OccurrenceKey] = r.Status
	}
	return m
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRunsEachOccurrenceOnceAndNeverBackfills(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	c.set("2026-09-10T12:00:00Z")
	e := newEngine(openDB(t), c, "a")
	rec := &recorder{}
	e.Register("test.note", rec.handler)
	// Starts a month ago, but the source only exists from now.
	if err := e.Put(ctx, Source{Key: "cedar:chore:dishes", GroupID: "cedar", Kind: "test.note", Start: "2026-08-10T18:00:00", Zone: "UTC", Rule: "FREQ=DAILY"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ { // four ticks an hour apart on the first day
		c.add(time.Hour)
		if _, err := e.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if got := rec.got(); len(got) != 0 {
		t.Fatalf("ran before 18:00 or backfilled: %v", got)
	}
	for i := 0; i < 50; i++ {
		c.add(time.Hour)
		if _, err := e.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Tick(ctx); err != nil { // a second tick in the same minute changes nothing
			t.Fatal(err)
		}
	}
	if want := []string{"2026-09-10T18:00:00", "2026-09-11T18:00:00", "2026-09-12T18:00:00"}; !eq(rec.got(), want) {
		t.Fatalf("got %v want %v", rec.got(), want)
	}
}

func TestTwoEnginesShareTheWorkWithoutDoubleRuns(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	c.set("2026-09-10T00:00:00Z")
	db := openDB(t)
	a, b := newEngine(db, c, "a"), newEngine(db, c, "b")
	var n atomic.Int32
	h := func(context.Context, Run) error { n.Add(1); return nil }
	a.Register("k", h)
	b.Register("k", h)
	for i := 0; i < 20; i++ {
		if err := a.Put(ctx, Source{Key: "s" + string(rune('a'+i)), Kind: "k", Start: "2026-09-10T01:00:00", Zone: "UTC", Rule: "FREQ=DAILY"}); err != nil {
			t.Fatal(err)
		}
	}
	c.set("2026-09-10T01:30:00Z")
	var wg sync.WaitGroup
	for _, e := range []*Engine{a, b, a, b} {
		wg.Add(1)
		go func(e *Engine) {
			defer wg.Done()
			for i := 0; i < 5; i++ {
				if _, err := e.Tick(ctx); err != nil {
					t.Error(err)
				}
			}
		}(e)
	}
	wg.Wait()
	if n.Load() != 20 {
		t.Fatalf("expected 20 runs, got %d", n.Load())
	}
}

func TestCatchUpPolicies(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		policy  Policy
		wantRun []string
	}{
		{RunOnce, []string{"2026-09-13T08:00:00"}},
		{Skip, nil},
		{RunAll, []string{"2026-09-11T08:00:00", "2026-09-12T08:00:00", "2026-09-13T08:00:00"}},
	} {
		t.Run(string(tc.policy), func(t *testing.T) {
			c := &clock{}
			c.set("2026-09-10T09:00:00Z")
			e := newEngine(openDB(t), c, "a")
			rec := &recorder{}
			e.Register("k", rec.handler)
			if err := e.Put(ctx, Source{Key: "s", Kind: "k", Start: "2026-09-01T08:00:00", Zone: "UTC", Rule: "FREQ=DAILY", CatchUp: tc.policy}); err != nil {
				t.Fatal(err)
			}
			// The server is down for three days, then comes back an hour after the last one was due.
			c.set("2026-09-13T09:00:00Z")
			res, err := e.Tick(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !eq(rec.got(), tc.wantRun) {
				t.Fatalf("ran %v want %v", rec.got(), tc.wantRun)
			}
			st := statuses(t, e, "s")
			if len(st) != 3 {
				t.Fatalf("every missed occurrence must be recorded, got %v", st)
			}
			for k, v := range st {
				ran := false
				for _, w := range tc.wantRun {
					ran = ran || w == k
				}
				if ran && v != StatusDone || !ran && v != StatusSkipped {
					t.Errorf("%s is %s", k, v)
				}
			}
			if res.Ran != len(tc.wantRun) || res.Skipped != 3-len(tc.wantRun) {
				t.Errorf("result %+v", res)
			}
			// Later ticks add nothing.
			c.add(time.Hour)
			if _, err := e.Tick(ctx); err != nil || len(rec.got()) != len(tc.wantRun) {
				t.Fatalf("extra runs: %v %v", err, rec.got())
			}
		})
	}
}

func TestSkipPolicyRunsAnOccurrenceWithinGrace(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	c.set("2026-09-10T07:00:00Z")
	e := newEngine(openDB(t), c, "a")
	rec := &recorder{}
	e.Register("k", rec.handler)
	if err := e.Put(ctx, Source{Key: "s", Kind: "k", Start: "2026-09-01T08:00:00", Zone: "UTC", Rule: "FREQ=DAILY", CatchUp: Skip, Grace: 10 * time.Minute}); err != nil {
		t.Fatal(err)
	}
	c.set("2026-09-10T08:04:00Z") // four minutes late: still on time
	if _, err := e.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if want := []string{"2026-09-10T08:00:00"}; !eq(rec.got(), want) {
		t.Fatalf("got %v", rec.got())
	}
}

func TestPausedSourceCatchesUpByItsPolicyOnResume(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	c.set("2026-09-10T07:00:00Z")
	e := newEngine(openDB(t), c, "a")
	rec := &recorder{}
	e.Register("k", rec.handler)
	_ = e.Put(ctx, Source{Key: "s", Kind: "k", Start: "2026-09-01T08:00:00", Zone: "UTC", Rule: "FREQ=DAILY", CatchUp: RunOnce})
	_ = e.SetEnabled(ctx, "s", false)
	c.set("2026-09-14T09:00:00Z")
	if _, err := e.Tick(ctx); err != nil || len(rec.got()) != 0 {
		t.Fatalf("paused source ran: %v %v", err, rec.got())
	}
	_ = e.SetEnabled(ctx, "s", true)
	if _, err := e.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if want := []string{"2026-09-14T08:00:00"}; !eq(rec.got(), want) {
		t.Fatalf("got %v", rec.got())
	}
}

func TestFailureRetriesWithBackoffThenStops(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	c.set("2026-09-10T07:00:00Z")
	e := newEngine(openDB(t), c, "a")
	e.MaxAttempts = 3
	var calls int
	e.Register("k", func(context.Context, Run) error { calls++; return errors.New("boom") })
	_ = e.Put(ctx, Source{Key: "s", Kind: "k", Start: "2026-09-10T08:00:00", Zone: "UTC"})
	c.set("2026-09-10T08:00:30Z")
	r, _ := e.Tick(ctx)
	if r.Retried != 1 || calls != 1 {
		t.Fatalf("first: %+v calls %d", r, calls)
	}
	c.add(30 * time.Second) // backoff is a minute, so nothing yet
	if r, _ = e.Tick(ctx); calls != 1 {
		t.Fatalf("retried too early: %+v", r)
	}
	c.add(time.Minute)
	if r, _ = e.Tick(ctx); r.Retried != 1 || calls != 2 {
		t.Fatalf("second: %+v calls %d", r, calls)
	}
	c.add(3 * time.Minute)
	if r, _ = e.Tick(ctx); r.Failed != 1 || calls != 3 {
		t.Fatalf("third: %+v calls %d", r, calls)
	}
	c.add(time.Hour)
	_, _ = e.Tick(ctx)
	if calls != 3 {
		t.Fatalf("a failed run ran again")
	}
	runs, _ := e.Runs(ctx, "s")
	if len(runs) != 1 || runs[0].Status != StatusFailed || runs[0].Attempts != 3 || runs[0].Error != "boom" {
		t.Fatalf("%+v", runs)
	}
}

func TestPanicIsAFailureNotACrash(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	c.set("2026-09-10T07:00:00Z")
	e := newEngine(openDB(t), c, "a")
	e.Register("k", func(context.Context, Run) error { panic("oops") })
	_ = e.Put(ctx, Source{Key: "s", Kind: "k", Start: "2026-09-10T08:00:00", Zone: "UTC"})
	c.set("2026-09-10T08:00:30Z")
	if r, err := e.Tick(ctx); err != nil || r.Retried != 1 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestExpiredLeaseIsTakenOverAndRecordedOnce(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	c.set("2026-09-10T07:00:00Z")
	db := openDB(t)
	a, b := newEngine(db, c, "a"), newEngine(db, c, "b")
	a.Lease, b.Lease = time.Minute, time.Minute
	var bRan, aRan int
	b.Register("k", func(context.Context, Run) error { bRan++; return nil })
	// Engine a stalls inside the handler past its lease; b takes the run over and finishes it.
	a.Register("k", func(ctx context.Context, r Run) error {
		aRan++
		c.add(2 * time.Minute)
		if _, err := b.Tick(ctx); err != nil {
			t.Error(err)
		}
		return nil
	})
	_ = a.Put(ctx, Source{Key: "s", Kind: "k", Start: "2026-09-10T08:00:00", Zone: "UTC"})
	c.set("2026-09-10T08:00:30Z")
	r, err := a.Tick(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if aRan != 1 || bRan != 1 {
		t.Fatalf("a ran %d, b ran %d", aRan, bRan)
	}
	if r.Ran != 0 {
		t.Fatalf("the stalled engine must not record a run it no longer holds: %+v", r)
	}
	runs, _ := a.Runs(ctx, "s")
	if len(runs) != 1 || runs[0].Status != StatusDone || runs[0].Attempts != 2 {
		t.Fatalf("%+v", runs)
	}
}

func TestRestartInTheMiddleDoesNotRepeat(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	c.set("2026-09-10T07:00:00Z")
	db := openDB(t)
	rec := &recorder{}
	first := newEngine(db, c, "first")
	first.Register("k", rec.handler)
	_ = first.Put(ctx, Source{Key: "s", Kind: "k", Start: "2026-09-10T08:00:00", Zone: "UTC", Rule: "FREQ=DAILY"})
	c.set("2026-09-10T08:00:05Z")
	_, _ = first.Tick(ctx)
	second := newEngine(db, c, "second") // the server restarted
	second.Register("k", rec.handler)
	c.set("2026-09-10T08:10:00Z")
	_, _ = second.Tick(ctx)
	if want := []string{"2026-09-10T08:00:00"}; !eq(rec.got(), want) {
		t.Fatalf("got %v", rec.got())
	}
}

func TestHoldPausesEverything(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	c.set("2026-09-10T07:00:00Z")
	e := newEngine(openDB(t), c, "a")
	held := true
	e.Hold = func(context.Context) (bool, error) { return held, nil }
	rec := &recorder{}
	e.Register("k", rec.handler)
	_ = e.Put(ctx, Source{Key: "s", Kind: "k", Start: "2026-09-10T08:00:00", Zone: "UTC"})
	c.set("2026-09-10T08:30:00Z")
	_, _ = e.Tick(ctx)
	if len(rec.got()) != 0 {
		t.Fatal("ran while held")
	}
	held = false
	_, _ = e.Tick(ctx)
	if len(rec.got()) != 1 {
		t.Fatalf("got %v", rec.got())
	}
}

func TestPutValidatesAndDeleteRemovesHistory(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	c.set("2026-09-10T07:00:00Z")
	e := newEngine(openDB(t), c, "a")
	for name, s := range map[string]Source{
		"no key":      {Kind: "k", Start: "2026-09-10T08:00:00", Zone: "UTC"},
		"bad zone":    {Key: "s", Kind: "k", Start: "2026-09-10T08:00:00", Zone: "Mars/Base"},
		"bad rule":    {Key: "s", Kind: "k", Start: "2026-09-10T08:00:00", Zone: "UTC", Rule: "FREQ=HOURLY"},
		"bad start":   {Key: "s", Kind: "k", Start: "tomorrow", Zone: "UTC"},
		"bad policy":  {Key: "s", Kind: "k", Start: "2026-09-10T08:00:00", Zone: "UTC", CatchUp: "maybe"},
		"bad payload": {Key: "s", Kind: "k", Start: "2026-09-10T08:00:00", Zone: "UTC", Payload: []byte("{")},
	} {
		if err := e.Put(ctx, s); !errors.Is(err, ErrBad) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	rec := &recorder{}
	e.Register("k", rec.handler)
	_ = e.Put(ctx, Source{Key: "s", Kind: "k", Start: "2026-09-10T08:00:00", Zone: "UTC"})
	c.set("2026-09-10T08:01:00Z")
	_, _ = e.Tick(ctx)
	if err := e.Delete(ctx, "s"); err != nil {
		t.Fatal(err)
	}
	if runs, _ := e.Runs(ctx, "s"); len(runs) != 0 {
		t.Fatalf("history left: %v", runs)
	}
}

func TestHandlerGetsGroupKindAndPayload(t *testing.T) {
	ctx := context.Background()
	c := &clock{}
	c.set("2026-09-10T07:00:00Z")
	e := newEngine(openDB(t), c, "a")
	var got Run
	e.Register("chore.rotate", func(_ context.Context, r Run) error { got = r; return nil })
	_ = e.Put(ctx, Source{Key: "lake:chore:1", GroupID: "lake", Kind: "chore.rotate", Start: "2026-09-10T08:00:00", Zone: "UTC", Payload: []byte(`{"chore":"1"}`)})
	c.set("2026-09-10T08:01:00Z")
	_, _ = e.Tick(ctx)
	if got.GroupID != "lake" || got.Kind != "chore.rotate" || string(got.Payload) != `{"chore":"1"}` || got.Key() != "lake:chore:1|2026-09-10T08:00:00" {
		t.Fatalf("%+v", got)
	}
}
