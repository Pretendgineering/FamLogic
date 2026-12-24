package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/albums"
	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/board"
	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/cameras"
	"github.com/pretendgineering/famlogic/server/internal/displays"
	"github.com/pretendgineering/famlogic/server/internal/feed"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/maintenance"
	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/profiles"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
	"github.com/pretendgineering/famlogic/server/internal/tiles"
	"github.com/pretendgineering/famlogic/server/internal/timelines"
	"github.com/pretendgineering/famlogic/server/internal/wakeclock"
)

func TestDisplaysAPI(t *testing.T) {
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc, _ := identity.NewService(db, identity.Params{Memory: 8, Time: 1, Threads: 1}, nil)
	jules, _ := svc.CreateAccount(ctx, "Jules", pw)
	robin, _ := svc.CreateAccount(ctx, "Robin", pw)
	casey, _ := svc.CreateAccount(ctx, "Casey", pw)
	gs := groups.NewService(db, time.Now)
	cedar, _ := gs.Create(ctx, jules.ID, "Cedar", "Jules")
	cat, _ := policy.Load()
	ps := policy.NewService(db, cat, time.Now)
	for _, who := range []struct{ id, name, preset string }{{robin.ID, "Robin", "adult"}, {casey.ID, "Casey", "younger_child"}} {
		inv, _ := gs.Invite(ctx, jules.ID, cedar.GroupID)
		m, err := gs.Accept(ctx, who.id, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := ps.SetPreset(ctx, jules.ID, cedar.GroupID, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := ps.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	tc, _ := tiles.Load()
	h := Handler(Deps{Version: "v", Identity: svc, Groups: gs, Displays: &displays.Service{DB: db, Allow: allow, Tiles: tc}})
	jt, _ := svc.Login(ctx, "Jules", pw, "phone", "web")
	rt, _ := svc.Login(ctx, "Robin", pw, "phone", "web")
	ct, _ := svc.Login(ctx, "Casey", pw, "phone", "web")
	g := "/v1/groups/" + cedar.GroupID
	read := func(b []byte, v any) { _ = json.Unmarshal(b, v) }
	req := map[string]any{
		"name": "Kitchen", "orientation": "landscape", "textScale": 120,
		"pages": []any{map[string]any{"id": "p1", "name": "Today", "columns": 4, "pageRows": 4, "items": []any{
			map[string]any{"id": "a", "tile": "clock", "w": 2, "h": 2, "col": 0, "row": 0},
			map[string]any{"id": "b", "tile": "feed", "w": 2, "h": 2, "col": 2, "row": 0},
		}}},
		"rotation": map[string]any{"enabled": false, "seconds": 0},
		"schedule": []any{},
		"dimming":  map[string]any{"dimAfterMinutes": 0, "nightStart": -1, "nightEnd": -1, "nightMode": "dim"},
		"timeline": map[string]any{"enabled": false, "edge": "bottom", "size": "medium", "ticks": false},
	}
	if rec := do(h, "GET", g+"/display-profiles", "", nil); rec.Code != 401 {
		t.Fatalf("no sign-in: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/display-profiles", ct.Token, req); rec.Code != 403 {
		t.Fatalf("a child made a profile: %d", rec.Code)
	}
	var made DisplayProfile
	rec := do(h, "POST", g+"/display-profiles", rt.Token, req)
	read(rec.Body.Bytes(), &made)
	if rec.Code != 201 || made.Version != 1 || len(made.Pages) != 1 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	req["textScale"] = 5
	if rec := do(h, "POST", g+"/display-profiles", rt.Token, req); rec.Code != 400 {
		t.Fatalf("bad text scale: %d", rec.Code)
	}
	req["textScale"] = 140
	req["version"] = 1
	if rec := do(h, "PUT", g+"/display-profiles/"+made.Id, rt.Token, req); rec.Code != 200 {
		t.Fatalf("update: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "PUT", g+"/display-profiles/"+made.Id, rt.Token, req); rec.Code != 409 {
		t.Fatalf("stale: %d", rec.Code)
	}
	var cp DisplayProfile
	rec = do(h, "POST", g+"/display-profiles/"+made.Id+"/duplicate", rt.Token, map[string]any{"name": "Weekend"})
	read(rec.Body.Bytes(), &cp)
	if rec.Code != 201 || cp.Id == made.Id || cp.TextScale != 140 {
		t.Fatalf("duplicate: %d %s", rec.Code, rec.Body.String())
	}
	sc := map[string]any{"name": "Kitchen TV", "room": "Kitchen", "profileId": made.Id, "viewer": map[string]any{"modules": []string{"calendar"}, "addGroceries": true, "timers": true}}
	if rec := do(h, "POST", g+"/displays", rt.Token, sc); rec.Code != 403 {
		t.Fatalf("an adult preset cannot manage screens: %d", rec.Code)
	}
	var disp Display
	rec = do(h, "POST", g+"/displays", jt.Token, sc)
	read(rec.Body.Bytes(), &disp)
	if rec.Code != 201 || disp.Viewer.Modules[0] != "calendar" {
		t.Fatalf("display: %d %s", rec.Code, rec.Body.String())
	}
	var pv DisplayPreview
	rec = do(h, "GET", g+"/display-profiles/"+made.Id+"/preview?displayId="+disp.Id, ct.Token, nil)
	read(rec.Body.Bytes(), &pv)
	if rec.Code != 200 || len(pv.Pages[0].Items) != 1 || len(pv.Pages[0].Hidden) != 1 || pv.Pages[0].Hidden[0].Tile != "feed" {
		t.Fatalf("preview hides what the screen may not show: %d %s", rec.Code, rec.Body.String())
	}
	sc["viewer"] = map[string]any{"modules": []string{"server"}, "addGroceries": false, "timers": false}
	if rec := do(h, "PUT", g+"/displays/"+disp.Id, jt.Token, sc); rec.Code != 400 {
		t.Fatalf("server can never be shown: %d", rec.Code)
	}
	// A screen pairs with a code, with no account anywhere.
	var pr DisplayPairing
	rec = do(h, "POST", "/v1/display-pairing", "", nil)
	read(rec.Body.Bytes(), &pr)
	if rec.Code != 201 || len(pr.Code) != 9 || pr.Secret == "" {
		t.Fatalf("start pairing: %d %s", rec.Code, rec.Body.String())
	}
	var cl DisplayClaim
	rec = do(h, "POST", "/v1/display-pairing/"+pr.Id+"/claim", "", map[string]any{"secret": pr.Secret})
	read(rec.Body.Bytes(), &cl)
	if rec.Code != 200 || cl.Status != "waiting" || cl.Token != nil {
		t.Fatalf("before approval: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "POST", g+"/displays/"+disp.Id+"/pairing", rt.Token, map[string]any{"code": pr.Code}); rec.Code != 403 {
		t.Fatalf("an adult preset cannot pair a screen: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/displays/"+disp.Id+"/pairing", jt.Token, map[string]any{"code": "0000 0000"}); rec.Code != 400 {
		t.Fatalf("a wrong code: %d", rec.Code)
	}
	if rec := do(h, "POST", g+"/displays/"+disp.Id+"/pairing", jt.Token, map[string]any{"code": pr.Code}); rec.Code != 204 {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}
	rec = do(h, "POST", "/v1/display-pairing/"+pr.Id+"/claim", "", map[string]any{"secret": pr.Secret})
	read(rec.Body.Bytes(), &cl)
	if rec.Code != 200 || cl.Status != "paired" || cl.Token == nil {
		t.Fatalf("claim: %d %s", rec.Code, rec.Body.String())
	}
	var scr DisplayScreen
	rec = do(h, "GET", "/v1/display/screen", *cl.Token, nil)
	read(rec.Body.Bytes(), &scr)
	if rec.Code != 200 || scr.Profile == nil || len(scr.Profile.Pages[0].Items) != 1 || scr.Display.Name != "Kitchen TV" {
		t.Fatalf("screen: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(h, "GET", "/v1/groups", *cl.Token, nil); rec.Code != 401 {
		t.Fatalf("a screen's token is never an account: %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/display/screen", jt.Token, nil); rec.Code != 401 {
		t.Fatalf("an account's token is never a screen: %d", rec.Code)
	}
	// A screen's reads answer only for modules it may show, with the plain fields.
	mux := http.NewServeMux()
	displayScreenRoutes(mux, &displays.Service{DB: db, Allow: allow, Tiles: tc}, ScreenReaders{Calendar: fakeScreenCalendar{}, Meals: fakeScreenMeals{}, Board: fakeScreenBoard{}, Wake: fakeScreenWake{}, People: fakeScreenPeople{}, Tasks: fakeScreenTasks{}, Maintenance: fakeScreenMaintenance{}, Albums: fakeScreenAlbums{}, Timelines: fakeScreenTimelines{}, Feed: fakeScreenFeed{}, Cameras: fakeScreenCameras{screen: disp.Id}})
	if rec := do(mux, "GET", "/v1/display/calendar/occurrences?from=2026-12-24T00:00:00Z&to=2026-12-25T00:00:00Z", *cl.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Pizza night") || strings.Contains(rec.Body.String(), "good plates") {
		t.Fatalf("the screen's calendar: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(mux, "GET", "/v1/display/calendar/occurrences?from=2026-12-24T00:00:00Z&to=2026-12-25T00:00:00Z", jt.Token, nil); rec.Code != 401 {
		t.Fatalf("an account token is no screen: %d", rec.Code)
	}
	if rec := do(mux, "GET", "/v1/display/meals?from=2026-12-24&days=1", *cl.Token, nil); rec.Code != 404 {
		t.Fatalf("this screen may not show meals: %d %s", rec.Code, rec.Body.String())
	}
	sc["viewer"] = map[string]any{"modules": []string{"calendar", "meals"}, "addGroceries": false, "timers": false}
	if rec := do(h, "PUT", g+"/displays/"+disp.Id, jt.Token, sc); rec.Code != 200 {
		t.Fatalf("allow meals: %d", rec.Code)
	}
	if rec := do(mux, "GET", "/v1/display/meals?from=2026-12-24&days=1", *cl.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Soup") {
		t.Fatalf("the screen's meals: %d %s", rec.Code, rec.Body.String())
	}
	for _, p := range []string{"/v1/display/boards", "/v1/display/boards/b1/notices", "/v1/display/announcements", "/v1/display/wake-schedules", "/v1/display/wake-schedules/w1/now", "/v1/display/profiles", "/v1/display/checklists", "/v1/display/maintenance/due", "/v1/display/albums", "/v1/display/photos", "/v1/display/photos/blob_1/file", "/v1/display/feed/posts", "/v1/display/cameras", "/v1/display/cameras/cam_1/snapshot"} {
		if rec := do(mux, "GET", p, *cl.Token, nil); rec.Code != 404 {
			t.Fatalf("%s is not shown by this screen: %d", p, rec.Code)
		}
	}
	sc["viewer"] = map[string]any{"modules": []string{"board", "wakeclock", "profiles", "shopping", "maintenance", "photos", "feed", "cameras"}, "albums": []string{"alb_1", "alb_2"}, "addGroceries": false, "timers": false}
	if rec := do(h, "PUT", g+"/displays/"+disp.Id, jt.Token, sc); rec.Code != 200 {
		t.Fatalf("allow board, wake clock and family: %d %s", rec.Code, rec.Body.String())
	}
	for p, want := range map[string]string{"/v1/display/boards": "Kitchen", "/v1/display/boards/b1/notices": "Recycling", "/v1/display/announcements": "Back door", "/v1/display/wake-schedules": "Casey", "/v1/display/wake-schedules/w1/now": "Casey", "/v1/display/profiles": "Pip", "/v1/display/checklists": "Groceries", "/v1/display/maintenance/due": "MOT"} {
		if rec := do(mux, "GET", p, *cl.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("%s: %d %s", p, rec.Code, rec.Body.String())
		}
	}
	for p, want := range map[string]string{"/v1/display/albums": "alb_2", "/v1/display/photos": "Beach", "/v1/display/photos/blob_1/file": "PICTURE"} {
		if rec := do(mux, "GET", p, *cl.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("%s: %d %s", p, rec.Code, rec.Body.String())
		}
	}
	if rec := do(mux, "GET", "/v1/display/feed/posts", *cl.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"authorName":"Robin"`) || strings.Contains(rec.Body.String(), "mem_robin") {
		t.Fatalf("the feed on a screen names the author by first name only: %d %s", rec.Code, rec.Body.String())
	}
	// One tile may name one album the screen is given; an album it is not given is ignored.
	if rec := do(mux, "GET", "/v1/display/photos?album=alb_2", *cl.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "alb_2") {
		t.Fatalf("a tile can name one of the screen's albums: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(mux, "GET", "/v1/display/photos?album=alb_other", *cl.Token, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "alb_other") || !strings.Contains(rec.Body.String(), "alb_1") {
		t.Fatalf("an album the screen is not given is ignored: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(mux, "GET", "/v1/display/photos/blob_other/file", *cl.Token, nil); rec.Code != 404 {
		t.Fatalf("a picture outside the albums is not found: %d", rec.Code)
	}
	// A screen's cameras come from the grants made to that screen, named by its own sign-in and never the request.
	if rec := do(mux, "GET", "/v1/display/cameras", *cl.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Front door") || strings.Contains(rec.Body.String(), "http") {
		t.Fatalf("the screen's cameras: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(mux, "GET", "/v1/display/cameras/cam_1/snapshot", *cl.Token, nil); rec.Code != 200 || rec.Body.String() != "JPEGBYTES" || rec.Header().Get("Cache-Control") != "private, no-store" || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("the screen's picture: %d %v %q", rec.Code, rec.Header(), rec.Body.String())
	}
	for id, want := range map[string]int{"cam_other": 404, "cam_busy": 429, "cam_down": 502} {
		if rec := do(mux, "GET", "/v1/display/cameras/"+id+"/snapshot", *cl.Token, nil); rec.Code != want {
			t.Fatalf("%s: %d want %d", id, rec.Code, want)
		}
	}
	if rec := do(mux, "GET", "/v1/display/cameras", jt.Token, nil); rec.Code != 401 {
		t.Fatalf("an account token is no screen: %d", rec.Code)
	}
	// The day bar answers only with the Timeline the screen's own profile names.
	if rec := do(mux, "GET", "/v1/display/timeline", *cl.Token, nil); rec.Code != 404 {
		t.Fatalf("a profile with no day bar has none to show: %d", rec.Code)
	}
	if _, err := db.Exec(`INSERT INTO timelines (id, group_id, owner_id, name, zone, audience, created_at) VALUES ('tl1', ?, ?, 'School day', 'UTC', 'group', '2026-12-20T00:00:00Z')`, cedar.GroupID, cedar.MembershipID); err != nil {
		t.Fatal(err)
	}
	req["version"] = 2
	req["timeline"] = map[string]any{"enabled": true, "timelineId": "tl1", "edge": "bottom", "size": "medium", "ticks": true}
	if rec := do(h, "PUT", g+"/display-profiles/"+made.Id, rt.Token, req); rec.Code != 200 {
		t.Fatalf("turn the day bar on: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(mux, "GET", "/v1/display/timeline", *cl.Token, nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Morning") {
		t.Fatalf("the screen's day bar: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(mux, "GET", "/v1/display/timeline", jt.Token, nil); rec.Code != 401 {
		t.Fatalf("an account token is no screen: %d", rec.Code)
	}
	if rec := do(mux, "GET", "/v1/display/boards/b1/notices", jt.Token, nil); rec.Code != 401 {
		t.Fatalf("an account token is no screen: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/displays/"+disp.Id+"/pairing", jt.Token, nil); rec.Code != 204 {
		t.Fatalf("unpair: %d", rec.Code)
	}
	if rec := do(h, "GET", "/v1/display/screen", *cl.Token, nil); rec.Code != 401 {
		t.Fatalf("a locked screen: %d", rec.Code)
	}
	if rec := do(h, "DELETE", g+"/display-profiles/"+made.Id, rt.Token, nil); rec.Code != 204 {
		t.Fatalf("retire: %d", rec.Code)
	}
	if rec := do(h, "GET", g+"/display-profiles/"+made.Id, rt.Token, nil); rec.Code != 404 {
		t.Fatalf("retired profile is gone: %d", rec.Code)
	}
}

type fakeScreenCalendar struct{}

func (fakeScreenCalendar) ScreenInstances(_ context.Context, _ string, from, _ time.Time) ([]calendar.Instance, error) {
	return []calendar.Instance{{EventID: "e1", CalendarID: "c1", Title: "Pizza night", Start: from.Add(18 * time.Hour), End: from.Add(19 * time.Hour)}}, nil
}

type fakeScreenMeals struct{}

func (fakeScreenMeals) ScreenWeek(_ context.Context, _, from string, _ int) ([]meals.Entry, error) {
	return []meals.Entry{{ID: "m1", Day: from, Slot: "Dinner", Title: "Soup", Servings: 4}}, nil
}

type fakeScreenBoard struct{}

func (fakeScreenBoard) ScreenBoards(context.Context, string) ([]board.Board, error) {
	return []board.Board{{ID: "b1", Name: "Kitchen"}}, nil
}
func (fakeScreenBoard) ScreenAnnouncements(context.Context, string) ([]board.Notice, error) {
	return []board.Notice{{ID: "n9", BoardID: "b1", Text: "Back door is stuck", Priority: "urgent", Required: true, Posted: time.Now()}}, nil
}
func (fakeScreenBoard) ScreenNotices(context.Context, string, string) ([]board.Notice, error) {
	return []board.Notice{{ID: "n1", BoardID: "b1", Text: "Recycling is Thursday", Priority: "normal", Posted: time.Now()}}, nil
}

type fakeScreenWake struct{}

func (fakeScreenWake) ScreenSchedules(context.Context, string) ([]wakeclock.Schedule, error) {
	return []wakeclock.Schedule{{ID: "w1", Label: "Casey", Icon: "star", Color: "#3366aa", HomeZone: "UTC", Days: map[int]wakeclock.Day{}}}, nil
}
func (fakeScreenWake) ScreenNow(context.Context, string, string) (wakeclock.State, error) {
	return wakeclock.State{ScheduleID: "w1", Label: "Casey", State: "asleep", Symbol: "moon", ChangeAt: "2026-12-23T07:00:00Z"}, nil
}

type fakeScreenPeople struct{}

func (fakeScreenPeople) ScreenPeople(context.Context, string) ([]profiles.Person, error) {
	return []profiles.Person{{ID: "p1", Name: "Pip", Emoji: "x"}}, nil
}

type fakeScreenTasks struct{}

func (fakeScreenTasks) ScreenChecklists(context.Context, string) ([]tasks.Task, error) {
	return []tasks.Task{{ID: "t1", Kind: tasks.KindChecklist, Title: "Groceries", Status: tasks.StatusOpen, Items: []tasks.Item{{ID: "i1", Text: "Milk"}}}}, nil
}

type fakeScreenMaintenance struct{}

func (fakeScreenMaintenance) ScreenDue(context.Context, string) ([]maintenance.DueItem, error) {
	return []maintenance.DueItem{{AssetID: "a1", AssetName: "Wagon", Due: maintenance.Due{Rule: maintenance.Rule{ID: "r1", Title: "MOT"}, DueOn: "2026-12-24", Soon: true}}}, nil
}

// fakeScreenAlbums answers for exactly the albums the screen's own list names, so the
// test shows the list reaches the service as saved.
type fakeScreenAlbums struct{}

func (fakeScreenAlbums) ScreenAlbums(_ context.Context, _ string, ids []string) ([]albums.Album, error) {
	out := []albums.Album{}
	for _, id := range ids {
		out = append(out, albums.Album{ID: id, Name: id, Audience: policy.Audience{Kind: policy.AudienceEveryone}})
	}
	return out, nil
}
func (fakeScreenAlbums) ScreenPhotos(_ context.Context, _ string, ids []string) ([]albums.Photo, error) {
	return []albums.Photo{{ID: "ph1", AlbumID: ids[0], BlobID: "blob_1", Caption: "Beach"}}, nil
}
func (fakeScreenAlbums) ScreenPhotoFile(_ context.Context, _ string, _ []string, blobID string) (blobs.Blob, io.ReadCloser, error) {
	if blobID != "blob_1" {
		return blobs.Blob{}, nil, albums.ErrNotFound
	}
	return blobs.Blob{ID: blobID, ContentType: "image/png", Size: 7}, io.NopCloser(strings.NewReader("PICTURE")), nil
}

type fakeScreenTimelines struct{}

func (fakeScreenTimelines) ScreenTimeline(_ context.Context, _, id string) (timelines.Timeline, error) {
	if id != "tl1" {
		return timelines.Timeline{}, timelines.ErrNotFound
	}
	return timelines.Timeline{ID: id, Name: "School day", Zone: "UTC", Audience: "group", Blocks: []timelines.Block{{Start: 420, End: 540, Label: "Morning"}}}, nil
}

// fakeScreenFeed answers as the feed service does for a screen: first name only.
type fakeScreenFeed struct{}

func (fakeScreenFeed) ScreenPosts(context.Context, string) ([]feed.Post, error) {
	return []feed.Post{{ID: "p1", Text: "Pizza on Friday", AuthorName: "Robin", Posted: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)}}, nil
}

// fakeScreenCameras answers as the cameras service does for a screen: only what that one screen was granted.
type fakeScreenCameras struct{ screen string }

func (f fakeScreenCameras) ScreenCameras(_ context.Context, _, displayID string) ([]cameras.ScreenCamera, error) {
	if displayID != f.screen {
		return []cameras.ScreenCamera{}, nil
	}
	return []cameras.ScreenCamera{{ID: "cam_1", Name: "Front door"}}, nil
}

func (f fakeScreenCameras) ScreenSnapshot(_ context.Context, _, displayID, cameraID string) (cameras.Snapshot, error) {
	switch {
	case displayID != f.screen || (cameraID != "cam_1" && cameraID != "cam_busy" && cameraID != "cam_down"):
		return cameras.Snapshot{}, cameras.ErrNotFound
	case cameraID == "cam_busy":
		return cameras.Snapshot{}, cameras.ErrTooSoon
	case cameraID == "cam_down":
		return cameras.Snapshot{}, cameras.ErrUnreachable
	}
	return cameras.Snapshot{ContentType: "image/jpeg", Data: []byte("JPEGBYTES")}, nil
}
