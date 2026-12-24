// Package progress is the Progress Tracker (spec 06AL): follow a number over time without forcing
// every goal into one scoring system. A count adds up toward a target (minutes read); a level is
// compared with a target (a score). Streaks are gentle: a day without an entry never shows a
// penalty or a "broken" message, it just starts a new run. A private tracker is only its owner's.
package progress

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area; Tool is the id in the Tools catalog.
const (
	Area = "progress"
	Tool = "progress"
)

// Kinds and directions.
const (
	KindCount = "count"
	KindLevel = "level"
	Up        = "up"
	Down      = "down"
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that tracker is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	ErrOff        = errors.New("The progress tracker is switched off for this group.")
)

// Tracker is a tracker as its reader sees it.
type Tracker struct {
	ID        string   `json:"id"`
	OwnerID   string   `json:"ownerId"`
	Name      string   `json:"name"`
	Unit      string   `json:"unit"`
	Kind      string   `json:"kind"`
	Target    *float64 `json:"target,omitempty"`
	Direction string   `json:"direction"`
	Deadline  string   `json:"deadline,omitempty"`
	Audience  string   `json:"audience"`
	CanAdd    bool     `json:"canAdd"`
	CanEdit   bool     `json:"canEdit"`
	// Summary: the current value (the sum of a count, the latest of a level), how far to the
	// target as a fraction from 0 to 1 when there is a target, the run of days with an entry
	// ending today or yesterday, and the entries newest last for a chart.
	Current  float64  `json:"current"`
	Fraction *float64 `json:"fraction,omitempty"`
	Reached  bool     `json:"reached"`
	Streak   int      `json:"streak"`
	Entries  []Entry  `json:"entries"`
	// Shared goals (S26 task 2, Proposed). SharedWith names the people a private goal is shared with,
	// Contribute says who may add to a group goal ("editors" or "members"), Milestones are the labelled
	// values along the way, and Contributions is each person's own total, only when the maker turned the
	// breakdown on. Contributions are listed in a fixed order by member, never ranked.
	SharedWith    []Share        `json:"sharedWith,omitempty"`
	Contribute    string         `json:"contribute,omitempty"`
	Breakdown     bool           `json:"breakdown,omitempty"`
	Milestones    []MilestoneRow `json:"milestones,omitempty"`
	Contributions []Contribution `json:"contributions,omitempty"`
	// Routine is the routine this count follows (S26 task 6, Proposed): each finished run adds one for the day.
	Routine string `json:"routine,omitempty"`
	// Chore is the chore this count follows: each completion by the owner adds one, and undoing it takes it away.
	Chore string `json:"chore,omitempty"`
	mine  *Share // the viewer's own share of a private goal, when it is shared with them
}

// Share is a person a goal is shared with and whether they may add to it.
type Share struct {
	Member string `json:"member"`
	CanAdd bool   `json:"canAdd"`
}

// Milestone is a labelled value along the way.
type Milestone struct {
	Label string  `json:"label"`
	At    float64 `json:"at"`
}

// MilestoneRow is a milestone with whether the total has got there.
type MilestoneRow struct {
	Label   string  `json:"label"`
	At      float64 `json:"at"`
	Reached bool    `json:"reached"`
}

// Contribution is one person's own total on a count goal.
type Contribution struct {
	Member string  `json:"member"`
	Total  float64 `json:"total"`
}

// Entry is one dated value.
type Entry struct {
	ID    string  `json:"id"`
	Day   string  `json:"day"`
	Value float64 `json:"value"`
	Note  string  `json:"note,omitempty"`
	By    string  `json:"by"`
}

// Input makes or changes a tracker.
type Input struct {
	Name      string
	Unit      string
	Kind      string
	Target    *float64
	Direction string
	Deadline  string
	Shared    bool
	// Shared goals. With shares a private goal with named people; Contribute is "editors" (the default)
	// or "members" for a group goal anyone who can see it may add to; Breakdown turns on each person's total.
	// On an update, a nil With or Milestones, an empty Contribute or a nil Breakdown leaves what is there; an empty
	// list clears it. That keeps an older client that does not know these fields from wiping them.
	With       []Share
	Contribute string
	Breakdown  *bool
	Milestones []Milestone
	// Routine links a count to one of the maker's routines. On an update, nil keeps it and an empty string unlinks.
	Routine *string
	// Chore links a count to one of the group's chores, the same way. A tracker follows a routine or a chore, not both.
	Chore *string
}

// Service runs the tracker.
type Service struct {
	DB      *sql.DB
	Allow   records.Authorize
	Enabled func(ctx context.Context, groupID, toolID string) (bool, error)
	Clock   func() time.Time
	// Away says whether a member is away on a date. Nil means nobody is: streaks run as before.
	Away func(ctx context.Context, group, member string, at time.Time) bool
	// Zone is a person's home time zone, used to work out their today; nil means UTC.
	Zone func(ctx context.Context, group, member string) string
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func (s *Service) may(ctx context.Context, a records.Actor, action string) (bool, error) {
	return s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
}

func (s *Service) gate(ctx context.Context, a records.Actor) (string, error) {
	if s.Enabled != nil {
		on, err := s.Enabled(ctx, a.GroupID, Tool)
		if err != nil {
			return "", err
		}
		if !on {
			return "", ErrOff
		}
	}
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func validDay(d string) bool {
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}

func (in *Input) check() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Unit = strings.TrimSpace(in.Unit)
	if in.Name == "" || len(in.Name) > 80 || len(in.Unit) > 20 {
		return fmt.Errorf("%w: a name of up to 80 characters and a unit of up to 20", ErrBad)
	}
	if in.Kind != KindCount && in.Kind != KindLevel {
		return fmt.Errorf("%w: choose count or level", ErrBad)
	}
	if in.Direction == "" {
		in.Direction = Up
	}
	if in.Direction != Up && in.Direction != Down {
		return fmt.Errorf("%w: direction is up or down", ErrBad)
	}
	if in.Kind == KindCount && in.Direction == Down {
		return fmt.Errorf("%w: a count only grows; use a level to come down to a target", ErrBad)
	}
	if in.Target != nil && (math.IsNaN(*in.Target) || math.IsInf(*in.Target, 0) || *in.Target < 0 || *in.Target > 1e9) {
		return fmt.Errorf("%w: the target is a number from 0 up", ErrBad)
	}
	if in.Kind == KindCount && in.Target != nil && *in.Target == 0 {
		return fmt.Errorf("%w: a count target is above zero", ErrBad)
	}
	if in.Deadline != "" && !validDay(in.Deadline) {
		return fmt.Errorf("%w: the deadline is a date", ErrBad)
	}
	if in.Routine != nil && *in.Routine != "" && in.Kind != KindCount {
		return fmt.Errorf("%w: only a count can follow a routine", ErrBad)
	}
	if in.Chore != nil && *in.Chore != "" && (in.Kind != KindCount || (in.Routine != nil && *in.Routine != "")) {
		return fmt.Errorf("%w: only a count can follow a chore, and not a routine as well", ErrBad)
	}
	if in.Contribute == "" {
		in.Contribute = "editors"
	}
	if in.Contribute != "editors" && in.Contribute != "members" {
		return fmt.Errorf("%w: contributions come from the editors or the members", ErrBad)
	}
	if in.Contribute == "members" && !in.Shared {
		return fmt.Errorf("%w: only a group goal can take contributions from every member", ErrBad)
	}
	if len(in.With) > 0 && in.Shared {
		return fmt.Errorf("%w: a group goal is already shared with everyone", ErrBad)
	}
	if len(in.With) > maxShares {
		return fmt.Errorf("%w: a goal is shared with up to %d people", ErrBad, maxShares)
	}
	if in.Breakdown != nil && *in.Breakdown && in.Kind != KindCount {
		return fmt.Errorf("%w: a breakdown adds up a count", ErrBad)
	}
	if len(in.Milestones) > maxMilestones {
		return fmt.Errorf("%w: a goal has up to %d milestones", ErrBad, maxMilestones)
	}
	for i := range in.Milestones {
		m := &in.Milestones[i]
		m.Label = strings.TrimSpace(m.Label)
		if m.Label == "" || len(m.Label) > 60 || math.IsNaN(m.At) || math.IsInf(m.At, 0) || m.At < 0 || m.At > 1e9 {
			return fmt.Errorf("%w: a milestone has a label of up to 60 characters and a value from 0 up", ErrBad)
		}
	}
	return nil
}

const (
	maxShares     = 20
	maxMilestones = 10
)

// Create makes a tracker. A private one needs create_personal; a group one create_shared.
func (s *Service) Create(ctx context.Context, a records.Actor, in Input) (Tracker, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return Tracker{}, err
	}
	need := "create_personal"
	aud := "private"
	if in.Shared {
		need, aud = "create_shared", "group"
	}
	if ok, err := s.may(ctx, a, need); err != nil {
		return Tracker{}, err
	} else if !ok {
		return Tracker{}, ErrNotAllowed
	}
	if err := in.check(); err != nil {
		return Tracker{}, err
	}
	if len(in.With) > 0 {
		if ok, err := s.may(ctx, a, "create_shared"); err != nil {
			return Tracker{}, err
		} else if !ok {
			return Tracker{}, ErrNotAllowed
		}
		if err := s.checkShares(ctx, a, me, in.With); err != nil {
			return Tracker{}, err
		}
	}
	routine := ""
	if in.Routine != nil {
		routine = *in.Routine
	}
	if err := s.checkRoutine(ctx, a.GroupID, routine); err != nil {
		return Tracker{}, err
	}
	chore := ""
	if in.Chore != nil {
		chore = *in.Chore
	}
	if err := s.checkChore(ctx, a.GroupID, chore); err != nil {
		return Tracker{}, err
	}
	id := ids.New("pt", s.now())
	var target any
	if in.Target != nil {
		target = *in.Target
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Tracker{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO progress_trackers (id, group_id, owner_id, name, unit, kind, target, direction, deadline, audience, created_at, contribute, breakdown, routine_id, chore_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, a.GroupID, me, in.Name, in.Unit, in.Kind, target, in.Direction, in.Deadline, aud, s.now().UTC().Format(time.RFC3339), in.Contribute, b2i(in.Breakdown != nil && *in.Breakdown), routine, chore); err != nil {
		return Tracker{}, err
	}
	if err := s.writeGoal(ctx, tx, id, in); err != nil {
		return Tracker{}, err
	}
	if err := tx.Commit(); err != nil {
		return Tracker{}, err
	}
	return s.Get(ctx, a, id)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// checkShares makes sure everyone a goal is shared with is an active member of the group other than its maker.
func (s *Service) checkShares(ctx context.Context, a records.Actor, me string, with []Share) error {
	seen := map[string]bool{}
	for _, w := range with {
		if w.Member == "" || w.Member == me || seen[w.Member] {
			return fmt.Errorf("%w: share a goal with each other person once", ErrBad)
		}
		seen[w.Member] = true
		var x int
		if err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, w.Member, a.GroupID).Scan(&x); err != nil {
			return fmt.Errorf("%w: that person is not in this group", ErrBad)
		}
	}
	return nil
}

// writeGoal replaces a goal's shares and milestones.
func (s *Service) writeGoal(ctx context.Context, tx *sql.Tx, id string, in Input) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM progress_goal_members WHERE tracker_id = ?`, id); err != nil {
		return err
	}
	for _, w := range in.With {
		if _, err := tx.ExecContext(ctx, `INSERT INTO progress_goal_members (tracker_id, member_id, can_add) VALUES (?, ?, ?)`, id, w.Member, b2i(w.CanAdd)); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM progress_milestones WHERE tracker_id = ?`, id); err != nil {
		return err
	}
	for i, m := range in.Milestones {
		if _, err := tx.ExecContext(ctx, `INSERT INTO progress_milestones (id, tracker_id, label, at, position) VALUES (?, ?, ?, ?, ?)`, ids.New("pm", s.now()), id, m.Label, m.At, i); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) load(ctx context.Context, a records.Actor, me, id string) (Tracker, error) {
	var t Tracker
	var target sql.NullFloat64
	var breakdown int
	err := s.DB.QueryRowContext(ctx, `SELECT id, owner_id, name, unit, kind, target, direction, deadline, audience, contribute, breakdown, routine_id, chore_id FROM progress_trackers WHERE id = ? AND group_id = ? AND archived_at IS NULL`, id, a.GroupID).
		Scan(&t.ID, &t.OwnerID, &t.Name, &t.Unit, &t.Kind, &target, &t.Direction, &t.Deadline, &t.Audience, &t.Contribute, &breakdown, &t.Routine, &t.Chore)
	t.Breakdown = breakdown == 1
	if errors.Is(err, sql.ErrNoRows) {
		return Tracker{}, ErrNotFound
	}
	if err != nil {
		return Tracker{}, err
	}
	if t.Audience == "private" && t.OwnerID != me {
		// A private goal exists only for its maker and the people it was shared with, never for a Group Admin as such.
		var add int
		err := s.DB.QueryRowContext(ctx, `SELECT can_add FROM progress_goal_members WHERE tracker_id = ? AND member_id = ?`, id, me).Scan(&add)
		if err != nil {
			return Tracker{}, ErrNotFound
		}
		t.mine = &Share{Member: me, CanAdd: add == 1}
	}
	if target.Valid {
		v := target.Float64
		t.Target = &v
	}
	return t, nil
}

// fill adds the summary and the permissions.
func (s *Service) fill(ctx context.Context, a records.Actor, me string, t *Tracker) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, day, value, note, by_member FROM progress_entries WHERE tracker_id = ? ORDER BY day, at`, t.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	t.Entries = []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.Day, &e.Value, &e.Note, &e.By); err != nil {
			return err
		}
		t.Entries = append(t.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	t.Current, t.Fraction, t.Reached = summarize(*t)
	today := s.today(ctx, a.GroupID, me)
	t.Streak = streak(t.Entries, today, func(day string) bool {
		d, err := time.Parse("2006-01-02", day)
		return err == nil && s.Away != nil && s.Away(ctx, a.GroupID, t.OwnerID, d)
	})
	view, err := s.may(ctx, a, "view")
	if err != nil {
		return err
	}
	if !view {
		return ErrNotFound
	}
	if err := s.fillGoal(ctx, me, t); err != nil {
		return err
	}
	if t.Audience == "private" {
		if t.OwnerID == me {
			t.CanAdd, t.CanEdit = true, true
		} else if t.mine != nil {
			t.CanAdd = t.mine.CanAdd
		}
		return nil
	}
	cs, err := s.may(ctx, a, "create_shared")
	if err != nil {
		return err
	}
	t.CanAdd, t.CanEdit = cs || t.OwnerID == me, cs || t.OwnerID == me
	if t.Contribute == "members" {
		t.CanAdd = true
	}
	return nil
}

// fillGoal adds what a shared goal shows: who it is shared with, its milestones and, when the maker allows
// it, each person's own total. When a goal takes contributions from several people and the maker has not turned
// the breakdown on, other people's entries do not say who made them.
func (s *Service) fillGoal(ctx context.Context, me string, t *Tracker) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT member_id, can_add FROM progress_goal_members WHERE tracker_id = ? ORDER BY member_id`, t.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var sh Share
		var add int
		if err := rows.Scan(&sh.Member, &add); err != nil {
			rows.Close()
			return err
		}
		sh.CanAdd = add == 1
		t.SharedWith = append(t.SharedWith, sh)
	}
	rows.Close()
	ms, err := s.DB.QueryContext(ctx, `SELECT label, at FROM progress_milestones WHERE tracker_id = ? ORDER BY position`, t.ID)
	if err != nil {
		return err
	}
	for ms.Next() {
		var m MilestoneRow
		if err := ms.Scan(&m.Label, &m.At); err != nil {
			ms.Close()
			return err
		}
		m.Reached = t.Current >= m.At
		if t.Kind == KindLevel && t.Direction == Down {
			m.Reached = len(t.Entries) > 0 && t.Current <= m.At
		}
		t.Milestones = append(t.Milestones, m)
	}
	ms.Close()
	if t.Breakdown && t.Kind == KindCount {
		tot := map[string]float64{}
		for _, e := range t.Entries {
			tot[e.By] += e.Value
		}
		for m, v := range tot {
			t.Contributions = append(t.Contributions, Contribution{Member: m, Total: v})
		}
		sort.Slice(t.Contributions, func(i, j int) bool { return t.Contributions[i].Member < t.Contributions[j].Member })
	}
	several := len(t.SharedWith) > 0 || t.Contribute == "members"
	if several && !t.Breakdown && t.OwnerID != me {
		for i := range t.Entries {
			if t.Entries[i].By != me {
				t.Entries[i].By = ""
			}
		}
	}
	return nil
}

// summarize works out the current value and the progress to the target.
func summarize(t Tracker) (float64, *float64, bool) {
	var cur float64
	switch t.Kind {
	case KindCount:
		for _, e := range t.Entries {
			cur += e.Value
		}
	default:
		if n := len(t.Entries); n > 0 {
			cur = t.Entries[n-1].Value
		}
	}
	if t.Target == nil {
		return cur, nil, false
	}
	target := *t.Target
	var f float64
	reached := false
	switch {
	case t.Kind == KindCount:
		f = cur / target
		reached = cur >= target
	case t.Direction == Up:
		if target > 0 {
			f = cur / target
		}
		reached = cur >= target
	default: // a level that should come down: measured from the first entry
		if len(t.Entries) == 0 {
			break
		}
		start := t.Entries[0].Value
		if start > target {
			f = (start - cur) / (start - target)
		} else if cur <= target {
			f = 1
		}
		reached = cur <= target
	}
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return cur, &f, reached
}

// streak counts the run of consecutive days with an entry that ends today or yesterday. A day
// with no entry yet does not end the run until the day after, and nothing here ever reports a
// loss: when the run has ended the number is simply 0. A day the owner was away (away says so) neither
// counts nor breaks the run, so a trip does not cost anyone their streak.
func streak(entries []Entry, today string, away func(day string) bool) int {
	days := map[string]bool{}
	for _, e := range entries {
		days[e.Day] = true
	}
	t, err := time.Parse("2006-01-02", today)
	if err != nil {
		return 0
	}
	excused := func(d time.Time) bool { return away != nil && away(d.Format("2006-01-02")) }
	d := t
	if !days[d.Format("2006-01-02")] && !excused(d) {
		d = d.AddDate(0, 0, -1)
	}
	n := 0
	for i := 0; i < 3660; i++ {
		switch {
		case days[d.Format("2006-01-02")]:
			n++
		case excused(d):
		default:
			return n
		}
		d = d.AddDate(0, 0, -1)
	}
	return n
}

// Get returns one tracker the actor can see.
func (s *Service) Get(ctx context.Context, a records.Actor, id string) (Tracker, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return Tracker{}, err
	}
	t, err := s.load(ctx, a, me, id)
	if err != nil {
		return Tracker{}, err
	}
	if err := s.fill(ctx, a, me, &t); err != nil {
		return Tracker{}, err
	}
	return t, nil
}

// List returns the trackers the actor can see: their own private ones and the group's.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Tracker, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return nil, err
	}
	if ok, err := s.may(ctx, a, "view"); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotAllowed
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM progress_trackers WHERE group_id = ? AND archived_at IS NULL AND (audience = 'group' OR owner_id = ? OR id IN (SELECT tracker_id FROM progress_goal_members WHERE member_id = ?)) ORDER BY created_at`, a.GroupID, me, me)
	if err != nil {
		return nil, err
	}
	var idsList []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idsList = append(idsList, id)
	}
	rows.Close()
	out := []Tracker{}
	for _, id := range idsList {
		t, err := s.load(ctx, a, me, id)
		if err != nil {
			continue
		}
		if err := s.fill(ctx, a, me, &t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Audience > out[j].Audience })
	return out, nil
}

// editable returns a tracker the actor can add entries to; edit makes it the right to change the goal itself,
// which a person a goal is shared with, or a member who may only contribute, does not have.
func (s *Service) editable(ctx context.Context, a records.Actor, id string, edit bool) (string, Tracker, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return "", Tracker{}, err
	}
	t, err := s.load(ctx, a, me, id)
	if err != nil {
		return "", Tracker{}, err
	}
	if err := s.fill(ctx, a, me, &t); err != nil {
		return "", Tracker{}, err
	}
	if (edit && !t.CanEdit) || (!edit && !t.CanAdd) {
		return "", Tracker{}, ErrNotAllowed
	}
	return me, t, nil
}

// Update changes a tracker's words and target. Needs the right to edit it.
func (s *Service) Update(ctx context.Context, a records.Actor, id string, in Input) (Tracker, error) {
	me, t, err := s.editable(ctx, a, id, true)
	if err != nil {
		return Tracker{}, err
	}
	in.Shared = t.Audience == "group"
	keepWith, keepMilestones := in.With == nil, in.Milestones == nil
	if keepWith {
		in.With = append([]Share(nil), t.SharedWith...)
	}
	if keepMilestones {
		for _, m := range t.Milestones {
			in.Milestones = append(in.Milestones, Milestone{Label: m.Label, At: m.At})
		}
	}
	if in.Contribute == "" {
		in.Contribute = t.Contribute
	}
	if in.Breakdown == nil {
		in.Breakdown = &t.Breakdown
	}
	if in.Routine == nil {
		in.Routine = &t.Routine
	}
	if in.Chore == nil {
		in.Chore = &t.Chore
	}
	if err := s.checkRoutine(ctx, a.GroupID, *in.Routine); err != nil {
		return Tracker{}, err
	}
	if err := s.checkChore(ctx, a.GroupID, *in.Chore); err != nil {
		return Tracker{}, err
	}
	if err := in.check(); err != nil {
		return Tracker{}, err
	}
	if len(in.With) > 0 && !keepWith {
		if ok, err := s.may(ctx, a, "create_shared"); err != nil {
			return Tracker{}, err
		} else if !ok {
			return Tracker{}, ErrNotAllowed
		}
		if err := s.checkShares(ctx, a, me, in.With); err != nil {
			return Tracker{}, err
		}
	}
	var target any
	if in.Target != nil {
		target = *in.Target
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Tracker{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE progress_trackers SET name = ?, unit = ?, kind = ?, target = ?, direction = ?, deadline = ?, contribute = ?, breakdown = ?, routine_id = ?, chore_id = ? WHERE id = ?`, in.Name, in.Unit, in.Kind, target, in.Direction, in.Deadline, in.Contribute, b2i(*in.Breakdown), *in.Routine, *in.Chore, id); err != nil {
		return Tracker{}, err
	}
	if err := s.writeGoal(ctx, tx, id, in); err != nil {
		return Tracker{}, err
	}
	if err := tx.Commit(); err != nil {
		return Tracker{}, err
	}
	return s.Get(ctx, a, id)
}

// Archive stops showing a tracker without losing its entries.
func (s *Service) Archive(ctx context.Context, a records.Actor, id string) error {
	if _, _, err := s.editable(ctx, a, id, true); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE progress_trackers SET archived_at = ? WHERE id = ?`, s.now().UTC().Format(time.RFC3339), id)
	return err
}

// AddEntry records a value for a day (today when empty). A day never in the future.
func (s *Service) AddEntry(ctx context.Context, a records.Actor, id, day string, value float64, note string) (Tracker, error) {
	me, t, err := s.editable(ctx, a, id, false)
	if err != nil {
		return Tracker{}, err
	}
	today := s.today(ctx, a.GroupID, me)
	if day == "" {
		day = today
	}
	note = strings.TrimSpace(note)
	if !validDay(day) || day > today || math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > 1e9 || len(note) > 200 {
		return Tracker{}, fmt.Errorf("%w: a day that is not in the future, a number, and a note of up to 200 characters", ErrBad)
	}
	if t.Kind == KindCount && value < 0 {
		return Tracker{}, fmt.Errorf("%w: a count adds; take one away by removing the entry", ErrBad)
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO progress_entries (id, tracker_id, day, value, note, by_member, at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ids.New("pe", s.now()), id, day, value, note, me, s.now().UTC().Format(time.RFC3339)); err != nil {
		return Tracker{}, err
	}
	return s.Get(ctx, a, id)
}

// RemoveEntry deletes an entry. The maker and anyone who may edit the goal can remove any entry; a person who
// only contributes can remove their own.
func (s *Service) RemoveEntry(ctx context.Context, a records.Actor, id, entryID string) (Tracker, error) {
	me, t, err := s.editable(ctx, a, id, false)
	if err != nil {
		return Tracker{}, err
	}
	q := `DELETE FROM progress_entries WHERE id = ? AND tracker_id = ?`
	args := []any{entryID, id}
	if !t.CanEdit {
		q += ` AND by_member = ?`
		args = append(args, me)
	}
	res, err := s.DB.ExecContext(ctx, q, args...)
	if err != nil {
		return Tracker{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Tracker{}, ErrNotFound
	}
	return s.Get(ctx, a, id)
}

// today is the person's own date in their home time zone, UTC when unknown.
func (s *Service) today(ctx context.Context, group, member string) string {
	loc := time.UTC
	if s.Zone != nil {
		if z := s.Zone(ctx, group, member); z != "" {
			if l, err := time.LoadLocation(z); err == nil {
				loc = l
			}
		}
	}
	return s.now().In(loc).Format("2006-01-02")
}

// checkRoutine says a linked routine exists in the group. Empty means no link.
func (s *Service) checkRoutine(ctx context.Context, group, routine string) error {
	if routine == "" {
		return nil
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM routines WHERE id = ? AND group_id = ? AND kind = 'routine' AND retired_at IS NULL`, routine, group).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: choose a routine of this group", ErrBad)
	}
	return nil
}

// RoutineDone adds one for the day to each of the member's count trackers that follow the routine. A run counts
// once however often it is ticked and unticked, and nothing is taken away later: a gentle count has no penalty.
func (s *Service) RoutineDone(ctx context.Context, group, member, routineID, runID string, at time.Time) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM progress_trackers WHERE group_id = ? AND owner_id = ? AND routine_id = ? AND kind = 'count' AND archived_at IS NULL`, group, member, routineID)
	if err != nil {
		return err
	}
	var tids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		tids = append(tids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	day := s.today(ctx, group, member)
	for _, id := range tids {
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO progress_entries (id, tracker_id, day, value, note, by_member, at) VALUES (?, ?, ?, 1, 'Routine done', ?, ?)`,
			"pe-run-"+runID+"-"+id, id, day, member, at.UTC().Format(time.RFC3339)); err != nil {
			return err
		}
	}
	return nil
}

// checkChore says a linked chore exists in the group. Empty means no link.
func (s *Service) checkChore(ctx context.Context, group, chore string) error {
	if chore == "" {
		return nil
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM chore_settings WHERE chore_id = ? AND group_id = ? AND retired_at IS NULL`, chore, group).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: choose a chore of this group", ErrBad)
	}
	return nil
}

// ChoreDone adds one for the day to each of the person's count trackers that follow the chore. The completion
// id keeps it to one however often it is replayed.
func (s *Service) ChoreDone(ctx context.Context, group, member, choreID, completionID string, at time.Time) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM progress_trackers WHERE group_id = ? AND owner_id = ? AND chore_id = ? AND kind = 'count' AND archived_at IS NULL`, group, member, choreID)
	if err != nil {
		return err
	}
	var tids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		tids = append(tids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	day := s.today(ctx, group, member)
	for _, id := range tids {
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO progress_entries (id, tracker_id, day, value, note, by_member, at) VALUES (?, ?, ?, 1, 'Chore done', ?, ?)`,
			"pe-chore-"+completionID+"-"+member+"-"+id, id, day, member, at.UTC().Format(time.RFC3339)); err != nil {
			return err
		}
	}
	return nil
}

// ChoreUndone takes back what a completion added: undoing a chore is a correction, not a penalty.
func (s *Service) ChoreUndone(ctx context.Context, completionID string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM progress_entries WHERE id LIKE ? ESCAPE '\'`, "pe-chore-"+strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(completionID)+"-%")
	return err
}
