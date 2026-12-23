// Package search finds records across modules and groups, without AI and
// without an index on disk. Each module supplies an Adapter that looks at its
// own records the way its own screens do, so a result can never be something
// the person could not open directly. The core never keeps a hit: counts,
// suggestions and history are worked out from what the adapters return for
// this person now, and saved or recent searches keep only the words and
// filters, never a result.
package search

import (
	"context"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Query is what a person asked for. Zero filters mean everything.
type Query struct {
	Text     string
	Modules  []string  // adapter module keys
	Kinds    []string  // record kinds within a module
	Groups   []string  // group ids; empty means every group the person is in
	From, To time.Time // matched against a hit's When; a hit with no When is dropped when either is set
	Limit    int
}

// Hit is one result. Link is the record's own place, "module/id", for the
// client to open inside the group named by GroupID.
type Hit struct {
	Module    string    `json:"module"`
	Kind      string    `json:"kind"`
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Snippet   string    `json:"snippet,omitempty"`
	When      time.Time `json:"when,omitempty"`
	Link      string    `json:"link"`
	GroupID   string    `json:"groupId"`
	GroupName string    `json:"groupName"`
}

// Adapter searches one module's records as one person in one group. The actor
// carries the group. An adapter must apply the same read rules its module's
// own Get uses and return nothing the actor could not open. A module that is
// off in the group, or that the person has no right to, returns no hits and no
// error that would reveal it exists.
type Adapter interface {
	Module() string
	Label() string
	Kinds() []string
	Search(ctx context.Context, a records.Actor, q Query) ([]Hit, error)
}

// GroupLister is who the person is a member of.
type GroupLister interface {
	List(ctx context.Context, accountID string) ([]groups.Summary, error)
}

// Result is everything the person may see for one query. Counts are of the
// hits returned for this person, never of records they cannot open.
type Result struct {
	Hits    []Hit          `json:"hits"`
	Counts  map[string]int `json:"counts"` // by module
	Partial bool           `json:"partial"`
}

// Service runs a query across the adapters and groups.
type Service struct {
	Groups   GroupLister
	Adapters []Adapter
}

const (
	DefaultLimit = 50
	MaxLimit     = 200
	MinTerm      = 2
)

// Modules lists what can be searched, for a client's module filter.
func (s *Service) Modules() []Adapter { return s.Adapters }

// Search asks every chosen adapter in every chosen group. A group the person
// cannot use right now (suspended, being deleted) is skipped, and an adapter
// that fails marks the result Partial rather than failing the search.
func (s *Service) Search(ctx context.Context, accountID string, q Query) (Result, error) {
	res := Result{Hits: []Hit{}, Counts: map[string]int{}}
	if len(NewMatcher(q.Text).terms) == 0 {
		return res, nil
	}
	limit := q.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	gs, err := s.Groups.List(ctx, accountID)
	if err != nil {
		return res, err
	}
	want := set(q.Groups)
	mods := set(q.Modules)
	kinds := set(q.Kinds)
	for _, g := range gs {
		if g.Suspended || g.DeletionState == "recovering" || (len(want) > 0 && !want[g.GroupID]) {
			continue
		}
		a := records.Actor{AccountID: accountID, GroupID: g.GroupID}
		for _, ad := range s.Adapters {
			if len(mods) > 0 && !mods[ad.Module()] {
				continue
			}
			hits, err := ad.Search(ctx, a, q)
			if err != nil {
				res.Partial = true
				continue
			}
			for _, h := range hits {
				if len(kinds) > 0 && !kinds[h.Kind] {
					continue
				}
				if (!q.From.IsZero() || !q.To.IsZero()) && (h.When.IsZero() || (!q.From.IsZero() && h.When.Before(q.From)) || (!q.To.IsZero() && h.When.After(q.To))) {
					continue
				}
				h.Module, h.GroupID, h.GroupName = ad.Module(), g.GroupID, g.GroupName
				if h.Link == "" {
					h.Link = ad.Module() + "/" + h.ID
				}
				res.Hits = append(res.Hits, h)
			}
		}
	}
	sort.SliceStable(res.Hits, func(i, j int) bool {
		a, b := res.Hits[i], res.Hits[j]
		if !a.When.Equal(b.When) {
			return a.When.After(b.When)
		}
		return a.Title < b.Title
	})
	if len(res.Hits) > limit {
		res.Hits = res.Hits[:limit]
	}
	for _, h := range res.Hits {
		res.Counts[h.Module]++
	}
	return res, nil
}

func set(xs []string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// Matcher is the one way every adapter decides a record matches: every word of
// the query must appear in the record's text, in any order, ignoring case.
type Matcher struct{ terms []string }

// NewMatcher splits the query into words of at least MinTerm letters.
func NewMatcher(text string) Matcher {
	var terms []string
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		if len([]rune(w)) >= MinTerm {
			terms = append(terms, w)
		}
	}
	return Matcher{terms}
}

// Match reports whether the fields together hold every word, and a short
// snippet from the first field that holds one.
func (m Matcher) Match(fields ...string) (string, bool) {
	if len(m.terms) == 0 {
		return "", false
	}
	all := strings.ToLower(strings.Join(fields, "\n"))
	for _, t := range m.terms {
		if !strings.Contains(all, t) {
			return "", false
		}
	}
	for _, f := range fields {
		low := strings.ToLower(f)
		if i := strings.Index(low, m.terms[0]); i >= 0 {
			return snippet(f, low, i), true
		}
	}
	return "", true
}

func snippet(orig, low string, i int) string {
	if len(orig) != len(low) { // case folding changed byte lengths; keep it simple
		return strings.TrimSpace(orig)
	}
	start, end := i-30, i+60
	if start < 0 {
		start = 0
	}
	if end > len(orig) {
		end = len(orig)
	}
	for start > 0 && start < len(orig) && orig[start]&0xC0 == 0x80 {
		start--
	}
	for end < len(orig) && orig[end]&0xC0 == 0x80 {
		end++
	}
	s := strings.Join(strings.Fields(orig[start:end]), " ")
	if start > 0 {
		s = "..." + s
	}
	if end < len(orig) {
		s += "..."
	}
	return s
}
