package main

// famlogic_help: FamLogic's own wiki (the same pages as server/wiki, built into the server), so
// Steward and outside agents can explain a feature or setting accurately, with or without the
// notes vault. The pages are public documentation: nothing about the family is in them.

import (
	"sort"
	"strings"
)

func init() {
	assistantTools = append(assistantTools, assistantTool{"famlogic_help",
		"FamLogic's own help pages (how features and settings work). With no page: the list of pages. With a page: that page (long ones in parts: read on from next). With find: the pages that mention it.",
		obj(map[string]any{
			"page": str("A page from the list, e.g. Map or Steward"),
			"find": str("A word or two to look for, e.g. Admin Mode"),
			"from": map[string]any{"type": "integer", "description": "Where to go on from (next, from the last part)"},
		}),
		func(s *Server, me *Member, a map[string]any) any {
			from, _ := a["from"].(float64)
			return helpPages(argStr(a, "page"), argStr(a, "find"), int(from))
		}})
}

func helpPages(page, find string, from int) any {
	entries, err := wikiFS.ReadDir("wiki")
	if err != nil {
		return map[string]any{"error": "the help pages aren't available"}
	}
	names := []string{}
	for _, e := range entries {
		if n, ok := strings.CutSuffix(e.Name(), ".md"); ok && n != "Vault-Guide" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	if find = strings.TrimSpace(strings.ToLower(find)); find != "" {
		hits := []map[string]string{}
		for _, n := range names {
			b, _ := wikiFS.ReadFile("wiki/" + n + ".md")
			for _, line := range strings.Split(string(b), "\n") {
				if strings.Contains(strings.ToLower(line), find) {
					hits = append(hits, map[string]string{"page": n, "line": strings.TrimSpace(line)})
					break
				}
			}
		}
		return map[string]any{"found": hits}
	}
	page = strings.TrimSuffix(strings.TrimSpace(page), ".md")
	if page == "" {
		return map[string]any{"pages": names}
	}
	for _, n := range names {
		if strings.EqualFold(n, page) || strings.EqualFold(strings.ReplaceAll(n, "-", " "), page) {
			b, _ := wikiFS.ReadFile("wiki/" + n + ".md")
			text := string(b)
			const part = 12000
			if from < 0 || from > len(text) {
				from = 0
			}
			end := min(from+part, len(text))
			out := map[string]any{"page": n, "text": text[from:end]}
			if end < len(text) {
				out["more"], out["next"] = true, end
			}
			return out
		}
	}
	return map[string]any{"error": "no such page", "pages": names}
}
