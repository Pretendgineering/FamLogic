package cameras

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

func screen(f *fx, id string) {
	f.db.Exec(`INSERT INTO displays (id, group_id, name, viewer, created_by, created_at) VALUES (?, ?, ?, '{}', 'x', 'x')`, id, f.group, id)
}

// The spec's acceptance example: the front door feed is approved on the kitchen screen but not on the living room one.
func TestAScreenShowsACameraOnlyWhenThatScreenWasGrantedIt(t *testing.T) {
	f, ctx := newFx(t)
	var got string
	cam := door(t, &got)
	list(f, "127.0.0.1")
	screen(f, "kitchen")
	screen(f, "living")
	c, _ := f.c.Add(ctx, f.jules, Input{Name: "Front door", SnapshotURL: cam.URL, Username: "viewer", Password: "s3cret-pass"})
	// A person's own grant does nothing for a screen.
	f.c.Grant(ctx, f.jules, c.ID, f.julesMem)
	if _, err := f.c.ScreenSnapshot(ctx, f.group, "kitchen", c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a screen showed a camera nobody granted it: %v", err)
	}
	if err := f.c.GrantDisplay(ctx, f.robin, c.ID, "kitchen"); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("only an admin grants a screen: %v", err)
	}
	if err := f.c.GrantDisplay(ctx, f.jules, c.ID, "no_such_screen"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if err := f.c.GrantDisplay(ctx, f.jules, "cam_nope", "kitchen"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if err := f.c.GrantDisplay(ctx, f.jules, c.ID, "kitchen"); err != nil {
		t.Fatal(err)
	}
	if l, _ := f.c.DisplayGrants(ctx, f.jules, c.ID); len(l) != 1 || l[0] != "kitchen" {
		t.Fatalf("%v", l)
	}
	if _, err := f.c.DisplayGrants(ctx, f.robin, c.ID); !errors.Is(err, ErrNotAllowed) {
		t.Fatal("only an admin sees which screens may show a camera")
	}
	snap, err := f.c.ScreenSnapshot(ctx, f.group, "kitchen", c.ID)
	if err != nil || !bytes.Equal(snap.Data, jpeg) {
		t.Fatalf("%v", err)
	}
	if l, _ := f.c.ScreenCameras(ctx, f.group, "kitchen"); len(l) != 1 || l[0].Name != "Front door" {
		t.Fatalf("%+v", l)
	}
	if l, _ := f.c.ScreenCameras(ctx, f.group, "living"); len(l) != 0 {
		t.Fatalf("the living room screen was offered a camera: %+v", l)
	}
	*f.now = f.now.Add(2 * time.Second)
	if _, err := f.c.ScreenSnapshot(ctx, f.group, "living", c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the living room screen got a picture: %v", err)
	}
	// Another group's screen id means nothing here.
	if _, err := f.c.ScreenSnapshot(ctx, "grp_other", "kitchen", c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	// Taking the grant back stops the next picture at once.
	if err := f.c.RevokeDisplay(ctx, f.jules, c.ID, "kitchen"); err != nil {
		t.Fatal(err)
	}
	*f.now = f.now.Add(2 * time.Second)
	if _, err := f.c.ScreenSnapshot(ctx, f.group, "kitchen", c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a revoked screen still showed a picture: %v", err)
	}
	// A retired screen shows nothing, and removing a camera removes its screen grants.
	f.c.GrantDisplay(ctx, f.jules, c.ID, "kitchen")
	f.db.Exec(`UPDATE displays SET retired_at = 'x' WHERE id = 'kitchen'`)
	*f.now = f.now.Add(2 * time.Second)
	if _, err := f.c.ScreenSnapshot(ctx, f.group, "kitchen", c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a retired screen showed a picture: %v", err)
	}
	f.db.Exec(`UPDATE displays SET retired_at = NULL WHERE id = 'kitchen'`)
	f.c.Delete(ctx, f.jules, c.ID)
	var n int
	f.db.QueryRow(`SELECT COUNT(*) FROM camera_display_grants`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d screen grants outlived the camera", n)
	}
}
