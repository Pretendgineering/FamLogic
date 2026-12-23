package cameras

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
)

// frigate is a made-up Frigate: it wants a login, and answers an events question with what it holds.
type frigate struct {
	mu     sync.Mutex
	events []frigateEvent
	asked  int
	down   bool
	logins int
}

func (fr *frigate) add(e frigateEvent) {
	fr.mu.Lock()
	fr.events = append(fr.events, e)
	fr.mu.Unlock()
}

func newFrigate(t *testing.T, ignoreAfter bool) (*frigate, *httptest.Server) {
	t.Helper()
	fr := &frigate{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fr.mu.Lock()
		defer fr.mu.Unlock()
		switch r.URL.Path {
		case "/api/login":
			var in map[string]string
			_ = json.NewDecoder(r.Body).Decode(&in)
			if in["user"] != "alerts" || in["password"] != "frigate-pass" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fr.logins++
			http.SetCookie(w, &http.Cookie{Name: "frigate_token", Value: "tok-1"})
		case "/api/events":
			fr.asked++
			if r.Header.Get("Authorization") != "Bearer tok-1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if fr.down {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			after, _ := strconv.ParseFloat(r.URL.Query().Get("after"), 64)
			cams := strings.Split(r.URL.Query().Get("cameras"), ",")
			out := []frigateEvent{}
			for _, e := range fr.events {
				if (ignoreAfter || e.StartTime > after) && (r.URL.Query().Get("cameras") == "" || contains(cams, e.Camera)) {
					out = append(out, e)
				}
			}
			json.NewEncoder(w).Encode(out)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return fr, s
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

type sent struct{ account, camera string }

type rec struct {
	mu  sync.Mutex
	got []sent
}

func (r *rec) Notify(_ context.Context, n notify.Notice) (notify.Outcome, int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, sent{n.AccountID, n.RecordRef})
	return notify.Alert, 1, nil
}

func (r *rec) take() []sent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.got
	r.got = nil
	return out
}

// alertsFx has a camera "Front door" granted to Robin and matched to Frigate's "front".
func alertsFx(t *testing.T, ignoreAfter bool) (*fx, context.Context, *frigate, *rec, string) {
	t.Helper()
	f, ctx := newFx(t)
	var got string
	cam := door(t, &got)
	list(f, "127.0.0.1")
	c, err := f.c.Add(ctx, f.jules, Input{Name: "Front door", SnapshotURL: cam.URL + "/snap.jpg", Username: "viewer", Password: "s3cret-pass"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.c.Grant(ctx, f.jules, c.ID, f.robinMem); err != nil {
		t.Fatal(err)
	}
	fr, srv := newFrigate(t, ignoreAfter)
	r := &rec{}
	f.c.Notify = r
	if _, err := f.c.SetFrigate(ctx, f.jules, FrigateInput{Address: srv.URL, Username: "alerts", Password: "frigate-pass"}); err != nil {
		t.Fatal(err)
	}
	if err := f.c.MapCamera(ctx, f.jules, c.ID, "front"); err != nil {
		t.Fatal(err)
	}
	return f, ctx, fr, r, c.ID
}

func ev(f *fx, camera, label string, ago time.Duration) frigateEvent {
	return frigateEvent{ID: label + camera + strconv.FormatInt(f.now.Add(-ago).UnixNano(), 10), Camera: camera, Label: label, StartTime: epoch(f.now.Add(-ago))}
}

func TestOnlyAnAdminConnectsFrigateAndOnlyAtAListedAddress(t *testing.T) {
	f, ctx := newFx(t)
	_, srv := newFrigate(t, false)
	in := FrigateInput{Address: srv.URL + "/some/page?x=1", Username: "alerts", Password: "frigate-pass"}
	if _, err := f.c.SetFrigate(ctx, f.jules, in); !errors.Is(err, ErrHostNotListed) {
		t.Fatalf("off until the server admin lists an address: %v", err)
	}
	list(f, "127.0.0.1")
	if _, err := f.c.SetFrigate(ctx, f.robin, in); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("an adult who is not an admin cannot: %v", err)
	}
	if _, err := f.c.Frigate(ctx, f.robin); !errors.Is(err, ErrNotAllowed) {
		t.Fatal("only an admin sees how Frigate stands")
	}
	bad := in
	bad.Password = "wrong"
	if _, err := f.c.SetFrigate(ctx, f.jules, bad); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("a login Frigate refuses is refused generically: %v", err)
	}
	if _, err := f.c.SetFrigate(ctx, f.jules, FrigateInput{Address: srv.URL, Username: "alerts"}); !errors.Is(err, ErrBad) {
		t.Fatalf("a username without a password: %v", err)
	}
	info, err := f.c.SetFrigate(ctx, f.jules, in)
	if err != nil || !info.Connected || info.Host != "127.0.0.1" || info.Status != StatusOK {
		t.Fatalf("%+v %v", info, err)
	}
	var addr string
	var sealed []byte
	f.db.QueryRow(`SELECT address, sealed_login FROM camera_frigate WHERE group_id = ?`, f.group).Scan(&addr, &sealed)
	if strings.Contains(addr, "/some") || strings.Contains(addr, "?") || strings.Contains(string(sealed), "frigate-pass") || len(sealed) == 0 {
		t.Fatalf("only the base address is kept and the login is sealed: %q", addr)
	}
	if err := f.c.RemoveFrigate(ctx, f.jules); err != nil {
		t.Fatal(err)
	}
	if info, _ := f.c.Frigate(ctx, f.jules); info.Connected {
		t.Fatal("removed")
	}
}

func TestAnEventAlertsOnlyThoseWhoMaySeeTheCameraAndWantIt(t *testing.T) {
	f, ctx, fr, r, id := alertsFx(t, false)
	*f.now = f.now.Add(time.Minute)
	fr.add(ev(f, "front", "person", 5*time.Second))
	fr.add(ev(f, "garage", "person", 5*time.Second)) // not matched to a camera
	if err := f.c.PollAll(ctx); err != nil {
		t.Fatal(err)
	}
	got := r.take()
	if len(got) != 1 || got[0] != (sent{"acc_robin", id}) {
		t.Fatalf("only Robin, who holds the grant, is told: %+v", got)
	}
	// A repeat within the window is one alert.
	*f.now = f.now.Add(time.Minute)
	fr.add(ev(f, "front", "person", time.Second))
	f.c.PollAll(ctx)
	if got := r.take(); len(got) != 0 {
		t.Fatalf("repeated events are one alert: %+v", got)
	}
	// Past the window it alerts again.
	*f.now = f.now.Add(6 * time.Minute)
	fr.add(ev(f, "front", "person", time.Second))
	f.c.PollAll(ctx)
	if got := r.take(); len(got) != 1 {
		t.Fatalf("a new alert after the window: %+v", got)
	}
	// A kind of object Robin did not pick does not alert; choosing it does; turning alerts off stops all.
	*f.now = f.now.Add(6 * time.Minute)
	fr.add(ev(f, "front", "car", time.Second))
	f.c.PollAll(ctx)
	if got := r.take(); len(got) != 0 {
		t.Fatalf("cars are not picked: %+v", got)
	}
	if _, err := f.c.SetAlertPrefs(ctx, f.robin, AlertPrefs{Enabled: true, Labels: []string{"car", "person"}}); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(6 * time.Minute)
	fr.add(ev(f, "front", "car", time.Second))
	f.c.PollAll(ctx)
	if got := r.take(); len(got) != 1 {
		t.Fatalf("cars now alert: %+v", got)
	}
	if _, err := f.c.SetAlertPrefs(ctx, f.robin, AlertPrefs{Enabled: false, Labels: []string{"person"}}); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(6 * time.Minute)
	fr.add(ev(f, "front", "person", time.Second))
	f.c.PollAll(ctx)
	if got := r.take(); len(got) != 0 {
		t.Fatalf("alerts off: %+v", got)
	}
	// Taking the viewing grant back stops alerts too.
	f.c.SetAlertPrefs(ctx, f.robin, AlertPrefs{Enabled: true, Labels: []string{"person"}})
	if err := f.c.Revoke(ctx, f.jules, id, f.robinMem); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(6 * time.Minute)
	fr.add(ev(f, "front", "person", time.Second))
	f.c.PollAll(ctx)
	if got := r.take(); len(got) != 0 {
		t.Fatalf("no grant, no alert: %+v", got)
	}
}

func TestOldEventsNeverAlertAndARestartRepeatsNothing(t *testing.T) {
	f, ctx, fr, r, _ := alertsFx(t, true) // a Frigate that ignores "after" and returns everything it has
	*f.now = f.now.Add(time.Hour)
	fr.add(ev(f, "front", "person", 40*time.Minute)) // old: from before Frigate was connected
	f.c.PollAll(ctx)
	if got := r.take(); len(got) != 0 {
		t.Fatalf("an old event never alerts: %+v", got)
	}
	fr.add(ev(f, "front", "person", 2*time.Second))
	f.c.PollAll(ctx)
	if got := r.take(); len(got) != 1 {
		t.Fatalf("a fresh one does: %+v", got)
	}
	// A restart: a new service on the same database, and Frigate still returns the same events.
	again := &Service{DB: f.db, Seal: f.c.Seal, Allow: f.c.Allow, Now: f.c.Now, Fetch: f.c.Fetch, Notify: r}
	*f.now = f.now.Add(10 * time.Minute)
	if err := again.PollAll(ctx); err != nil {
		t.Fatal(err)
	}
	if got := r.take(); len(got) != 0 {
		t.Fatalf("a restart repeats nothing: %+v", got)
	}
}

func TestWhenFrigateIsUnreachableTheServerBacksOffAndRecovers(t *testing.T) {
	f, ctx, fr, r, _ := alertsFx(t, false)
	fr.mu.Lock()
	fr.down = true
	base := fr.asked
	fr.mu.Unlock()
	f.c.PollAll(ctx)
	info, _ := f.c.Frigate(ctx, f.jules)
	if info.Status != StatusOffline {
		t.Fatalf("the admin is shown it is offline: %+v", info)
	}
	asked := func() int { fr.mu.Lock(); defer fr.mu.Unlock(); return fr.asked }
	after1 := asked()
	f.c.PollAll(ctx) // straight away: backing off, so it does not ask
	if asked() != after1 {
		t.Fatal("it waits after a failure")
	}
	*f.now = f.now.Add(backoff(1) + time.Second)
	f.c.PollAll(ctx)
	if asked() <= after1 || after1 <= base {
		t.Fatal("it tries again after the wait")
	}
	var fails int
	f.db.QueryRow(`SELECT fail_count FROM camera_frigate WHERE group_id = ?`, f.group).Scan(&fails)
	if fails != 2 || backoff(2) <= backoff(1) || backoff(50) != MaxBackoff {
		t.Fatalf("waits grow to a limit: %d", fails)
	}
	fr.mu.Lock()
	fr.down = false
	fr.mu.Unlock()
	*f.now = f.now.Add(backoff(2) + time.Second)
	fr.add(ev(f, "front", "person", time.Second))
	f.c.PollAll(ctx)
	if info, _ := f.c.Frigate(ctx, f.jules); info.Status != StatusOK {
		t.Fatalf("recovered: %+v", info)
	}
	if got := r.take(); len(got) != 1 {
		t.Fatalf("and it alerts again: %+v", got)
	}
}

func TestMatchesAndChoicesAreChecked(t *testing.T) {
	f, ctx, _, _, id := alertsFx(t, false)
	if err := f.c.MapCamera(ctx, f.robin, id, "x"); !errors.Is(err, ErrNotAllowed) {
		t.Fatal("only an admin matches cameras")
	}
	if err := f.c.MapCamera(ctx, f.jules, id, "bad name; drop"); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	if err := f.c.MapCamera(ctx, f.jules, "cam_nope", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if info, _ := f.c.Frigate(ctx, f.jules); len(info.Mappings) != 1 || info.Mappings[0].FrigateName != "front" {
		t.Fatalf("%+v", info)
	}
	if err := f.c.MapCamera(ctx, f.jules, id, ""); err != nil {
		t.Fatal(err)
	}
	if info, _ := f.c.Frigate(ctx, f.jules); len(info.Mappings) != 0 {
		t.Fatal("cleared")
	}
	if _, err := f.c.SetAlertPrefs(ctx, f.robin, AlertPrefs{Enabled: true, Labels: []string{"Bad Label!"}}); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	p, _ := f.c.AlertPrefs(ctx, f.casey)
	if !p.Enabled || len(p.Labels) != 1 || p.Labels[0] != "person" {
		t.Fatalf("until a person chooses, people alert: %+v", p)
	}
}
