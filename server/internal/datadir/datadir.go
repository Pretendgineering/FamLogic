// Package datadir creates and checks the data directory layout on disk.
package datadir

import (
	"fmt"
	"os"
	"path/filepath"
)

// Layout holds the folders under the data directory.
type Layout struct {
	Root    string
	DB      string // the SQLite database and its recovery points
	Vault   string // Markdown mirror of shared-ordinary records
	Blobs   string // attachments, photos and media
	Backups string // local backup destination
	Logs    string // the server log, one file a day, kept 14 days
}

// For returns the layout for a root folder without touching the disk.
func For(root string) Layout {
	return Layout{
		Root:    root,
		DB:      filepath.Join(root, "db"),
		Vault:   filepath.Join(root, "vault"),
		Blobs:   filepath.Join(root, "blobs"),
		Backups: filepath.Join(root, "backups"),
		Logs:    filepath.Join(root, "logs"),
	}
}

// Prepare creates the layout if it is missing and checks it can be written.
// Running it again on an existing layout changes nothing.
func Prepare(root string) (Layout, error) {
	l := For(root)
	if st, err := os.Stat(root); err == nil && !st.IsDir() {
		return l, fmt.Errorf("the data directory %s is a file, not a folder", root)
	}
	for _, d := range []string{l.Root, l.DB, l.Vault, l.Blobs, l.Backups, l.Logs} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return l, fmt.Errorf("cannot create %s: %w", d, err)
		}
	}
	probe := filepath.Join(l.Root, ".write-test")
	if err := os.WriteFile(probe, nil, 0o600); err != nil {
		return l, fmt.Errorf("the data directory %s is not writable: %w", root, err)
	}
	os.Remove(probe)
	return l, nil
}
