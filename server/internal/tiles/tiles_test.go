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
