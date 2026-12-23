package launcher

import (
	"encoding/json"
	"os"
	"sort"
	"testing"
	"time"
)

type fixtureCase struct {
	Title  string          `json:"title"`
	At     string          `json:"at"`
	App    string          `json:"app"`
	Zone   string          `json:"zone"`
	Policy json.RawMessage `json:"policy"`
	Facts  json.RawMessage `json:"facts"`
	Used   map[string]int  `json:"used"`
	Total  *int            `json:"usedTotal"`
	Grants []Grant         `json:"grants"`
	Expect struct {
		Allowed   bool     `json:"allowed"`
		Codes     []string `json:"codes"`
		Links     []string `json:"links"`
		Remaining *int     `json:"remaining"`
		Global    *Global  `json:"global"`
	} `json:"expect"`
}

type fixtureFile struct {
	Base struct {
		Policy json.RawMessage `json:"policy"`
		Zone   string          `json:"zone"`
		Facts  json.RawMessage `json:"facts"`
		Used   map[string]int  `json:"used"`
		Total  int             `json:"usedTotal"`
		Grants []Grant         `json:"grants"`
	} `json:"base"`
	Cases []fixtureCase `json:"cases"`
}

func TestSharedAccessCases(t *testing.T) {
	raw, err := os.ReadFile("../../../contracts/fixtures/launcher-access.json")
	if err != nil {
		t.Fatal(err)
	}
	var f fixtureFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) < 20 {
		t.Fatalf("expected the shared cases, got %d", len(f.Cases))
	}
	for _, c := range f.Cases {
		var p Policy
		_ = json.Unmarshal(f.Base.Policy, &p)
		if len(c.Policy) > 0 {
			// A case overrides only the keys it names.
			var over map[string]json.RawMessage
			_ = json.Unmarshal(c.Policy, &over)
			if v, ok := over["default"]; ok {
				_ = json.Unmarshal(v, &p.Default)
			}
			if v, ok := over["apps"]; ok {
				p.Apps = nil
				_ = json.Unmarshal(v, &p.Apps)
			}
			if v, ok := over["bedtime"]; ok {
				_ = json.Unmarshal(v, &p.Bedtime)
			}
			if v, ok := over["school"]; ok {
				_ = json.Unmarshal(v, &p.School)
			}
			if v, ok := over["dailyMinutes"]; ok {
				_ = json.Unmarshal(v, &p.DailyMinutes)
			}
			if v, ok := over["day"]; ok {
				_ = json.Unmarshal(v, &p.Day)
			}
		}
		var facts Facts
		_ = json.Unmarshal(f.Base.Facts, &facts)
		if len(c.Facts) > 0 {
			_ = json.Unmarshal(c.Facts, &facts) // keys present replace; keys absent keep the base value
		}
		zone := f.Base.Zone
		if c.Zone != "" {
			zone = c.Zone
		}
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		at, err := time.Parse(time.RFC3339, c.At)
		if err != nil {
			t.Fatalf("%s: %v", c.Title, err)
		}
		used := f.Base.Used
		if c.Used != nil {
			used = c.Used
		}
		total := f.Base.Total
		if c.Total != nil {
			total = *c.Total
		}
		grants := f.Base.Grants
		if c.Grants != nil {
			grants = c.Grants
		}
		in := Inputs{Now: at, Loc: loc, Facts: facts, Used: used, UsedTotal: total, Grants: grants}
		got := Decide(p, c.App, in)
		if got.Allowed != c.Expect.Allowed {
			t.Errorf("%s: allowed = %v, want %v (%+v)", c.Title, got.Allowed, c.Expect.Allowed, got.Reasons)
			continue
		}
		var codes []string
		for _, r := range got.Reasons {
			codes = append(codes, r.Code)
		}
		want := append([]string{}, c.Expect.Codes...)
		sort.Strings(codes)
		sort.Strings(want)
		if len(c.Expect.Codes) > 0 && !equal(codes, want) {
			t.Errorf("%s: reasons = %v, want %v", c.Title, codes, want)
		}
		if c.Expect.Remaining != nil && (got.RemainingMinutes == nil || *got.RemainingMinutes != *c.Expect.Remaining) {
			t.Errorf("%s: remaining = %v, want %d", c.Title, got.RemainingMinutes, *c.Expect.Remaining)
		}
		if len(c.Expect.Links) > 0 {
			var ids []string
			for _, r := range got.Reasons {
				for _, l := range r.Links {
					ids = append(ids, l.ID)
				}
			}
			if !equal(ids, c.Expect.Links) {
				t.Errorf("%s: links = %v, want %v", c.Title, ids, c.Expect.Links)
			}
		}
		if g := c.Expect.Global; g != nil {
			if gs := GlobalState(p, in); gs != *g {
				t.Errorf("%s: global = %+v, want %+v", c.Title, gs, *g)
			}
		}
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
