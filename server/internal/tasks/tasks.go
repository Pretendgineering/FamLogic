// Package tasks is the task model: one record structure with four kinds (single
// task, checklist, chore, routine) whose kind is worked out from what the record
// holds, never stored separately (spec 06T, 06U). Records live in the common
// record store, so audience, revisions, the recycle bin and the change feed all
// apply. Recurrence is stored here and run by the jobs engine (S13).
package tasks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Family is the record family and the permission area.
const Family = "tasks"

// Kinds, derived (06T).
const (
	KindSingle    = "single"
	KindChecklist = "checklist"
	KindChore     = "chore"
	KindRoutine   = "routine"
)

// Priorities and statuses.
const (
	StatusOpen = "open"
	StatusDone = "done"
)

var priorities = map[string]bool{"low": true, "normal": true, "high": true, "urgent": true}

// Errors, safe to show.
var (
	ErrBad        = errors.New("that task is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Item is one checklist item or routine step.
type Item struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Done bool   `json:"done"`
	// By and At say who checked it and when; empty while unchecked.
	By string `json:"by,omitempty"`
	At string `json:"at,omitempty"`
	// Via names the agent credential that ticked it, when a credential did.
	Via string `json:"via,omitempty"`
}

// Entry is one line of a task's history.
type Entry struct {
	At     string `json:"at"`
	By     string `json:"by"` // membership id
	Action string `json:"action"`
	Note   string `json:"note,omitempty"`
	// Via names the agent credential the change came through, when it was not a person acting directly.
	Via string `json:"via,omitempty"`
}

// Recurrence is stored as the person set it; S13 interprets the rule.
type Recurrence struct {
	Rule string `json:"rule"`
}

// Task is a task as its reader sees it.
type Task struct {
	ID            string
	Revision      int
	Kind          string
	Title         string
	Notes         string
	Priority      string
	Status        string
	Start, Due    string
	Assignees     []string
	Items         []Item
	Recurrence    *Recurrence
	Prerequisites []string
	// Reminders are minutes before the due time; OnlyKinds and ExceptKinds optionally hold a reminder back from someone whose kind of day does not fit (Proposed).
	Reminders              []int
	OnlyKinds, ExceptKinds []string
	// PlaceID ties the task to a saved place: arriving there while it is open reminds its people (Proposed).
	PlaceID     string
	Owner       string
	Private     bool
	Audience    policy.Audience
	CompletedAt string
	CompletedBy string
	History     []Entry
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Service stores and changes tasks.
type Service struct {
	DB      *sql.DB
	Records *records.Service
	Allow   records.Authorize
	Now     func() time.Time
	// Notify sends reminders; nil turns them off. Kind says a person's kind of day on a date; nil means reminders never wait for it.
	Notify Notifier
	Kind   func(ctx context.Context, group, subject, date string) (kind, setBy string, err error)
	// Zone is a person's home time zone (an IANA name); nil or empty means UTC. It decides which day a due time falls on for that person.
	Zone func(ctx context.Context, group, member string) string
	// PlaceKnown says whether a person may see a saved place, so a task is only tied to one they can. Nil accepts none.
	PlaceKnown func(ctx context.Context, a records.Actor, place string) bool
	// ChoreFor says whether a task is a chore and whether it is still to do for a person right now. A chore tied to a place is
	// reminded on arrival only for the person who has an open occurrence to do. Nil treats every task as an ordinary one.
	ChoreFor func(ctx context.Context, group, taskID, member string) (isChore, mine bool)
	// Events hears that a task was made or finished, by id and kind only; nil turns it off.
	Events interface {
		Emit(ctx context.Context, groupID, kind, recordID string)
	}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Actor is who is acting, in one group.
type Actor = records.Actor

// Membership returns the actor's membership id in the group.
func (s *Service) membership(ctx context.Context, a Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

// KindOf derives the kind from what a task holds (06T): recurrence makes it a
// chore, steps on top make it a routine, steps alone make it a checklist.
func KindOf(hasRecurrence bool, items int) string {
	switch {
	case hasRecurrence && items > 0:
		return KindRoutine
	case hasRecurrence:
		return KindChore
	case items > 0:
		return KindChecklist
	}
	return KindSingle
}

// CreateInput is a new task. Only the title is required.
type CreateInput struct {
	Title                  string
	Notes                  string
	Priority               string
	Start, Due             string
	Assignees              []string
	Items                  []string
	Recurrence             *Recurrence
	Reminders              []int
	OnlyKinds, ExceptKinds []string
	PlaceID                string
	// Audience is nil for a private task when nobody is assigned. Anything shared
	// is named here, or follows from assigning people.
	Audience *policy.Audience
	ChangeID string
}

func validTime(s string) bool {
	if s == "" {
		return true
	}
	_, err := time.Parse(time.RFC3339, s)
	return err == nil
}

func validText(s string, max int) bool {
	return utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}

func (in CreateInput) check() error {
	t := strings.TrimSpace(in.Title)
	if t == "" || !validText(t, 200) || !validText(in.Notes, 20000) {
		return fmt.Errorf("%w: give it a title of up to 200 characters", ErrBad)
	}
	if in.Priority != "" && !priorities[in.Priority] {
		return fmt.Errorf("%w: priority is low, normal, high or urgent", ErrBad)
	}
	if err := checkReminders(in.Reminders); err != nil {
		return err
	}
	if !validTime(in.Start) || !validTime(in.Due) {
		return fmt.Errorf("%w: dates must look like 2026-12-25T09:00:00Z", ErrBad)
	}
	if len(in.Items) > 200 {
		return fmt.Errorf("%w: a checklist holds up to 200 items", ErrBad)
	}
	for _, it := range in.Items {
		if strings.TrimSpace(it) == "" || !validText(it, 300) {
			return fmt.Errorf("%w: every item needs text of up to 300 characters", ErrBad)
		}
	}
	if in.Recurrence != nil && strings.TrimSpace(in.Recurrence.Rule) == "" {
		return fmt.Errorf("%w: a repeat needs a rule", ErrBad)
	}
	return nil
}

func uniq(in []string) ([]string, error) {
	seen := map[string]bool{}
	for _, x := range in {
		if seen[x] {
			return nil, fmt.Errorf("%w: %q is listed twice", ErrBad, x)
		}
		seen[x] = true
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out, nil
}

// Create makes a task. With nobody assigned and no audience it is private to
// the creator. Assigning someone needs the assign grant and a shared place to
// put it: failing either is an error, never a quiet fallback to private (06U).
func (s *Service) Create(ctx context.Context, a Actor, in CreateInput) (Task, error) {
	if err := in.check(); err != nil {
		return Task{}, err
	}
	if err := s.checkPlace(ctx, a, in.PlaceID); err != nil {
		return Task{}, err
	}
	if in.ChangeID == "" {
		return Task{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Task{}, err
	}
	assignees, err := uniq(in.Assignees)
	if err != nil {
		return Task{}, err
	}
	class := records.ClassPrivate
	var aud policy.Audience
	switch {
	case in.Audience != nil && in.Audience.Kind != policy.AudiencePrivate:
		class, aud = records.ClassShared, *in.Audience
	case len(assignees) > 0 && !(len(assignees) == 1 && assignees[0] == me):
		ids := append([]string{me}, assignees...)
		ids, err = uniq(dedupe(ids))
		if err != nil {
			return Task{}, err
		}
		class, aud = records.ClassShared, policy.Audience{Kind: policy.AudienceSelected, IDs: ids}
	}
	if len(assignees) > 0 {
		if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, "assign"); err != nil {
			return Task{}, err
		} else if !ok {
			return Task{}, ErrNotAllowed
		}
		if class == records.ClassShared && aud.Kind == policy.AudienceSelected {
			in := map[string]bool{}
			for _, id := range aud.IDs {
				in[id] = true
			}
			for _, x := range assignees {
				if !in[x] {
					return Task{}, fmt.Errorf("%w: %q is not in the audience", ErrBad, x)
				}
			}
		}
	}
	pri := in.Priority
	if pri == "" {
		pri = "normal"
	}
	payload := map[string]any{
		"title": strings.TrimSpace(in.Title), "notes": in.Notes, "priority": pri, "status": StatusOpen,
		"start": in.Start, "due": in.Due, "assignees": toAny(assignees), "prerequisites": []any{},
		"reminders": intsAny(in.Reminders), "onlyKinds": toAny(in.OnlyKinds), "exceptKinds": toAny(in.ExceptKinds), "placeId": in.PlaceID,
		"history": []any{entry(s.now(), me, "created")},
	}
	var items []any
	for _, t := range in.Items {
		items = append(items, map[string]any{"id": ids.New("ti", s.now()), "text": strings.TrimSpace(t), "done": false})
	}
	payload["items"] = orEmpty(items)
	if in.Recurrence != nil {
		payload["recurrence"] = map[string]any{"rule": strings.TrimSpace(in.Recurrence.Rule)}
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: class, Audience: aud, Payload: payload, ChangeID: in.ChangeID})
	if err != nil {
		return Task{}, err
	}
	if s.Events != nil && !res.Replayed {
		s.Events.Emit(ctx, a.GroupID, "task.created", res.Record.ID)
	}
	return fromRecord(res.Record), nil
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range in {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func toAny(in []string) []any {
	out := make([]any, 0, len(in))
	for _, x := range in {
		out = append(out, x)
	}
	return out
}

func orEmpty(in []any) []any {
	if in == nil {
		return []any{}
	}
	return in
}

func entry(at time.Time, by, action string) map[string]any {
	return map[string]any{"at": at.UTC().Format(time.RFC3339), "by": by, "action": action}
}

// Get returns one task the actor may read.
func (s *Service) Get(ctx context.Context, a Actor, id string) (Task, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return Task{}, err
	}
	if r.Family != Family {
		return Task{}, ErrNotFound
	}
	return fromRecord(r), nil
}

func newItemID(s *Service) string { return ids.New("ti", s.now()) }

// FromRecord reads a task out of its stored record, for the vault bridge. It
// does no permission check: the caller has already decided who may see it.
func FromRecord(r records.Record) Task { return fromRecord(r) }
