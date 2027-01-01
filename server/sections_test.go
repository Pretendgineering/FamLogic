package main

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The data file is the family's own section and one per module. testdata/datafile.json is a
// made-up file with something in every field, written before there were sections (0.107.0).

// sectionFiles: the files that may use each module's section. Others ask for what they need.
var sectionFiles = map[string][]string{
	"thereabouts": {"places.go", "trails.go", "trips.go", "safety.go", "requests.go", "fence_tasks.go"},
	"chores":      {"rewards.go", "habits.go", "barter.go"},
	"routines":    {"routine_conditions.go", "routine_bank.go"},
	"calendar":    {"calendar_feeds.go"},
	"meals":       {"meals_stock.go", "meals_more.go"},
	"garage":      {"vehicles.go"},
	"display":     {"display.go"},
	"agents":      {"assistant.go"},
	"api":         {"apikeys.go"},
}

func TestTheDataFileIsUnchanged(t *testing.T) {
	was, err := os.ReadFile("testdata/datafile.json")
	if err != nil {
		t.Fatal(err)
	}
	var d data
	if err := json.Unmarshal(was, &d); err != nil {
		t.Fatal(err)
	}
	now, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var a, b map[string]any
	_ = json.Unmarshal(was, &a)
	_ = json.Unmarshal(now, &b)
	for k := range a {
		if !reflect.DeepEqual(a[k], b[k]) {
			t.Errorf("%s: was %v, now %v", k, a[k], b[k])
		}
	}
}

func TestSectionsBelongToTheirModules(t *testing.T) {
	owner := map[reflect.Type]string{reflect.TypeFor[familyData](): ""}
	for _, m := range allModules {
		if m.Data == nil {
			continue
		}
		if _, twice := owner[reflect.TypeOf(m.Data)]; twice {
			t.Errorf("%T belongs to two modules", m.Data)
		}
		owner[reflect.TypeOf(m.Data)] = m.ID
		if len(sectionFiles[m.ID]) == 0 {
			t.Errorf("say which files use %T", m.Data)
		}
	}
	d := reflect.TypeFor[data]()
	whose, names := map[string]string{}, map[string]string{}
	for i := range d.NumField() {
		sec := d.Field(i)
		id, known := owner[sec.Type]
		if !sec.Anonymous || !known {
			t.Errorf("%s isn't a module's section: put it in one, or in familyData", sec.Name)
			continue
		}
		delete(owner, sec.Type)
		for j := range sec.Type.NumField() {
			f := sec.Type.Field(j)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			// Two sections with the same name would silently leave both out of the file.
			if other, dup := names[name]; dup || name == "" || whose[f.Name] != "" {
				t.Errorf("%s.%s is called %q, like %s", sec.Name, f.Name, name, other)
			}
			names[name], whose[f.Name] = sec.Name+"."+f.Name, id
		}
	}
	for sec := range owner {
		t.Errorf("%s isn't in the data file", sec.Name())
	}
	// Who uses what.
	use := regexp.MustCompile(`\.d\.([A-Z]\w*)`)
	files, _ := os.ReadDir(".")
	for _, f := range files {
		n := f.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(n)
		for _, m := range use.FindAllStringSubmatch(string(b), -1) {
			if id := whose[m[1]]; id != "" && !slices.Contains(sectionFiles[id], n) {
				t.Errorf("%s reaches into %s's %s", n, id, m[1])
			}
		}
	}
}
