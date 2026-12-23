package feed

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"time"
)

// Memories are posts from earlier years that fall on today's date, shown to the person who may read
// them under today's access rules (spec 06N). A person can turn them off, or hide one post, one
// person's posts or one day of the year; hiding only changes that person's own Memories and never
// touches a post.

// MaxMemories is the most posts one day's Memories shows, and MaxHidden the most things one person hides.
const (
	MaxMemories = 10
	MaxHidden   = 200
)

var (
	idPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	datePattern = regexp.MustCompile(`^(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$`)
)

// MemorySettings is one person's own Memories choices.
type MemorySettings struct {
	Enabled      bool
	HiddenPosts  []string
	HiddenPeople []string // membership ids
	HiddenDates  []string // MM-DD
}

// MemoryList is a day's Memories for one person.
type MemoryList struct {
	Enabled bool
	Posts   []Post
}

func (s *Service) memorySettings(ctx context.Context, me string) (MemorySettings, error) {
	out := MemorySettings{Enabled: true, HiddenPosts: []string{}, HiddenPeople: []string{}, HiddenDates: []string{}}
	if s.DB == nil {
		return out, nil
	}
	var en int
	switch err := s.DB.QueryRowContext(ctx, `SELECT enabled FROM feed_memory_prefs WHERE membership_id = ?`, me).Scan(&en); {
	case err == nil:
		out.Enabled = en == 1
	case err.Error() == "sql: no rows in result set":
	default:
		return out, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT kind, value FROM feed_memory_hidden WHERE membership_id = ? ORDER BY kind, value`, me)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return out, err
		}
		switch k {
		case "post":
			out.HiddenPosts = append(out.HiddenPosts, v)
		case "person":
			out.HiddenPeople = append(out.HiddenPeople, v)
		case "date":
			out.HiddenDates = append(out.HiddenDates, v)
		}
	}
	return out, rows.Err()
}

// MemorySettings returns the person's own Memories choices. Anyone who may read the Feed has them.
func (s *Service) MemorySettings(ctx context.Context, a Actor) (MemorySettings, error) {
	if ok, err := s.Records.Allowed(ctx, a, Family, "view"); err != nil {
		return MemorySettings{}, err
	} else if !ok {
		return MemorySettings{}, ErrNotAllowed
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return MemorySettings{}, err
	}
	return s.memorySettings(ctx, me)
}

// SetMemorySettings replaces the person's own Memories choices.
func (s *Service) SetMemorySettings(ctx context.Context, a Actor, in MemorySettings) (MemorySettings, error) {
	if s.DB == nil {
		return MemorySettings{}, ErrBad
	}
	if ok, err := s.Records.Allowed(ctx, a, Family, "view"); err != nil {
		return MemorySettings{}, err
	} else if !ok {
		return MemorySettings{}, ErrNotAllowed
	}
	if len(in.HiddenPosts)+len(in.HiddenPeople)+len(in.HiddenDates) > MaxHidden {
		return MemorySettings{}, fmt.Errorf("%w: at most %d things can be hidden", ErrBad, MaxHidden)
	}
	for _, v := range in.HiddenPosts {
		if !idPattern.MatchString(v) {
			return MemorySettings{}, fmt.Errorf("%w: a post id is not valid", ErrBad)
		}
	}
	for _, v := range in.HiddenPeople {
		if !idPattern.MatchString(v) {
			return MemorySettings{}, fmt.Errorf("%w: a person id is not valid", ErrBad)
		}
	}
	for _, v := range in.HiddenDates {
		if !datePattern.MatchString(v) {
			return MemorySettings{}, fmt.Errorf("%w: a day is written month-day, such as 12-25", ErrBad)
		}
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return MemorySettings{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return MemorySettings{}, err
	}
	defer tx.Rollback()
	en := 0
	if in.Enabled {
		en = 1
	}
	at := s.now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, `INSERT INTO feed_memory_prefs (membership_id, enabled, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (membership_id) DO UPDATE SET enabled = excluded.enabled, updated_at = excluded.updated_at`, me, en, at); err != nil {
		return MemorySettings{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM feed_memory_hidden WHERE membership_id = ?`, me); err != nil {
		return MemorySettings{}, err
	}
	for kind, vals := range map[string][]string{"post": in.HiddenPosts, "person": in.HiddenPeople, "date": in.HiddenDates} {
		for _, v := range vals {
			if _, err := tx.ExecContext(ctx, `INSERT INTO feed_memory_hidden (membership_id, kind, value) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, me, kind, v); err != nil {
				return MemorySettings{}, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return MemorySettings{}, err
	}
	return s.memorySettings(ctx, me)
}

// Memories returns the posts from earlier years that fall on the given date (written year-month-day,
// the person's own today), newest year first. Posts are read under today's access rules like the
// Feed itself, an expired post is left out, and nothing the person hid is shown. A person who turned
// Memories off gets none. zone is the person's time zone, so a late post is not counted on the wrong day.
func (s *Service) Memories(ctx context.Context, a Actor, date, zone string) (MemoryList, error) {
	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		return MemoryList{}, fmt.Errorf("%w: give the date as year-month-day", ErrBad)
	}
	loc := time.UTC
	if zone != "" {
		if loc, err = time.LoadLocation(zone); err != nil {
			return MemoryList{}, fmt.Errorf("%w: that time zone is not known", ErrBad)
		}
	}
	set, err := s.MemorySettings(ctx, a)
	if err != nil {
		return MemoryList{}, err
	}
	out := MemoryList{Enabled: set.Enabled, Posts: []Post{}}
	if !set.Enabled {
		return out, nil
	}
	md := day.Format("01-02")
	for _, h := range set.HiddenDates {
		if h == md {
			return out, nil
		}
	}
	hidPost, hidPerson := map[string]bool{}, map[string]bool{}
	for _, v := range set.HiddenPosts {
		hidPost[v] = true
	}
	for _, v := range set.HiddenPeople {
		hidPerson[v] = true
	}
	posts, err := s.readable(ctx, a, time.Time{})
	if err != nil {
		return MemoryList{}, err
	}
	for _, p := range posts {
		t := p.Posted.In(loc)
		if t.Format("01-02") != md || t.Year() >= day.Year() || hidPost[p.ID] || hidPerson[p.Author] {
			continue
		}
		out.Posts = append(out.Posts, p)
	}
	sort.SliceStable(out.Posts, func(i, j int) bool { return out.Posts[i].Posted.After(out.Posts[j].Posted) })
	if len(out.Posts) > MaxMemories {
		out.Posts = out.Posts[:MaxMemories]
	}
	return out, nil
}
