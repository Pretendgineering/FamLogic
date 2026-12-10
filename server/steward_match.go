package main

// Steward's names for people and fences. People say "Sammy", "mum's" or "the coop"; the model
// passes that on. Here it becomes one person or one fence, only among those the person talking
// can see, and only when it's clear: when two would do, Steward asks which (never picks one), and
// when it took a near match, it says what it matched so the person can catch a mistake.

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode"
)

// matchKey is a name as people say it: lower case, letters and digits only, no "the", no "'s".
func matchKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(strings.Trim(s, "[]@")))
	s = strings.TrimPrefix(s, "the ")
	s = strings.TrimSuffix(strings.TrimSuffix(s, "'s"), "’s")
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// editDistance is how many letters differ between a and b: added, dropped, changed, or two
// swapped ("Jhon").
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	d := make([][]int, len(ra)+1)
	for i := range d {
		d[i] = make([]int, len(rb)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(ra)][len(rb)]
}

// family words: what people call each other, to the roles FamLogic knows.
var familyWords = map[string][]string{
	"mum":     {"mom", "mum", "mother", "mommy", "mummy", "mama", "ma"},
	"dad":     {"dad", "father", "daddy", "papa", "pa"},
	"gran":    {"gran", "granny", "grandma", "grandmother", "nana", "nan"},
	"grandad": {"grandad", "grandpa", "grandfather", "gramps"},
}

// matchScore says how well what was said fits a name: 0 not at all, up to 100 exactly.
func matchScore(said, name string) int {
	q, n := matchKey(said), matchKey(name)
	switch {
	case q == "" || n == "":
		return 0
	case strings.EqualFold(strings.TrimSpace(said), strings.TrimSpace(name)):
		return 100
	case q == n:
		return 95
	}
	for _, words := range familyWords {
		if slices.Contains(words, q) && slices.Contains(words, n) {
			return 90 // "mum" for Mom
		}
	}
	// One of several words in the name ("Co-op" in "Main Street Co-op", "Sam" in "Sam Lee").
	for _, w := range strings.Fields(strings.ToLower(name)) {
		if matchKey(w) == q && len(q) >= 2 {
			return 85
		}
	}
	if len([]rune(q)) >= 3 && (strings.HasPrefix(n, q) || strings.HasPrefix(q, n) && len([]rune(n)) >= 3) {
		return 75 // "Sammy" for Sam, "Grandmas" for Grandma
	}
	d, l := editDistance(q, n), len([]rune(n))
	if l >= 4 && d == 1 || l >= 7 && d == 2 {
		return 60 // a slip: "Jhon" for John
	}
	return 0
}

// bestMatches are the names (by index) that fit best, all equally well; and how well.
func bestMatches(said string, names []string) ([]int, int) {
	best, top := []int{}, 0
	for i, n := range names {
		switch sc := matchScore(said, n); {
		case sc == 0 || sc < top:
		case sc > top:
			best, top = []int{i}, sc
		default:
			best = append(best, i)
		}
	}
	return best, top
}

// stewardAsk is what a tool gives Steward when it can't tell what was meant: say this to the
// person and wait for their answer (nothing was done).
func stewardAsk(question string, options []string) map[string]any {
	return map[string]any{"error": "not sure who or where was meant; nothing was saved", "ask": question, "options": options}
}

// sharesAGroup: the people someone can see (in one of their groups; everyone for the main admin).
func (s *Server) sharesAGroup(me *Member, m Member) bool {
	if me == nil || me.ID == "admin" || strings.HasPrefix(me.ID, "agent:") || me.ID == m.ID {
		return true
	}
	for _, c := range me.Circles {
		if slices.Contains(m.Circles, c) {
			return true
		}
	}
	return false
}

// resolvePerson finds who someone meant, among the people they can see. It gives their id and,
// when it wasn't an exact match, a note saying what was matched; or an ask, when it's not clear.
func (s *Server) resolvePerson(me *Member, said string) (id, matched string, ask map[string]any) {
	said = strings.TrimSpace(said)
	var people []Member
	for _, m := range s.store.Members() {
		if !m.Display && s.sharesAGroup(me, m) {
			if m.ID == said {
				return m.ID, "", nil
			}
			people = append(people, m)
		}
	}
	names := make([]string, len(people))
	for i, m := range people {
		names[i] = m.Name
	}
	if me != nil && slices.Contains([]string{"me", "myself", "i"}, matchKey(said)) && me.ID != "admin" {
		return me.ID, "", nil
	}
	best, top := bestMatches(said, names)
	switch {
	case len(best) == 0:
		return "", "", map[string]any{"error": "nobody in the family is called " + said + "; ask who they meant", "people": names}
	case len(best) > 1:
		opts := []string{}
		for _, i := range best {
			opts = append(opts, people[i].Name)
		}
		return "", "", stewardAsk("Which one: "+strings.Join(opts, " or ")+"?", opts)
	}
	m := people[best[0]]
	if top < 95 {
		matched = `"` + said + `" is ` + m.Name
	}
	return m.ID, matched, nil
}

// resolveFence finds the fence someone meant, among those they can see.
func (s *Server) resolveFence(me *Member, said string) (p Place, matched string, ask map[string]any) {
	said = strings.TrimSpace(said)
	var places []Place
	if me != nil && me.ID == "admin" {
		places = s.store.AllPlaces()
	} else if me != nil {
		places = s.store.PlacesFor(me.ID)
	}
	names := make([]string, len(places))
	for i, pl := range places {
		if pl.ID == said {
			return pl, "", nil
		}
		names[i] = pl.Name
	}
	best, top := bestMatches(said, names)
	switch {
	case len(best) == 0:
		return Place{}, "", map[string]any{"error": "no fence called " + said + "; ask which place they meant, or offer to make a fence there", "fences": names}
	case len(best) > 1:
		opts := []string{}
		for _, i := range best {
			opts = append(opts, places[i].Name)
		}
		return Place{}, "", stewardAsk("Which place: "+strings.Join(opts, " or ")+"?", opts)
	}
	p = places[best[0]]
	if top < 95 {
		matched = `"` + said + `" is the ` + p.Name + ` fence`
	}
	return p, matched, nil
}

func appendNonEmpty(xs []string, x string) []string {
	if x != "" {
		return append(xs, x)
	}
	return xs
}

// confirmAdd turns a list's answer to an added item into what Steward should tell the person:
// which list it went on, or the error as it came.
func (s *Server) confirmAdd(res any, text string, matched []string) any {
	l, ok := res.(map[string]any)
	if !ok || l["error"] != nil || l["id"] == nil {
		return res
	}
	saved := map[string]any{"list": l["title"], "listId": l["id"], "item": text}
	items, _ := l["items"].([]any)
	for i := len(items) - 1; i >= 0; i-- {
		it, _ := items[i].(map[string]any)
		if it["text"] == text {
			saved["itemId"] = it["id"] // so it can be changed straight after (edit_list_item)
			if f, _ := it["fence"].(string); f != "" {
				saved["goesOff"] = map[bool]string{false: "on arriving at ", true: "on leaving "}[it["fenceLeave"] == true] + f
			}
			break
		}
	}
	out := map[string]any{"saved": saved}
	if len(matched) > 0 {
		out["matched"] = matched
	}
	return out
}

// familyToDo is the family's shared to-dos (for everyone): a to-dos list for nobody in
// particular, the first by title, or a new one called Family.
func (s *Server) familyToDo(me *Member) (List, any) {
	for _, l := range s.lists.all(s.store.Members()) {
		if l.Kind == "todos" && len(l.Who) == 0 {
			return l, nil
		}
	}
	res := s.callAs(me, s.handleCreateList, "POST", "/api/lists", nil, map[string]any{"title": "Family", "kind": "todos"})
	if m, ok := res.(map[string]any); ok && m["error"] == nil {
		if id, _ := m["id"].(string); id != "" {
			return s.lists.get(id, s.store.Members())
		}
	}
	return List{}, res
}

// stewardRemind saves a fence reminder as To-Do items: on each person's own list, or the
// family's shared to-dos for everyone. Every item goes through the same checks as a tap would.
func (s *Server) stewardRemind(me *Member, a map[string]any) any {
	if s.lists == nil || !s.store.Modules().Enabled["todos"] {
		return map[string]any{"error": "To-Do isn't switched on, so there's nowhere to keep the reminder"}
	}
	text := argStr(a, "text")
	p, how, ask := s.resolveFence(me, argStr(a, "place"))
	if ask != nil {
		return ask
	}
	matched := appendNonEmpty(nil, how)
	leave := strings.HasPrefix(strings.ToLower(argStr(a, "when")), "leav")
	everyone := false
	var who []string
	if list, ok := a["who"].([]any); ok {
		for _, w := range list {
			ws, _ := w.(string)
			if strings.EqualFold(strings.TrimSpace(ws), "everyone") {
				everyone = true
				continue
			}
			id, how, ask := s.resolvePerson(me, ws)
			if ask != nil {
				return ask
			}
			if !slices.Contains(who, id) {
				who = append(who, id)
			}
			matched = appendNonEmpty(matched, how)
		}
	}
	if len(who) == 0 && !everyone {
		if !hasOwnList(me) {
			return map[string]any{"error": "ask who the reminder is for (this console isn't a person with their own to-dos)"}
		}
		who = []string{me.ID}
	}
	// Someone else's To-Do, or the family's, is an admin's to change (other grown-ups and children
	// set their own); an admin's Steward does it only when they're in Admin Mode, as by hand.
	forOthers := everyone || len(who) > 1 || who[0] != me.ID
	if forOthers && !isFamilyAdmin(me) {
		return map[string]any{"error": "only an admin can set reminders for someone else or for everyone; set it for yourself, or ask an admin"}
	}
	if forOthers && !actingAdmin(me) {
		return map[string]any{"error": "reminders for someone else or for everyone need Admin Mode: turn it on (Settings → You in the app, or Home in the console), then ask again"}
	}
	type target struct {
		list  List
		whose string
	}
	var targets []target
	var errs []string
	if everyone {
		l, res := s.familyToDo(me)
		if res != nil {
			return res
		}
		targets = append(targets, target{l, "everyone"})
	}
	for _, id := range who {
		m, ok := s.store.MemberByID(id)
		if !ok {
			continue
		}
		if m.ID != me.ID && !adminReachesPrivate(me, m) { // another grown-up's own list is theirs, even to an admin
			errs = append(errs, m.Name+"'s To-Do is their own; ask them, or set it for yourself or for everyone")
			continue
		}
		l, err := s.personalList(m)
		if err != nil {
			errs = append(errs, m.Name+" doesn't use the app, so has no to-dos of their own")
			continue
		}
		targets = append(targets, target{l, m.Name})
	}
	var saved []map[string]any
	when := map[bool]string{false: "on arriving at ", true: "on leaving "}[leave] + p.Name
	for _, t := range targets {
		res := s.callAs(me, s.handleAddItem, "POST", "/api/lists/"+url.PathEscape(t.list.ID)+"/items", map[string]string{"id": t.list.ID},
			map[string]any{"text": text, "fence": p.Name, "fenceLeave": leave})
		if m, isMap := res.(map[string]any); isMap && m["error"] != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", t.whose, m["error"]))
			continue
		}
		saved = append(saved, map[string]any{"for": t.whose, "list": t.list.Title, "listId": t.list.ID, "item": text, "goesOff": when})
	}
	out := map[string]any{}
	if len(saved) > 0 {
		out["saved"] = saved
	} else {
		out["error"] = "nothing was saved"
	}
	if len(errs) > 0 {
		out["errors"] = errs
	}
	if len(matched) > 0 {
		out["matched"] = matched
	}
	return out
}
