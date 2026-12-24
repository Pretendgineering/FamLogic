// Package appupdate lets a server offer the Android apps that were built with it. The release
// workflow copies the signed APKs and an apps.json into the image (default folder /apps); this
// package reads that file and answers, for one package id at a time, whether the server carries a
// newer build, and opens the file for download. It never offers another package (a FOSS app is
// never offered the Google edition, the launcher is never offered the app) and it never installs
// anything: the app checks the file itself before handing it to Android.
package appupdate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// DefaultDir is where the server image keeps the apps.
const DefaultDir = "/apps"

// MaxOpen is how many downloads may be running at once.
const MaxOpen = 4

// Errors, safe to show.
var (
	ErrBad      = errors.New("that request is not valid")
	ErrNotFound = errors.New("this server has no app file for that")
	ErrBusy     = errors.New("other downloads are running, try again in a moment")
)

// State says what a check found.
type State string

const (
	// Newer: the server carries a higher build of that package than the one asked about.
	Newer State = "newer"
	// Current: the same build.
	Current State = "current"
	// Older: the server carries a lower build, so the server is the one to update. Never offered.
	Older State = "older"
	// None: nothing is offered, and Reason says why.
	None State = "none"
)

// Why nothing is offered.
const (
	ReasonNoFiles        = "no_files"
	ReasonSwitchedOff    = "switched_off"
	ReasonUnknownPackage = "unknown_package"
)

// Build is one app the server carries.
type Build struct {
	Package      string `json:"package"`
	Product      string `json:"product"`
	Edition      string `json:"edition"`
	VersionName  string `json:"versionName"`
	VersionCode  int64  `json:"versionCode"`
	File         string `json:"file"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256"`
	SignerSHA256 string `json:"signerSha256"`
}

type manifest struct {
	Format  int     `json:"format"`
	Release string  `json:"release"`
	Apps    []Build `json:"apps"`
	Notes   string  `json:"notes"`
}

// Answer is the result of a check.
type Answer struct {
	State   State
	Reason  string
	Release string
	Notes   string
	Build   *Build
}

// Status is what a server admin sees.
type Status struct {
	Serving  bool
	HasFiles bool
	Release  string
	Builds   []Build
}

// Service reads the folder and keeps the serving switch.
type Service struct {
	DB    *sql.DB
	Dir   string // empty: DefaultDir
	Clock func() time.Time

	mu     sync.Mutex
	open   int
	loaded bool
	stamp  time.Time
	size   int64
	man    manifest
	err    error
}

var packageID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
var hexSum = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (s *Service) dir() string {
	if s.Dir != "" {
		return s.Dir
	}
	return DefaultDir
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

// load reads apps.json again only when the file changed. A missing or unreadable file means the
// server carries no apps; it is never an error for the caller.
func (s *Service) load() manifest {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.dir(), "apps.json")
	fi, err := os.Stat(path)
	if err != nil {
		s.loaded, s.man, s.err = true, manifest{}, err
		return s.man
	}
	if s.loaded && s.err == nil && fi.ModTime().Equal(s.stamp) && fi.Size() == s.size {
		return s.man
	}
	s.loaded, s.stamp, s.size = true, fi.ModTime(), fi.Size()
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > 1<<20 {
		s.man, s.err = manifest{}, errors.New("unreadable")
		return s.man
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil || m.Format != 1 {
		s.man, s.err = manifest{}, errors.New("not a format 1 apps.json")
		return s.man
	}
	// Keep only entries that are well formed and whose file is really there with the size recorded.
	// The file name must be a plain name inside the folder.
	good := m.Apps[:0]
	for _, b := range m.Apps {
		if !packageID.MatchString(b.Package) || b.VersionCode <= 0 || !hexSum.MatchString(b.SHA256) ||
			!hexSum.MatchString(b.SignerSHA256) || b.File == "" || b.File != filepath.Base(b.File) ||
			strings.HasPrefix(b.File, ".") || !strings.HasSuffix(b.File, ".apk") {
			continue
		}
		if st, err := os.Stat(filepath.Join(s.dir(), b.File)); err != nil || !st.Mode().IsRegular() || st.Size() != b.Size {
			continue
		}
		good = append(good, b)
	}
	m.Apps = good
	s.man, s.err = m, nil
	return s.man
}

func stamped(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z") }

func (s *Service) serving(ctx context.Context) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT serving FROM app_update_serving WHERE id = 1`).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return n == 1, err
}

// Status is the picture a server admin sees: whether serving is on, and the builds the image carries.
func (s *Service) Status(ctx context.Context) (Status, error) {
	on, err := s.serving(ctx)
	if err != nil {
		return Status{}, err
	}
	m := s.load()
	builds := append([]Build(nil), m.Apps...)
	sort.Slice(builds, func(i, j int) bool { return builds[i].Package < builds[j].Package })
	return Status{Serving: on, HasFiles: len(builds) > 0, Release: m.Release, Builds: builds}, nil
}

// SetServing switches serving on or off. Only a server admin reaches this (the route checks Server Admin Mode).
func (s *Service) SetServing(ctx context.Context, admin string, on bool) (Status, error) {
	n := 0
	if on {
		n = 1
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO app_update_serving (id, serving, changed_by, updated_at) VALUES (1, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET serving = excluded.serving, changed_by = excluded.changed_by, updated_at = excluded.updated_at`,
		n, admin, stamped(s.now())); err != nil {
		return Status{}, err
	}
	return s.Status(ctx)
}

// Check answers for one package id and the versionCode the asking app has installed.
func (s *Service) Check(ctx context.Context, pkg string, have int64) (Answer, error) {
	if !packageID.MatchString(pkg) || have < 0 {
		return Answer{}, ErrBad
	}
	on, err := s.serving(ctx)
	if err != nil {
		return Answer{}, err
	}
	m := s.load()
	if len(m.Apps) == 0 {
		return Answer{State: None, Reason: ReasonNoFiles}, nil
	}
	if !on {
		return Answer{State: None, Reason: ReasonSwitchedOff}, nil
	}
	for i := range m.Apps {
		b := m.Apps[i]
		if b.Package != pkg {
			continue
		}
		a := Answer{Release: m.Release, Notes: m.Notes, Build: &b}
		switch {
		case b.VersionCode > have:
			a.State = Newer
		case b.VersionCode == have:
			a.State = Current
		default:
			a.State = Older
		}
		return a, nil
	}
	return Answer{State: None, Reason: ReasonUnknownPackage}, nil
}

// Download is an open app file. Close it when done.
type Download struct {
	*os.File
	Build   Build
	release func()
}

// Close closes the file and frees its place.
func (d *Download) Close() error {
	err := d.File.Close()
	d.release()
	return err
}

// Open finds the file for one package id. Only a package listed in apps.json is ever opened, and
// the name comes from apps.json, never from the request.
func (s *Service) Open(ctx context.Context, pkg string) (*Download, error) {
	if !packageID.MatchString(pkg) {
		return nil, ErrBad
	}
	on, err := s.serving(ctx)
	if err != nil {
		return nil, err
	}
	if !on {
		return nil, ErrNotFound
	}
	var found *Build
	m := s.load()
	for i := range m.Apps {
		if m.Apps[i].Package == pkg {
			found = &m.Apps[i]
			break
		}
	}
	if found == nil {
		return nil, ErrNotFound
	}
	s.mu.Lock()
	if s.open >= MaxOpen {
		s.mu.Unlock()
		return nil, ErrBusy
	}
	s.open++
	s.mu.Unlock()
	free := func() { s.mu.Lock(); s.open--; s.mu.Unlock() }
	f, err := os.Open(filepath.Join(s.dir(), found.File))
	if err != nil {
		free()
		return nil, ErrNotFound
	}
	return &Download{File: f, Build: *found, release: free}, nil
}
