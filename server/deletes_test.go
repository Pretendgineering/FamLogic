package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// deleteFamily: Mom and Dad (parents, not admins), Gran (an admin), the console owner, a teen.
type deleteFamily struct {
	*chatFamily
	gran, granID string
}

func newDeleteFamily(t *testing.T) *deleteFamily {
	f := newChatFamily(t)
	e := f.e
	e.cookie = f.owner
	_, inv := e.do("POST", "/api/admin/invites", "", map[string]string{"name": "Gran"})
	e.cookie = nil
	_, out := e.do("POST", "/api/join", "", map[string]string{"code": inv["code"].(string), "name": "Gran"})
	e.cookie = f.owner
	if err := e.app.store.SetAccess(out["member"].(map[string]any)["id"].(string), AccessAdmin, true); err != nil {
		t.Fatal(err)
	}
	e.status("PUT", "/api/admin/modules", "", map[string]any{"enabled": map[string]bool{"thereabouts": true, "chat": true, "calendar": true, "lists": true, "todos": true, "api": true}, "setupDone": true})
	e.inAdminMode(out["token"].(string), out["member"].(map[string]any)["id"].(string))
	return &deleteFamily{chatFamily: f, gran: out["token"].(string), granID: out["member"].(map[string]any)["id"].(string)}
}

func TestDeleteRule(t *testing.T) {
	mom, admin := &Member{ID: "m1"}, &Member{ID: "g1", Admin: true}
	adminOn := &Member{ID: "g1", Admin: true, adminMode: true}
	for _, c := range []struct {
		me   *Member
		by   string
		want bool
	}{
		{mom, "m1", true}, {mom, "d1", false}, {mom, "", false}, {nil, "", false},
		// An admin uses admin authority only in Admin Mode; the console login always.
		{admin, "m1", false}, {admin, "", false}, {admin, "g1", true},
		{adminOn, "m1", true}, {adminOn, "", true}, {&Member{ID: "admin"}, "", true},
	} {
		if got := mayDelete(c.me, c.by); got != c.want {
			t.Errorf("mayDelete(%v, %q) = %v", c.me, c.by, got)
		}
	}
	if !strings.Contains(cantDeleteWhy("m1", "Mom"), "Mom") || !strings.Contains(cantDeleteWhy("", ""), "admin") {
		t.Fatal("reasons")
	}
	weekly := CalEvent{RRule: "FREQ=WEEKLY", Skip: []string{"2026-12-08T17:00"}}
	for _, c := range []struct {
		skip  []string
		rrule string
		want  bool
	}{
		{[]string{"2026-12-08T17:00"}, "FREQ=WEEKLY", false},                    // the same
		{nil, "FREQ=WEEKLY;INTERVAL=2", false},                                  // changed, nothing taken out (an edit)
		{[]string{"2026-12-08T17:00", "2026-12-15T17:00"}, "FREQ=WEEKLY", true}, // one more skipped
		{nil, "FREQ=WEEKLY;UNTIL=20261231T000000Z", true},                       // ends now
		{nil, "FREQ=WEEKLY;COUNT=5", true},                                      // ends now
		{nil, "", true},                                                         // no longer repeats
	} {
		if got := takesShowingsOut(weekly, c.skip, c.rrule); got != c.want {
			t.Errorf("takesShowingsOut(%v, %q) = %v", c.skip, c.rrule, got)
		}
	}
	ending := CalEvent{RRule: "FREQ=DAILY;UNTIL=20261231"}
	if takesShowingsOut(ending, nil, "FREQ=DAILY;UNTIL=20270131") || !takesShowingsOut(ending, nil, "FREQ=DAILY;UNTIL=20261201") {
		t.Fatal("UNTIL: later is an edit, sooner takes showings out")
	}
	counted := CalEvent{RRule: "FREQ=DAILY;COUNT=10"}
	if takesShowingsOut(counted, nil, "FREQ=DAILY;COUNT=12") || !takesShowingsOut(counted, nil, "FREQ=DAILY;COUNT=3") {
		t.Fatal("COUNT: more is an edit, fewer takes showings out")
	}
}

func TestCalendarDeleteIsForWhoAddedIt(t *testing.T) {
	f := newDeleteFamily(t)
	e := f.e
	// Everyone's in them (family events, which everyone sees: who may delete is the question here).
	everyone := []string{f.momID, f.dadID, f.kidID, f.teenID, f.granID}
	add := func(tok, title string) string {
		st, ev := e.status("POST", "/api/events", tok, map[string]any{"title": title, "start": "2026-12-01T17:00", "end": "2026-12-01T18:00", "every": "week", "who": everyone})
		if st != 200 {
			t.Fatalf("add %s: %d %v", title, st, ev)
		}
		return ev["id"].(string)
	}
	canDelete := func(tok string, mode ...string) map[string]bool {
		_, out := e.status("GET", fmt.Sprintf("/api/events?from=%d&to=%d", time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local).UnixMilli(), time.Date(2026, 12, 7, 0, 0, 0, 0, time.Local).UnixMilli())+strings.Join(mode, ""), tok, nil)
		got := map[string]bool{}
		for _, o := range out["events"].([]any) {
			ev := o.(map[string]any)
			got[ev["title"].(string)] = ev["canDelete"] == true
		}
		return got
	}
	swim := add(f.mom, "Swimming") // Mom's, with Dad in it
	add(f.dad, "Football")

	// A note written by hand (or before 0.79): nobody is known to have added it.
	dir := filepath.Join(filepath.Dir(e.dataFile()), "vault", "Calendar")
	os.WriteFile(filepath.Join(dir, "old.md"), []byte("---\ntype: event\nfamlogic_id: old1\nuid: old1@x\ntitle: Old one\nstart: 2026-12-02T10:00\nend: 2026-12-02T11:00\n---\n"), 0o644)

	if got := fmt.Sprint(canDelete(f.mom)); got != "map[Football:false Swimming:true old:false]" {
		t.Fatalf("Mom: %s", got)
	}
	if got := fmt.Sprint(canDelete(f.dad)); got != "map[Football:true Swimming:false old:false]" {
		t.Fatalf("Dad: %s", got)
	}
	// Gran is an admin: like any grown-up until she turns Admin Mode on.
	if got := fmt.Sprint(canDelete(f.gran)); got != "map[Football:false Swimming:false old:false]" {
		t.Fatalf("Gran (admin, mode off): %s", got)
	}
	if got := fmt.Sprint(canDelete(f.gran, "&adminMode=1")); got != "map[Football:true Swimming:true old:true]" {
		t.Fatalf("Gran (Admin Mode): %s", got)
	}

	// Dad is in Swimming, but didn't add it: no deleting it, any part of it, by either route.
	for _, path := range []string{"/api/events/" + swim, "/api/events/" + swim + fmt.Sprintf("?scope=one&at=%d", time.Date(2026, 12, 8, 17, 0, 0, 0, time.Local).UnixMilli())} {
		st, out := e.status("DELETE", path, f.dad, nil)
		if st != 403 || !strings.Contains(fmt.Sprint(out["error"]), "Mom") {
			t.Fatalf("Dad deleted Mom's event via %s: %d %v", path, st, out)
		}
	}
	if st, _ := e.status("POST", "/api/events/"+swim+"/delete", f.dad, nil); st != 403 {
		t.Fatalf("Dad via POST delete: %d", st)
	}
	// He can still change it (editing isn't deleting).
	if st, _ := e.status("PATCH", "/api/events/"+swim, f.dad, map[string]any{"where": "Pool"}); st != 200 {
		t.Fatalf("Dad couldn't edit: %d", st)
	}
	// The old one: only an admin in Admin Mode, and the error says why.
	if st, out := e.status("DELETE", "/api/events/old1", f.mom, nil); st != 403 || !strings.Contains(fmt.Sprint(out["error"]), "before FamLogic") {
		t.Fatalf("Mom deleted the old one: %d %v", st, out)
	}
	if st, _ := e.status("DELETE", "/api/events/old1", f.gran, nil); st != 403 {
		t.Fatalf("Gran deleted the old one without Admin Mode: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/events/old1?adminMode=1", f.gran, nil); st != 204 {
		t.Fatalf("Gran couldn't delete the old one in Admin Mode: %d", st)
	}
	// Mom deletes her own; the console owner can delete anyone's.
	if st, _ := e.status("DELETE", "/api/events/"+swim, f.mom, nil); st != 204 {
		t.Fatalf("Mom couldn't delete her own: %d", st)
	}
	e.cookie = f.owner
	fb := ""
	for _, ev := range e.app.cal.all(e.app.store.Members()) {
		if ev.Title == "Football" {
			fb = ev.ID
			if ev.By != f.dadID {
				t.Fatalf("Football added by %q", ev.By)
			}
		}
	}
	if st, _ := e.status("DELETE", "/api/events/"+fb, "", nil); st != 204 {
		t.Fatalf("owner couldn't delete: %d", st)
	}
}

// Calendar apps (CalDAV) follow the same rule: deleting the object, or taking showings out of
// someone else's repeating event; editing it is still fine.
func TestCalDAVDeleteIsForWhoAddedIt(t *testing.T) {
	f := newDeleteFamily(t)
	e := f.e
	members := e.app.store.Members()
	who := func(id string) *Member {
		m, _ := e.app.store.MemberByID(id)
		return m
	}
	mom, dad, gran := who(f.momID), who(f.dadID), who(f.granID)
	b := &davBackend{s: e.app}
	as := func(m *Member) context.Context { return context.WithValue(context.Background(), davUserKey{}, m) }

	// Mom's calendar app adds a weekly event: it's hers.
	put := func(m *Member, ev CalEvent) error {
		_, err := b.PutCalendarObject(as(m), "", e.app.cal.toICS(ev, members), nil)
		return err
	}
	base := CalEvent{UID: "swim@phone", Title: "Swimming", Start: "2026-12-01T17:00", End: "2026-12-01T18:00", RRule: "FREQ=WEEKLY"}
	if err := put(mom, base); err != nil {
		t.Fatal(err)
	}
	ev, _ := e.app.cal.event("swim@phone", members)
	if ev.By != f.momID {
		t.Fatalf("added by %q", ev.By)
	}
	// Dad's app moves it: an edit, fine.
	moved := base
	moved.Where = "Pool"
	if err := put(dad, moved); err != nil {
		t.Fatalf("Dad's edit: %v", err)
	}
	// Dad's app deletes one showing (EXDATE) or ends it (UNTIL): refused, saying why.
	skipped := moved
	skipped.Skip = []string{"2026-12-08T17:00"}
	ended := moved
	ended.RRule = "FREQ=WEEKLY;UNTIL=20261215T000000Z"
	for _, change := range []CalEvent{skipped, ended} {
		if err := put(dad, change); err == nil || !strings.Contains(err.Error(), "Mom") {
			t.Fatalf("Dad's app took showings out: %v", err)
		}
	}
	if got, _ := e.app.cal.event("swim@phone", members); len(got.Skip) != 0 || got.RRule != "FREQ=WEEKLY" {
		t.Fatalf("changed anyway: %+v", got)
	}
	// Deleting the whole thing: refused for Dad, fine for Gran (an admin).
	path := b.objectPath(as(dad), CalEvent{UID: "swim@phone"})
	if err := b.DeleteCalendarObject(as(dad), path); err == nil {
		t.Fatal("Dad's app deleted Mom's event")
	}
	// A calendar app can't be in Admin Mode, so Gran (an admin) is like any grown-up there:
	// she deletes someone else's event from the app or the console, in Admin Mode.
	if err := put(gran, skipped); err == nil {
		t.Fatal("Gran's calendar app took showings out of Mom's event")
	}
	if err := b.DeleteCalendarObject(as(gran), b.objectPath(as(gran), CalEvent{UID: "swim@phone"})); err == nil {
		t.Fatal("Gran's calendar app deleted Mom's event")
	}
	if got, _ := e.app.cal.event("swim@phone", members); got.Title == "" {
		t.Fatal("gone anyway")
	}
}

func TestListDeleteIsForWhoAddedIt(t *testing.T) {
	f := newDeleteFamily(t)
	e := f.e
	e.cookie = nil
	vault := filepath.Join(filepath.Dir(e.dataFile()), "vault")
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Shopping"})
	id := l["id"].(string)
	if l["canDelete"] != true {
		t.Fatalf("Mom can't delete her own list: %v", l)
	}
	add := func(tok, text string) string {
		_, got := e.status("POST", "/api/lists/"+id+"/items", tok, map[string]any{"text": text, "who": f.dadID})
		for _, it := range got["items"].([]any) {
			if it.(map[string]any)["text"] == text {
				return it.(map[string]any)["id"].(string)
			}
		}
		t.Fatalf("no %s: %v", text, got)
		return ""
	}
	milk := add(f.mom, "Milk") // Mom's, for Dad
	bread := add(f.dad, "Bread")
	// An item written in Obsidian, before anyone noted who adds things.
	note := filepath.Join(vault, "Lists", "Shopping.md")
	b, _ := os.ReadFile(note)
	os.WriteFile(note, append(b, []byte("- [ ] Eggs\n")...), 0o644)
	// Who added it is hidden in the note, and not in what the apps get.
	b, _ = os.ReadFile(note)
	if !strings.Contains(string(b), "- [ ] Milk @Dad %%by:"+f.momID+"%%") || !strings.Contains(string(b), "added_by: "+f.momID) {
		t.Fatalf("note:\n%s", b)
	}
	flags := func(tok string) string {
		path := "/api/lists"
		if t, on := strings.CutSuffix(tok, "|on"); on {
			tok, path = t, path+"?adminMode=1"
		}
		_, out := e.status("GET", path, tok, nil)
		ls := out["lists"].([]any)[0].(map[string]any)
		got := fmt.Sprint("list:", ls["canDelete"] == true)
		for _, it := range ls["items"].([]any) {
			it := it.(map[string]any)
			if strings.Contains(it["text"].(string), "%%") {
				t.Fatalf("marker shows: %v", it)
			}
			got += fmt.Sprint(" ", it["text"], ":", it["canDelete"] == true)
		}
		return got
	}
	for tok, want := range map[string]string{
		f.mom:          "list:true Milk:true Bread:false Eggs:false",
		f.dad:          "list:false Milk:false Bread:true Eggs:false",
		f.gran:         "list:false Milk:false Bread:false Eggs:false", // an admin, Admin Mode off
		f.gran + "|on": "list:true Milk:true Bread:true Eggs:true",
	} {
		if got := flags(tok); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	// Dad has Milk assigned to him, but didn't add it: he can tick it, change it, not delete it.
	if st, out := e.status("DELETE", "/api/lists/"+id+"/items/"+milk, f.dad, nil); st != 403 || !strings.Contains(fmt.Sprint(out["error"]), "Mom") {
		t.Fatalf("Dad deleted Mom's item: %d %v", st, out)
	}
	if st, _ := e.status("PATCH", "/api/lists/"+id+"/items/"+milk, f.dad, map[string]any{"done": true}); st != 200 {
		t.Fatalf("Dad couldn't tick: %d", st)
	}
	_, got := e.status("PATCH", "/api/lists/"+id+"/items/"+bread, f.dad, map[string]any{"done": true})
	// Clearing ticked items: only Dad's own go; Mom's Milk stays ticked.
	_, got = e.status("POST", "/api/lists/"+id+"/clear", f.dad, nil)
	b, _ = os.ReadFile(note)
	if strings.Contains(string(b), "Bread") || !strings.Contains(string(b), "- [x] Milk @Dad ✅ ") || !strings.Contains(string(b), "%%by:"+f.momID+"%%") {
		t.Fatalf("Dad cleared:\n%s", b)
	}
	// Editing keeps who added it.
	milk = ""
	for _, it := range got["items"].([]any) {
		if it.(map[string]any)["text"] == "Milk" {
			milk = it.(map[string]any)["id"].(string)
		}
	}
	_, got = e.status("PATCH", "/api/lists/"+id+"/items/"+milk, f.dad, map[string]any{"text": "Oat milk", "fence": "Shop"})
	b, _ = os.ReadFile(note)
	if !strings.Contains(string(b), "- [x] Oat milk @Dad 📍 Shop ✅ ") || !strings.Contains(string(b), "%%by:"+f.momID+"%%") {
		t.Fatalf("edited:\n%s", b)
	}
	// The old item: only an admin.
	eggs := ""
	for _, it := range got["items"].([]any) {
		if it.(map[string]any)["text"] == "Eggs" {
			eggs = it.(map[string]any)["id"].(string)
		}
	}
	if st, out := e.status("DELETE", "/api/lists/"+id+"/items/"+eggs, f.mom, nil); st != 403 || !strings.Contains(fmt.Sprint(out["error"]), "before FamLogic") {
		t.Fatalf("Mom deleted the old item: %d %v", st, out)
	}
	if st, _ := e.status("DELETE", "/api/lists/"+id+"/items/"+eggs, f.gran, nil); st != 403 {
		t.Fatalf("Gran deleted it without Admin Mode: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/lists/"+id+"/items/"+eggs+"?adminMode=1", f.gran, nil); st != 200 {
		t.Fatalf("Gran couldn't in Admin Mode: %d", st)
	}
	// The list itself: not Dad, Mom yes.
	if st, _ := e.status("DELETE", "/api/lists/"+id, f.dad, nil); st != 403 {
		t.Fatalf("Dad deleted Mom's list: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/lists/"+id, f.mom, nil); st != 204 {
		t.Fatalf("Mom couldn't delete her list: %d", st)
	}
	// A list from before (no added_by): only an admin, even for its one person.
	os.WriteFile(filepath.Join(vault, "To-dos", "Kid.md"), []byte("---\ntype: todos\nfamlogic_id: lold\nwho: \"[[Kid]]\"\n---\n# Kid\n- [ ] Homework\n"), 0o644)
	if st, _ := e.status("DELETE", "/api/lists/lold", f.mom, nil); st != 403 {
		t.Fatalf("Mom deleted an old list: %d", st)
	}
	e.cookie = f.owner
	if st, _ := e.status("DELETE", "/api/lists/lold", "", nil); st != 204 {
		t.Fatalf("the owner couldn't: %d", st)
	}
}

func TestReminderDeleteIsForWhoSetIt(t *testing.T) {
	f := newDeleteFamily(t)
	e := f.e
	_, adm := e.do("GET", "/api/admin/members", "", nil)
	family := adm["circles"].([]any)[0].(map[string]any)["id"].(string)
	e.cookie = nil
	_, p := e.status("POST", "/api/places", f.mom, map[string]any{"circleId": family, "name": "Shop", "lat": homeLat, "lon": homeLon, "radius": 100})
	place := p["id"].(string)
	// Mom reminds Dad; Dad reminds himself; one from before By (set for themselves).
	e.status("POST", "/api/reminders", f.mom, map[string]any{"placeId": place, "text": "Get milk", "who": []string{f.dadID}})
	e.status("POST", "/api/reminders", f.dad, map[string]any{"placeId": place, "text": "Get bread"})
	_, mine := e.status("GET", "/api/reminders", f.dad, nil)
	ids := map[string]string{}
	for _, r := range mine["reminders"].([]any) {
		r := r.(map[string]any)
		ids[r["text"].(string)] = r["id"].(string)
		if want := r["text"] == "Get bread"; (r["canDelete"] == true) != want {
			t.Fatalf("canDelete: %v", r)
		}
	}
	if len(ids) != 2 {
		t.Fatalf("Dad's: %v", mine)
	}
	if st, out := e.status("DELETE", "/api/reminders/"+ids["Get milk"], f.dad, nil); st != 403 || !strings.Contains(fmt.Sprint(out["error"]), "Mom") {
		t.Fatalf("Dad deleted Mom's reminder for him: %d %v", st, out)
	}
	if st, _ := e.status("DELETE", "/api/reminders/"+ids["Get bread"], f.mom, nil); st != 403 {
		t.Fatalf("Mom deleted Dad's own: %d", st)
	}
	// The teen can't see Dad's: as if it weren't there.
	if st, _ := e.status("DELETE", "/api/reminders/"+ids["Get bread"], f.teen, nil); st != 404 {
		t.Fatalf("the teen: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/reminders/"+ids["Get bread"], f.dad, nil); st != 204 {
		t.Fatalf("Dad his own: %d", st)
	}
	if st, _ := e.status("POST", "/api/reminders/"+ids["Get milk"]+"/delete", f.mom, nil); st != 204 {
		t.Fatalf("Mom hers for Dad: %d", st)
	}
	// An admin, in Admin Mode, may take away a child's (set by someone else), but never another
	// grown-up's own: Dad's reminder for himself stays his, Admin Mode or not.
	e.status("POST", "/api/reminders", f.dad, map[string]any{"placeId": place, "text": "Post"})
	_, mine = e.status("GET", "/api/reminders", f.dad, nil)
	post := "/api/reminders/" + mine["reminders"].([]any)[0].(map[string]any)["id"].(string)
	for _, q := range []string{"", "?adminMode=1"} {
		if st, _ := e.status("DELETE", post+q, f.gran, nil); st != 403 {
			t.Fatalf("Gran deleted Dad's own reminder (%q): %d", q, st)
		}
	}
	e.status("POST", "/api/reminders", f.mom, map[string]any{"placeId": place, "text": "PE kit", "who": []string{f.teenID}})
	_, teens := e.status("GET", "/api/reminders", f.teen, nil)
	kit := "/api/reminders/" + teens["reminders"].([]any)[0].(map[string]any)["id"].(string)
	if st, _ := e.status("DELETE", kit, f.gran, nil); st != 403 {
		t.Fatalf("Gran deleted the teen's without Admin Mode: %d", st)
	}
	if st, _ := e.status("DELETE", kit+"?adminMode=1", f.gran, nil); st != 204 {
		t.Fatalf("Gran in Admin Mode, the teen's: %d", st)
	}
}

// An AI agent with an API key: what it adds it may delete; not what people added.
func TestAgentDeletesOnlyWhatItAdded(t *testing.T) {
	f := newDeleteFamily(t)
	e := f.e
	_, k := e.status("POST", "/api/admin/keys", "", map[string]any{"name": "Hermes", "scopes": []string{"lists"}})
	key := k["key"].(string)
	e.cookie = nil
	_, l := e.status("POST", "/api/lists", f.mom, map[string]any{"title": "Shopping"})
	id := l["id"].(string)
	_, got := e.status("POST", "/api/lists/"+id+"/items", f.mom, map[string]any{"text": "Milk"})
	milk := got["items"].([]any)[0].(map[string]any)["id"].(string)
	st, got := e.status("POST", "/api/lists/"+id+"/items", key, map[string]any{"text": "Eggs"})
	if st != 200 {
		t.Fatalf("agent add: %d %v", st, got)
	}
	eggs := got["items"].([]any)[1].(map[string]any)["id"].(string)
	if st, _ := e.status("DELETE", "/api/lists/"+id+"/items/"+milk, key, nil); st != 403 {
		t.Fatalf("agent deleted Mom's item: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/lists/"+id+"/items/"+eggs, key, nil); st != 200 {
		t.Fatalf("agent couldn't delete its own: %d", st)
	}
	if st, _ := e.status("DELETE", "/api/lists/"+id, key, nil); st != 403 {
		t.Fatalf("agent retired Mom's list: %d", st)
	}
}
