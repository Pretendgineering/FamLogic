package mapservices

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

func newSvc(t *testing.T, body string, calls *[]string) (*Service, *time.Time) {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	s := &Service{DB: db, Clock: func() time.Time { return now },
		Allow: func(ctx context.Context, acc, grp, area, action string) (bool, error) {
			return acc != "acc_friend", nil
		},
		Fetch: func(ctx context.Context, u string) ([]byte, error) {
			*calls = append(*calls, u)
			return []byte(body), nil
		}}
	return s, &now
}

var actor = records.Actor{AccountID: "acc_robin", GroupID: "g1"}

func TestEverythingStartsOffAndAnAdminSwitchesEachOn(t *testing.T) {
	var calls []string
	s, _ := newSvc(t, `[]`, &calls)
	ctx := context.Background()
	c, _ := s.Config(ctx)
	if c.Tiles || c.Search || c.TileURL != DefaultTileURL || c.Attribution == "" {
		t.Fatalf("a new server has everything off and an attribution ready: %+v", c)
	}
	if _, err := s.Search(ctx, actor, "Lake Road"); !errors.Is(err, ErrOff) || len(calls) != 0 {
		t.Fatalf("search is off and nothing goes out: %v %v", err, calls)
	}
	on := true
	c, err := s.Set(ctx, "acc_admin", &on, nil)
	if err != nil || !c.Tiles || c.Search {
		t.Fatalf("tiles on, search still off: %v %+v", err, c)
	}
}

func TestSearchSendsOnlyTheWordsKeepsAnswersAndPacesRequests(t *testing.T) {
	var calls []string
	s, now := newSvc(t, `[{"display_name":"Cedar Lake Park","lat":"10.5","lon":"20.25"},{"display_name":"Bad","lat":"x","lon":"1"},{"display_name":"Off the map","lat":"95","lon":"1"}]`, &calls)
	ctx := context.Background()
	on := true
	_, _ = s.Set(ctx, "acc_admin", nil, &on)
	res, err := s.Search(ctx, actor, "  Cedar   Lake ")
	if err != nil || len(res) != 1 || res[0].Name != "Cedar Lake Park" || res[0].Lat != 10.5 {
		t.Fatalf("search: %v %+v", err, res)
	}
	if len(calls) != 1 || !strings.Contains(calls[0], "q=Cedar+Lake") || strings.Contains(calls[0], "acc_") || strings.Contains(calls[0], "g1") {
		t.Fatalf("only the typed words go out: %v", calls)
	}
	if _, err := s.Search(ctx, actor, "cedar lake"); err != nil || len(calls) != 1 {
		t.Fatalf("a repeat is answered from the kept answer: %v %v", err, calls)
	}
	if _, err := s.Search(ctx, actor, "Another place"); !errors.Is(err, ErrBusy) {
		t.Fatalf("a second new search within a second waits: %v", err)
	}
	*now = now.Add(2 * time.Second)
	if _, err := s.Search(ctx, actor, "Another place"); err != nil || len(calls) != 2 {
		t.Fatalf("after a second it is asked: %v %v", err, calls)
	}
	for _, q := range []string{"ab", strings.Repeat("x", 201)} {
		if _, err := s.Search(ctx, actor, q); !errors.Is(err, ErrBad) {
			t.Fatalf("%q: %v", q, err)
		}
	}
	if _, err := s.Search(ctx, records.Actor{AccountID: "acc_friend", GroupID: "g1"}, "Cedar Lake"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("someone without the map: %v", err)
	}
}
