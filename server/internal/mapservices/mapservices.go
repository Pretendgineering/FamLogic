// Package mapservices holds the two outside services the map can use, both off until a server admin
// switches them on: map pictures (tiles, loaded by each viewer's browser from the tile address) and
// address search (asked by this server on a person's behalf, so only the typed words leave, with no
// name, account or position). The tile address and the search address are deployment facts, set
// when the server starts, so a family can point both at its own servers.
package mapservices

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/safefetch"
)

// Area gates the search to people who can use the map.
const Area = "map"

// Defaults when the server does not set an address.
const (
	DefaultTileURL   = "https://tile.openstreetmap.org/{z}/{x}/{y}.png"
	DefaultAttrib    = "Map data from OpenStreetMap contributors"
	DefaultSearchURL = "https://nominatim.openstreetmap.org/search"
	// UserAgent names the software, as the public OpenStreetMap servers require, and nothing about the family.
	UserAgent = "FamLogic-self-hosted/1.0"
	minGap    = time.Second // one request a second to the search service
	cacheFor  = 24 * time.Hour
	maxCache  = 200
	maxQuery  = 200
	minQuery  = 3
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that search is not valid")
	ErrOff        = errors.New("address search is switched off on this server")
	ErrNotAllowed = records.ErrNotAllowed
	ErrBusy       = errors.New("address search is busy, try again in a moment")
	ErrFailed     = errors.New("address search is not available right now")
)

// Config is what every member's client needs to know.
type Config struct {
	Tiles       bool   `json:"tiles"`
	TileURL     string `json:"tileUrl"`
	Attribution string `json:"attribution"`
	Search      bool   `json:"search"`
}

// Result is one place found by an address search. It is a place, never a person's position.
type Result struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lng  float64 `json:"lng"`
}

// Fetch gets one address on the outside service.
type Fetch func(ctx context.Context, u string) ([]byte, error)

// Service keeps the switches and does the search.
type Service struct {
	DB          *sql.DB
	Allow       records.Authorize
	TileURL     string // empty: DefaultTileURL
	Attribution string
	SearchURL   string // empty: DefaultSearchURL
	Fetch       Fetch  // nil: a plain HTTPS client
	Clock       func() time.Time

	mu    sync.Mutex
	last  time.Time
	cache map[string]cached
}

type cached struct {
	at  time.Time
	res []Result
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z") }

func (s *Service) enabled(ctx context.Context, service string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT enabled FROM map_services WHERE service = ?`, service).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return n == 1, err
}

// Config is the picture of what is on, for any signed-in member.
func (s *Service) Config(ctx context.Context) (Config, error) {
	t, err := s.enabled(ctx, "tiles")
	if err != nil {
		return Config{}, err
	}
	q, err := s.enabled(ctx, "search")
	if err != nil {
		return Config{}, err
	}
	c := Config{Tiles: t, Search: q, TileURL: s.TileURL, Attribution: s.Attribution}
	if c.TileURL == "" {
		c.TileURL = DefaultTileURL
	}
	if c.Attribution == "" {
		c.Attribution = DefaultAttrib
	}
	return c, nil
}

// Set switches services on or off. Only a server admin reaches this (the route checks Server Admin Mode).
func (s *Service) Set(ctx context.Context, admin string, tiles, search *bool) (Config, error) {
	for service, v := range map[string]*bool{"tiles": tiles, "search": search} {
		if v == nil {
			continue
		}
		n := 0
		if *v {
			n = 1
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO map_services (service, enabled, changed_by, updated_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (service) DO UPDATE SET enabled = excluded.enabled, changed_by = excluded.changed_by, updated_at = excluded.updated_at`,
			service, n, admin, stamp(s.now())); err != nil {
			return Config{}, err
		}
	}
	return s.Config(ctx)
}

func (s *Service) fetch(ctx context.Context, u string) ([]byte, error) {
	if s.Fetch != nil {
		return s.Fetch(ctx, u)
	}
	// The server's own fetcher refuses private and link-local addresses unless the server admin has
	// listed the host (outbound allow-list), so a mistyped or hostile address cannot reach the home network.
	f := &safefetch.Fetcher{AllowHost: s.hostListed, Timeout: 8 * time.Second}
	h := http.Header{}
	h.Set("User-Agent", UserAgent)
	h.Set("Accept", "application/json")
	res, err := f.Open(ctx, u, h)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, ErrFailed
	}
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}

func (s *Service) hostListed(host string) bool {
	var n int
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbound_allow WHERE host = ?`, host).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

// Search finds places by name. Only the typed words are sent, never the person; answers are kept a day
// and the service is asked at most once a second.
func (s *Service) Search(ctx context.Context, a records.Actor, query string) ([]Result, error) {
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, "view"); err != nil || !ok {
		if err != nil {
			return nil, err
		}
		return nil, ErrNotAllowed
	}
	query = strings.Join(strings.Fields(query), " ")
	if n := utf8.RuneCountInString(query); n < minQuery || n > maxQuery {
		return nil, ErrBad
	}
	on, err := s.enabled(ctx, "search")
	if err != nil {
		return nil, err
	}
	if !on {
		return nil, ErrOff
	}
	key := strings.ToLower(query)
	s.mu.Lock()
	if c, ok := s.cache[key]; ok && s.now().Sub(c.at) < cacheFor {
		s.mu.Unlock()
		return c.res, nil
	}
	if wait := minGap - s.now().Sub(s.last); wait > 0 {
		s.mu.Unlock()
		return nil, ErrBusy
	}
	s.last = s.now()
	s.mu.Unlock()

	base := s.SearchURL
	if base == "" {
		base = DefaultSearchURL
	}
	body, err := s.fetch(ctx, base+"?format=jsonv2&limit=5&q="+url.QueryEscape(query))
	if err != nil {
		return nil, ErrFailed
	}
	var raw []struct {
		Name string `json:"display_name"`
		Lat  string `json:"lat"`
		Lon  string `json:"lon"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, ErrFailed
	}
	out := []Result{}
	for _, r := range raw {
		la, e1 := strconv.ParseFloat(r.Lat, 64)
		lo, e2 := strconv.ParseFloat(r.Lon, 64)
		if e1 != nil || e2 != nil || la < -90 || la > 90 || lo < -180 || lo > 180 {
			continue
		}
		out = append(out, Result{Name: r.Name, Lat: la, Lng: lo})
	}
	s.mu.Lock()
	if s.cache == nil || len(s.cache) >= maxCache {
		s.cache = map[string]cached{}
	}
	s.cache[key] = cached{at: s.now(), res: out}
	s.mu.Unlock()
	return out, nil
}
