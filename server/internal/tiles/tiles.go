// Package tiles holds the one tile catalog (spec section 7). Saved layouts are
// checked against it on the server, so a client cannot store a tile or a size
// the catalog does not offer.
package tiles

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

//go:embed catalog.gen.json
var catalogJSON []byte

// Setting is one per-instance setting of a tile.
type Setting struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Type    string `json:"type"`
	Default any    `json:"default"`
	// Options are the allowed values of a choice setting.
	Options []Option `json:"options,omitempty"`
}

// Option is one allowed value of a choice setting.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Tile is one catalog entry.
type Tile struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Module string `json:"module"`
	// Tool is the group tool this tile belongs to, if any; starters leave the
	// tile out where the group has switched that tool off.
	Tool      string            `json:"tool,omitempty"`
	Sizes     []string          `json:"sizes"`
	Minimum   string            `json:"minimum"`
	Essential map[string]string `json:"essential"`
	Empty     string            `json:"empty"`
	Denied    string            `json:"denied"`
	Easy      bool              `json:"easy"`
	// Source says the tile offers the Data source setting (spec 03K): the
	// active group, chosen groups or every group the person may use.
	Source   bool      `json:"source,omitempty"`
	Settings []Setting `json:"settings"`
}

// Catalog is the loaded contracts/tiles.yaml.
type Catalog struct {
	Version int    `json:"version"`
	Tiles   []Tile `json:"tiles"`
	byID    map[string]Tile
}

// Load reads the embedded catalog.
func Load() (*Catalog, error) {
	var c Catalog
	if err := json.Unmarshal(catalogJSON, &c); err != nil {
		return nil, fmt.Errorf("tile catalog: %w", err)
	}
	c.byID = make(map[string]Tile, len(c.Tiles))
	for _, t := range c.Tiles {
		if _, dup := c.byID[t.ID]; dup {
			return nil, fmt.Errorf("tile catalog: duplicate id %q", t.ID)
		}
		c.byID[t.ID] = t
	}
	return &c, nil
}

// Get returns a tile by id.
func (c *Catalog) Get(id string) (Tile, bool) {
	t, ok := c.byID[id]
	return t, ok
}

// ParseSize reads "WxH" into columns and rows.
func ParseSize(s string) (w, h int, err error) {
	a, b, ok := strings.Cut(s, "x")
	if !ok {
		return 0, 0, fmt.Errorf("size %q is not WxH", s)
	}
	if w, err = strconv.Atoi(a); err != nil || w < 1 {
		return 0, 0, fmt.Errorf("size %q is not WxH", s)
	}
	if h, err = strconv.Atoi(b); err != nil || h < 1 {
		return 0, 0, fmt.Errorf("size %q is not WxH", s)
	}
	return w, h, nil
}

// Offers reports whether the tile may be placed at this size.
func (t Tile) Offers(size string) bool {
	for _, s := range t.Sizes {
		if s == size {
			return true
		}
	}
	return false
}

// SourceKey is the reserved settings key of the Data source setting.
const SourceKey = "source"

// Source modes.
const (
	SourceActive = "active"
	SourceGroups = "groups"
	SourceAll    = "all"
)

// MaxSourceGroups bounds how many groups one tile can combine.
const MaxSourceGroups = 20

const maxStringSetting = 2000

// ValidateSettings checks a tile instance's settings: only declared keys (and
// the Data source for tiles that offer it), each of the declared type.
func (t Tile) ValidateSettings(in map[string]any) error {
	for k, v := range in {
		if k == SourceKey && t.Source {
			if err := validateSource(v); err != nil {
				return err
			}
			continue
		}
		var def *Setting
		for i := range t.Settings {
			if t.Settings[i].Key == k {
				def = &t.Settings[i]
			}
		}
		if def == nil {
			return fmt.Errorf("%s has no setting %q", t.ID, k)
		}
		switch def.Type {
		case "boolean":
			if _, ok := v.(bool); !ok {
				return fmt.Errorf("%s: %s must be true or false", t.ID, k)
			}
		case "integer":
			f, ok := v.(float64)
			if !ok || f != float64(int64(f)) || f < -1_000_000 || f > 1_000_000 {
				return fmt.Errorf("%s: %s must be a whole number", t.ID, k)
			}
		case "string":
			str, ok := v.(string)
			if !ok || len([]rune(str)) > maxStringSetting {
				return fmt.Errorf("%s: %s must be text of up to %d characters", t.ID, k, maxStringSetting)
			}
		case "choice":
			str, ok := v.(string)
			found := false
			for _, o := range def.Options {
				if ok && o.Value == str {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("%s: %s is not one of the choices", t.ID, k)
			}
		}
	}
	return nil
}

func validateSource(v any) error {
	m, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("source must be an object")
	}
	mode, _ := m["mode"].(string)
	var groups []any
	if g, present := m["groups"]; present {
		arr, ok := g.([]any)
		if !ok {
			return fmt.Errorf("source groups must be a list of group ids")
		}
		groups = arr
	}
	for k := range m {
		if k != "mode" && k != "groups" {
			return fmt.Errorf("source has no field %q", k)
		}
	}
	switch mode {
	case SourceActive, SourceAll:
		if len(groups) != 0 {
			return fmt.Errorf("source groups are only for mode %q", SourceGroups)
		}
	case SourceGroups:
		if len(groups) < 1 || len(groups) > MaxSourceGroups {
			return fmt.Errorf("choose from 1 to %d groups", MaxSourceGroups)
		}
		seen := map[string]bool{}
		for _, g := range groups {
			id, ok := g.(string)
			if !ok || id == "" || len(id) > 64 || seen[id] {
				return fmt.Errorf("source groups must be distinct group ids")
			}
			seen[id] = true
		}
	default:
		return fmt.Errorf("source mode is active, groups or all")
	}
	return nil
}
