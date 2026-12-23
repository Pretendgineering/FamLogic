package search

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type fakeGroups []groups.Summary

func (f fakeGroups) List(context.Context, string) ([]groups.Summary, error) { return f, nil }

type fakeAdapter struct {
	mod  string
	by   map[string][]Hit // by group id
	fail bool
	seen []records.Actor
}

func (f *fakeAdapter) Module() string  { return f.mod }
func (f *fakeAdapter) Label() string   { return f.mod }
func (f *fakeAdapter) Kinds() []string { return nil }
func (f *fakeAdapter) Search(_ context.Context, a records.Actor, _ Query) ([]Hit, error) {
	f.seen = append(f.seen, a)
	if f.fail {
		return nil, errors.New("boom")
	}
	return f.by[a.GroupID], nil
}

var t0 = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

func TestSearchAcrossGroupsLabelsAndCountsOnlyWhatIsReturned(t *testing.T) {
	cedar := groups.Summary{GroupID: "g1", GroupName: "Cedar"}
	lake := groups.Summary{GroupID: "g2", GroupName: "Lake"}
	gone := groups.Summary{GroupID: "g3", GroupName: "Gone", Suspended: true}
	tasks := &fakeAdapter{mod: "tasks", by: map[string][]Hit{"g1": {{Kind: "single", ID: "a", Title: "Toyota service", When: t0}}, "g2": {{Kind: "chore", ID: "b", Title: "Toyota wash", When: t0.Add(time.Hour)}}, "g3": {{ID: "z", Title: "hidden"}}}}
	cal := &fakeAdapter{mod: "calendar", by: map[string][]Hit{"g1": {{Kind: "event", ID: "e", Title: "Toyota recall", When: t0.Add(-time.Hour)}}}}
	s := &Service{Groups: fakeGroups{cedar, lake, gone}, Adapters: []Adapter{tasks, cal}}
	res, err := s.Search(context.Background(), "acc", Query{Text: "toyota"})
	if err != nil || len(res.Hits) != 3 {
		t.Fatalf("%v %+v", err, res)
	}
	if res.Hits[0].ID != "b" || res.Hits[0].GroupName != "Lake" || res.Hits[0].Module != "tasks" || res.Hits[0].Link != "tasks/b" {
		t.Fatalf("labels or order: %+v", res.Hits[0])
	}
	if res.Counts["tasks"] != 2 || res.Counts["calendar"] != 1 {
		t.Fatalf("counts %v", res.Counts)
	}
	for _, a := range tasks.seen {
		if a.GroupID == "g3" {
			t.Fatal("a suspended group was searched")
		}
		if a.AccountID != "acc" {
			t.Fatal("searched as someone else")
		}
	}
	// Filters: one module, one group, a date range, a kind.
	res, _ = s.Search(context.Background(), "acc", Query{Text: "toyota", Modules: []string{"calendar"}})
	if len(res.Hits) != 1 || res.Counts["tasks"] != 0 {
		t.Fatalf("module filter %+v", res)
	}
	res, _ = s.Search(context.Background(), "acc", Query{Text: "toyota", Groups: []string{"g2"}})
	if len(res.Hits) != 1 || res.Hits[0].ID != "b" {
		t.Fatalf("group filter %+v", res)
	}
	res, _ = s.Search(context.Background(), "acc", Query{Text: "toyota", From: t0.Add(-30 * time.Minute)})
	if len(res.Hits) != 2 {
		t.Fatalf("date filter %+v", res)
	}
	res, _ = s.Search(context.Background(), "acc", Query{Text: "toyota", Kinds: []string{"chore"}})
	if len(res.Hits) != 1 || res.Hits[0].Kind != "chore" {
		t.Fatalf("kind filter %+v", res)
	}
}

func TestSearchNeedsRealWordsAndSurvivesAFailingAdapter(t *testing.T) {
	bad := &fakeAdapter{mod: "bad", fail: true}
	ok := &fakeAdapter{mod: "ok", by: map[string][]Hit{"g1": {{ID: "x", Title: "milk"}}}}
	s := &Service{Groups: fakeGroups{{GroupID: "g1", GroupName: "Cedar"}}, Adapters: []Adapter{bad, ok}}
	if res, _ := s.Search(context.Background(), "acc", Query{Text: "a  "}); len(res.Hits) != 0 || len(bad.seen) != 0 {
		t.Fatal("a one-letter query reached the adapters")
	}
	res, err := s.Search(context.Background(), "acc", Query{Text: "milk"})
	if err != nil || !res.Partial || len(res.Hits) != 1 {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestMatcher(t *testing.T) {
	m := NewMatcher("Blue, car!")
	if sn, ok := m.Match("Wash the car", "very BLUE paint"); !ok || sn == "" {
		t.Fatalf("%q %v", sn, ok)
	}
	if _, ok := m.Match("blue"); ok {
		t.Fatal("matched with a word missing")
	}
	if _, ok := NewMatcher("a").Match("a"); ok {
		t.Fatal("a one-letter word matched")
	}
}

func newHistory(t *testing.T) (*History, *time.Time) {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"acc_a", "acc_b"} {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, t0.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	now := t0
	return &History{DB: db, Now: func() time.Time { now = now.Add(time.Second); return now }}, &now
}

func TestRecentSearchesKeepOnlyWordsAndStayPrivate(t *testing.T) {
	h, _ := newHistory(t)
	ctx := context.Background()
	for _, w := range []string{"toyota", "tomato soup", "toyota", "x"} {
		if err := h.Remember(ctx, "acc_a", w, Filters{}); err != nil {
			t.Fatal(err)
		}
	}
	h.Remember(ctx, "acc_b", "toyota secret", Filters{})
	r, _ := h.Recent(ctx, "acc_a")
	if len(r) != 2 || r[0].Text != "toyota" || r[1].Text != "tomato soup" {
		t.Fatalf("%+v", r)
	}
	if sg, _ := h.Suggest(ctx, "acc_a", "to"); len(sg) != 2 {
		t.Fatalf("%v", sg)
	}
	if sg, _ := h.Suggest(ctx, "acc_a", "toy"); len(sg) != 0 { // "toyota" is exact? no: prefix "toy" completes "toyota"
		if sg[0] != "toyota" {
			t.Fatalf("%v", sg)
		}
	}
	if sg, _ := h.Suggest(ctx, "acc_b", "toyota s"); len(sg) != 1 || sg[0] != "toyota secret" {
		t.Fatalf("%v", sg)
	}
	if sg, _ := h.Suggest(ctx, "acc_a", "toyota s"); len(sg) != 0 {
		t.Fatalf("another person's search was suggested: %v", sg)
	}
	for i := 0; i < MaxRecent+5; i++ {
		h.Remember(ctx, "acc_a", "word"+string(rune('a'+i)), Filters{})
	}
	if r, _ := h.Recent(ctx, "acc_a"); len(r) != MaxRecent {
		t.Fatalf("%d recent kept", len(r))
	}
	h.ClearRecent(ctx, "acc_a")
	if r, _ := h.Recent(ctx, "acc_a"); len(r) != 0 {
		t.Fatal("not cleared")
	}
}

func TestSavedSearches(t *testing.T) {
	h, _ := newHistory(t)
	ctx := context.Background()
	if _, err := h.Save(ctx, "acc_a", "", "toyota", Filters{}); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	s, err := h.Save(ctx, "acc_a", "Car", "toyota", Filters{Modules: []string{"tasks"}, Groups: []string{"g1"}})
	if err != nil {
		t.Fatal(err)
	}
	l, _ := h.Saved(ctx, "acc_a")
	if len(l) != 1 || l[0].Text != "toyota" || l[0].Filters.Modules[0] != "tasks" {
		t.Fatalf("%+v", l)
	}
	if err := h.Forget(ctx, "acc_b", s.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another person forgot it: %v", err)
	}
	if err := h.Forget(ctx, "acc_a", s.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < MaxSaved; i++ {
		h.Save(ctx, "acc_a", "n", "toyota", Filters{})
	}
	if _, err := h.Save(ctx, "acc_a", "n", "toyota", Filters{}); !errors.Is(err, ErrFull) {
		t.Fatalf("%v", err)
	}
}
