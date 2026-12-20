package crypto

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// The recovery kit is one file holding the master key and the backup key,
// sealed under a passphrase the family chooses and keeps apart from the
// server and from its backups (spec 05C, OPEN-07). With the kit, a clean host
// can read a backup without the original server or its boot drive.

// KitFormat names the file format; KitVersion changes only when it must.
const (
	KitFormat  = "famlogic-recovery-kit"
	KitVersion = 1
)

// MinPassphraseLength is the shortest passphrase accepted, in characters.
// Proposed (spec 12): a long phrase beats a short complex one.
const MinPassphraseLength = 12

// Argon2id settings written into new kits. A kit records its own, so these can
// be raised later without breaking old kits.
const (
	kitTime    = 3
	kitMemory  = 64 * 1024 // KiB
	kitThreads = 4

	// Limits on what an imported kit may ask for, so a crafted file cannot
	// make the server run out of memory or time.
	maxKitMemory  = 1024 * 1024 // KiB
	maxKitTime    = 10
	maxKitThreads = 16
)

// ErrKitPassphrase is returned for a wrong passphrase and for a damaged kit
// alike: they cannot be told apart, and should not be.
var ErrKitPassphrase = errors.New("the recovery kit did not open: wrong passphrase or damaged file")

type kitFile struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	KDF     kitKDF `json:"kdf"`
	Sealed  string `json:"sealed"`
}

type kitKDF struct {
	Alg       string `json:"alg"`
	Time      uint32 `json:"time"`
	MemoryKiB uint32 `json:"memory_kib"`
	Threads   uint8  `json:"threads"`
	Salt      string `json:"salt"`
}

// kitPayload is what the passphrase protects.
type kitPayload struct {
	CreatedAt   string `json:"created_at"`
	MasterKey   string `json:"master_key"`
	MasterKeyID string `json:"master_key_id"`
	BackupKey   string `json:"backup_key"`
	BackupKeyID string `json:"backup_key_id"`
}

// Kit is an opened recovery kit.
type Kit struct {
	CreatedAt time.Time
	Master    Key
	Backup    Key
}

func kitContext(version int) []byte { return []byte(fmt.Sprintf("%s v%d", KitFormat, version)) }

func kitKey(passphrase string, k kitKDF, salt []byte) Key {
	var out Key
	copy(out[:], argon2.IDKey([]byte(passphrase), salt, k.Time, k.MemoryKiB, k.Threads, KeySize))
	return out
}

// ExportKit returns the recovery kit file for the given keys.
func ExportKit(master, backup Key, passphrase string, now time.Time) ([]byte, error) {
	if utf8.RuneCountInString(passphrase) < MinPassphraseLength {
		return nil, fmt.Errorf("the passphrase must be at least %d characters", MinPassphraseLength)
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	kdf := kitKDF{Alg: "argon2id", Time: kitTime, MemoryKiB: kitMemory, Threads: kitThreads, Salt: base64.StdEncoding.EncodeToString(salt)}
	payload, err := json.Marshal(kitPayload{
		CreatedAt:   now.UTC().Format(time.RFC3339),
		MasterKey:   base64.StdEncoding.EncodeToString(master[:]),
		MasterKeyID: master.ID(),
		BackupKey:   base64.StdEncoding.EncodeToString(backup[:]),
		BackupKeyID: backup.ID(),
	})
	if err != nil {
		return nil, err
	}
	sealed, err := seal(kitKey(passphrase, kdf, salt), payload, kitContext(KitVersion))
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(kitFile{
		Format: KitFormat, Version: KitVersion, KDF: kdf,
		Sealed: base64.StdEncoding.EncodeToString(sealed),
	}, "", "  ")
}

// OpenKit opens a recovery kit with its passphrase and checks it is whole.
func OpenKit(file []byte, passphrase string) (Kit, error) {
	var f kitFile
	if err := json.Unmarshal(file, &f); err != nil || f.Format != KitFormat {
		return Kit{}, errors.New("this is not a FamLogic recovery kit")
	}
	if f.Version != KitVersion {
		return Kit{}, fmt.Errorf("this recovery kit is format %d; this server reads format %d", f.Version, KitVersion)
	}
	k := f.KDF
	if k.Alg != "argon2id" || k.Time < 1 || k.Time > maxKitTime || k.MemoryKiB < 8 || k.MemoryKiB > maxKitMemory || k.Threads < 1 || k.Threads > maxKitThreads {
		return Kit{}, errors.New("this recovery kit asks for settings this server will not use")
	}
	salt, err := base64.StdEncoding.DecodeString(k.Salt)
	if err != nil || len(salt) < 8 {
		return Kit{}, ErrKitPassphrase
	}
	sealed, err := base64.StdEncoding.DecodeString(f.Sealed)
	if err != nil {
		return Kit{}, ErrKitPassphrase
	}
	raw, err := open(kitKey(passphrase, k, salt), sealed, kitContext(f.Version))
	if err != nil {
		return Kit{}, ErrKitPassphrase
	}
	var p kitPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Kit{}, ErrKitPassphrase
	}
	master, err := decodeKey(p.MasterKey, p.MasterKeyID)
	if err != nil {
		return Kit{}, fmt.Errorf("the master key in this kit is damaged: %w", err)
	}
	backup, err := decodeKey(p.BackupKey, p.BackupKeyID)
	if err != nil {
		return Kit{}, fmt.Errorf("the backup key in this kit is damaged: %w", err)
	}
	created, _ := time.Parse(time.RFC3339, p.CreatedAt)
	return Kit{CreatedAt: created, Master: master, Backup: backup}, nil
}

func decodeKey(b64, id string) (Key, error) {
	b, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(b) != KeySize {
		return Key{}, errors.New("wrong length")
	}
	var k Key
	copy(k[:], b)
	if k.ID() != id {
		return Key{}, errors.New("its checksum does not match")
	}
	return k, nil
}

// Matches reports whether the kit holds exactly these keys. Setup uses it to
// confirm the saved kit is the right one before finishing.
func (k Kit) Matches(master, backup Key) bool { return k.Master == master && k.Backup == backup }

// ImportKit restores both keys from a kit onto an empty key mount, as on a
// clean host. It never replaces a key that is already there.
func ImportKit(file []byte, passphrase, keyDir string) (Kit, error) {
	kit, err := OpenKit(file, passphrase)
	if err != nil {
		return Kit{}, err
	}
	for _, name := range []string{MasterKeyFile, BackupKeyFile} {
		if _, err := os.Stat(filepath.Join(keyDir, name)); err == nil {
			return Kit{}, fmt.Errorf("the key mount %s already holds %s, which will not be replaced. Import into an empty key mount", keyDir, name)
		}
	}
	if err := StoreMaster(keyDir, kit.Master); err != nil {
		return Kit{}, err
	}
	if err := StoreBackupKey(keyDir, kit.Backup); err != nil {
		return Kit{}, err
	}
	return kit, nil
}
