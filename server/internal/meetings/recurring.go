package meetings

import (
	"context"
	"fmt"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Standing is a recurring agenda item: it is added to every new meeting, once.
type Standing struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Settings is the group's meeting setup: recurring agenda items and, optionally,
// the chore whose rotation says who chairs.
type Settings struct {
	ID         string     `json:"id"`
	Revision   int        `json:"revision"`
	ChairChore string     `json:"chairChore"`
	Standing   []Standing `json:"standing"`
}

// SettingsInput saves the setup.
type SettingsInput struct {
	ChairChore string
	Standing   []Standing
}

func (s *Service) settingsRecord(ctx context.Context, a records.Actor) (records.Record, bool, error) {
	rs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return records.Record{}, false, err
	}
	for _, r := range rs {
		if str(r.Payload, "type") == typeSettings {
			return r, true, nil
		}
	}
	return records.Record{}, false, nil
}

func settingsOf(r records.Record) Settings {
	out := Settings{ID: r.ID, Revision: r.Revision, ChairChore: str(r.Payload, "chair_chore"), Standing: []Standing{}}
	for _, x := range anyList(r.Payload["standing"]) {
		m, _ := x.(map[string]any)
		out.Standing = append(out.Standing, Standing{ID: str(m, "id"), Title: str(m, "title"), Text: str(m, "text")})
	}
	return out
}

// Settings returns the group's meeting setup (empty until someone saves one).
func (s *Service) Settings(ctx context.Context, a records.Actor) (Settings, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return Settings{}, err
	}
	r, ok, err := s.settingsRecord(ctx, a)
	if err != nil || !ok {
		return Settings{Standing: []Standing{}}, err
	}
	return settingsOf(r), nil
}

// SaveSettings sets the recurring agenda items and the chair rotation. It needs the
// right to edit shared meetings. A topic's id is kept so a rename is not a new item.
func (s *Service) SaveSettings(ctx context.Context, a records.Actor, base int, in SettingsInput, changeID string) (Settings, error) {
	if _, err := s.gate(ctx, a); err != nil {
		return Settings{}, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return Settings{}, ErrNotAllowed
	}
	if len(in.Standing) > 20 {
		return Settings{}, fmt.Errorf("%w: up to 20 recurring items", ErrBad)
	}
	standing := make([]any, 0, len(in.Standing))
	for _, it := range in.Standing {
		if t := strings.TrimSpace(it.Title); t == "" || !validText(t, 120) || !validText(it.Text, 4000) {
			return Settings{}, fmt.Errorf("%w: give each recurring item a title of up to 120 characters", ErrBad)
		}
		id := it.ID
		if id == "" {
			id = ids.New("mts", s.now())
		}
		standing = append(standing, map[string]any{"id": id, "title": strings.TrimSpace(it.Title), "text": it.Text})
	}
	if in.ChairChore != "" {
		if s.Rotation == nil {
			return Settings{}, fmt.Errorf("%w: a rotating chair is not available here", ErrBad)
		}
		if _, err := s.Rotation.PreviewTurns(ctx, a, in.ChairChore, nil); err != nil {
			return Settings{}, fmt.Errorf("%w: pick a chore the group has, one that is not retired", ErrBad)
		}
	}
	payload := map[string]any{"type": typeSettings, "chair_chore": in.ChairChore, "standing": standing}
	r, ok, err := s.settingsRecord(ctx, a)
	if err != nil {
		return Settings{}, err
	}
	if !ok {
		rec, err := s.create(ctx, a, payload, changeID)
		if err != nil {
			return Settings{}, err
		}
		return settingsOf(rec), nil
	}
	res, err := s.Records.Update(ctx, a, r.ID, base, payload, changeID)
	if err != nil {
		return Settings{}, err
	}
	return settingsOf(res.Record), nil
}

// compose builds the topics of a new meeting: recurring items first, then topics
// carried over from a skipped meeting, then the ones written for this meeting. A
// recurring item whose title is already on the agenda is not added again. It
// returns the ids of the skipped meetings whose topics were carried, so they are
// marked and never carried twice, and the chair for the date.
func (s *Service) compose(ctx context.Context, a records.Actor, mem string, in Input) (items []any, skipped []records.Record, chair string, err error) {
	set := Settings{Standing: []Standing{}}
	if r, ok, e := s.settingsRecord(ctx, a); e != nil {
		return nil, nil, "", e
	} else if ok {
		set = settingsOf(r)
	}
	seen := map[string]bool{}
	for _, it := range in.Items {
		seen[strings.ToLower(strings.TrimSpace(it.Title))] = true
	}
	for _, st := range set.Standing {
		key := strings.ToLower(strings.TrimSpace(st.Title))
		if seen[key] {
			continue
		}
		seen[key] = true
		items = append(items, map[string]any{"id": ids.New("mti", s.now()), "title": st.Title, "text": st.Text, "notes": "", "jobs": []any{}, "standing": st.ID, "carried": false})
	}
	// Topics of the latest meeting whose date passed without it being started move over, once.
	cutoff := in.Scheduled
	if cutoff == "" {
		cutoff = s.now().Format("2006-01-02")
	}
	rs, e := s.Records.List(ctx, a, Family)
	if e != nil {
		return nil, nil, "", e
	}
	for _, r := range rs {
		if str(r.Payload, "type") == typeSettings || str(r.Payload, "state") != StatePlanned {
			continue
		}
		if d := str(r.Payload, "scheduled"); d == "" || d >= cutoff {
			continue
		}
		skipped = append(skipped, r)
		for _, it := range itemsOf(r.Payload["items"]) {
			key := strings.ToLower(strings.TrimSpace(it.Title))
			if it.Standing != "" || seen[key] {
				continue // recurring items come back by themselves; no duplicates
			}
			seen[key] = true
			jobs := make([]any, 0, len(it.Jobs))
			for _, j := range it.Jobs {
				jobs = append(jobs, map[string]any{"id": ids.New("mtj", s.now()), "text": j.Text, "assignee": j.Assignee, "due": j.Due, "task": false})
			}
			items = append(items, map[string]any{"id": ids.New("mti", s.now()), "title": it.Title, "text": it.Text, "notes": it.Notes, "jobs": jobs, "standing": "", "carried": true})
		}
	}
	chair = mem
	if set.ChairChore != "" && s.Rotation != nil && in.Scheduled != "" {
		if who, e := s.Rotation.PreviewTurns(ctx, a, set.ChairChore, []string{in.Scheduled}); e == nil && len(who) == 1 && who[0] != "" {
			chair = who[0]
		}
	}
	return items, skipped, chair, nil
}

// Next is the meeting a Home tile points at: one under way, else the soonest planned
// meeting dated today or later, else a planned one with no date. Meetings the actor
// cannot see, finished and skipped ones never count. today is "2026-12-22".
func (s *Service) Next(ctx context.Context, a records.Actor, today string) (*Meeting, error) {
	list, err := s.List(ctx, a)
	if err != nil {
		return nil, err
	}
	var best *Meeting
	rank := func(m Meeting) (int, string) {
		switch {
		case m.State == StateRunning:
			return 0, ""
		case m.State == StatePlanned && m.Scheduled != "" && m.Scheduled >= today:
			return 1, m.Scheduled
		case m.State == StatePlanned && m.Scheduled == "":
			return 2, ""
		}
		return 9, ""
	}
	for i := range list {
		r, d := rank(list[i])
		if r == 9 {
			continue
		}
		if best == nil {
			best = &list[i]
			continue
		}
		br, bd := rank(*best)
		if r < br || (r == br && d < bd) {
			best = &list[i]
		}
	}
	return best, nil
}
