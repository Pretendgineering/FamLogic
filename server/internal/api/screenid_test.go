package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/displays"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/screenid"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type fakeID struct {
	who     *screenid.Identity
	touched int
	cleared int
}

func (f *fakeID) People(context.Context, string) ([]screenid.Person, error) {
	return []screenid.Person{{MembershipID: "m_robin", FirstName: "Robin"}}, nil
}
func (f *fakeID) Identify(_ context.Context, _, _, m, pin string, _ time.Duration) (screenid.Identity, error) {
	switch pin {
	case "2580":
		id := screenid.Identity{MembershipID: m, FirstName: "Robin", AccountID: "acc_robin", Expires: time.Date(2026, 12, 23, 12, 1, 0, 0, time.UTC)}
		f.who = &id
		return id, nil
	case "0000":
		return screenid.Identity{}, screenid.ErrLocked
	}
	return screenid.Identity{}, screenid.ErrWrong
}
func (f *fakeID) Current(_ context.Context, _, _ string, touch bool) (screenid.Identity, bool, error) {
	if touch {
		f.touched++
	}
	if f.who == nil {
		return screenid.Identity{}, false, nil
	}
	return *f.who, true, nil
}
func (f *fakeID) Clear(context.Context, string) error { f.who = nil; f.cleared++; return nil }

type fakeMine struct {
	asked tasks.Actor
	done  []string
}

func (f *fakeMine) List(_ context.Context, a tasks.Actor, _ string) ([]tasks.Task, error) {
	f.asked = a
	return []tasks.Task{
		{ID: "t1", Title: "Later", Status: "open", Due: "2026-12-30", Assignees: []string{"m_robin"}},
		{ID: "t2", Title: "Soon", Status: "open", Due: "2026-12-24", Assignees: []string{"m_robin"}, Priority: "high"},
		{ID: "t3", Title: "Someone else's", Status: "open", Assignees: []string{"m_pat"}},
		{ID: "t4", Title: "Done", Status: "done", Assignees: []string{"m_robin"}},
	}, nil
}

func (f *fakeMine) Get(ctx context.Context, a tasks.Actor, id string) (tasks.Task, error) {
	all, _ := f.List(ctx, a, "tasks")
	for _, t := range all {
		if t.ID == id {
			t.Revision = 3
			return t, nil
		}
	}
	return tasks.Task{}, tasks.ErrNotFound
}
func (f *fakeMine) Complete(_ context.Context, a tasks.Actor, id string, base int, _ string) (tasks.Task, error) {
	f.asked = a
	f.done = append(f.done, fmt.Sprintf("%s@%d", id, base))
	return tasks.Task{ID: id}, nil
}

func TestScreenCompletesOnlyThePersonsOwnOpenTasksWhereAllowed(t *testing.T) {
	sc := displays.Screen{GroupID: "grp1", Display: displays.Screened{ID: "ds1"}}
	sc.Viewer.Identify = true
	fi, fm := &fakeID{}, &fakeMine{}
	mux := http.NewServeMux()
	screenIdentityRoutes(mux, fi, fm, func(w http.ResponseWriter, r *http.Request) (displays.Screen, bool) { return sc, true })
	post := func(id string) int {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/display/me/tasks/"+id+"/complete", nil))
		return rec.Code
	}
	if c := post("t2"); c != 404 {
		t.Fatalf("off until the screen allows it: %d", c)
	}
	sc.Viewer.IdentifyComplete = true
	if c := post("t2"); c != 401 {
		t.Fatalf("nobody identified: %d", c)
	}
	fi.who = &screenid.Identity{MembershipID: "m_robin", FirstName: "Robin", AccountID: "acc_robin"}
	for _, id := range []string{"t3", "t4", "nope"} {
		if c := post(id); c != 404 {
			t.Fatalf("someone else's, done or unknown task %s: %d", id, c)
		}
	}
	if len(fm.done) != 0 {
		t.Fatalf("nothing completed yet: %v", fm.done)
	}
	if c := post("t2"); c != 200 || len(fm.done) != 1 || fm.done[0] != "t2@3" || fm.asked.AccountID != "acc_robin" || fi.touched == 0 {
		t.Fatalf("own open task done as that person: %d %v %+v touched %d", c, fm.done, fm.asked, fi.touched)
	}
}

func TestScreenIdentificationRoutes(t *testing.T) {
	sc := displays.Screen{GroupID: "grp1", Display: displays.Screened{ID: "ds1"}}
	fi, fm := &fakeID{}, &fakeMine{}
	mux := http.NewServeMux()
	screenIdentityRoutes(mux, fi, fm, func(w http.ResponseWriter, r *http.Request) (displays.Screen, bool) { return sc, true })
	call := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec
	}
	// Off until the screen's own settings turn it on, and then nothing is revealed.
	for _, c := range [][2]string{{"GET", "/v1/display/people"}, {"POST", "/v1/display/identify"}, {"GET", "/v1/display/me"}, {"DELETE", "/v1/display/identify"}} {
		if rec := call(c[0], c[1], `{"membershipId":"m_robin","pin":"2580"}`); rec.Code != 404 {
			t.Fatalf("%v on a screen that does not identify: %d", c, rec.Code)
		}
	}
	sc.Viewer.Identify = true
	if rec := call("GET", "/v1/display/me", ""); rec.Code != 200 || strings.Contains(rec.Body.String(), "Robin") || !strings.Contains(rec.Body.String(), `"identified":false`) {
		t.Fatalf("nobody at the screen: %d %s", rec.Code, rec.Body)
	}
	if rec := call("GET", "/v1/display/people", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Robin") {
		t.Fatalf("people: %d %s", rec.Code, rec.Body)
	}
	// A screen that names its people (a kids' tablet) offers only them, and treats anyone else like a wrong PIN.
	sc.Viewer.IdentifyPeople = []string{"m_casey"}
	if rec := call("GET", "/v1/display/people", ""); rec.Code != 200 || strings.Contains(rec.Body.String(), "Robin") {
		t.Fatalf("only the named people are offered: %d %s", rec.Code, rec.Body)
	}
	if rec := call("POST", "/v1/display/identify", `{"membershipId":"m_robin","pin":"2580"}`); rec.Code != 401 || fi.who != nil {
		t.Fatalf("someone not named cannot identify even with the right PIN: %d", rec.Code)
	}
	sc.Viewer.IdentifyPeople = nil
	if rec := call("POST", "/v1/display/identify", `{"membershipId":"m_robin","pin":"9999"}`); rec.Code != 401 {
		t.Fatalf("wrong: %d", rec.Code)
	}
	if rec := call("POST", "/v1/display/identify", `{"membershipId":"m_robin","pin":"0000"}`); rec.Code != 429 {
		t.Fatalf("locked: %d", rec.Code)
	}
	rec := call("POST", "/v1/display/identify", `{"membershipId":"m_robin","pin":"2580"}`)
	var got ScreenIdentity
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || !got.Identified || *got.FirstName != "Robin" {
		t.Fatalf("identify: %d %s", rec.Code, rec.Body)
	}
	// Their own open tasks only, soonest first, read as that person with their own permissions.
	if len(got.Tasks) != 2 || got.Tasks[0].Title != "Soon" || got.Tasks[1].Title != "Later" || strings.Contains(rec.Body.String(), "Someone else") {
		t.Fatalf("tasks: %s", rec.Body)
	}
	if fm.asked.AccountID != "acc_robin" || fm.asked.GroupID != "grp1" {
		t.Fatalf("read as %+v", fm.asked)
	}
	if rec := call("GET", "/v1/display/me", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Soon") || fi.touched != 0 {
		t.Fatalf("a plain refresh is not use: %d touched %d", rec.Code, fi.touched)
	}
	if rec := call("GET", "/v1/display/me?active=true", ""); rec.Code != 200 || fi.touched != 1 {
		t.Fatalf("touching is use: %d touched %d", rec.Code, fi.touched)
	}
	if rec := call("DELETE", "/v1/display/identify", ""); rec.Code != 204 || fi.cleared != 1 {
		t.Fatalf("leave: %d", rec.Code)
	}
	if rec := call("GET", "/v1/display/me", ""); !strings.Contains(rec.Body.String(), `"identified":false`) {
		t.Fatalf("back to shared: %s", rec.Body)
	}
}

func TestOwnScreenPinRoutes(t *testing.T) {
	dir := t.TempDir()
	l, _ := datadir.Prepare(filepath.Join(dir, "data"))
	db, _ := testdb.Open(filepath.Join(l.DB, "f.db"))
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	const pw = "a long made-up password"
	boot, _ := svc.Bootstrap(context.Background(), identity.BootstrapInput{Username: "Jules", Password: pw, GroupName: "Cedar", DeviceName: "Laptop", DeviceKind: "web"})
	svc.CreateAccount(context.Background(), "Casey", pw)
	other, _ := svc.Login(context.Background(), "Casey", pw, "Phone", "phone")
	pins := &screenid.Service{DB: db}
	h := Handler(Deps{Version: "v", Identity: svc, Groups: groups.NewService(db, nil), ScreenIdentity: pins})
	p := "/v1/groups/" + boot.Group.ID + "/shared-screen-pin"
	tok := boot.Session.Token
	if rec := do(h, "GET", p, "", nil); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
	if rec := do(h, "GET", p, other.Token, nil); rec.Code != 404 {
		t.Fatalf("not in the group: %d", rec.Code)
	}
	for _, bad := range []string{"1234", "12", "abcd", ""} {
		if rec := do(h, "PUT", p, tok, map[string]string{"pin": bad}); rec.Code != 400 {
			t.Fatalf("%q: %d", bad, rec.Code)
		}
	}
	rec := do(h, "PUT", p, tok, map[string]string{"pin": "2580"})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"set":true`) || strings.Contains(rec.Body.String(), "2580") {
		t.Fatalf("set: %d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), `"style":"digits"`) {
		t.Fatalf("a digit PIN says so: %s", rec.Body)
	}
	for _, bad := range []string{"1111", "1239", "123"} {
		if rec := do(h, "PUT", p, tok, map[string]string{"pin": bad, "style": "pictures"}); rec.Code != 400 {
			t.Fatalf("pictures %q: %d", bad, rec.Code)
		}
	}
	rec = do(h, "PUT", p, tok, map[string]string{"pin": "1352", "style": "pictures"})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"style":"pictures"`) || strings.Contains(rec.Body.String(), "1352") {
		t.Fatalf("pictures: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "DELETE", p, tok, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"set":false`) {
		t.Fatalf("clear: %d %s", rec.Code, rec.Body)
	}
}
