package jobs

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Policy says what happens to occurrences that came due while the server was
// down or the source was paused (spec 12.7).
type Policy string

const (
	// RunOnce runs only the latest missed occurrence.
	RunOnce Policy = "run_once"
	// Skip runs nothing that is older than the grace period.
	Skip Policy = "skip"
	// RunAll runs every missed occurrence, in order.
	RunAll Policy = "run_all"
)

// Run statuses.
const (
	StatusPending = "pending"
	StatusRunning = "running"
	StatusDone    = "done"
	StatusSkipped = "skipped"
	StatusFailed  = "failed"
)

// ErrBad is returned for a source that cannot be accepted.
var ErrBad = errors.New("jobs: invalid source")

// Source is one recurring schedule owned by a module. Start, Rule, ExDates
// and RDates are written as in a calendar: Start is a wall-clock time
// ("2026-03-08T02:30:00") or a date, in Zone.
type Source struct {
	Key      string
	GroupID  string // empty for a system job
	Kind     string // names the handler
	Start    string
	Zone     string
	Rule     string // empty: a single occurrence at Start
	ExDates  []string
	RDates   []string
	CatchUp  Policy
	Grace    time.Duration // how late an occurrence may run before it counts as missed
	Disabled bool
	Payload  json.RawMessage // module data handed to the handler
}

// Run is one occurrence handed to a handler. A handler may be called again for
// the same run if the server stopped before it was settled, so whatever it
// changes must be keyed by SourceKey and OccurrenceKey (see Key).
type Run struct {
	SourceKey     string
	OccurrenceKey string
	Kind          string
	GroupID       string
	Start         time.Time
	Attempt       int
	Payload       json.RawMessage
}

// Key is a stable identifier for this occurrence, for handlers to dedupe on.
func (r Run) Key() string { return r.SourceKey + "|" + r.OccurrenceKey }

// Handler does the work of one run. Returning an error retries it later, up to
// the engine's attempt limit.
type Handler func(ctx context.Context, r Run) error

// Engine materialises occurrences, claims them with leases, runs them and
// records each once. Any number of engines may share a database.
type Engine struct {
	DB          *sql.DB
	Now         func() time.Time
	Owner       string        // unique per engine; random if empty
	Lease       time.Duration // default 5 minutes
	MaxAttempts int           // default 5
	Batch       int           // runs claimed per Tick, default 50
	// Hold, when it returns true, pauses all jobs (after a restore, until an
	// admin has reviewed the data).
	Hold func(ctx context.Context) (bool, error)

	mu       sync.Mutex
	handlers map[string]Handler
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now().UTC()
	}
	return time.Now().UTC()
}

func (e *Engine) owner() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.Owner == "" {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		e.Owner = hex.EncodeToString(b)
	}
	return e.Owner
}

func (e *Engine) lease() time.Duration {
	if e.Lease > 0 {
		return e.Lease
	}
	return 5 * time.Minute
}

func (e *Engine) maxAttempts() int {
	if e.MaxAttempts > 0 {
		return e.MaxAttempts
	}
	return 5
}

// Register sets the handler for a kind of source. Register before the first Tick.
func (e *Engine) Register(kind string, h Handler) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.handlers == nil {
		e.handlers = map[string]Handler{}
	}
	e.handlers[kind] = h
}

func tstr(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

func (s Source) schedule() (Schedule, error) {
	loc, err := LoadZone(s.Zone)
	if err != nil {
		return Schedule{}, err
	}
	start, err := ParseLocal(s.Start)
	if err != nil {
		return Schedule{}, err
	}
	sc := Schedule{Start: start, Zone: loc}
	if strings.TrimSpace(s.Rule) != "" {
		if sc.Rule, err = ParseRule(s.Rule); err != nil {
			return Schedule{}, err
		}
	}
	for _, x := range s.ExDates {
		l, err := ParseLocal(x)
		if err != nil {
			return Schedule{}, err
		}
		sc.ExDates = append(sc.ExDates, l)
	}
	for _, x := range s.RDates {
		l, err := ParseLocal(x)
		if err != nil {
			return Schedule{}, err
		}
		sc.RDates = append(sc.RDates, l)
	}
	return sc, nil
}

// Put adds a source or replaces one's schedule and settings. A new source
// starts from now: it never runs occurrences from before it existed. An
// existing source keeps its place, so editing a rule neither repeats nor
// skips what was already recorded; the new schedule applies from now on.
func (e *Engine) Put(ctx context.Context, s Source) error {
	if strings.TrimSpace(s.Key) == "" || strings.TrimSpace(s.Kind) == "" {
		return fmt.Errorf("%w: key and kind are required", ErrBad)
	}
	switch s.CatchUp {
	case RunOnce, Skip, RunAll:
	case "":
		s.CatchUp = RunOnce
	default:
		return fmt.Errorf("%w: unknown catch-up policy %q", ErrBad, s.CatchUp)
	}
	if s.Grace < 0 {
		return fmt.Errorf("%w: grace cannot be negative", ErrBad)
	}
	if s.Grace == 0 {
		s.Grace = 5 * time.Minute
	}
	sc, err := s.schedule()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBad, err)
	}
	payload := string(s.Payload)
	if payload == "" {
		payload = "{}"
	}
	if !json.Valid([]byte(payload)) {
		return fmt.Errorf("%w: payload is not JSON", ErrBad)
	}
	ex, _ := json.Marshal(nonNil(s.ExDates))
	rd, _ := json.Marshal(nonNil(s.RDates))
	now := tstr(e.now())
	en := 1
	if s.Disabled {
		en = 0
	}
	tx, err := e.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO job_sources
		(source_key, group_id, kind, start_local, zone, rule, exdates, rdates, catch_up, grace_seconds, enabled, payload, cursor_utc, created_at, updated_at)
		VALUES (?, NULLIF(?, ''), ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (source_key) DO UPDATE SET group_id = excluded.group_id, kind = excluded.kind,
			start_local = excluded.start_local, zone = excluded.zone, rule = excluded.rule,
			exdates = excluded.exdates, rdates = excluded.rdates, catch_up = excluded.catch_up,
			grace_seconds = excluded.grace_seconds, enabled = excluded.enabled, payload = excluded.payload,
			updated_at = excluded.updated_at`,
		s.Key, s.GroupID, s.Kind, sc.Start.String(), s.Zone, strings.TrimSpace(s.Rule), string(ex), string(rd),
		string(s.CatchUp), int(s.Grace/time.Second), en, payload, now, now, now); err != nil {
		return err
	}
	return tx.Commit()
}

func nonNil(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// Delete removes a source and its history.
func (e *Engine) Delete(ctx context.Context, key string) error {
	_, err := e.DB.ExecContext(ctx, `DELETE FROM job_sources WHERE source_key = ?`, key)
	return err
}

// SetEnabled pauses or resumes a source. While paused nothing is
// materialised; on resume its catch-up policy decides what happens to the
// occurrences that came due meanwhile.
func (e *Engine) SetEnabled(ctx context.Context, key string, on bool) error {
	v := 0
	if on {
		v = 1
	}
	res, err := e.DB.ExecContext(ctx, `UPDATE job_sources SET enabled = ?, updated_at = ? WHERE source_key = ?`, v, tstr(e.now()), key)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// Result counts what one Tick did.
type Result struct {
	Materialised int // occurrences recorded as pending
	Skipped      int // occurrences recorded as skipped by catch-up
	Ran          int // runs that finished
	Retried      int // runs that failed and will try again
	Failed       int // runs that failed for good
}

const materialiseBatch = 2000

// Tick records occurrences that have come due and runs what is claimable. It
// is safe to call from several engines at once.
func (e *Engine) Tick(ctx context.Context) (Result, error) {
	var res Result
	if e.Hold != nil {
		held, err := e.Hold(ctx)
		if err != nil || held {
			return res, err
		}
	}
	if err := e.materialise(ctx, &res); err != nil {
		return res, err
	}
	err := e.runDue(ctx, &res)
	return res, err
}

type srcRow struct {
	Source
	cursor time.Time
}

func (e *Engine) materialise(ctx context.Context, res *Result) error {
	now := e.now()
	rows, err := e.DB.QueryContext(ctx, `SELECT source_key FROM job_sources WHERE enabled = 1 ORDER BY source_key`)
	if err != nil {
		return err
	}
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, k)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, k := range keys {
		for {
			more, err := e.materialiseOne(ctx, k, now, res)
			if err != nil {
				return err
			}
			if !more {
				break
			}
		}
	}
	return nil
}

func (e *Engine) loadSource(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, key string) (srcRow, error) {
	var s srcRow
	var group, rule sql.NullString
	var ex, rd, payload, cursor string
	var grace, en int
	err := q.QueryRowContext(ctx, `SELECT group_id, kind, start_local, zone, rule, exdates, rdates, catch_up, grace_seconds, enabled, payload, cursor_utc
		FROM job_sources WHERE source_key = ?`, key).
		Scan(&group, &s.Kind, &s.Start, &s.Zone, &rule, &ex, &rd, &s.CatchUp, &grace, &en, &payload, &cursor)
	if err != nil {
		return s, err
	}
	s.Key, s.GroupID, s.Rule = key, group.String, rule.String
	s.Grace, s.Disabled, s.Payload = time.Duration(grace)*time.Second, en == 0, json.RawMessage(payload)
	if err := json.Unmarshal([]byte(ex), &s.ExDates); err != nil {
		return s, err
	}
	if err := json.Unmarshal([]byte(rd), &s.RDates); err != nil {
		return s, err
	}
	s.cursor, err = time.Parse("2006-01-02T15:04:05Z", cursor)
	return s, err
}

// materialiseOne records one batch of a source's due occurrences and moves its
// cursor, in one transaction, so a crash can neither lose nor repeat them.
func (e *Engine) materialiseOne(ctx context.Context, key string, now time.Time, res *Result) (bool, error) {
	tx, err := e.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	// Take the write lock first. A transaction that reads and then writes
	// cannot be upgraded while another writer is active, and fails at once
	// instead of waiting.
	if _, err := tx.ExecContext(ctx, `UPDATE job_sources SET cursor_utc = cursor_utc WHERE source_key = ?`, key); err != nil {
		return false, err
	}
	s, err := e.loadSource(ctx, tx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if s.Disabled || !s.cursor.Before(now) {
		return false, nil
	}
	sc, err := s.schedule()
	if err != nil {
		return false, nil // a stored source that no longer parses is left alone, not run
	}
	occ, err := sc.Occurrences(s.cursor, now, materialiseBatch)
	if err != nil {
		return false, err
	}
	final := len(occ) < materialiseBatch
	next := now
	if !final {
		next = occ[len(occ)-1].Start
	}
	missedBefore := now.Add(-s.Grace)
	for i, o := range occ {
		status := StatusPending
		switch s.CatchUp {
		case Skip:
			if o.Start.Before(missedBefore) {
				status = StatusSkipped
			}
		case RunOnce:
			if !final || i != len(occ)-1 {
				status = StatusSkipped
			}
		}
		fin := any(nil)
		if status == StatusSkipped {
			fin = tstr(now)
		}
		r, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO job_runs (source_key, occurrence_key, start_utc, status, finished_at) VALUES (?, ?, ?, ?, ?)`,
			key, o.Key, tstr(o.Start), status, fin)
		if err != nil {
			return false, err
		}
		if n, _ := r.RowsAffected(); n == 1 {
			if status == StatusSkipped {
				res.Skipped++
			} else {
				res.Materialised++
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job_sources SET cursor_utc = ? WHERE source_key = ?`, tstr(next), key); err != nil {
		return false, err
	}
	return !final, tx.Commit()
}

func (e *Engine) claim(ctx context.Context, now time.Time) ([]Run, error) {
	rows, err := e.DB.QueryContext(ctx, `UPDATE job_runs
		SET status = 'running', lease_owner = ?1, lease_until = ?2, attempts = attempts + 1
		WHERE (source_key, occurrence_key) IN (
			SELECT r.source_key, r.occurrence_key FROM job_runs r
			JOIN job_sources s ON s.source_key = r.source_key
			WHERE s.enabled = 1 AND r.start_utc <= ?3
			  AND ((r.status = 'pending' AND (r.not_before IS NULL OR r.not_before <= ?3))
			    OR (r.status = 'running' AND r.lease_until < ?3))
			ORDER BY r.start_utc, r.source_key LIMIT ?4)
		RETURNING source_key, occurrence_key, start_utc, attempts`,
		e.owner(), tstr(now.Add(e.lease())), tstr(now), batchOr(e.Batch))
	if err != nil {
		return nil, err
	}
	var out []Run
	for rows.Next() {
		var r Run
		var start string
		if err := rows.Scan(&r.SourceKey, &r.OccurrenceKey, &start, &r.Attempt); err != nil {
			rows.Close()
			return nil, err
		}
		if r.Start, err = time.Parse("2006-01-02T15:04:05Z", start); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	rows.Close()
	return out, rows.Err()
}

func batchOr(n int) int {
	if n > 0 {
		return n
	}
	return 50
}

func (e *Engine) runDue(ctx context.Context, res *Result) error {
	now := e.now()
	runs, err := e.claim(ctx, now)
	if err != nil {
		return err
	}
	for _, r := range runs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		src, err := e.loadSource(ctx, e.DB, r.SourceKey)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue // deleted while claimed; the cascade removed the run
			}
			return err
		}
		r.Kind, r.GroupID, r.Payload = src.Kind, src.GroupID, src.Payload
		e.mu.Lock()
		h := e.handlers[r.Kind]
		e.mu.Unlock()
		var herr error
		if h == nil {
			herr = fmt.Errorf("no handler registered for %q", r.Kind)
		} else {
			herr = safely(ctx, h, r)
		}
		if err := e.settle(ctx, r, herr, res); err != nil {
			return err
		}
	}
	return nil
}

func safely(ctx context.Context, h Handler, r Run) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("handler panicked: %v", p)
		}
	}()
	return h(ctx, r)
}

// settle records the outcome. It only changes a run this engine still holds,
// so a run whose lease expired and was taken over is not recorded twice.
func (e *Engine) settle(ctx context.Context, r Run, herr error, res *Result) error {
	now := e.now()
	var q string
	var args []any
	switch {
	case herr == nil:
		q, args = `UPDATE job_runs SET status = 'done', finished_at = ?, error = NULL, lease_owner = NULL, lease_until = NULL
			WHERE source_key = ? AND occurrence_key = ? AND status = 'running' AND lease_owner = ?`,
			[]any{tstr(now), r.SourceKey, r.OccurrenceKey, e.owner()}
	case r.Attempt >= e.maxAttempts():
		q, args = `UPDATE job_runs SET status = 'failed', finished_at = ?, error = ?, lease_owner = NULL, lease_until = NULL
			WHERE source_key = ? AND occurrence_key = ? AND status = 'running' AND lease_owner = ?`,
			[]any{tstr(now), herr.Error(), r.SourceKey, r.OccurrenceKey, e.owner()}
	default:
		back := time.Minute << min(r.Attempt-1, 6) // 1, 2, 4 ... 64 minutes
		q, args = `UPDATE job_runs SET status = 'pending', not_before = ?, error = ?, lease_owner = NULL, lease_until = NULL
			WHERE source_key = ? AND occurrence_key = ? AND status = 'running' AND lease_owner = ?`,
			[]any{tstr(now.Add(back)), herr.Error(), r.SourceKey, r.OccurrenceKey, e.owner()}
	}
	out, err := e.DB.ExecContext(ctx, q, args...)
	if err != nil {
		return err
	}
	if n, _ := out.RowsAffected(); n == 1 {
		switch {
		case herr == nil:
			res.Ran++
		case r.Attempt >= e.maxAttempts():
			res.Failed++
		default:
			res.Retried++
		}
	}
	return nil
}

// Loop ticks every interval until ctx ends. Errors go to report.
func (e *Engine) Loop(ctx context.Context, every time.Duration, report func(error)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if _, err := e.Tick(ctx); err != nil && ctx.Err() == nil && report != nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// RunInfo is the recorded state of one occurrence.
type RunInfo struct {
	OccurrenceKey string
	Start         time.Time
	Status        string
	Attempts      int
	Error         string
}

// Runs lists a source's recorded occurrences, oldest first, for audit and tests.
func (e *Engine) Runs(ctx context.Context, key string) ([]RunInfo, error) {
	rows, err := e.DB.QueryContext(ctx, `SELECT occurrence_key, start_utc, status, attempts, COALESCE(error, '')
		FROM job_runs WHERE source_key = ? ORDER BY start_utc, occurrence_key`, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RunInfo
	for rows.Next() {
		var r RunInfo
		var start string
		if err := rows.Scan(&r.OccurrenceKey, &start, &r.Status, &r.Attempts, &r.Error); err != nil {
			return nil, err
		}
		r.Start, _ = time.Parse("2006-01-02T15:04:05Z", start)
		out = append(out, r)
	}
	return out, rows.Err()
}
