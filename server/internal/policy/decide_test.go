package policy

import "testing"

func cat(t *testing.T) *Catalog {
	t.Helper()
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestPresetsOnlyUseCatalogGrantsAndNeverAdminPowers(t *testing.T) {
	c := cat(t)
	for _, p := range c.Presets {
		for area, list := range p.Grants {
			for _, x := range list {
				if !c.HasGrant(area, x) {
					t.Errorf("preset %s grants %s/%s which is not in the catalog", p.ID, area, x)
				}
				if x == "manage_area" || x == "operate_device" {
					t.Errorf("preset %s grants %s", p.ID, x)
				}
			}
		}
	}
}

// Expected outcomes are written out by hand, not derived from the presets.
func TestDecideExamples(t *testing.T) {
	c := cat(t)
	cases := []struct {
		name         string
		m            Member
		area, action string
		want         bool
		src          string
	}{
		{"adult views calendar", Member{Preset: "adult"}, "calendar", "view", true, SourcePreset},
		{"younger child cannot post to board", Member{Preset: "younger_child"}, "board", "create_shared", false, SourceNone},
		{"younger child can complete a chore", Member{Preset: "younger_child"}, "chores", "complete", true, SourcePreset},
		{"friend cannot see chores", Member{Preset: "friend"}, "chores", "view", false, SourceNone},
		{"03I: allow posting for one younger child", Member{Preset: "younger_child", Overrides: map[string]string{"board/create_shared": Allow}}, "board", "create_shared", true, SourceOverride},
		{"...without widening anything else", Member{Preset: "younger_child", Overrides: map[string]string{"board/create_shared": Allow}}, "board", "edit_shared", false, SourceNone},
		{"deny beats the preset", Member{Preset: "adult", Overrides: map[string]string{"calendar/create_shared": Deny}}, "calendar", "create_shared", false, SourceOverride},
		{"03H: explicit allow stays an override even when it matches", Member{Preset: "adult", Overrides: map[string]string{"calendar/view": Allow}}, "calendar", "view", true, SourceOverride},
		{"unknown preset grants nothing", Member{Preset: "nope"}, "calendar", "view", false, SourceNone},
		{"action not in area", Member{Preset: "adult"}, "steward", "delete_shared", false, SourceNotInArea},
		{"group admin holds everything", Member{Preset: "friend", IsGroupAdmin: true}, "calendar", "manage_area", true, SourceGroupAdmin},
		{"a deny never strips a group admin", Member{IsGroupAdmin: true, Overrides: map[string]string{"calendar/view": Deny}}, "calendar", "view", true, SourceGroupAdmin},
		{"suspended admin gets nothing", Member{IsGroupAdmin: true, Suspended: true}, "calendar", "view", false, SourceSuspended},
		{"suspended member gets nothing", Member{Preset: "adult", Suspended: true}, "calendar", "view", false, SourceSuspended},
	}
	for _, tc := range cases {
		got := c.Decide(tc.m, tc.area, tc.action)
		if got.Allowed != tc.want || got.Source != tc.src {
			t.Errorf("%s: got %+v, want allowed=%v source=%s", tc.name, got, tc.want, tc.src)
		}
	}
}

func TestGrantsListIsStable(t *testing.T) {
	c := cat(t)
	if len(c.Grants()) < 30 {
		t.Fatalf("catalog looks truncated: %d grants", len(c.Grants()))
	}
}
