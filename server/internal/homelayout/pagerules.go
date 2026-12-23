package homelayout

import (
	"regexp"
	"strings"
)

// Time-of-day Home pages (IDEA-022). A layout may carry rules that say which of the person's own pages
// opens first, by weekday, time of day or the kind of day it is (a Day Profile kind). The rules only choose
// a page: they never move a tile, and the person can always switch page by hand. Mode "off" (the default)
// runs nothing, "suggest" offers the page, and "automatic" opens it on launch or on return to Home.
const (
	PageRulesOff       = "off"
	PageRulesSuggest   = "suggest"
	PageRulesAutomatic = "automatic"
	// MaxPageRules bounds the rules in one layout.
	MaxPageRules = 20
)

var (
	weekdays    = map[string]bool{"mon": true, "tue": true, "wed": true, "thu": true, "fri": true, "sat": true, "sun": true}
	clockText   = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	kindIDRegex = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// PageRule opens a page when all its conditions hold. A rule with no days holds on every day; From and To
// (HH:MM, the person's own clock) are both given or both left out, and a To before From wraps past midnight.
type PageRule struct {
	// Page is the page number, from 0 (page 1).
	Page int      `json:"page"`
	Days []string `json:"days,omitempty"`
	From string   `json:"from,omitempty"`
	To   string   `json:"to,omitempty"`
	// Kind is a Day Profile kind id; the rule holds only on a day of that kind for the person.
	Kind string `json:"kind,omitempty"`
}

// PageRules are a layout's rules, tried in order; the first that holds wins.
type PageRules struct {
	Mode  string     `json:"mode"`
	Rules []PageRule `json:"rules"`
}

// cleanRules checks the rules and returns them tidy. A nil input stays nil (the caller keeps what is
// stored); mode "off" with no rules is stored as nothing.
func cleanRules(in *PageRules) (*PageRules, error) {
	if in == nil {
		return nil, nil
	}
	out := PageRules{Mode: strings.TrimSpace(in.Mode), Rules: []PageRule{}}
	if out.Mode == "" {
		out.Mode = PageRulesOff
	}
	if out.Mode != PageRulesOff && out.Mode != PageRulesSuggest && out.Mode != PageRulesAutomatic {
		return nil, invalid("page rules mode is off, suggest or automatic")
	}
	if len(in.Rules) > MaxPageRules {
		return nil, invalid("a layout holds at most %d page rules", MaxPageRules)
	}
	for _, r := range in.Rules {
		if r.Page < 0 || r.Page >= MaxPageNames {
			return nil, invalid("a page rule names a page from 1 to %d", MaxPageNames)
		}
		seen := map[string]bool{}
		days := []string{}
		for _, d := range r.Days {
			d = strings.ToLower(strings.TrimSpace(d))
			if !weekdays[d] {
				return nil, invalid("a day is mon, tue, wed, thu, fri, sat or sun")
			}
			if !seen[d] {
				seen[d] = true
				days = append(days, d)
			}
		}
		if (r.From == "") != (r.To == "") {
			return nil, invalid("give both a start and an end time, or neither")
		}
		if r.From != "" && (!clockText.MatchString(r.From) || !clockText.MatchString(r.To)) {
			return nil, invalid("a time is written HH:MM")
		}
		if r.Kind != "" && !kindIDRegex.MatchString(r.Kind) {
			return nil, invalid("a kind of day is not valid")
		}
		if len(days) == 0 && r.From == "" && r.Kind == "" {
			return nil, invalid("a page rule needs a day, a time or a kind of day")
		}
		out.Rules = append(out.Rules, PageRule{Page: r.Page, Days: days, From: r.From, To: r.To, Kind: r.Kind})
	}
	if out.Mode == PageRulesOff && len(out.Rules) == 0 {
		return &PageRules{Mode: PageRulesOff, Rules: []PageRule{}}, nil
	}
	return &out, nil
}
