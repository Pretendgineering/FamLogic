package policy

import "sort"

// Sharing levels are cumulative (03F). The actions here are the shopping list
// set the spec uses as its model; each module declares its own and maps them
// to these four tiers.
const (
	LevelNone       = ""
	LevelView       = "view"
	LevelContribute = "contribute"
	LevelEdit       = "edit"
	LevelManage     = "manage"
)

var levelActions = map[string][]string{
	LevelView:       {"view"},
	LevelContribute: {"add_items", "check_off"},
	LevelEdit:       {"edit_items", "remove_items"},
	LevelManage:     {"rename", "change_sharing", "delete_list"},
}

var levelOrder = []string{LevelView, LevelContribute, LevelEdit, LevelManage}

// LevelActions returns every action a level includes, with all lower tiers.
func LevelActions(level string) []string {
	var out []string
	for _, l := range levelOrder {
		out = append(out, levelActions[l]...)
		if l == level {
			return out
		}
	}
	return nil
}

// Rule is one sharing setting for an audience or a person.
type Rule struct {
	// NoAccess blocks the person outright and overrides broader sharing.
	NoAccess bool
	// Level is one of the four tiers, unless Custom is set.
	Level string
	// Custom replaces the level with an explicit action list.
	Custom []string
}

func (r *Rule) actions() map[string]bool {
	out := map[string]bool{}
	if r == nil || r.NoAccess {
		return out
	}
	if r.Custom != nil {
		for _, a := range r.Custom {
			out[a] = true
		}
		return out
	}
	for _, a := range LevelActions(r.Level) {
		out[a] = true
	}
	return out
}

// Verdict is one action's answer with the rule behind it (the Effective
// permissions preview, 03G).
type Verdict struct {
	Action  string
	Allowed bool
	Rule    string // "no_access", "individual", "broader", "administrative_restriction", "not_shared"
}

// EffectiveSharing applies 03G: the most specific rule wins. An individual
// setting replaces the broader one, whether it expands or restricts. An
// unspecified individual inherits the broader rule. Administrative
// restrictions (prohibited actions) always win. allActions lists the actions
// the module supports, so the preview covers each of them.
func EffectiveSharing(broader, individual *Rule, prohibited map[string]bool, allActions []string) []Verdict {
	var rule *Rule
	source := "not_shared"
	switch {
	case individual != nil:
		rule, source = individual, "individual"
		if individual.NoAccess {
			source = "no_access"
		}
	case broader != nil:
		rule, source = broader, "broader"
	}
	granted := rule.actions()
	acts := append([]string(nil), allActions...)
	sort.Strings(acts)
	out := make([]Verdict, 0, len(acts))
	for _, a := range acts {
		v := Verdict{Action: a, Allowed: granted[a], Rule: source}
		if !granted[a] && source != "no_access" && source != "not_shared" {
			v.Rule = source // not included at that level
		}
		if prohibited[a] && v.Allowed {
			v.Allowed, v.Rule = false, "administrative_restriction"
		}
		out = append(out, v)
	}
	return out
}

// AllListActions is the shopping list action set.
func AllListActions() []string { return LevelActions(LevelManage) }

// Assignment defaults (03E): View + Complete, nothing more.
var assignmentDefault = []string{"view", "complete", "add_note", "attach_evidence"}

// Relation says how a person is connected to an item.
type Relation struct {
	Tagged   bool
	Shared   *Rule // a sharing rule for this person, if any
	Assigned bool
}

// ItemAccess works out what the relations give. A tag alone gives nothing;
// a share gives the access it names without responsibility; an assignment
// gives the default View + Complete set and makes the person responsible.
func ItemAccess(r Relation, assignmentActions []string) (actions map[string]bool, responsible bool) {
	actions = map[string]bool{}
	for a := range r.Shared.actions() {
		actions[a] = true
	}
	if r.Assigned {
		if assignmentActions == nil {
			assignmentActions = assignmentDefault
		}
		for _, a := range assignmentActions {
			actions[a] = true
		}
	}
	return actions, r.Assigned
}
