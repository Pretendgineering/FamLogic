package policy

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestEveryoneIsDynamicSelectAllIsNot(t *testing.T) {
	// 03C acceptance example.
	eligible := []string{"m_jules", "m_robin"}
	everyone := Audience{Kind: AudienceEveryone}
	all := SelectAll(eligible)
	later := append(append([]string(nil), eligible...), "m_casey")
	if got := everyone.Resolve("m_jules", later); !reflect.DeepEqual(got, []string{"m_casey", "m_jules", "m_robin"}) {
		t.Fatalf("Everyone should include the new member: %v", got)
	}
	if got := all.Resolve("m_jules", later); !reflect.DeepEqual(got, []string{"m_jules", "m_robin"}) {
		t.Fatalf("Select all must not add later joiners: %v", got)
	}
	// Leaving the group ends access through either audience.
	left := []string{"m_jules"}
	if got := everyone.Resolve("m_jules", left); !reflect.DeepEqual(got, []string{"m_jules"}) {
		t.Fatalf("everyone after Robin left: %v", got)
	}
	if got := all.Resolve("m_jules", left); !reflect.DeepEqual(got, []string{"m_jules"}) {
		t.Fatalf("select all after Robin left: %v", got)
	}
	if got := (Audience{Kind: AudiencePrivate}).Resolve("m_jules", later); !reflect.DeepEqual(got, []string{"m_jules"}) {
		t.Fatalf("private: %v", got)
	}
}

// AUD-02.
func TestAudienceNeedsDeliberateResolution(t *testing.T) {
	known := map[string]bool{"m_jules": true, "m_robin": true}
	cases := map[string]Audience{
		"nobody selected":  {Kind: AudienceSelected},
		"unknown name":     {Kind: AudienceSelected, IDs: []string{"m_nobody"}},
		"selected twice":   {Kind: AudienceSelected, IDs: []string{"m_jules", "m_jules"}},
		"unknown audience": {Kind: "world"},
	}
	for name, a := range cases {
		var re *ResolutionError
		if err := a.Validate(known); !errors.As(err, &re) {
			t.Errorf("%s: want a resolution error, got %v", name, err)
		}
	}
	if err := (Audience{Kind: AudienceSelected, IDs: []string{"m_jules"}}).Validate(known); err != nil {
		t.Fatal(err)
	}
}

// AUD-03.
func TestStaleConfirmationIsRejected(t *testing.T) {
	a := Audience{Kind: AudienceSelected, IDs: []string{"m_jules", "m_robin"}}
	token := Confirmation(a, []string{"m_robin"})
	if err := CheckConfirmation(token, a, []string{"m_robin"}); err != nil {
		t.Fatal(err)
	}
	if err := CheckConfirmation(token, a, []string{"m_jules"}); !errors.Is(err, ErrStaleConfirmation) {
		t.Fatalf("assignment changed after the preview: %v", err)
	}
	b := Audience{Kind: AudienceSelected, IDs: []string{"m_jules"}}
	if err := CheckConfirmation(token, b, []string{"m_robin"}); !errors.Is(err, ErrStaleConfirmation) {
		t.Fatalf("audience changed after the preview: %v", err)
	}
	if Confirmation(Audience{Kind: AudienceSelected, IDs: []string{"b", "a"}}, nil) != Confirmation(Audience{Kind: AudienceSelected, IDs: []string{"a", "b"}}, nil) {
		t.Fatal("order must not matter")
	}
}

func allowed(vs []Verdict) map[string]bool {
	out := map[string]bool{}
	for _, v := range vs {
		if v.Allowed {
			out[v.Action] = true
		}
	}
	return out
}

func set(a ...string) map[string]bool {
	out := map[string]bool{}
	for _, x := range a {
		out[x] = true
	}
	return out
}

// 03F and 03G acceptance examples, written out by hand.
func TestSharingLevelsAndConflicts(t *testing.T) {
	all := AllListActions()
	cases := []struct {
		name                string
		broader, individual *Rule
		prohibited          map[string]bool
		want                map[string]bool
	}{
		{"Everyone Contribute plus individual View yields View", &Rule{Level: LevelContribute}, &Rule{Level: LevelView}, nil, set("view")},
		{"Everyone View plus individual Edit yields Edit", &Rule{Level: LevelView}, &Rule{Level: LevelEdit}, nil, set("view", "add_items", "check_off", "edit_items", "remove_items")},
		{"individual No access beats Everyone Manage", &Rule{Level: LevelManage}, &Rule{NoAccess: true}, nil, set()},
		{"unspecified individual inherits", &Rule{Level: LevelContribute}, nil, nil, set("view", "add_items", "check_off")},
		{"custom View plus Add items", nil, &Rule{Custom: []string{"view", "add_items"}}, nil, set("view", "add_items")},
		{"custom replaces the broader level", &Rule{Level: LevelManage}, &Rule{Custom: []string{"view"}}, nil, set("view")},
		{"admin prohibits deletion even for individual Manage", nil, &Rule{Level: LevelManage}, set("delete_list"), set("view", "add_items", "check_off", "edit_items", "remove_items", "rename", "change_sharing")},
		{"nothing shared", nil, nil, nil, set()},
	}
	for _, tc := range cases {
		got := allowed(EffectiveSharing(tc.broader, tc.individual, tc.prohibited, all))
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	// The preview names the restriction.
	for _, v := range EffectiveSharing(nil, &Rule{Level: LevelManage}, set("delete_list"), all) {
		if v.Action == "delete_list" && (v.Allowed || v.Rule != "administrative_restriction") {
			t.Fatalf("the preview must identify the restriction: %+v", v)
		}
	}
}

// 03E acceptance example.
func TestTagShareAssign(t *testing.T) {
	assigned, resp := ItemAccess(Relation{Assigned: true}, nil)
	if !resp || !assigned["complete"] || !assigned["attach_evidence"] || assigned["change_reward"] || assigned["reassign"] || assigned["change_due"] {
		t.Fatalf("assignment default: %v responsible=%v", assigned, resp)
	}
	tagged, resp := ItemAccess(Relation{Tagged: true}, nil)
	if len(tagged) != 0 || resp {
		t.Fatalf("a tag alone gives nothing: %v", tagged)
	}
	shared, resp := ItemAccess(Relation{Shared: &Rule{Level: LevelView}}, nil)
	if !shared["view"] || resp || shared["complete"] {
		t.Fatalf("a view share reads but is not responsible: %v %v", shared, resp)
	}
}

// 03D acceptance example (GRP-01).
func TestHistoryForNewMembers(t *testing.T) {
	joined := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	before := joined.Add(-72 * time.Hour)
	after := joined.Add(24 * time.Hour)
	if !PreJoinVisible(ClassUpcomingEvent, before, joined, nil) || !PreJoinVisible(ClassMaintenanceRecord, before, joined, nil) {
		t.Fatal("upcoming events and maintenance history are visible by default")
	}
	if PreJoinVisible(ClassPastEvent, before, joined, nil) || PreJoinVisible(ClassChatHistory, before, joined, nil) {
		t.Fatal("past events and chat history are hidden by default")
	}
	enable := map[string]bool{ClassPastEvent: true}
	if !PreJoinVisible(ClassPastEvent, before, joined, enable) {
		t.Fatal("enabling past calendar access shows past events")
	}
	if PreJoinVisible(ClassChatHistory, before, joined, enable) {
		t.Fatal("it must not change chat access")
	}
	if !PreJoinVisible(ClassChatHistory, after, joined, nil) {
		t.Fatal("messages after joining are not history")
	}
	if PreJoinVisible("brand_new_class", before, joined, nil) {
		t.Fatal("unknown classes stay hidden")
	}
}
