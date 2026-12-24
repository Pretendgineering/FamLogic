// Package routines runs routines (spec 06X). A routine is a reusable bank entry
// with ordered steps. A run is one person's pass through it, with its own copy
// of the steps, so editing the routine never changes a run in progress or one
// already finished. Unfinished steps at the end of a run stay incomplete with
// no penalty and no credit; ending never grants completion.
package routines

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/jobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// Area is the permission area. Routines follow Tasks (spec build contract).
const Area = tasks.Family

// JobKind names the scheduled-start handler registered with the jobs engine.
const JobKind = "routines.start"

// Kinds of routine, sources and ways a run ends.
const (
	KindRoutine   = "routine"
	KindReference = "reference"

	SourceScheduled = "scheduled"
	SourceManual    = "manual"
	SourceOnce      = "once"

	EndScheduled = "scheduled_end"
	EndAllDone   = "all_done"
	EndNextStart = "next_start"
	EndManual    = "manual"
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that routine is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	ErrClosed     = errors.New("this run has finished")
)

// Step is one step of a routine.
type Step struct {
	ID           string `json:"id,omitempty"`
	Text         string `json:"text"`
	Picture      string `json:"picture,omitempty"`
	DurationKind string `json:"durationKind,omitempty"`
	DurationSecs int    `json:"durationSecs,omitempty"`
}

// Routine is a bank entry.
type Routine struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Emoji        string   `json:"emoji,omitempty"`
	Kind         string   `json:"kind"`
	Members      []string `json:"members"`
	Start        string   `json:"start,omitempty"`
	Zone         string   `json:"zone,omitempty"`
	Rule         string   `json:"rule,omitempty"`
	EndsAfterMin int      `json:"endsAfterMin"`
	EndWhenDone  bool     `json:"endWhenDone"`
	Carryover    bool     `json:"carryover"`
	Guided       bool     `json:"guided"`
	// Essential keeps a scheduled start for someone who is away (medication, animal care, a safety check).
	Essential bool `json:"essential"`
	// KeepEssential on a save means the caller did not say, so the stored choice stays as it is.
	KeepEssential bool `json:"-"`
	// OnlyKinds and ExceptKinds are day profile ids: the routine starts only on those kinds of day, or not on
	// these. Both empty means every day. An essential routine ignores them, so it never stops for a kind of day.
	OnlyKinds   []string `json:"onlyKinds"`
	ExceptKinds []string `json:"exceptKinds"`
	// KeepKinds on a save means the caller did not say, so the stored lists stay as they are.
	KeepKinds bool   `json:"-"`
	Retired   bool   `json:"retired"`
	Steps     []Step `json:"steps"`
	// EndsOnLeaving is a saved place: when the person leaves it, their run of this routine closes (the first
	// applicable end wins, so a scheduled end or finishing every step still comes first). Empty means no such rule.
	EndsOnLeaving string `json:"endsOnLeaving,omitempty"`
	// KeepLeaving on a save means the caller did not say, so the stored place stays as it is.
	KeepLeaving bool `json:"-"`
	// StartsOnArriving is a saved place: when a person this routine is for arrives there, a run starts for them (unless one is
	// already going, they are away, or it does not follow their kind of day). Empty means no such rule.
	StartsOnArriving string `json:"startsOnArriving,omitempty"`
	// KeepArriving on a save means the caller did not say, so the stored place stays as it is.
	KeepArriving bool `json:"-"`
}

// RunStep is a step as copied into a run.
type RunStep struct {
	Position     int    `json:"position"`
	Text         string `json:"text"`
	Picture      string `json:"picture,omitempty"`
	DurationKind string `json:"durationKind"`
	DurationSecs int    `json:"durationSecs"`
	ExtraSecs    int    `json:"extraSecs"`
	Carried      bool   `json:"carried"`
	MissedBefore bool   `json:"missedBefore"`
	DoneAt       string `json:"doneAt,omitempty"`
	DoneBy       string `json:"doneBy,omitempty"`
}

// Run is one person's pass through a routine.
type Run struct {
	ID          string    `json:"id"`
	RoutineID   string    `json:"routineId"`
	MemberID    string    `json:"memberId"`
	Source      string    `json:"source"`
	Title       string    `json:"title"`
	Emoji       string    `json:"emoji,omitempty"`
	StartedAt   string    `json:"startedAt"`
	EndsAt      string    `json:"endsAt,omitempty"`
	ClosedAt    string    `json:"closedAt,omitempty"`
	CloseReason string    `json:"closeReason,omitempty"`
	Complete    bool      `json:"complete"`
	Steps       []RunStep `json:"steps"`
	Help        []Help    `json:"help,omitempty"`
}

// Help is a request for more time or for a grown-up's help on a step.
type Help struct {
	ID         string `json:"id"`
	RunID      string `json:"runId"`
	Position   int    `json:"position"`
	MemberID   string `json:"memberId"`
	Kind       string `json:"kind"`
	CreatedAt  string `json:"createdAt"`
	AnsweredBy string `json:"answeredBy,omitempty"`
	AnsweredAt string `json:"answeredAt,omitempty"`
	ExtraSecs  int    `json:"extraSecs,omitempty"`
}

// Service runs routines.
type Service struct {
	DB    *sql.DB
	Jobs  *jobs.Engine
	Allow records.Authorize
	Now   func() time.Time
	// Away says whether a member is away on the date of a time. Nil means nobody is. A routine that starts
	// on a schedule does not start for someone who is away; starting one by hand always works.
	Away func(ctx context.Context, group, member string, at time.Time) bool
	// Kind says which kind of day (a day profile id) a date is for a person, or "" when none applies. Nil
	// means none ever does, so routines limited to a kind of day never start.
	Kind func(ctx context.Context, group, subject, date string) (string, string, error)
	// Done is told when a run first has every step done. A failure here never stops a person ticking a step.
	Done func(ctx context.Context, group, member, routineID, runID string, at time.Time) error
}

// Actor is who is acting, in one group.
type Actor = records.Actor

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func (s *Service) may(ctx context.Context, a Actor, action string) (bool, error) {
	return s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
}

func (s *Service) membership(ctx context.Context, a Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// Register adds the scheduled-start handler to the jobs engine.
func (s *Service) Register() { s.Jobs.Register(JobKind, s.handle) }

func sourceKey(id string) string { return "routine:" + id }

func (in Routine) check() error {
	if t := strings.TrimSpace(in.Title); t == "" || len(t) > 100 {
		return fmt.Errorf("%w: give it a name of up to 100 characters", ErrBad)
	}
	if in.Kind != KindRoutine && in.Kind != KindReference {
		return fmt.Errorf("%w: it is either a routine or a reference", ErrBad)
	}
	if len(in.Steps) == 0 || len(in.Steps) > 60 {
		return fmt.Errorf("%w: a routine has 1 to 60 steps", ErrBad)
	}
	for _, st := range in.Steps {
		if t := strings.TrimSpace(st.Text); t == "" || len(t) > 200 {
			return fmt.Errorf("%w: each step needs words, up to 200 characters", ErrBad)
		}
		switch st.DurationKind {
		case "", "none", "suggested", "minimum":
		default:
			return fmt.Errorf("%w: a step is untimed, suggested or minimum", ErrBad)
		}
		if st.DurationSecs < 0 || st.DurationSecs > 86400 || ((st.DurationKind == "suggested" || st.DurationKind == "minimum") && st.DurationSecs < 1) {
			return fmt.Errorf("%w: a timed step needs a time of up to a day", ErrBad)
		}
	}
	seen := map[string]bool{}
	for _, m := range in.Members {
		if m == "" || seen[m] {
			return fmt.Errorf("%w: each person can be listed once", ErrBad)
		}
		seen[m] = true
	}
	if in.EndsAfterMin < 0 || in.EndsAfterMin > 10080 {
		return fmt.Errorf("%w: a run lasts up to a week", ErrBad)
	}
	if in.Start != "" || in.Rule != "" || in.Zone != "" {
		if in.Kind == KindReference {
			return fmt.Errorf("%w: a reference is never scheduled", ErrBad)
		}
		if strings.TrimSpace(in.Start) == "" || in.Zone == "" || len(in.Members) == 0 {
			return fmt.Errorf("%w: a scheduled routine needs a start, a time zone and people", ErrBad)
		}
		if _, err := time.LoadLocation(in.Zone); err != nil {
			return fmt.Errorf("%w: the time zone is not one I know", ErrBad)
		}
		if in.Rule != "" {
			if _, err := jobs.ParseRule(in.Rule); err != nil {
				return fmt.Errorf("%w: the repeat rule is not valid", ErrBad)
			}
		}
	}
	return nil
}

// Save creates a routine (id empty) or replaces one. Needs the assign grant.
func (s *Service) Save(ctx context.Context, a Actor, in Routine) (Routine, error) {
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return Routine{}, err
	} else if !ok {
		return Routine{}, ErrNotAllowed
	}
	in.Title = strings.TrimSpace(in.Title)
	if err := in.check(); err != nil {
		return Routine{}, err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Routine{}, err
	}
	for _, m := range in.Members {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, m, a.GroupID).Scan(&n); err != nil || n != 1 {
			return Routine{}, fmt.Errorf("%w: everyone listed must be in this group", ErrBad)
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Routine{}, err
	}
	defer tx.Rollback()
	members, _ := json.Marshal(in.Members)
	if in.Members == nil {
		members = []byte("[]")
	}
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	for _, k := range append(append([]string{}, in.OnlyKinds...), in.ExceptKinds...) {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM day_profiles WHERE id = ? AND group_id = ? AND retired_at IS NULL`, k, a.GroupID).Scan(&n); err != nil || n != 1 {
			return Routine{}, fmt.Errorf("%w: that kind of day is not in this group", ErrBad)
		}
	}
	onlyJSON, _ := json.Marshal(nonNilStrings(in.OnlyKinds))
	exceptJSON, _ := json.Marshal(nonNilStrings(in.ExceptKinds))
	now := ts(s.now())
	if in.ID == "" {
		in.ID = ids.New("rt", s.now())
		_, err = tx.ExecContext(ctx, `INSERT INTO routines (id, group_id, title, emoji, kind, members, start_local, zone, rule, ends_after_min, end_when_done, carryover, guided, essential, only_kinds, except_kinds, ends_on_leaving, starts_on_arriving, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, in.ID, a.GroupID, in.Title, in.Emoji, in.Kind, string(members), strings.TrimSpace(in.Start), in.Zone, strings.TrimSpace(in.Rule),
			in.EndsAfterMin, b2i(in.EndWhenDone), b2i(in.Carryover), b2i(in.Guided), b2i(in.Essential), string(onlyJSON), string(exceptJSON), in.EndsOnLeaving, in.StartsOnArriving, me, now, now)
	} else {
		var res sql.Result
		res, err = tx.ExecContext(ctx, `UPDATE routines SET title = ?, emoji = ?, kind = ?, members = ?, start_local = ?, zone = ?, rule = ?, ends_after_min = ?, end_when_done = ?, carryover = ?, guided = ?, essential = CASE WHEN ? THEN essential ELSE ? END,
			only_kinds = CASE WHEN ? THEN only_kinds ELSE ? END, except_kinds = CASE WHEN ? THEN except_kinds ELSE ? END, ends_on_leaving = CASE WHEN ? THEN ends_on_leaving ELSE ? END, starts_on_arriving = CASE WHEN ? THEN starts_on_arriving ELSE ? END, updated_at = ?
			WHERE id = ? AND group_id = ? AND retired_at IS NULL`, in.Title, in.Emoji, in.Kind, string(members), strings.TrimSpace(in.Start), in.Zone, strings.TrimSpace(in.Rule),
			in.EndsAfterMin, b2i(in.EndWhenDone), b2i(in.Carryover), b2i(in.Guided), in.KeepEssential, b2i(in.Essential), in.KeepKinds, string(onlyJSON), in.KeepKinds, string(exceptJSON), in.KeepLeaving, in.EndsOnLeaving, in.KeepArriving, in.StartsOnArriving, now, in.ID, a.GroupID)
		if err == nil {
			if n, _ := res.RowsAffected(); n != 1 {
				return Routine{}, ErrNotFound
			}
			_, err = tx.ExecContext(ctx, `DELETE FROM routine_steps WHERE routine_id = ?`, in.ID)
		}
	}
	if err != nil {
		return Routine{}, err
	}
	for i, st := range in.Steps {
		kind := st.DurationKind
		if kind == "" {
			kind = "none"
		}
		secs := st.DurationSecs
		if kind == "none" {
			secs = 0
		}
		id := st.ID
		if id == "" {
			id = ids.New("rs", s.now())
		}
		pic := strings.TrimSpace(st.Picture)
		if pic == "" {
			pic = PictureFor(st.Text)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO routine_steps (id, routine_id, position, text, picture, duration_kind, duration_secs) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, in.ID, i, strings.TrimSpace(st.Text), pic, kind, secs); err != nil {
			return Routine{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return Routine{}, err
	}
	if err := s.syncJob(ctx, a.GroupID, in); err != nil {
		return Routine{}, err
	}
	return s.Get(ctx, a, in.ID)
}

// syncJob registers or removes the scheduled start for a routine.
func (s *Service) syncJob(ctx context.Context, group string, in Routine) error {
	if s.Jobs == nil {
		return nil
	}
	if in.Start == "" || in.Kind != KindRoutine {
		return s.Jobs.Delete(ctx, sourceKey(in.ID))
	}
	payload, _ := json.Marshal(map[string]string{"routineId": in.ID})
	return s.Jobs.Put(ctx, jobs.Source{Key: sourceKey(in.ID), GroupID: group, Kind: JobKind, Start: strings.TrimSpace(in.Start),
		Zone: in.Zone, Rule: strings.TrimSpace(in.Rule), CatchUp: jobs.RunOnce, Payload: payload})
}

// Retire banks a routine: it keeps its history and starts no more runs.
func (s *Service) Retire(ctx context.Context, a Actor, id string) error {
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return err
	} else if !ok {
		return ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE routines SET retired_at = ?, updated_at = ? WHERE id = ? AND group_id = ? AND retired_at IS NULL`, ts(s.now()), ts(s.now()), id, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	if s.Jobs != nil {
		return s.Jobs.Delete(ctx, sourceKey(id))
	}
	return nil
}

func scanRoutine(row interface{ Scan(...any) error }) (Routine, error) {
	var r Routine
	var members string
	var endDone, carry, guided, essential int
	var onlyK, exceptK string
	var retired sql.NullString
	if err := row.Scan(&r.ID, &r.Title, &r.Emoji, &r.Kind, &members, &r.Start, &r.Zone, &r.Rule, &r.EndsAfterMin, &endDone, &carry, &guided, &essential, &onlyK, &exceptK, &r.EndsOnLeaving, &r.StartsOnArriving, &retired); err != nil {
		return r, err
	}
	_ = json.Unmarshal([]byte(members), &r.Members)
	if r.Members == nil {
		r.Members = []string{}
	}
	_ = json.Unmarshal([]byte(onlyK), &r.OnlyKinds)
	_ = json.Unmarshal([]byte(exceptK), &r.ExceptKinds)
	r.OnlyKinds, r.ExceptKinds = nonNilStrings(r.OnlyKinds), nonNilStrings(r.ExceptKinds)
	r.EndWhenDone, r.Carryover, r.Guided, r.Essential, r.Retired = endDone == 1, carry == 1, guided == 1, essential == 1, retired.Valid
	return r, nil
}

const routineCols = `id, title, emoji, kind, members, start_local, zone, rule, ends_after_min, end_when_done, carryover, guided, essential, only_kinds, except_kinds, ends_on_leaving, starts_on_arriving, retired_at`

func (s *Service) steps(ctx context.Context, id string) ([]Step, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, text, picture, duration_kind, duration_secs FROM routine_steps WHERE routine_id = ? ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Step{}
	for rows.Next() {
		var st Step
		if err := rows.Scan(&st.ID, &st.Text, &st.Picture, &st.DurationKind, &st.DurationSecs); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// Get returns one routine to anyone who can view tasks in the group.
func (s *Service) Get(ctx context.Context, a Actor, id string) (Routine, error) {
	if ok, err := s.may(ctx, a, "view"); err != nil {
		return Routine{}, err
	} else if !ok {
		return Routine{}, ErrNotAllowed
	}
	r, err := scanRoutine(s.DB.QueryRowContext(ctx, `SELECT `+routineCols+` FROM routines WHERE id = ? AND group_id = ?`, id, a.GroupID))
	if errors.Is(err, sql.ErrNoRows) {
		return Routine{}, ErrNotFound
	}
	if err != nil {
		return Routine{}, err
	}
	r.Steps, err = s.steps(ctx, id)
	return r, err
}

// List returns the bank, newest first, with banked ones only on request.
func (s *Service) List(ctx context.Context, a Actor, withRetired bool) ([]Routine, error) {
	if ok, err := s.may(ctx, a, "view"); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotAllowed
	}
	q := `SELECT ` + routineCols + ` FROM routines WHERE group_id = ?`
	if !withRetired {
		q += ` AND retired_at IS NULL`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY created_at DESC, id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	var out []Routine
	for rows.Next() {
		r, err := scanRoutine(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, r)
	}
	rows.Close()
	if out == nil {
		out = []Routine{}
	}
	for i := range out {
		if out[i].Steps, err = s.steps(ctx, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func nonNilStrings(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// followsDay says whether a scheduled start is allowed on the kind of day a person has ("" when none applies).
func (r Routine) followsDay(kind string) bool {
	if r.Essential {
		return true
	}
	for _, k := range r.ExceptKinds {
		if k == kind {
			return false
		}
	}
	if len(r.OnlyKinds) == 0 {
		return true
	}
	for _, k := range r.OnlyKinds {
		if k == kind {
			return true
		}
	}
	return false
}
