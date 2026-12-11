package main

import (
	"strings"
	"testing"
)

func TestFamlogicHelp(t *testing.T) {
	help := stewardTool("famlogic_help")
	list := help(nil, &Member{ID: "x"}, map[string]any{}).(map[string]any)
	pages := list["pages"].([]string)
	if len(pages) < 5 || strings.Contains(strings.Join(pages, ","), "Vault-Guide") {
		t.Fatalf("pages: %v", pages)
	}
	got := help(nil, &Member{ID: "x"}, map[string]any{"page": "Map"}).(map[string]any)
	if got["page"] != "Map" || len(got["text"].(string)) < 100 {
		t.Fatalf("Map page: %v", got)
	}
	found := help(nil, &Member{ID: "x"}, map[string]any{"find": "weather alerts"}).(map[string]any)["found"].([]map[string]string)
	if len(found) == 0 {
		t.Fatal("nothing found for weather alerts")
	}
	if e := help(nil, &Member{ID: "x"}, map[string]any{"page": "Nope"}).(map[string]any)["error"]; e == nil {
		t.Fatal("no error for a missing page")
	}
}
