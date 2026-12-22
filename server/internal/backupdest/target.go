package backupdest

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/backup"
)

// A Target is one place archives can be kept: a folder, an SFTP server, an
// object store. The copy logic is the same for all of them.
type Target interface {
	// Available says whether the place can be reached now. A false answer
	// carries a plain-words reason and is reported as unavailable, not failed.
	Available(ctx context.Context) (ok bool, why string)
	// Put stores the local file under name. A half-sent file must never be
	// left under that name.
	Put(ctx context.Context, name, localPath string) error
	// Open reads a stored archive.
	Open(ctx context.Context, name string) (io.ReadCloser, error)
	// Names lists the archives stored, oldest first.
	Names(ctx context.Context) ([]string, error)
	// Remove deletes one stored archive.
	Remove(ctx context.Context, name string) error
	Close() error
}

// archive names are the only files this package ever lists or removes.
func isArchiveName(n string) bool {
	return strings.HasPrefix(n, "famlogic-") && strings.HasSuffix(n, ".flbk")
}

func sortedArchiveNames(all []string) []string {
	var out []string
	for _, n := range all {
		if isArchiveName(n) {
			out = append(out, n)
		}
	}
	sort.Strings(out) // names carry a UTC timestamp
	return out
}

// pruneTarget keeps the newest keep archives and removes the rest.
func pruneTarget(ctx context.Context, t Target, keep int) {
	names, err := t.Names(ctx)
	if err != nil {
		return
	}
	names = sortedArchiveNames(names)
	if len(names) <= keep {
		return
	}
	for _, n := range names[:len(names)-keep] {
		_ = t.Remove(ctx, n)
	}
}

// dirTarget is a folder on a disk, a mounted share or a USB drive.
type dirTarget struct{ dir string }

func (d dirTarget) Available(context.Context) (bool, string) {
	// Never create the folder: if a USB drive is not mounted, its mount point
	// is an empty folder on the system disk, and writing there would look like
	// a good copy that is not.
	if st, err := os.Stat(d.dir); err != nil || !st.IsDir() {
		return false, "the folder is not there. If it is a USB drive or a network share, check that it is connected."
	}
	if mounted, known := isMountPoint(d.dir); known && !mounted && isUnderMountRoot(d.dir) {
		return false, "nothing is mounted at that folder. Connect the drive or share, then try again."
	}
	return true, ""
}

func (d dirTarget) Put(_ context.Context, name, local string) error {
	return copyAtomic(local, filepath.Join(d.dir, name))
}

func (d dirTarget) Open(_ context.Context, name string) (io.ReadCloser, error) {
	return os.Open(filepath.Join(d.dir, name))
}

func (d dirTarget) Names(context.Context) ([]string, error) {
	files, err := backup.List(d.dir)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = filepath.Base(f)
	}
	return out, nil
}

func (d dirTarget) Remove(_ context.Context, name string) error {
	return os.Remove(filepath.Join(d.dir, name))
}

func (d dirTarget) Close() error { return nil }

func openLocal(p string) (*os.File, error) { return os.Open(p) }
