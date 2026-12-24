// Package health keeps a person's own wellness figures (S29, spec 06AS): measurements, water and sleep
// check-ins. Everything is private and sealed: each entry is a sensitive record whose audience is its maker
// alone, so nobody else reads it, not a Group Admin, not a parent, not a shared screen or the family feed.
// Nothing is diagnosed or recommended here. A figure keeps the value and unit exactly as the person typed
// them, with a note of where it came from (typed by hand, or estimated). Caregiver sharing is a later task.
package health

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/pretendgineering/famlogic/server/internal/audit"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Family is the record family and the permission area.
const Family = "health"

const typeEntry = "entry"

// Kinds of entry.
const (
	KindMeasure = "measure"
	KindWater   = "water"
	KindSleep   = "sleep"
)

// Sources. Imported is reserved for a later task that reads a device; the API never accepts it.
const (
	SourceManual    = "manual"
	SourceEstimated = "estimated"
	SourceImported  = "imported"
)

// Metrics the app knows by name; any other name is a custom metric kept as typed.
var knownMetrics = map[string]bool{"weight": true, "height": true, "blood_pressure": true, "heart_rate": true, "temperature": true, "oxygen": true}

// Errors, safe to show.
var (
	ErrBad        = errors.New("that entry is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Actor is who is acting, in one group.
type Actor = records.Actor

// Authorize reports whether an account may take an action in an area.
type Authorize = records.Authorize

// Entry is one figure as its maker sees it.
type Entry struct {
	ID       string
	Revision int
	Kind     string
	Metric   string // measure only: a known metric or a custom name as typed
	Value    string // exactly as typed: "72.5", "120/80"
	Unit     string // exactly as typed: "kg", "mmHg", "oz"
	Number   float64
	Number2  float64 // the second figure of a blood pressure
	At       string  // when it was taken, RFC 3339 UTC; for sleep, when the sleep ended
	From     string  // sleep: when it began
	Quality  int     // sleep: 1 to 5, 0 when not given
	Nap      bool
	Source   string
	Note     string
}

// Input makes an entry. A blank At means now.
type Input struct {
	Kind, Metric, Value, Unit, At, From, Source, Note string
	Quality                                           int
	Nap                                               bool
	ChangeID                                          string
}

// Edit changes an entry. Nil leaves a value as it is.
type Edit struct {
	Metric, Value, Unit, At, From, Source, Note *string
	Quality                                     *int
	Nap                                         *bool
}

// Service stores and reads a person's own entries.
type Service struct {
	Records *records.Service
	Allow   Authorize
	Clock   func() time.Time
	// DB, Notify and Settings serve the refill reminders. Without Notify the sweep does nothing.
	DB       *sql.DB
	Notify   Notifier
	Settings SettingsReader
	// Audit, when set, is told when a carer is named or ended and when a carer reads someone's records. It never holds anything up.
	Audit interface {
		RecordLater(ctx context.Context, e audit.Entry)
	}

	seen sync.Map // carer + person -> when a read was last recorded
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func (s *Service) may(ctx context.Context, a Actor, action string) error {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, action)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotAllowed
	}
	return nil
}

func text(s string, max int) bool {
	return utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}

// parseFigure reads a typed number. A comma may stand for the decimal point; the typed text is kept as it is.
func parseFigure(s string) (float64, bool) {
	s = strings.TrimSpace(strings.Replace(s, ",", ".", 1))
	if s == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || math.Abs(n) > 1e9 {
		return 0, false
	}
	return n, true
}

// check validates an entry and fills its derived figures.
func (e *Entry) check(now time.Time) error {
	if !text(e.Note, 500) || !text(e.Unit, 20) {
		return fmt.Errorf("%w: a note is up to 500 characters and a unit up to 20", ErrBad)
	}
	if e.Source == "" {
		e.Source = SourceManual
	}
	if e.Source != SourceManual && e.Source != SourceEstimated {
		return fmt.Errorf("%w: a figure is typed by hand or estimated", ErrBad)
	}
	at, err := time.Parse(time.RFC3339, e.At)
	if err != nil || at.After(now.Add(5*time.Minute)) {
		return fmt.Errorf("%w: a time that is not in the future", ErrBad)
	}
	e.At = at.UTC().Format(time.RFC3339)
	switch e.Kind {
	case KindMeasure:
		e.Metric = strings.TrimSpace(e.Metric)
		if e.Metric == "" || !text(e.Metric, 40) {
			return fmt.Errorf("%w: name what was measured, in up to 40 characters", ErrBad)
		}
		if k := strings.ToLower(strings.ReplaceAll(e.Metric, " ", "_")); knownMetrics[k] {
			e.Metric = k
		}
		e.Value = strings.TrimSpace(e.Value)
		if e.Metric == "blood_pressure" {
			a, b, ok := strings.Cut(e.Value, "/")
			n1, ok1 := parseFigure(a)
			n2, ok2 := parseFigure(b)
			if !ok || !ok1 || !ok2 || n1 < 0 || n2 < 0 {
				return fmt.Errorf("%w: a blood pressure looks like 120/80", ErrBad)
			}
			e.Number, e.Number2 = n1, n2
		} else {
			n, ok := parseFigure(e.Value)
			if !ok || (knownMetrics[e.Metric] && n < 0) {
				return fmt.Errorf("%w: a measurement is a number", ErrBad)
			}
			e.Number, e.Number2 = n, 0
		}
		if utf8.RuneCountInString(e.Value) > 40 {
			return fmt.Errorf("%w: a value is up to 40 characters", ErrBad)
		}
		e.From, e.Quality, e.Nap = "", 0, false
	case KindWater:
		n, ok := parseFigure(e.Value)
		if !ok || n <= 0 || e.Value == "" || utf8.RuneCountInString(e.Value) > 40 {
			return fmt.Errorf("%w: an amount of water is a number above zero", ErrBad)
		}
		e.Number, e.Number2, e.Metric, e.From, e.Quality, e.Nap = n, 0, "", "", 0, false
	case KindSleep:
		from, err := time.Parse(time.RFC3339, e.From)
		if err != nil || !from.Before(at) || at.Sub(from) > 24*time.Hour {
			return fmt.Errorf("%w: sleep has a start and a later end, within a day", ErrBad)
		}
		e.From = from.UTC().Format(time.RFC3339)
		if e.Quality < 0 || e.Quality > 5 {
			return fmt.Errorf("%w: quality is from 1 to 5", ErrBad)
		}
		e.Number, e.Number2, e.Metric, e.Value, e.Unit = at.Sub(from).Minutes(), 0, "", "", ""
	default:
		return fmt.Errorf("%w: a measurement, water or sleep", ErrBad)
	}
	return nil
}

func (e Entry) payload() map[string]any {
	return map[string]any{"type": typeEntry, "kind": e.Kind, "metric": e.Metric, "value": e.Value, "unit": e.Unit, "number": e.Number, "number2": e.Number2,
		"at": e.At, "from": e.From, "quality": e.Quality, "nap": e.Nap, "source": e.Source, "note": e.Note}
}

func str(p map[string]any, k string) string  { v, _ := p[k].(string); return v }
func num(p map[string]any, k string) float64 { v, _ := p[k].(float64); return v }

func entryOf(r records.Record) Entry {
	return Entry{ID: r.ID, Revision: r.Revision, Kind: str(r.Payload, "kind"), Metric: str(r.Payload, "metric"), Value: str(r.Payload, "value"), Unit: str(r.Payload, "unit"),
		Number: num(r.Payload, "number"), Number2: num(r.Payload, "number2"), At: str(r.Payload, "at"), From: str(r.Payload, "from"), Quality: int(num(r.Payload, "quality")),
		Nap: r.Payload["nap"] == true, Source: str(r.Payload, "source"), Note: str(r.Payload, "note")}
}

// mine is the maker's own entry or nothing: a private entry is never anyone else's, whatever their role.
func (s *Service) mine(ctx context.Context, a Actor, id string) (records.Record, string, error) {
	return s.mineOf(ctx, a, id, typeEntry)
}

// mineOf is the maker's own record of one type or nothing.
func (s *Service) mineOf(ctx context.Context, a Actor, id, typ string) (records.Record, string, error) {
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return records.Record{}, "", ErrNotFound
	}
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "type") != typ || r.OwnerID != me {
		return records.Record{}, "", ErrNotFound
	}
	return r, me, nil
}

const maxEntries = 50000

// Add keeps a new entry for the actor.
func (s *Service) Add(ctx context.Context, a Actor, in Input) (Entry, error) {
	if err := s.may(ctx, a, "create_personal"); err != nil {
		return Entry{}, err
	}
	if in.ChangeID == "" {
		return Entry{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	if in.At == "" {
		in.At = s.now().UTC().Format(time.RFC3339)
	}
	e := Entry{Kind: in.Kind, Metric: in.Metric, Value: in.Value, Unit: in.Unit, At: in.At, From: in.From, Quality: in.Quality, Nap: in.Nap, Source: in.Source, Note: in.Note}
	if err := e.check(s.now()); err != nil {
		return Entry{}, err
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassSensitive,
		Audience: policy.Audience{Kind: policy.AudiencePrivate}, Payload: e.payload(), ChangeID: in.ChangeID})
	if err != nil {
		return Entry{}, err
	}
	return entryOf(res.Record), nil
}

// Filter narrows a list. Empty fields match everything; From and To are RFC 3339 times on an entry's At.
type Filter struct {
	Kind, Metric, From, To string
	Limit                  int
}

// List returns the actor's own entries, newest first.
func (s *Service) List(ctx context.Context, a Actor, f Filter) ([]Entry, error) {
	if err := s.may(ctx, a, "view"); err != nil {
		return nil, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return nil, ErrNotFound
	}
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 200
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	out := []Entry{}
	for _, r := range recs {
		if r.OwnerID != me || str(r.Payload, "type") != typeEntry {
			continue
		}
		e := entryOf(r)
		if (f.Kind != "" && e.Kind != f.Kind) || (f.Metric != "" && !strings.EqualFold(e.Metric, f.Metric)) || (f.From != "" && e.At < f.From) || (f.To != "" && e.At > f.To) {
			continue
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At > out[j].At })
	if len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

// Edit corrects an entry at a revision the caller has seen.
func (s *Service) Edit(ctx context.Context, a Actor, id string, base int, in Edit, changeID string) (Entry, error) {
	if err := s.may(ctx, a, "edit_own"); err != nil {
		return Entry{}, err
	}
	r, _, err := s.mine(ctx, a, id)
	if err != nil {
		return Entry{}, err
	}
	if in.Source != nil && *in.Source != SourceManual && *in.Source != SourceEstimated {
		return Entry{}, fmt.Errorf("%w: a figure is typed by hand or estimated", ErrBad)
	}
	e := entryOf(r)
	set := func(dst *string, src *string) {
		if src != nil {
			*dst = *src
		}
	}
	set(&e.Metric, in.Metric)
	set(&e.Value, in.Value)
	set(&e.Unit, in.Unit)
	set(&e.At, in.At)
	set(&e.From, in.From)
	set(&e.Source, in.Source)
	set(&e.Note, in.Note)
	if in.Quality != nil {
		e.Quality = *in.Quality
	}
	if in.Nap != nil {
		e.Nap = *in.Nap
	}
	if err := e.checkEdit(s.now()); err != nil {
		return Entry{}, err
	}
	res, err := s.Records.Update(ctx, a, id, base, e.payload(), changeID)
	if err != nil {
		return Entry{}, err
	}
	return entryOf(res.Record), nil
}

// checkEdit validates like a new entry, letting an imported source stay what it was.
func (e *Entry) checkEdit(now time.Time) error {
	if e.Source == SourceImported {
		e.Source = SourceManual
		err := e.check(now)
		e.Source = SourceImported
		return err
	}
	return e.check(now)
}

// Remove deletes one of the actor's own entries.
func (s *Service) Remove(ctx context.Context, a Actor, id string) error {
	if _, _, err := s.mine(ctx, a, id); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}
