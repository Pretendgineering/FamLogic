// Package policy holds the capability catalog and policy.Decide (spec 12.4).
// A grant is always area x action. Decide answers action grants only: whether
// a particular record may be read or changed also depends on its owner,
// audience and sharing, which are checked on top of this (03C to 03G).
package policy

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
)

//go:embed catalog.gen.json
var catalogJSON []byte

// Action is one entry in the action list.
type Action struct {
	ID      string `json:"id"`
	Meaning string `json:"meaning"`
}

// Area is a place a grant applies, with the actions that make sense there.
type Area struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Actions []string `json:"actions"`
}

// Preset is a named set of default grants.
type Preset struct {
	ID       string              `json:"id"`
	Label    string              `json:"label"`
	Proposed bool                `json:"proposed"`
	Grants   map[string][]string `json:"grants"`
}

// Catalog is the loaded contracts/capabilities.yaml.
type Catalog struct {
	Version int      `json:"version"`
	Actions []Action `json:"actions"`
	Areas   []Area   `json:"areas"`
	Presets []Preset `json:"presets"`

	areas   map[string]map[string]bool
	presets map[string]map[string]map[string]bool
}

// Load reads the embedded catalog.
func Load() (*Catalog, error) {
	var c Catalog
	if err := json.Unmarshal(catalogJSON, &c); err != nil {
		return nil, fmt.Errorf("policy: bad catalog: %w", err)
	}
	c.areas = map[string]map[string]bool{}
	for _, a := range c.Areas {
		set := map[string]bool{}
		for _, x := range a.Actions {
			set[x] = true
		}
		c.areas[a.ID] = set
	}
	c.presets = map[string]map[string]map[string]bool{}
	for _, p := range c.Presets {
		byArea := map[string]map[string]bool{}
		for area, list := range p.Grants {
			set := map[string]bool{}
			for _, x := range list {
				set[x] = true
			}
			byArea[area] = set
		}
		c.presets[p.ID] = byArea
	}
	return &c, nil
}

// HasGrant reports whether (area, action) exists in the catalog.
func (c *Catalog) HasGrant(area, action string) bool { return c.areas[area][action] }

// HasPreset reports whether a built-in preset exists.
func (c *Catalog) HasPreset(id string) bool { _, ok := c.presets[id]; return ok }

// PresetGrants says whether a built-in preset includes (area, action).
func (c *Catalog) PresetGrants(preset, area, action string) bool {
	return c.presets[preset][area][action]
}

// Grants lists every (area, action) pair in the catalog, in a stable order.
func (c *Catalog) Grants() [][2]string {
	var out [][2]string
	for _, a := range c.Areas {
		acts := append([]string(nil), a.Actions...)
		sort.Strings(acts)
		for _, x := range acts {
			out = append(out, [2]string{a.ID, x})
		}
	}
	return out
}
