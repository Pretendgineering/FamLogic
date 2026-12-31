package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Assistant's prompt stays small: the part sent with every request, and each skill.
// If this fails, something grew; trim it or move it into a skill.
func TestAssistantPromptBudget(t *testing.T) {
	f := newChatFamily(t)
	allModulesOn(t, f.e) // the most it can be
	s := f.e.app
	tools, _ := json.Marshal(s.skillTools())
	every := len(s.assistantCore(false)) + len(tools)
	if every > 3600 { // about 900 tokens
		t.Errorf("the prompt sent every time is %d characters (budget 3600)", every)
	}
	for _, sk := range assistantSkills {
		if n := len(skillText(&sk)); n > 2200 {
			t.Errorf("skill %s is %d characters (budget 2200)", sk.Name, n)
		}
		for _, a := range sk.Actions {
			if toolByName(a) == nil {
				t.Errorf("skill %s names an action that doesn't exist: %s", sk.Name, a)
			}
		}
	}
	// Every action is in some skill, so a model in skills mode can find it.
	for _, tool := range assistantTools {
		found := false
		for _, sk := range assistantSkills {
			for _, a := range sk.Actions {
				found = found || a == tool.name
			}
		}
		if !found {
			t.Errorf("action %s isn't in any skill", tool.name)
		}
	}
	// The system prompt doesn't change from one minute to the next (so it can be cached).
	if strings.Contains(s.assistantCore(false), ":") && strings.Contains(s.assistantCore(false), "2026") {
		t.Error("the system prompt shouldn't hold the time")
	}
}

func TestGuessSkills(t *testing.T) {
	f := newChatFamily(t)
	allModulesOn(t, f.e)
	guessSkills := f.e.app.guessSkills
	cases := map[string]string{
		"add milk to the shopping list":        "lists",
		"I unloaded the dishwasher":            "chores",
		"Sam has the dentist tomorrow at 3pm":  "calendar",
		"what's for dinner tonight":            "meals",
		"put quiet time on the TV for an hour": "tv",
	}
	for say, want := range cases {
		got := guessSkills(say, "")
		if len(got) == 0 || got[0] != want {
			t.Errorf("%q: %v, want %s first", say, got, want)
		}
	}
	if g := guessSkills("hello", "chores"); len(g) != 1 || g[0] != "chores" {
		t.Errorf("the page's skill: %v", g)
	}
}

func TestCompactResult(t *testing.T) {
	out := compactResult(map[string]any{"chores": []any{
		map[string]any{"id": "c1", "title": "Bins", "color": "#fff", "notes": "", "due": float64(1795756732575), "who": []any{}},
	}})
	if strings.Contains(out, "color") || strings.Contains(out, "notes") || strings.Contains(out, "1795756732575") || !strings.Contains(out, "2026") {
		t.Errorf("compact: %s", out)
	}
}

// A model that skips act and calls an action by name still gets it done; act with
// the arguments next to the action (not inside args) works too.
func TestRunCallForgiving(t *testing.T) {
	f := newChatFamily(t)
	s := f.e.app
	mom := s.store.Members()[0]
	for _, m := range s.store.Members() {
		if m.Name == "Mom" {
			mom = m
		}
	}
	if out, _ := s.runCall(&mom, "open_skill", `{"name":"chores"}`); !strings.Contains(out.(string), "add_chore") {
		t.Fatalf("open_skill: %v", out)
	}
	if _, a := s.runCall(&mom, "act", `{"action":"list_chores","args":{}}`); a != "list_chores" {
		t.Fatalf("act: %s", a)
	}
	if _, a := s.runCall(&mom, "act", `{"action":"list_lists"}`); a != "list_lists" {
		t.Fatalf("act without args: %s", a)
	}
	if out, _ := s.runCall(&mom, "act", `{"action":"add_chore","args":{}}`); !strings.Contains(compactResult(out), "missing title") {
		t.Fatalf("missing: %v", out)
	}
	if out, _ := s.runCall(&mom, "nope", `{}`); !strings.Contains(compactResult(out), "no such action") {
		t.Fatalf("unknown: %v", out)
	}
}

func TestAssistantAddRoutine(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "routines": true, "agents": true}, "setupDone": true})
	mom, _ := e.app.store.MemberByID(f.momID)
	tool := toolByName("add_routine")
	if tool == nil {
		t.Fatal("no add_routine tool")
	}
	out := tool.run(e.app, mom, map[string]any{"title": "Bedtime", "starts": "19:30", "ends": "20:30", "items": []any{"🛁 Bath", "Pyjamas", "Story"}})
	if m, ok := out.(map[string]any); !ok || m["error"] != nil {
		t.Fatalf("add_routine: %v", out)
	}
	_, all := e.status("GET", "/api/routines", f.mom, nil)
	found := false
	for _, r := range all["routines"].([]any) {
		if r.(map[string]any)["title"] == "Bedtime" && len(r.(map[string]any)["items"].([]any)) == 3 {
			found = true
		}
	}
	if !found {
		t.Fatalf("routine not made: %v", all)
	}
}

func TestWebSearchTool(t *testing.T) {
	var gotQuery string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query().Get("q")
		w.Write([]byte(`{"results":[{"title":"Joe's Diner","url":"https://joes.example","content":"Open until 10 pm."},{"title":"Other","url":"https://o.example","content":"x"}]}`))
	}))
	defer fake.Close()
	f := newChatFamily(t)
	e := f.e
	tool := toolByName("web_search")
	if tool == nil {
		t.Fatal("no web_search tool")
	}
	mom, _ := e.app.store.MemberByID(f.momID)
	// Not set up: it says so, and the skill isn't offered.
	if out := tool.run(e.app, mom, map[string]any{"query": "joe's diner"}); out.(map[string]any)["error"] == nil {
		t.Fatalf("search without a server: %v", out)
	}
	if strings.Contains(e.app.assistantCore(false), "- web:") {
		t.Fatal("the web skill is offered with no search server")
	}
	c := e.app.store.Assistant()
	c.SearchURL = fake.URL
	e.app.store.SetAssistant(c)
	out := tool.run(e.app, mom, map[string]any{"query": "  joe's   diner hours "})
	res := out.(map[string]any)["results"].([]map[string]string)
	if gotQuery != "joe's diner hours" || len(res) != 2 || res[0]["title"] != "Joe's Diner" {
		t.Fatalf("search: %q %v", gotQuery, out)
	}
	if !strings.Contains(e.app.assistantCore(false), "- web:") {
		t.Fatal("the web skill should be offered once search is set up")
	}
}

func TestRouteByPart(t *testing.T) {
	c := AssistantConfig{URL: "http://local", Model: "m", Source: "server", Fallback: &AssistantEndpoint{URL: "https://cloud", Model: "big", Source: "cloud"},
		Routes: map[string]string{"profiles": "local", "meals": "cloud"}}
	if eps, _ := c.route([]string{"chores"}); len(eps) != 2 {
		t.Fatalf("no rule: both: %v", eps)
	}
	if eps, only := c.route([]string{"profiles"}); only != "local" || len(eps) != 1 || eps[0].Source != "server" {
		t.Fatalf("profiles local: %v %v", eps, only)
	}
	if eps, only := c.route([]string{"meals", "profiles"}); only != "local" || len(eps) != 1 {
		t.Fatalf("local wins: %v %v", eps, only)
	}
	if eps, _ := c.route([]string{"meals"}); len(eps) != 1 || eps[0].Source != "cloud" {
		t.Fatalf("meals cloud: %v", eps)
	}
	c.Fallback = nil
	if eps, _ := c.route([]string{"meals"}); len(eps) != 0 {
		t.Fatalf("no cloud model set up: %v", eps)
	}
}

// With no list named, a to-do goes on the person's own To-Do list.
func TestAssistantDefaultList(t *testing.T) {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "todos": true, "agents": true}, "setupDone": true})
	mom, _ := e.app.store.MemberByID(f.momID)
	teen, _ := e.app.store.MemberByID(f.teenID)
	tool := toolByName("add_to_list")
	if out, ok := tool.run(e.app, mom, map[string]any{"text": "Call the bank"}).(map[string]any); !ok || out["error"] != nil {
		t.Fatalf("mine: %v", out)
	}
	// A child's own list is theirs: a grown-up out of Admin Mode can't add to it.
	if out, ok := tool.run(e.app, mom, map[string]any{"text": "Tidy the desk", "who": "Kid"}).(map[string]any); !ok || !strings.Contains(out["error"].(string), "private") {
		t.Fatalf("the kid's, by Mom: %v", out)
	}
	if err := e.app.store.SetAccess(f.momID, AccessAdmin, true); err != nil {
		t.Fatal(err)
	}
	momOn, _ := e.app.store.MemberByID(f.momID)
	momOn.adminMode = true
	if out, ok := tool.run(e.app, momOn, map[string]any{"text": "Tidy the desk", "who": "Kid"}).(map[string]any); !ok || out["error"] != nil {
		t.Fatalf("the kid's, by an admin in Admin Mode: %v", out)
	}
	if out, ok := tool.run(e.app, teen, map[string]any{"text": "Feed the fish"}).(map[string]any); !ok || out["error"] != nil {
		t.Fatalf("the teen's own: %v", out)
	}
	members := e.app.store.Members()
	all := e.app.lists.all(members)
	has := func(who, text string) bool {
		l, _ := e.app.lists.get(personalOf(all, who), members)
		for _, it := range l.Items {
			if it.Text == text {
				return true
			}
		}
		return false
	}
	if !has(f.momID, "Call the bank") || !has(f.kidID, "Tidy the desk") || !has(f.teenID, "Feed the fish") {
		t.Fatalf("not on their own lists: %+v", all)
	}
}
