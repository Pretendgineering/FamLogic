package crypto

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"sync"
	"time"
)

// Record classes that are encrypted at rest (spec 12.4). A data key exists
// for each group and class.
const (
	ClassPrivate   = "private"
	ClassSensitive = "sensitive"
)

var classPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

const sealedVersion = 1

// Keyring holds the key hierarchy: master key -> per-group key-encryption key
// -> data keys per group and class. Only wrapped keys are stored; unwrapped
// keys live in memory.
type Keyring struct {
	db  *sql.DB
	now func() time.Time

	mu       sync.Mutex
	masters  map[string]Key // by key ID: the current master and, mid-rotation, the previous one
	current  string         // ID of the master used for new wraps
	keks     map[string]Key // by group
	dataKeys map[dkRef]Key
}

type dkRef struct {
	group, class string
	version      uint32
}

// NewKeyring opens the keyring. previous may be nil; it is the master key from
// an interrupted rotation, still needed to unwrap rows not yet re-wrapped.
func NewKeyring(ctx context.Context, db *sql.DB, master Key, previous *Key, now func() time.Time) (*Keyring, error) {
	k := &Keyring{
		db: db, now: now,
		masters:  map[string]Key{master.ID(): master},
		current:  master.ID(),
		keks:     map[string]Key{},
		dataKeys: map[dkRef]Key{},
	}
	if previous != nil {
		k.masters[previous.ID()] = *previous
	}
	// Finish an interrupted rotation, and refuse a master that fits nothing.
	if err := k.rewrapStale(ctx); err != nil {
		return nil, err
	}
	return k, nil
}

func (k *Keyring) stamp() string { return k.now().UTC().Format(time.RFC3339) }

func kekContext(group, masterID string) []byte {
	return []byte("famlogic kek v1|" + group + "|" + masterID)
}

func dataKeyContext(group, class string, version uint32) []byte {
	return []byte(fmt.Sprintf("famlogic data key v1|%s|%s|%d", group, class, version))
}

func recordContext(group, class string, version uint32, extra []byte) []byte {
	return append([]byte(fmt.Sprintf("famlogic record v1|%s|%s|%d|", group, class, version)), extra...)
}

// EnsureGroup creates the group's key-encryption key if it has none. It is
// safe to call again.
func (k *Keyring) EnsureGroup(ctx context.Context, group string) error {
	if group == "" {
		return errors.New("a group ID is required")
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	_, err := k.kek(ctx, group, true)
	return err
}

func (k *Keyring) kek(ctx context.Context, group string, create bool) (Key, error) {
	if kek, ok := k.keks[group]; ok {
		return kek, nil
	}
	var masterID string
	var wrapped []byte
	err := k.db.QueryRowContext(ctx, `SELECT master_key_id, wrapped_kek FROM group_keys WHERE group_id = ?`, group).Scan(&masterID, &wrapped)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if !create {
			return Key{}, fmt.Errorf("group %s has no keys yet", group)
		}
		kek, err := NewKey()
		if err != nil {
			return Key{}, err
		}
		master := k.masters[k.current]
		w, err := seal(master, kek[:], kekContext(group, k.current))
		if err != nil {
			return Key{}, err
		}
		if _, err := k.db.ExecContext(ctx, `INSERT INTO group_keys (group_id, master_key_id, wrapped_kek, created_at) VALUES (?, ?, ?, ?)`, group, k.current, w, k.stamp()); err != nil {
			return Key{}, err
		}
		k.keks[group] = kek
		return kek, nil
	case err != nil:
		return Key{}, err
	}
	master, ok := k.masters[masterID]
	if !ok {
		return Key{}, fmt.Errorf("the master key does not fit this database (needs key %s). Mount the right key folder or restore from the recovery kit", masterID)
	}
	raw, err := open(master, wrapped, kekContext(group, masterID))
	if err != nil {
		return Key{}, fmt.Errorf("the key for group %s is damaged: %w", group, err)
	}
	var kek Key
	copy(kek[:], raw)
	k.keks[group] = kek
	return kek, nil
}

// dataKey returns the key for a version, or the newest one (version 0) when
// create is true and none exists yet.
func (k *Keyring) dataKey(ctx context.Context, group, class string, version uint32, current bool) (Key, uint32, error) {
	kek, err := k.kek(ctx, group, false)
	if err != nil {
		return Key{}, 0, err
	}
	if current {
		err := k.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM data_keys WHERE group_id = ? AND class = ?`, group, class).Scan(&version)
		if err != nil {
			return Key{}, 0, err
		}
		if version == 0 {
			return k.newDataKey(ctx, group, class, kek, 1)
		}
	}
	ref := dkRef{group, class, version}
	if dk, ok := k.dataKeys[ref]; ok {
		return dk, version, nil
	}
	var wrapped []byte
	err = k.db.QueryRowContext(ctx, `SELECT wrapped_key FROM data_keys WHERE group_id = ? AND class = ? AND version = ?`, group, class, version).Scan(&wrapped)
	if errors.Is(err, sql.ErrNoRows) {
		return Key{}, 0, ErrCannotDecrypt
	}
	if err != nil {
		return Key{}, 0, err
	}
	raw, err := open(kek, wrapped, dataKeyContext(group, class, version))
	if err != nil {
		return Key{}, 0, ErrCannotDecrypt
	}
	var dk Key
	copy(dk[:], raw)
	k.dataKeys[ref] = dk
	return dk, version, nil
}

func (k *Keyring) newDataKey(ctx context.Context, group, class string, kek Key, version uint32) (Key, uint32, error) {
	dk, err := NewKey()
	if err != nil {
		return Key{}, 0, err
	}
	w, err := seal(kek, dk[:], dataKeyContext(group, class, version))
	if err != nil {
		return Key{}, 0, err
	}
	if _, err := k.db.ExecContext(ctx, `INSERT INTO data_keys (group_id, class, version, wrapped_key, created_at) VALUES (?, ?, ?, ?, ?)`, group, class, version, w, k.stamp()); err != nil {
		return Key{}, 0, err
	}
	k.dataKeys[dkRef{group, class, version}] = dk
	return dk, version, nil
}

// Seal encrypts plaintext for a group and class under that group's newest data
// key. The aad (for example the record ID) is authenticated: Open needs the
// same value. The group, class and key version are authenticated too, so
// sealed bytes cannot be moved to another group or class.
func (k *Keyring) Seal(ctx context.Context, group, class string, plaintext, aad []byte) ([]byte, error) {
	if !classPattern.MatchString(class) {
		return nil, fmt.Errorf("%q is not a valid class", class)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	dk, version, err := k.dataKey(ctx, group, class, 0, true)
	if err != nil {
		return nil, err
	}
	ct, err := seal(dk, plaintext, recordContext(group, class, version, aad))
	if err != nil {
		return nil, err
	}
	out := make([]byte, 5, 5+len(ct))
	out[0] = sealedVersion
	binary.BigEndian.PutUint32(out[1:], version)
	return append(out, ct...), nil
}

// Open decrypts bytes made by Seal.
func (k *Keyring) Open(ctx context.Context, group, class string, sealed, aad []byte) ([]byte, error) {
	if len(sealed) < 5 || sealed[0] != sealedVersion || !classPattern.MatchString(class) {
		return nil, ErrCannotDecrypt
	}
	version := binary.BigEndian.Uint32(sealed[1:5])
	k.mu.Lock()
	dk, _, err := k.dataKey(ctx, group, class, version, false)
	k.mu.Unlock()
	if err != nil {
		if errors.Is(err, ErrCannotDecrypt) {
			return nil, err
		}
		return nil, fmt.Errorf("%w (%s)", ErrCannotDecrypt, err)
	}
	return open(dk, sealed[5:], recordContext(group, class, version, aad))
}

// RotateDataKey makes a new data key the one used for new writes. Older keys
// stay, wrapped, so history opens without being re-encrypted. It returns the
// new version.
func (k *Keyring) RotateDataKey(ctx context.Context, group, class string) (uint32, error) {
	if !classPattern.MatchString(class) {
		return 0, fmt.Errorf("%q is not a valid class", class)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	kek, err := k.kek(ctx, group, false)
	if err != nil {
		return 0, err
	}
	var latest uint32
	if err := k.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM data_keys WHERE group_id = ? AND class = ?`, group, class).Scan(&latest); err != nil {
		return 0, err
	}
	_, v, err := k.newDataKey(ctx, group, class, kek, latest+1)
	return v, err
}

// RotateMaster replaces the master key. Every group key is re-wrapped under
// the new master in one transaction; no data key and no record changes.
// The new key is saved to the key mount before the database commits, keeping
// the old one beside it as master.key.previous until the commit is done, so a
// crash at any point leaves a state the next start can finish.
func (k *Keyring) RotateMaster(ctx context.Context, keyDir string, next Key) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	old := k.masters[k.current]
	if next == old {
		return errors.New("the new master key is the same as the current one")
	}
	if err := keepPrevious(keyDir, old); err != nil {
		return err
	}
	if err := replaceMaster(keyDir, next); err != nil {
		return err
	}
	k.masters[next.ID()] = next
	prev := k.current
	k.current = next.ID()
	if err := k.rewrapStale(ctx); err != nil {
		k.current = prev
		return err
	}
	delete(k.masters, prev)
	return removePrevious(keyDir)
}

// rewrapStale re-wraps every group key that is not wrapped under the current
// master, in one transaction.
func (k *Keyring) rewrapStale(ctx context.Context) error {
	tx, err := k.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT group_id, master_key_id, wrapped_kek FROM group_keys`)
	if err != nil {
		return err
	}
	type row struct {
		group, masterID string
		wrapped         []byte
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.group, &r.masterID, &r.wrapped); err != nil {
			rows.Close()
			return err
		}
		all = append(all, r)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	cur := k.masters[k.current]
	for _, r := range all {
		master, ok := k.masters[r.masterID]
		if !ok {
			return fmt.Errorf("the master key does not fit this database (needs key %s). Mount the right key folder or restore from the recovery kit", r.masterID)
		}
		if r.masterID == k.current {
			continue
		}
		raw, err := open(master, r.wrapped, kekContext(r.group, r.masterID))
		if err != nil {
			return fmt.Errorf("the key for group %s is damaged: %w", r.group, err)
		}
		w, err := seal(cur, raw, kekContext(r.group, k.current))
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE group_keys SET master_key_id = ?, wrapped_kek = ? WHERE group_id = ?`, k.current, w, r.group); err != nil {
			return err
		}
	}
	return tx.Commit()
}
