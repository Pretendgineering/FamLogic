// Package timelines is Timelines (spec 06AM): a visual day of blocks. Blocks may
// run overnight and must not overlap; gaps stay blank. Edits take effect from
// a chosen instant: by default the end of the block now running, so an editor
// never changes an active block without saying so.
package timelines

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area; Tool is the id in the Tools catalog.
const (
	Area = "timelines"
	Tool = "timelines"
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that timeline is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	ErrOff        = errors.New("Timelines are switched off for this group.")
)

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Block is one stretch of the day. Start and End are minutes after midnight; an
// End at or before Start runs past midnight into the next morning.
type Block struct {
	Start     int    `json:"start"`
	End       int    `json:"end"`
	Label     string `json:"label"`
	Emoji     string `json:"emoji,omitempty"`
	Color     string `json:"color,omitempty"`
	RoutineID string `json:"routineId,omitempty"`
}

func (b Block) span() (int, int) {
	e := b.End
	if e <= b.Start {
		e += 1440
	}
	return b.Start, e
}

// Timeline is a reusable day.
type Timeline struct {
	ID         string  `json:"id"`
	OwnerID    string  `json:"ownerId"`
	Name       string  `json:"name"`
	Zone       string  `json:"zone"`
	Audience   string  `json:"audience"`
	Rev        int     `json:"rev"`
	Blocks     []Block `json:"blocks"`
	NextBlocks []Block `json:"nextBlocks,omitempty"`
	NextFrom   string  `json:"nextFrom,omitempty"`
	CanEdit    bool    `json:"canEdit"`
}

// Input saves a timeline. ApplyNow makes the change take effect at once, even
// for a running block; otherwise it takes effect when that block ends.
type Input struct {
	ID       string
	Name     string
	Zone     string
	Shared   bool
	Blocks   []Block
	ApplyNow bool
}

// Check validates blocks: times in range, no overlap (counting overnight wrap).
func Check(blocks []Block) error {
	if len(blocks) > 48 {
		return fmt.Errorf("%w: up to 48 blocks", ErrBad)
	}
	type iv struct{ s, e int }
	var all []iv
	for i, b := range blocks {
		if b.Start < 0 || b.Start > 1439 || b.End < 0 || b.End > 1440 || b.End == b.Start {
			return fmt.Errorf("%w: block %d needs times within a day, ending after it starts or running overnight", ErrBad, i+1)
		}
		if l := strings.TrimSpace(b.Label); l == "" || len(l) > 80 {
			return fmt.Errorf("%w: block %d needs words of up to 80 characters", ErrBad, i+1)
		}
		if b.Color != "" && !colorRe.MatchString(b.Color) {
			return fmt.Errorf("%w: block %d colour is a six-digit hex such as #4477aa", ErrBad, i+1)
		}
		s, e := b.span()
		all = append(all, iv{s, e}, iv{s + 1440, e + 1440}, iv{s - 1440, e - 1440})
	}
	for i := 0; i < len(blocks); i++ {
		s1, e1 := blocks[i].span()
		for j := 0; j < len(all); j++ {
			if j/3 == i {
				continue
			}
			if s1 < all[j].e && all[j].s < e1 {
				return fmt.Errorf("%w: block %d overlaps block %d", ErrBad, i+1, j/3+1)
			}
		}
	}
	return nil
}

// Service runs timelines.
type Service struct {
	DB      *sql.DB
	Allow   records.Authorize
	Enabled func(ctx context.Context, groupID, toolID string) (bool, error)
	Clock   func() time.Time
	// Kinds says which kind of day each of the next days is for a person (profile ids by date). Nil means no
	// day profiles: nothing is looked up and people follow their weekday assignments.
	Kinds func(ctx context.Context, groupID, subject, from string, days int) (map[string]string, error)
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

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

// activeEnd finds when the block running at the instant ends, in the timeline's zone.
func activeEnd(blocks []Block, loc *time.Location, at time.Time) (time.Time, bool) {
	local := at.In(loc)
	min := local.Hour()*60 + local.Minute()
	for _, b := range blocks {
		s, e := b.span()
		for _, shift := range []int{0, -1440} {
			if min >= s+shift && min < e+shift {
				day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
				return day.Add(time.Duration(e+shift) * time.Minute), true
			}
		}
	}
	return time.Time{}, false
}

// Save makes or revises a timeline. Needs create_personal (private) or create_shared.
func (s *Service) Save(ctx context.Context, a records.Actor, in Input) (Timeline, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return Timeline{}, err
	}
	need := "create_personal"
	if in.Shared {
		need = "create_shared"
	}
	if ok, err := s.may(ctx, a, need); err != nil {
		return Timeline{}, err
	} else if !ok {
		return Timeline{}, ErrNotAllowed
	}
	in.Name = strings.TrimSpace(in.Name)
	loc, lerr := time.LoadLocation(in.Zone)
	if in.Name == "" || len(in.Name) > 80 || lerr != nil || in.Zone == "" {
		return Timeline{}, fmt.Errorf("%w: a name and a time zone are needed", ErrBad)
	}
	if err := Check(in.Blocks); err != nil {
		return Timeline{}, err
	}
	sort.Slice(in.Blocks, func(i, j int) bool { return in.Blocks[i].Start < in.Blocks[j].Start })
	blocks, _ := json.Marshal(in.Blocks)
	if in.Blocks == nil {
		blocks = []byte("[]")
	}
	now := s.now()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Timeline{}, err
	}
	defer tx.Rollback()
	rev := 1
	from := now
	if in.ID == "" {
		from = time.Unix(0, 0) // the first revision always applies
		in.ID = ids.New("tl", now)
		aud := "private"
		if in.Shared {
			aud = "group"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO timelines (id, group_id, owner_id, name, zone, audience, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, in.ID, a.GroupID, me, in.Name, in.Zone, aud, ts(now)); err != nil {
			return Timeline{}, err
		}
	} else {
		var owner, aud, zone string
		if err := tx.QueryRowContext(ctx, `SELECT owner_id, audience, zone FROM timelines WHERE id = ? AND group_id = ? AND retired_at IS NULL`, in.ID, a.GroupID).Scan(&owner, &aud, &zone); err != nil {
			return Timeline{}, ErrNotFound
		}
		if owner != me && aud != "group" {
			return Timeline{}, ErrNotFound
		}
		if owner != me {
			if ok, err := s.may(ctx, a, "create_shared"); err != nil {
				return Timeline{}, err
			} else if !ok {
				return Timeline{}, ErrNotAllowed
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE timelines SET name = ?, zone = ? WHERE id = ?`, in.Name, in.Zone, in.ID); err != nil {
			return Timeline{}, err
		}
		var cur int
		var curBlocks string
		if err := tx.QueryRowContext(ctx, `SELECT rev, blocks FROM timeline_revisions WHERE timeline_id = ? AND effective_from <= ? ORDER BY rev DESC LIMIT 1`, in.ID, ts(now)).Scan(&cur, &curBlocks); err != nil {
			return Timeline{}, err
		}
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(rev), 0) FROM timeline_revisions WHERE timeline_id = ?`, in.ID).Scan(&rev)
		rev++
		// A later revision that has not begun yet is replaced by this one.
		if _, err := tx.ExecContext(ctx, `DELETE FROM timeline_revisions WHERE timeline_id = ? AND effective_from > ?`, in.ID, ts(now)); err != nil {
			return Timeline{}, err
		}
		if !in.ApplyNow {
			var old []Block
			_ = json.Unmarshal([]byte(curBlocks), &old)
			l2, _ := time.LoadLocation(zone)
			if end, ok := activeEnd(old, l2, now); ok {
				from = end
			}
		}
	}
	_ = loc
	if _, err := tx.ExecContext(ctx, `INSERT INTO timeline_revisions (timeline_id, rev, effective_from, blocks, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?)`, in.ID, rev, ts(from), string(blocks), me, ts(now)); err != nil {
		return Timeline{}, err
	}
	if err := tx.Commit(); err != nil {
		return Timeline{}, err
	}
	return s.Get(ctx, a, in.ID)
}

func (s *Service) visible(ctx context.Context, me, id, owner, aud string) bool {
	if owner == me || aud == "group" {
		return true
	}
	var n int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM timeline_assignments WHERE timeline_id = ? AND subject = ?`, id, me).Scan(&n)
	return n > 0
}

// Get returns one timeline as it stands now, with any change waiting to begin.
func (s *Service) Get(ctx context.Context, a records.Actor, id string) (Timeline, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return Timeline{}, err
	}
	if ok, err := s.may(ctx, a, "view"); err != nil {
		return Timeline{}, err
	} else if !ok {
		return Timeline{}, ErrNotAllowed
	}
	var t Timeline
	var retired sql.NullString
	err = s.DB.QueryRowContext(ctx, `SELECT id, owner_id, name, zone, audience, retired_at FROM timelines WHERE id = ? AND group_id = ?`, id, a.GroupID).Scan(&t.ID, &t.OwnerID, &t.Name, &t.Zone, &t.Audience, &retired)
	if errors.Is(err, sql.ErrNoRows) || retired.Valid || (err == nil && !s.visible(ctx, me, t.ID, t.OwnerID, t.Audience)) {
		return Timeline{}, ErrNotFound
	}
	if err != nil {
		return Timeline{}, err
	}
	var blocks string
	if err := s.DB.QueryRowContext(ctx, `SELECT rev, blocks FROM timeline_revisions WHERE timeline_id = ? AND effective_from <= ? ORDER BY rev DESC LIMIT 1`, id, ts(s.now())).Scan(&t.Rev, &blocks); err != nil {
		return Timeline{}, err
	}
	_ = json.Unmarshal([]byte(blocks), &t.Blocks)
	if t.Blocks == nil {
		t.Blocks = []Block{}
	}
	var nb, from string
	if err := s.DB.QueryRowContext(ctx, `SELECT blocks, effective_from FROM timeline_revisions WHERE timeline_id = ? AND effective_from > ? ORDER BY rev DESC LIMIT 1`, id, ts(s.now())).Scan(&nb, &from); err == nil {
		_ = json.Unmarshal([]byte(nb), &t.NextBlocks)
		t.NextFrom = from
	}
	t.CanEdit = t.OwnerID == me
	if !t.CanEdit && t.Audience == "group" {
		t.CanEdit, _ = s.may(ctx, a, "create_shared")
	}
	return t, nil
}

// List shows the timelines I own, those shown to the group, and those assigned to me.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Timeline, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM timelines WHERE group_id = ? AND retired_at IS NULL ORDER BY created_at, id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	var list []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, id)
	}
	rows.Close()
	out := []Timeline{}
	for _, id := range list {
		t, err := s.Get(ctx, a, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// Retire removes a timeline from use, keeping its history. Its owner, or a
// shared timeline's editors.
func (s *Service) Retire(ctx context.Context, a records.Actor, id string) error {
	t, err := s.Get(ctx, a, id)
	if err != nil {
		return err
	}
	if !t.CanEdit {
		return ErrNotAllowed
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM timeline_assignments WHERE timeline_id = ?`, id); err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE timelines SET retired_at = ? WHERE id = ?`, ts(s.now()), id)
	return err
}

// Assign makes a person or shared display follow a timeline on the given
// weekdays (0 is Monday). An empty list stops them following it. Assigning
// to oneself needs create_personal; to anyone else, assign.
func (s *Service) Assign(ctx context.Context, a records.Actor, id, subject string, weekdays []int) error {
	me, err := s.gate(ctx, a)
	if err != nil {
		return err
	}
	if _, err := s.Get(ctx, a, id); err != nil {
		return err
	}
	need := "assign"
	if subject == me {
		need = "create_personal"
	}
	if ok, err := s.may(ctx, a, need); err != nil {
		return err
	} else if !ok {
		return ErrNotAllowed
	}
	if strings.HasPrefix(subject, "display:") {
		if len(subject) < 9 || len(subject) > 88 {
			return fmt.Errorf("%w: a display needs a name", ErrBad)
		}
	} else {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, subject, a.GroupID).Scan(&n); err != nil || n != 1 {
			return ErrNotFound
		}
	}
	for _, d := range weekdays {
		if d < 0 || d > 6 {
			return fmt.Errorf("%w: days are 0 for Monday to 6 for Sunday", ErrBad)
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM timeline_assignments WHERE group_id = ? AND subject = ? AND timeline_id = ?`, a.GroupID, subject, id); err != nil {
		return err
	}
	for _, d := range weekdays {
		if _, err := tx.ExecContext(ctx, `INSERT INTO timeline_assignments (group_id, subject, weekday, timeline_id) VALUES (?, ?, ?, ?)
			ON CONFLICT (group_id, subject, weekday) DO UPDATE SET timeline_id = excluded.timeline_id`, a.GroupID, subject, d, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AssignKinds sets the kinds of day on which a person follows a timeline, in place of their weekday
// assignment. An empty list stops them. The same permission as Assign: oneself needs create_personal,
// anyone else assign. A person follows one timeline per kind of day.
func (s *Service) AssignKinds(ctx context.Context, a records.Actor, id, subject string, kinds []string) error {
	me, err := s.gate(ctx, a)
	if err != nil {
		return err
	}
	if _, err := s.Get(ctx, a, id); err != nil {
		return err
	}
	need := "assign"
	if subject == me {
		need = "create_personal"
	}
	if ok, err := s.may(ctx, a, need); err != nil {
		return err
	} else if !ok {
		return ErrNotAllowed
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, subject, a.GroupID).Scan(&n); err != nil || n != 1 {
		return ErrNotFound
	}
	for _, k := range kinds {
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM day_profiles WHERE id = ? AND group_id = ? AND retired_at IS NULL`, k, a.GroupID).Scan(&n); err != nil || n != 1 {
			return fmt.Errorf("%w: that kind of day does not exist", ErrBad)
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM timeline_kind_assignments WHERE group_id = ? AND subject = ? AND timeline_id = ?`, a.GroupID, subject, id); err != nil {
		return err
	}
	for _, k := range kinds {
		if _, err := tx.ExecContext(ctx, `INSERT INTO timeline_kind_assignments (group_id, subject, profile_id, timeline_id) VALUES (?, ?, ?, ?)
			ON CONFLICT (group_id, subject, profile_id) DO UPDATE SET timeline_id = excluded.timeline_id`, a.GroupID, subject, k, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// KindAssignments lists who follows a timeline on which kinds of day (profile ids). Needs the assign grant.
func (s *Service) KindAssignments(ctx context.Context, a records.Actor, id string) (map[string][]string, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return nil, err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotAllowed
	}
	if _, err := s.Get(ctx, a, id); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT x.subject, x.profile_id FROM timeline_kind_assignments x
		JOIN day_profiles p ON p.id = x.profile_id AND p.retired_at IS NULL WHERE x.group_id = ? AND x.timeline_id = ? ORDER BY x.subject, x.profile_id`, a.GroupID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var sub, k string
		if err := rows.Scan(&sub, &k); err != nil {
			return nil, err
		}
		out[sub] = append(out[sub], k)
	}
	return out, rows.Err()
}

// Assignments lists who follows a timeline on which weekdays. Needs the assign grant.
func (s *Service) Assignments(ctx context.Context, a records.Actor, id string) (map[string][]int, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return nil, err
	}
	if ok, err := s.may(ctx, a, "assign"); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotAllowed
	}
	if _, err := s.Get(ctx, a, id); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT subject, weekday FROM timeline_assignments WHERE group_id = ? AND timeline_id = ? ORDER BY subject, weekday`, a.GroupID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]int{}
	for rows.Next() {
		var sub string
		var d int
		if err := rows.Scan(&sub, &d); err != nil {
			return nil, err
		}
		out[sub] = append(out[sub], d)
	}
	return out, rows.Err()
}

// NowView is what a person's timeline says at an instant.
type NowView struct {
	TimelineID string `json:"timelineId,omitempty"`
	Name       string `json:"name,omitempty"`
	Zone       string `json:"zone,omitempty"`
	Current    *Block `json:"current,omitempty"`
	Next       *Block `json:"next,omitempty"`
	// Minute is the minute of the local day, for the marker.
	Minute int `json:"minute"`
}

// Now says which block a person (or display) is in and which is next, following
// their assignment for the local weekday. Overnight blocks carry across midnight
// and use the weekday the block began on. Gaps are blank, with no current block.
func (s *Service) Now(ctx context.Context, a records.Actor, subject string, at time.Time) (NowView, error) {
	me, err := s.gate(ctx, a)
	if err != nil {
		return NowView{}, err
	}
	if subject == "" {
		subject = me
	}
	if subject != me {
		if ok, err := s.may(ctx, a, "assign"); err != nil {
			return NowView{}, err
		} else if !ok {
			return NowView{}, ErrNotAllowed
		}
	} else if ok, err := s.may(ctx, a, "view"); err != nil {
		return NowView{}, err
	} else if !ok {
		return NowView{}, ErrNotAllowed
	}
	zone := "UTC"
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id, t.zone FROM timeline_assignments x JOIN timelines t ON t.id = x.timeline_id WHERE x.group_id = ? AND x.subject = ? AND t.retired_at IS NULL LIMIT 1`, a.GroupID, subject)
	if err == nil {
		if rows.Next() {
			var id string
			_ = rows.Scan(&id, &zone)
		}
		rows.Close()
	}
	loc, _ := time.LoadLocation(zone)
	local := at.In(loc)
	weekday := (int(local.Weekday()) + 6) % 7
	min := local.Hour()*60 + local.Minute()
	view := NowView{Minute: min, Zone: zone}
	// The kind of day for today and yesterday, when the person has any day profiles in use.
	kindOn := map[string]string{}
	if s.Kinds != nil && !strings.HasPrefix(subject, "display:") {
		var has int
		_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM timeline_kind_assignments WHERE group_id = ? AND subject = ?`, a.GroupID, subject).Scan(&has)
		if has > 0 {
			if m, err := s.Kinds(ctx, a.GroupID, subject, local.AddDate(0, 0, -1).Format("2006-01-02"), 2); err == nil {
				kindOn = m
			}
		}
	}
	pick := func(day int) (string, string, string) {
		var id, name, z string
		// day is the weekday asked for: today's, or yesterday's for an overnight block.
		date := local.Format("2006-01-02")
		if day != weekday {
			date = local.AddDate(0, 0, -1).Format("2006-01-02")
		}
		if k := kindOn[date]; k != "" {
			if err := s.DB.QueryRowContext(ctx, `SELECT t.id, t.name, t.zone FROM timeline_kind_assignments x JOIN timelines t ON t.id = x.timeline_id WHERE x.group_id = ? AND x.subject = ? AND x.profile_id = ? AND t.retired_at IS NULL`, a.GroupID, subject, k).Scan(&id, &name, &z); err == nil {
				return id, name, z
			}
		}
		_ = s.DB.QueryRowContext(ctx, `SELECT t.id, t.name, t.zone FROM timeline_assignments x JOIN timelines t ON t.id = x.timeline_id WHERE x.group_id = ? AND x.subject = ? AND x.weekday = ? AND t.retired_at IS NULL`, a.GroupID, subject, day).Scan(&id, &name, &z)
		return id, name, z
	}
	blocksAt := func(id string, when time.Time) []Block {
		var raw string
		if err := s.DB.QueryRowContext(ctx, `SELECT blocks FROM timeline_revisions WHERE timeline_id = ? AND effective_from <= ? ORDER BY rev DESC LIMIT 1`, id, ts(when)).Scan(&raw); err != nil {
			return nil
		}
		var b []Block
		_ = json.Unmarshal([]byte(raw), &b)
		return b
	}
	// An overnight block that began yesterday may still be running.
	if id, name, _ := pick((weekday + 6) % 7); id != "" {
		for _, b := range blocksAt(id, at) {
			if s0, e := b.span(); e > 1440 && min < e-1440 && s0 < 1440 {
				bb := b
				view.TimelineID, view.Name, view.Current = id, name, &bb
			}
		}
	}
	if id, name, _ := pick(weekday); id != "" {
		bl := blocksAt(id, at)
		if view.TimelineID == "" {
			view.TimelineID, view.Name = id, name
		}
		sort.Slice(bl, func(i, j int) bool { return bl[i].Start < bl[j].Start })
		for i := range bl {
			b := bl[i]
			if view.Current == nil && min >= b.Start && (b.End > b.Start && min < b.End || b.End <= b.Start) {
				view.Current = &b
			} else if b.Start > min && view.Next == nil {
				view.Next = &b
			}
		}
	}
	return view, nil
}

// ScreenFollowing is the Timeline a shared screen has been given for today, set by
// assigning a timeline to "display:<screen id>" on some weekdays. Today is read in
// the timeline's own zone. It answers "" when the screen has none for today, and the
// caller then keeps the Timeline its profile names.
func (s *Service) ScreenFollowing(ctx context.Context, groupID, screenID string, at time.Time) (string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id, t.zone, x.weekday FROM timeline_assignments x JOIN timelines t ON t.id = x.timeline_id
		WHERE x.group_id = ? AND x.subject = ? AND t.retired_at IS NULL AND t.audience = 'group' ORDER BY x.weekday, t.id`, groupID, "display:"+screenID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var id, zone string
		var weekday int
		if err := rows.Scan(&id, &zone, &weekday); err != nil {
			return "", err
		}
		loc, err := time.LoadLocation(zone)
		if err != nil {
			loc = time.UTC
		}
		if (int(at.In(loc).Weekday())+6)%7 == weekday {
			return id, nil
		}
	}
	return "", rows.Err()
}

// ScreenTimeline is a Timeline shared with the whole group, as a shared screen shows
// it on its day bar: the day as it stands now, with no owner, no waiting change, no
// linked routines and no edit rights. It runs with no account, so the caller must
// already have checked that this is the timeline the screen's profile names. A
// timeline that is not shared with the group, or is gone, is "not found".
func (s *Service) ScreenTimeline(ctx context.Context, groupID, id string) (Timeline, error) {
	var t Timeline
	var retired sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, zone, audience, retired_at FROM timelines WHERE id = ? AND group_id = ?`, id, groupID).Scan(&t.ID, &t.Name, &t.Zone, &t.Audience, &retired)
	if errors.Is(err, sql.ErrNoRows) || retired.Valid || (err == nil && t.Audience != "group") {
		return Timeline{}, ErrNotFound
	}
	if err != nil {
		return Timeline{}, err
	}
	var blocks string
	if err := s.DB.QueryRowContext(ctx, `SELECT rev, blocks FROM timeline_revisions WHERE timeline_id = ? AND effective_from <= ? ORDER BY rev DESC LIMIT 1`, id, ts(s.now())).Scan(&t.Rev, &blocks); err != nil {
		return Timeline{}, err
	}
	_ = json.Unmarshal([]byte(blocks), &t.Blocks)
	out := make([]Block, 0, len(t.Blocks))
	for _, b := range t.Blocks {
		b.RoutineID = ""
		out = append(out, b)
	}
	t.Blocks = out
	return t, nil
}
