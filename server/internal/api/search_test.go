package api

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

func TestSearchAPI(t *testing.T) {
	fx := newCalFx(t)
	ctx := t.Context()
	rob := records.Actor{AccountID: fx.rt.AccountID, GroupID: fx.group}
	_, err := fx.tasks.Create(ctx, rob, tasks.CreateInput{Title: "Renew zebrafish licence", ChangeID: "s1"}) // private to Robin
	if err != nil {
		t.Fatal(err)
	}
	get := func(tok, path string) (int, SearchResult) {
		rec := do(fx.h, "GET", path, tok, nil)
		var r SearchResult
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		return rec.Code, r
	}
	q := "/v1/search?q=" + url.QueryEscape("zebrafish")
	if code, r := get(fx.rt.Token, q); code != 200 || len(r.Hits) != 1 || r.Counts["tasks"] != 1 || r.Hits[0].GroupName != "Cedar" || r.Hits[0].Module != "tasks" {
		t.Fatalf("owner: %d %+v", code, r)
	}
	for name, tok := range map[string]string{"Jules": fx.jt.Token, "Casey": fx.ct.Token} {
		if code, r := get(tok, q); code != 200 || len(r.Hits) != 0 || r.Counts["tasks"] != 0 {
			t.Fatalf("%s saw a private task: %d %+v", name, code, r)
		}
	}
	if code, _ := get(fx.rt.Token, "/v1/search?q=x"); code != 200 { // too short finds nothing but is not an error
		t.Fatalf("%d", code)
	}
	for _, bad := range []string{"/v1/search", "/v1/search?q=ab&from=yesterday", "/v1/search?q=ab&limit=0"} {
		if code, _ := get(fx.rt.Token, bad); code != 400 {
			t.Fatalf("%s: %d", bad, code)
		}
	}
	if code, _ := get("", q); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
	// Recent: Robin has it, others do not, and suggestions come only from one's own.
	var rl SavedSearchList
	_ = json.Unmarshal(do(fx.h, "GET", "/v1/search/recent", fx.rt.Token, nil).Body.Bytes(), &rl)
	if len(rl.Searches) == 0 || rl.Searches[0].Text != "zebrafish" {
		t.Fatalf("%+v", rl)
	}
	get(fx.rt.Token, "/v1/search?q=robinonly")
	var jl SavedSearchList
	_ = json.Unmarshal(do(fx.h, "GET", "/v1/search/recent", fx.jt.Token, nil).Body.Bytes(), &jl)
	for _, s := range jl.Searches {
		if s.Text == "robinonly" {
			t.Fatal("Jules sees Robin's recent search")
		}
	}
	var sg SearchSuggestions
	_ = json.Unmarshal(do(fx.h, "GET", "/v1/search/suggest?q=zeb", fx.rt.Token, nil).Body.Bytes(), &sg)
	if len(sg.Suggestions) != 1 || sg.Suggestions[0] != "zebrafish" {
		t.Fatalf("%+v", sg)
	}
	_ = json.Unmarshal(do(fx.h, "GET", "/v1/search/suggest?q=robino", fx.jt.Token, nil).Body.Bytes(), &sg)
	if len(sg.Suggestions) != 0 {
		t.Fatalf("%+v", sg)
	}
	// Saved: rerunning applies today's permissions, so after Robin deletes the task nothing is found.
	var sv SavedSearch
	rec := do(fx.h, "POST", "/v1/search/saved", fx.rt.Token, map[string]any{"name": "Fish", "text": "zebrafish", "filters": map[string]any{"modules": []string{"tasks"}}})
	_ = json.Unmarshal(rec.Body.Bytes(), &sv)
	if rec.Code != 201 || sv.Name == nil || *sv.Name != "Fish" {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if rec := do(fx.h, "DELETE", "/v1/search/saved/"+sv.Id, fx.jt.Token, nil); rec.Code != 404 {
		t.Fatalf("another person forgot it: %d", rec.Code)
	}
	if rec := do(fx.h, "POST", "/v1/search/saved", fx.rt.Token, map[string]any{"name": "", "text": "zebrafish"}); rec.Code != 400 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(fx.h, "DELETE", "/v1/search/saved/"+sv.Id, fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
	if rec := do(fx.h, "DELETE", "/v1/search/recent", fx.rt.Token, nil); rec.Code != 204 {
		t.Fatalf("%d", rec.Code)
	}
	var mods SearchModuleList
	_ = json.Unmarshal(do(fx.h, "GET", "/v1/search/modules", fx.rt.Token, nil).Body.Bytes(), &mods)
	if len(mods.Modules) != 1 || mods.Modules[0].Module != "tasks" {
		t.Fatalf("%+v", mods)
	}
}
