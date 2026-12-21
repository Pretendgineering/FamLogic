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
}

// Tile is one catalog entry.
type Tile struct {
	ID        string            `json:"id"`
	Label     string            `json:"label"`
	Module    string            `json:"module"`
	Sizes     []string          `json:"sizes"`
	Minimum   string            `json:"minimum"`
	Essential map[string]string `json:"essential"`
	Empty     string            `json:"empty"`
	Denied    string            `json:"denied"`
	Easy      bool              `json:"easy"`
	Settings  []Setting         `json:"settings"`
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
