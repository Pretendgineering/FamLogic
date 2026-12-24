package appupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

const (
	appFoss     = "org.famlogic.app.dev"
	appGoogle   = "org.famlogic.app.google.dev"
	launcher    = "org.famlogic.launcher.dev"
	signerCedar = "b4f07253f37913d6f08e4e38504653a7184ea01367996bde85ed4a00f0769af4"
)

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// carry writes a folder like the one the server image holds: APKs (made-up bytes) and apps.json.
func carry(t *testing.T, code int64, notes string) string {
	t.Helper()
	dir := t.TempDir()
	var apps []Build
	for _, p := range []struct{ pkg, product, edition string }{
		{appFoss, "app", "foss"}, {appGoogle, "app", "google"}, {launcher, "launcher", "foss"},
	} {
		body := []byte("made-up apk for " + p.pkg)
		name := "famlogic-" + p.product + "-" + p.edition + "-1.0.0-alpha.20.apk"
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
		apps = append(apps, Build{Package: p.pkg, Product: p.product, Edition: p.edition, VersionName: "1.0.0-alpha.20",
			VersionCode: code, File: name, Size: int64(len(body)), SHA256: sum(body), SignerSHA256: signerCedar})
	}
	raw, _ := json.Marshal(manifest{Format: 1, Release: "1.0.0-alpha.20", Apps: apps, Notes: notes})
	if err := os.WriteFile(filepath.Join(dir, "apps.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newSvc(t *testing.T, dir string) *Service {
	t.Helper()
	db, err := testdb.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &Service{DB: db, Dir: dir}
}

func TestOffersOnlyTheAskedPackageAndOnlyANewerBuild(t *testing.T) {
	s := newSvc(t, carry(t, 20, "What is new."))
	ctx := context.Background()

	a, err := s.Check(ctx, appFoss, 12)
	if err != nil || a.State != Newer || a.Build == nil || a.Build.Package != appFoss || a.Build.VersionName != "1.0.0-alpha.20" || a.Notes != "What is new." {
		t.Fatalf("newer for the FOSS app: %+v %v", a, err)
	}
	if a.Build.File != "" && a.Build.Package != appFoss {
		t.Fatal("the answer carries another package")
	}
	for have, want := range map[int64]State{20: Current, 25: Older, 0: Newer} {
		a, err := s.Check(ctx, appFoss, have)
		if err != nil || a.State != want {
			t.Fatalf("have %d: %+v %v, want %s", have, a, err, want)
		}
	}
	// A package the server does not carry is never mapped onto another one.
	a, err = s.Check(ctx, "org.famlogic.app.other", 1)
	if err != nil || a.State != None || a.Reason != ReasonUnknownPackage || a.Build != nil {
		t.Fatalf("unknown package: %+v %v", a, err)
	}
	// The launcher is asked about separately and gets the launcher.
	a, _ = s.Check(ctx, launcher, 1)
	if a.State != Newer || a.Build.Package != launcher {
		t.Fatalf("launcher: %+v", a)
	}
	if _, err := s.Check(ctx, "../etc/passwd", 1); !errors.Is(err, ErrBad) {
		t.Fatalf("a bad package id must be refused, got %v", err)
	}
	if _, err := s.Check(ctx, appFoss, -1); !errors.Is(err, ErrBad) {
		t.Fatalf("a negative version must be refused, got %v", err)
	}
}

func TestNoFilesAndSwitchedOffOfferNothing(t *testing.T) {
	ctx := context.Background()
	s := newSvc(t, filepath.Join(t.TempDir(), "missing"))
	a, err := s.Check(ctx, appFoss, 1)
	if err != nil || a.State != None || a.Reason != ReasonNoFiles {
		t.Fatalf("no folder: %+v %v", a, err)
	}
	st, _ := s.Status(ctx)
	if st.HasFiles || len(st.Builds) != 0 || !st.Serving {
		t.Fatalf("status with no files: %+v", st)
	}

	s = newSvc(t, carry(t, 20, ""))
	st, err = s.SetServing(ctx, "acc_admin", false)
	if err != nil || st.Serving || !st.HasFiles || len(st.Builds) != 3 {
		t.Fatalf("switched off: %+v %v", st, err)
	}
	a, _ = s.Check(ctx, appFoss, 1)
	if a.State != None || a.Reason != ReasonSwitchedOff {
		t.Fatalf("serving off must offer nothing: %+v", a)
	}
	if _, err := s.Open(ctx, appFoss); !errors.Is(err, ErrNotFound) {
		t.Fatalf("serving off must not open a file, got %v", err)
	}
	if st, _ = s.SetServing(ctx, "acc_admin", true); !st.Serving {
		t.Fatal("switching back on")
	}
	if a, _ = s.Check(ctx, appFoss, 1); a.State != Newer {
		t.Fatalf("on again: %+v", a)
	}
}

func TestLeavesOutEntriesThatAreMissingWrongSizedOrUnsafe(t *testing.T) {
	dir := carry(t, 20, "")
	var m manifest
	raw, _ := os.ReadFile(filepath.Join(dir, "apps.json"))
	_ = json.Unmarshal(raw, &m)
	// One file removed, one resized, one pointing outside the folder.
	_ = os.Remove(filepath.Join(dir, m.Apps[0].File))
	_ = os.WriteFile(filepath.Join(dir, m.Apps[1].File), []byte("changed length of file"), 0o644)
	m.Apps[2].File = "../outside.apk"
	raw, _ = json.Marshal(m)
	_ = os.WriteFile(filepath.Join(dir, "apps.json"), raw, 0o644)

	s := newSvc(t, dir)
	st, err := s.Status(context.Background())
	if err != nil || st.HasFiles || len(st.Builds) != 0 {
		t.Fatalf("every unsafe or damaged entry must be left out: %+v %v", st, err)
	}
}

func TestOpensTheListedFileAndLimitsOpenDownloads(t *testing.T) {
	ctx := context.Background()
	s := newSvc(t, carry(t, 20, ""))
	var open []*Download
	for i := 0; i < MaxOpen; i++ {
		d, err := s.Open(ctx, appFoss)
		if err != nil {
			t.Fatalf("download %d: %v", i, err)
		}
		if d.Build.Package != appFoss {
			t.Fatalf("opened %s", d.Build.Package)
		}
		open = append(open, d)
	}
	if _, err := s.Open(ctx, appFoss); !errors.Is(err, ErrBusy) {
		t.Fatalf("one more than the limit must be busy, got %v", err)
	}
	open[0].Close()
	d, err := s.Open(ctx, launcher)
	if err != nil {
		t.Fatalf("a place was freed: %v", err)
	}
	d.Close()
	for _, o := range open[1:] {
		o.Close()
	}
	if _, err := s.Open(ctx, "org.famlogic.app.other"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a package that is not listed, got %v", err)
	}
	if _, err := s.Open(ctx, "a/b"); !errors.Is(err, ErrBad) {
		t.Fatalf("a bad package id, got %v", err)
	}
}

func TestReadsAChangedAppsJSON(t *testing.T) {
	dir := carry(t, 20, "")
	s := newSvc(t, dir)
	if a, _ := s.Check(context.Background(), appFoss, 20); a.State != Current {
		t.Fatalf("first read: %+v", a)
	}
	other := carry(t, 30, "")
	for _, n := range []string{"apps.json"} {
		raw, _ := os.ReadFile(filepath.Join(other, n))
		_ = os.WriteFile(filepath.Join(dir, n), raw, 0o644)
	}
	entries, _ := os.ReadDir(other)
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".apk" {
			raw, _ := os.ReadFile(filepath.Join(other, e.Name()))
			_ = os.WriteFile(filepath.Join(dir, e.Name()), raw, 0o644)
		}
	}
	if a, _ := s.Check(context.Background(), appFoss, 20); a.State != Newer {
		t.Fatalf("after the file changed: %+v", a)
	}
}
