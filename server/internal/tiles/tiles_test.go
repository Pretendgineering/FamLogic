package tiles

import "testing"

func TestCatalogIsConsistent(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Tiles) == 0 {
		t.Fatal("the catalog has no tiles")
	}
	for _, tile := range c.Tiles {
		if !tile.Offers(tile.Minimum) {
			t.Errorf("%s: minimum %s is not one of its sizes", tile.ID, tile.Minimum)
		}
		for _, s := range tile.Sizes {
			if _, _, err := ParseSize(s); err != nil {
				t.Errorf("%s: %v", tile.ID, err)
			}
			if tile.Essential[s] == "" {
				t.Errorf("%s: size %s says nothing about what it must show", tile.ID, s)
			}
		}
		for _, s := range tile.Settings {
			if s.Key == "" || s.Label == "" {
				t.Errorf("%s: a setting needs a key and a label", tile.ID)
			}
		}
	}
}

func TestOffersAndLookup(t *testing.T) {
	c, _ := Load()
	clock, ok := c.Get("clock")
	if !ok || !clock.Offers("2x2") || clock.Offers("9x9") {
		t.Fatal("clock sizes are wrong")
	}
	if _, ok := c.Get("nope"); ok {
		t.Fatal("unknown tile found")
	}
}

func TestParseSizeRefusesJunk(t *testing.T) {
	for _, s := range []string{"", "2", "0x1", "ax2", "2x", "2x0", "-1x2"} {
		if _, _, err := ParseSize(s); err == nil {
			t.Errorf("%q was accepted", s)
		}
	}
	if w, h, err := ParseSize("4x2"); err != nil || w != 4 || h != 2 {
		t.Fatal("4x2 misread")
	}
}

func TestValidateSettings(t *testing.T) {
	c, _ := Load()
	clock, _ := c.Get("clock")
	board, _ := c.Get("board")
	note, _ := c.Get("note")
	ok := []struct {
		t  Tile
		in map[string]any
	}{
		{clock, nil},
		{clock, map[string]any{"hour24": true}},
		{note, map[string]any{"text": "Back at 5"}},
		{board, map[string]any{"board": "rec_1", "source": map[string]any{"mode": "active"}}},
		{board, map[string]any{"source": map[string]any{"mode": "groups", "groups": []any{"g1", "g2"}}}},
		{board, map[string]any{"source": map[string]any{"mode": "all"}}},
	}
	for i, x := range ok {
		if err := x.t.ValidateSettings(x.in); err != nil {
			t.Errorf("ok %d refused: %v", i, err)
		}
	}
	bad := []struct {
		name string
		t    Tile
		in   map[string]any
	}{
		{"unknown key", clock, map[string]any{"nope": true}},
		{"wrong type", clock, map[string]any{"hour24": "yes"}},
		{"too long", note, map[string]any{"text": string(make([]rune, 2001))}},
		{"source on a tile without it", clock, map[string]any{"source": map[string]any{"mode": "active"}}},
		{"source not an object", board, map[string]any{"source": "all"}},
		{"unknown mode", board, map[string]any{"source": map[string]any{"mode": "some"}}},
		{"groups with active", board, map[string]any{"source": map[string]any{"mode": "active", "groups": []any{"g1"}}}},
		{"groups mode without groups", board, map[string]any{"source": map[string]any{"mode": "groups"}}},
		{"duplicate group", board, map[string]any{"source": map[string]any{"mode": "groups", "groups": []any{"g1", "g1"}}}},
		{"extra field", board, map[string]any{"source": map[string]any{"mode": "all", "x": 1}}},
	}
	for _, x := range bad {
		if err := x.t.ValidateSettings(x.in); err == nil {
			t.Errorf("%s was accepted", x.name)
		}
	}
}
