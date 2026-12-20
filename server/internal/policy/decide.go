package policy

// Override states. Anything not set is Inherit: follow the preset (03H).
const (
	Inherit = "inherit"
	Allow   = "allow"
	Deny    = "deny"
)

// Source says which rule produced a decision, for the effective-permissions
// preview (03G).
const (
	SourceGroupAdmin = "group_admin"
	SourceSuspended  = "suspended"
	SourceNotInArea  = "not_in_catalog"
	SourceOverride   = "override"
	SourcePreset     = "preset"
	SourceNone       = "not_granted"
)

// Member is what Decide needs to know about one membership.
type Member struct {
	Preset       string
	IsGroupAdmin bool
	Suspended    bool
	// Overrides maps "area/action" to Allow or Deny.
	Overrides map[string]string
	// Grants is the membership's preset as this group has edited it, keyed
	// "area/action". When nil the built-in catalog preset is used.
	Grants map[string]bool
}

// Decision is the answer and the rule behind it.
type Decision struct {
	Allowed bool
	Source  string
}

// Key builds an Overrides key.
func Key(area, action string) string { return area + "/" + action }

// Decide answers whether a membership holds one grant. Order of rules:
//  1. A grant outside the catalog is denied.
//  2. A suspended membership is denied everything (02Q).
//  3. A Group Admin holds every grant in their own group; presets and
//     overrides never take admin authority away or confer it (03I).
//  4. An explicit Allow or Deny override wins over the preset, even when it
//     matches the preset (03H).
//  5. Otherwise the preset decides.
func (c *Catalog) Decide(m Member, area, action string) Decision {
	if !c.HasGrant(area, action) {
		return Decision{false, SourceNotInArea}
	}
	if m.Suspended {
		return Decision{false, SourceSuspended}
	}
	if m.IsGroupAdmin {
		return Decision{true, SourceGroupAdmin}
	}
	switch m.Overrides[Key(area, action)] {
	case Allow:
		return Decision{true, SourceOverride}
	case Deny:
		return Decision{false, SourceOverride}
	}
	granted := c.PresetGrants(m.Preset, area, action)
	if m.Grants != nil {
		granted = m.Grants[Key(area, action)]
	}
	if granted {
		return Decision{true, SourcePreset}
	}
	return Decision{false, SourceNone}
}
