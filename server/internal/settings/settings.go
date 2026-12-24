// Package settings holds the typed settings catalog and the values people
// choose (spec section 6). It does not decide who may change a value; callers
// check that first. A value that was never chosen is "not set" and resolves to
// the catalog default; false, zero and an empty string are real values.
package settings

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

//go:embed catalog.gen.json
var catalogJSON []byte

// Def is one catalog entry.
type Def struct {
	Key           string   `json:"key"`
	Label         string   `json:"label"`
	Type          string   `json:"type"`
	Allowed       []any    `json:"allowed"`
	Default       any      `json:"default"`
	Scope         string   `json:"scope"`
	AdminLockable bool     `json:"adminLockable"`
	DependsOn     []string `json:"dependsOn"`
	ReadableBy    string   `json:"readableBy"`
	ChangeableBy  string   `json:"changeableBy"`
}

// Catalog is the loaded contracts/settings.yaml.
type Catalog struct {
	Version  int   `json:"version"`
	Settings []Def `json:"settings"`
	byKey    map[string]Def
}

// Load reads the embedded catalog.
func Load() (*Catalog, error) {
	var c Catalog
	if err := json.Unmarshal(catalogJSON, &c); err != nil {
		return nil, fmt.Errorf("settings: bad catalog: %w", err)
	}
	c.byKey = map[string]Def{}
	for _, d := range c.Settings {
		c.byKey[d.Key] = d
	}
	return &c, nil
}

// Def returns the entry for a key.
func (c *Catalog) Def(key string) (Def, bool) { d, ok := c.byKey[key]; return d, ok }

var (
	ErrUnknown  = errors.New("settings: no such setting")
	ErrBadValue = errors.New("settings: that value is not allowed for this setting")
	ErrLocked   = errors.New("settings: a Group Admin has locked this setting")
	ErrScope    = errors.New("settings: wrong kind of owner for this setting")
)

// Source says where a resolved value came from.
type Source string

const (
	FromDefault Source = "default"
	FromChoice  Source = "choice"
	FromLock    Source = "lock"
)

// Resolved is a setting's effective value. IsSet is false when the value is the
// catalog default and nobody chose it.
type Resolved struct {
	Value  any
	IsSet  bool
	Source Source
}

// Service reads and writes values.
type Service struct {
	DB  *sql.DB
	Cat *Catalog
	Now func() time.Time
}

// Defs lists the catalog in its own order.
func (s *Service) Defs() []Def { return s.Cat.Settings }

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Validate checks a value against the catalog entry and returns it in its
// stored form.
func (d Def) Validate(v any) (any, error) {
	switch d.Type {
	case "boolean":
		if b, ok := v.(bool); ok {
			return b, nil
		}
	case "integer":
		switch n := v.(type) {
		case int:
			return float64(n), nil
		case float64:
			if n == float64(int64(n)) {
				return n, nil
			}
		}
	case "string":
		if str, ok := v.(string); ok {
			return str, nil
		}
	case "enum":
		if str, ok := v.(string); ok {
			for _, a := range d.Allowed {
				if a == str {
					return str, nil
				}
			}
		}
	case "list":
		if l, ok := v.([]any); ok {
			return l, nil
		}
	}
	return nil, ErrBadValue
}

func (s *Service) def(key, scope string) (Def, error) {
	d, ok := s.Cat.Def(key)
	if !ok {
		return d, ErrUnknown
	}
	if d.Scope != scope {
		return d, ErrScope
	}
	return d, nil
}

// Get resolves a membership setting: a Group Admin's lock first, then the
// member's own choice, then the catalog default.
func (s *Service) Get(ctx context.Context, key, groupID, membershipID string) (Resolved, error) {
	d, err := s.def(key, "membership")
	if err != nil {
		return Resolved{}, err
	}
	var raw string
	err = s.DB.QueryRowContext(ctx, `SELECT value FROM setting_locks WHERE group_id = ? AND key = ?`, groupID, key).Scan(&raw)
	if err == nil {
		v, err := decode(raw)
		return Resolved{Value: v, IsSet: true, Source: FromLock}, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Resolved{}, err
	}
	err = s.DB.QueryRowContext(ctx, `SELECT value FROM setting_values WHERE key = ? AND owner_id = ?`, key, membershipID).Scan(&raw)
	if err == nil {
		v, err := decode(raw)
		return Resolved{Value: v, IsSet: true, Source: FromChoice}, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Resolved{}, err
	}
	return Resolved{Value: d.Default, Source: FromDefault}, nil
}

func decode(raw string) (any, error) {
	var v any
	err := json.Unmarshal([]byte(raw), &v)
	return v, err
}

// Set records a member's own choice. It is refused while a lock holds.
func (s *Service) Set(ctx context.Context, key, groupID, membershipID, byAccount string, value any) error {
	d, err := s.def(key, "membership")
	if err != nil {
		return err
	}
	v, err := d.Validate(value)
	if err != nil {
		return err
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM setting_locks WHERE group_id = ? AND key = ?`, groupID, key).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrLocked
	}
	b, _ := json.Marshal(v)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO setting_values (key, owner_id, value, changed_by, changed_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (key, owner_id) DO UPDATE SET value = excluded.value, changed_by = excluded.changed_by, changed_at = excluded.changed_at`,
		key, membershipID, string(b), byAccount, s.now().UTC().Format(time.RFC3339Nano))
	return err
}

// Reset removes a member's choice so the setting is "not set" again.
func (s *Service) Reset(ctx context.Context, key, membershipID string) error {
	if _, err := s.def(key, "membership"); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM setting_values WHERE key = ? AND owner_id = ?`, key, membershipID)
	return err
}

// Lock fixes a lockable setting for a whole group. Members' own choices are
// kept and apply again when the lock is lifted.
func (s *Service) Lock(ctx context.Context, key, groupID, byAccount string, value any) error {
	d, err := s.def(key, "membership")
	if err != nil {
		return err
	}
	if !d.AdminLockable {
		return ErrScope
	}
	v, err := d.Validate(value)
	if err != nil {
		return err
	}
	b, _ := json.Marshal(v)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO setting_locks (group_id, key, value, changed_by, changed_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (group_id, key) DO UPDATE SET value = excluded.value, changed_by = excluded.changed_by, changed_at = excluded.changed_at`,
		groupID, key, string(b), byAccount, s.now().UTC().Format(time.RFC3339Nano))
	return err
}

// Unlock lifts a group lock.
func (s *Service) Unlock(ctx context.Context, key, groupID string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM setting_locks WHERE group_id = ? AND key = ?`, groupID, key)
	return err
}

// Entry is one choice a member made.
type Entry struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value any    `json:"value"`
}

// Mine lists the membership settings the person chose themselves, for their own export. A Group Admin's lock and
// a default are not their choice and are left out.
func (s *Service) Mine(ctx context.Context, groupID, membershipID string) ([]Entry, error) {
	out := []Entry{}
	for _, d := range s.Cat.Settings {
		if d.Scope != "membership" {
			continue
		}
		r, err := s.Get(ctx, d.Key, groupID, membershipID)
		if err != nil {
			return nil, err
		}
		if r.Source == FromChoice {
			out = append(out, Entry{Key: d.Key, Label: d.Label, Value: r.Value})
		}
	}
	return out, nil
}
