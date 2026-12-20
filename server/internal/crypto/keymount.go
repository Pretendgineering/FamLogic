// Package crypto holds the key hierarchy, envelope encryption and the
// recovery kit (spec 12.4, OPEN-07).
package crypto

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// KeySize is the length in bytes of every key.
const KeySize = 32

// MasterKeyFile is the name of the master key file inside the key mount.
const MasterKeyFile = "master.key"

const masterKeyHeader = "famlogic-master-key-v1"

// Key is a 32-byte secret. It never prints itself.
type Key [KeySize]byte

// String hides the key, so a log line or an error can never leak it.
func (Key) String() string { return "[key]" }

// GoString hides the key in %#v output too.
func (Key) GoString() string { return "[key]" }

// NewKey returns a fresh random key.
func NewKey() (Key, error) {
	var k Key
	if _, err := rand.Read(k[:]); err != nil {
		return Key{}, fmt.Errorf("cannot read random bytes: %w", err)
	}
	return k, nil
}

// ID is a short public fingerprint of the key, safe to show and log. It lets
// the server and a recovery kit tell whether they hold the same key.
func (k Key) ID() string {
	m := hmac.New(sha256.New, k[:])
	m.Write([]byte("famlogic key id v1"))
	return hex.EncodeToString(m.Sum(nil)[:8])
}

// ErrNoKey means the key mount is usable but holds no master key.
var ErrNoKey = errors.New("the key mount holds no master key")

// CheckMount checks the key mount is a real folder outside the data
// directory, and that neither folder holds the other. It does not create
// anything: an absent mount is a deployment mistake, not a first run.
func CheckMount(keyDir, dataDir string) error {
	if keyDir == "" {
		return errors.New("no key mount is set")
	}
	st, err := os.Stat(keyDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("the key mount %s does not exist. Mount a separate folder or Docker secret there, outside the data volume", keyDir)
		}
		return fmt.Errorf("cannot read the key mount %s: %w", keyDir, err)
	}
	if !st.IsDir() {
		return fmt.Errorf("the key mount %s is a file, not a folder", keyDir)
	}
	realKey, err := filepath.EvalSymlinks(keyDir)
	if err != nil {
		return fmt.Errorf("cannot resolve the key mount %s: %w", keyDir, err)
	}
	realData := dataDir
	if r, err := filepath.EvalSymlinks(dataDir); err == nil {
		realData = r
	} else if abs, err := filepath.Abs(dataDir); err == nil {
		realData = abs
	}
	if realKey, err = filepath.Abs(realKey); err != nil {
		return err
	}
	if within(realKey, realData) || within(realData, realKey) {
		return fmt.Errorf("the key mount %s overlaps the data directory %s. Keep the key on a separate mount, or a copy of the data would carry the key with it", keyDir, dataDir)
	}
	return nil
}

// within reports whether path is the same as, or inside, dir.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// LoadMaster reads the master key from the key mount.
func LoadMaster(keyDir string) (Key, error) {
	path := filepath.Join(keyDir, MasterKeyFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Key{}, ErrNoKey
		}
		return Key{}, fmt.Errorf("cannot read the master key %s: %w", path, err)
	}
	k, err := parseMaster(string(raw))
	if err != nil {
		return Key{}, fmt.Errorf("the master key file %s is damaged (%s). Restore it from the recovery kit", path, err)
	}
	return k, nil
}

func parseMaster(s string) (Key, error) { return parseKey(s, masterKeyHeader) }

// CreateMaster writes a new master key to the key mount. It refuses to
// replace one that exists, because that would orphan everything encrypted.
func CreateMaster(keyDir string) (Key, error) {
	k, err := NewKey()
	if err != nil {
		return Key{}, err
	}
	if err := StoreMaster(keyDir, k); err != nil {
		return Key{}, err
	}
	return k, nil
}

// StoreMaster writes the given master key to an empty key mount, as when a
// recovery kit is imported. It never overwrites an existing key file.
func StoreMaster(keyDir string, k Key) error {
	path := filepath.Join(keyDir, MasterKeyFile)
	tmp, err := os.CreateTemp(keyDir, ".master-*")
	if err != nil {
		return fmt.Errorf("the key mount %s is not writable: %w", keyDir, err)
	}
	defer os.Remove(tmp.Name())
	body := masterBody(k)
	if _, err := tmp.WriteString(body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// Link, not rename: it fails if a key file appeared in the meantime.
	if err := os.Link(tmp.Name(), path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("a master key already exists in %s and will not be replaced", keyDir)
		}
		return fmt.Errorf("cannot save the master key in %s: %w", keyDir, err)
	}
	return nil
}

// OpenMaster is the startup rule. It checks the mount, then loads the key.
// A key is created only when firstRun is true (no database exists yet);
// otherwise a missing key means the wrong or an empty mount, and creating a
// new one would silently lock the family out of its data.
func OpenMaster(keyDir, dataDir string, firstRun bool) (Key, error) {
	if err := CheckMount(keyDir, dataDir); err != nil {
		return Key{}, err
	}
	k, err := LoadMaster(keyDir)
	if err == nil {
		return k, nil
	}
	if !errors.Is(err, ErrNoKey) {
		return Key{}, err
	}
	if !firstRun {
		return Key{}, fmt.Errorf("the key mount %s has no master key, but this server already has data. Mount the folder that holds %s, or restore it from the recovery kit", keyDir, MasterKeyFile)
	}
	return CreateMaster(keyDir)
}

// PreviousKeyFile holds the old master key while a rotation is under way.
const PreviousKeyFile = "master.key.previous"

func masterBody(k Key) string { return keyBody(masterKeyHeader, k) }

// writeFileAtomic writes body to path through a temporary file in the same
// folder, so a crash leaves the old file or the new one, never half of one.
func writeFileAtomic(path, body string) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".key-*")
	if err != nil {
		return fmt.Errorf("the key mount %s is not writable: %w", dir, err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func keepPrevious(keyDir string, old Key) error {
	return writeFileAtomic(filepath.Join(keyDir, PreviousKeyFile), masterBody(old))
}

func replaceMaster(keyDir string, k Key) error {
	return writeFileAtomic(filepath.Join(keyDir, MasterKeyFile), masterBody(k))
}

func removePrevious(keyDir string) error {
	err := os.Remove(filepath.Join(keyDir, PreviousKeyFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// LoadPrevious returns the old master key left by an interrupted rotation, or
// nil when there is none.
func LoadPrevious(keyDir string) (*Key, error) {
	raw, err := os.ReadFile(filepath.Join(keyDir, PreviousKeyFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	k, err := parseMaster(string(raw))
	if err != nil {
		return nil, fmt.Errorf("the file %s is damaged (%s)", PreviousKeyFile, err)
	}
	return &k, nil
}

// FinishRotation removes the leftover previous key once the keyring has
// re-wrapped everything under the current master.
func FinishRotation(keyDir string) error { return removePrevious(keyDir) }

// BackupKeyFile is the backup key's file in the key mount. Backups are sealed
// with this key, which is separate from the master key and also held in the
// recovery kit (spec 12.4, 02E).
const BackupKeyFile = "backup.key"

const backupKeyHeader = "famlogic-backup-key-v1"

// OpenBackupKey loads the backup key from the key mount, creating it when it
// is missing. Unlike the master key, a missing backup key never locks anyone
// out of data, so it is simply made; the recovery kit must then be exported
// again.
func OpenBackupKey(keyDir string) (key Key, created bool, err error) {
	path := filepath.Join(keyDir, BackupKeyFile)
	raw, err := os.ReadFile(path)
	if err == nil {
		k, perr := parseKey(string(raw), backupKeyHeader)
		if perr != nil {
			return Key{}, false, fmt.Errorf("the backup key file %s is damaged (%s). Restore it from the recovery kit", path, perr)
		}
		return k, false, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return Key{}, false, fmt.Errorf("cannot read the backup key %s: %w", path, err)
	}
	k, err := NewKey()
	if err != nil {
		return Key{}, false, err
	}
	if err := StoreBackupKey(keyDir, k); err != nil {
		return Key{}, false, err
	}
	return k, true, nil
}

// StoreBackupKey writes the backup key to the key mount without replacing
// one that is there.
func StoreBackupKey(keyDir string, k Key) error {
	path := filepath.Join(keyDir, BackupKeyFile)
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("a backup key already exists in %s and will not be replaced", keyDir)
	}
	return writeFileAtomic(path, keyBody(backupKeyHeader, k))
}

func keyBody(header string, k Key) string {
	return header + "\n" + base64.StdEncoding.EncodeToString(k[:]) + "\n"
}

func parseKey(s, header string) (Key, error) {
	f := strings.Fields(s)
	if len(f) != 2 || f[0] != header {
		return Key{}, errors.New("unknown format")
	}
	b, err := base64.StdEncoding.DecodeString(f[1])
	if err != nil || len(b) != KeySize {
		return Key{}, errors.New("wrong key length")
	}
	var k Key
	copy(k[:], b)
	return k, nil
}
