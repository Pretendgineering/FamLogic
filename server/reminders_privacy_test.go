package main

import (
	"sort"
	"strings"
	"testing"
)

// Everyone's place reminders (?all=1) shows each grown-up only what's theirs to see: their own,
// the ones they set for someone else, and (an admin in Admin Mode) children's. Another
// grown-up's own reminders aren't shown to anyone else, admins included.
func TestAllRemindersRespectPrivacy(t *testing.T) {
	f := newDeleteFamily(t)
	e := f.e
	_, adm := e.do("GET", "/api/admin/members", "", nil)
	family := adm["circles"].([]any)[0].(map[string]any)["id"].(string)
	e.cookie = nil
	_, p := e.status("POST", "/api/places", f.mom, map[string]any{"circleId": family, "name": "Shop", "lat": homeLat, "lon": homeLon, "radius": 100})
	place := p["id"].(string)
	e.status("POST", "/api/reminders", f.mom, map[string]any{"placeId": place, "text": "Get milk", "who": []string{f.dadID}})
	e.status("POST", "/api/reminders", f.dad, map[string]any{"placeId": place, "text": "Get bread"})
	e.status("POST", "/api/reminders", f.mom, map[string]any{"placeId": place, "text": "PE kit", "who": []string{f.teenID}})
	e.status("POST", "/api/reminders", f.teen, map[string]any{"placeId": place, "text": "Locker key"})
	seen := func(tok, q string) string {
		_, out := e.status("GET", "/api/reminders?all=1"+q, tok, nil)
		var got []string
		for _, r := range out["reminders"].([]any) {
			got = append(got, r.(map[string]any)["text"].(string))
		}
		sort.Strings(got)
		return strings.Join(got, ", ")
	}
	for _, c := range []struct{ who, tok, q, want string }{
		{"Dad (his own)", f.dad, "", "Get bread, Get milk"},
		{"Mom (the ones she set)", f.mom, "", "Get milk, PE kit"},
		{"Gran, Admin Mode off", f.gran, "", ""},
		{"Gran, Admin Mode on (the teen's, not Dad's)", f.gran, "&adminMode=1", "Locker key, PE kit"},
	} {
		if got := seen(c.tok, c.q); got != c.want {
			t.Errorf("%s: %q, want %q", c.who, got, c.want)
		}
	}
	e.cookie = f.owner // the console login: children's, not a grown-up's own
	if got := seen("", ""); strings.Contains(got, "Get bread") || !strings.Contains(got, "Locker key") {
		t.Errorf("console: %q", got)
	}
}
