// Package testdb gives tests a fully migrated database without paying for the migrations every time. Running every migration costs about 80
// milliseconds, but about 2.7 seconds under the race detector, and a package with a hundred tests paid that a hundred times. The first call in a
// test run migrates a template once; every call after copies it. migrate.Up on the copy has nothing left to do, and the migrations themselves are
// still tested where they belong (internal/migrate) and by the template being built from the same embedded set the server uses.
//
// Only tests import this package.
package testdb

import (
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/store"
)

var (
	once     sync.Once
	template string
	buildErr error
)

func build() {
	dir, err := os.MkdirTemp("", "famlogic-testdb-")
	if err != nil {
		buildErr = err
		return
	}
	template = filepath.Join(dir, "template.db")
	db, err := store.Open(template)
	if err != nil {
		buildErr = err
		return
	}
	ms, err := migrate.Embedded()
	if err != nil {
		db.Close()
		buildErr = err
		return
	}
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		db.Close()
		buildErr = err
		return
	}
	// Fold the write-ahead log into the one file so copying the file copies everything.
	if _, err := db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		db.Close()
		buildErr = err
		return
	}
	buildErr = db.Close()
}

// Open copies the migrated template to path and opens it. The path must not exist yet.
func Open(path string) (*sql.DB, error) {
	once.Do(build)
	if buildErr != nil {
		return nil, fmt.Errorf("testdb: cannot build the template database: %w", buildErr)
	}
	src, err := os.Open(template)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return nil, err
	}
	if err := dst.Close(); err != nil {
		return nil, err
	}
	return store.Open(path)
}
