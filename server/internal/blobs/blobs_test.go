package blobs

import (
	"bytes"
	"context"
	"errors"
	"image"
	pngenc "image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type fx struct {
	s                       *Service
	rs                      *records.Service
	now                     *time.Time
	dir                     string
	jules, robin, casey, mo records.Actor
	other                   records.Actor // an adult of a second group, Lake
	shared, private         string        // two records of Jules's
}

// A tiny valid PNG header is enough for the type check to call it a PNG.
var png = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0x42}, 3000)...)

func newFx(t *testing.T) (*fx, context.Context) {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "f.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(context.Background(), db, master, nil, clock)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"acc_jules", "acc_robin", "acc_casey", "acc_mo", "acc_sam"} {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	cat, _ := policy.Load()
	g, p := groups.NewService(db, clock), policy.NewService(db, cat, clock)
	ctx := context.Background()
	f := &fx{now: &now, dir: filepath.Join(dir, "blobs")}
	cedar, err := g.Create(ctx, "acc_jules", "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	lake, err := g.Create(ctx, "acc_sam", "Lake", "Sam")
	if err != nil {
		t.Fatal(err)
	}
	if err := kr.EnsureGroup(ctx, lake.GroupID); err != nil {
		t.Fatal(err)
	}
	for _, who := range []struct{ acc, name, preset string }{{"acc_robin", "Robin", "adult"}, {"acc_casey", "Casey", "younger_child"}, {"acc_mo", "Mo", "teenager"}} {
		inv, _ := g.Invite(ctx, "acc_jules", cedar.GroupID)
		m, err := g.Accept(ctx, who.acc, inv.Token, who.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.SetPreset(ctx, "acc_jules", cedar.GroupID, m.MembershipID, who.preset); err != nil {
			t.Fatal(err)
		}
	}
	act := func(acc, grp string) records.Actor { return records.Actor{AccountID: acc, GroupID: grp} }
	f.jules, f.robin, f.casey, f.mo, f.other = act("acc_jules", cedar.GroupID), act("acc_robin", cedar.GroupID), act("acc_casey", cedar.GroupID), act("acc_mo", cedar.GroupID), act("acc_sam", lake.GroupID)
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := p.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	f.rs = &records.Service{DB: db, Seal: kr, Now: clock, Allow: allow}
	f.s = &Service{DB: db, Dir: f.dir, Seal: kr, Records: f.rs, Now: clock}
	// Jules has a shared record (everyone in Cedar) and a private one.
	sh, err := f.rs.Create(ctx, f.jules, records.CreateInput{Family: "tasks", Schema: 1, Class: records.ClassShared, Audience: policy.Audience{Kind: policy.AudienceEveryone}, Payload: map[string]any{"title": "Shared"}, ChangeID: "c1"})
	if err != nil {
		t.Fatal(err)
	}
	pr, err := f.rs.Create(ctx, f.jules, records.CreateInput{Family: "tasks", Schema: 1, Class: records.ClassPrivate, Payload: map[string]any{"title": "Mine"}, ChangeID: "c2"})
	if err != nil {
		t.Fatal(err)
	}
	f.shared, f.private = sh.Record.ID, pr.Record.ID
	return f, ctx
}

func read(t *testing.T, rc io.ReadCloser) []byte {
	t.Helper()
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("reading: %v", err)
	}
	return b
}

func TestStoredSealedAndReadBack(t *testing.T) {
	f, ctx := newFx(t)
	b, err := f.s.Put(ctx, f.jules, "profile_photo", "../../etc/Sam's photo.png", bytes.NewReader(png))
	if err != nil {
		t.Fatal(err)
	}
	if b.ContentType != "image/png" || b.Size != int64(len(png)) || b.State != "pending" || b.Name != "Sam's photo.png" {
		t.Fatalf("blob: %+v", b)
	}
	// On disk it is not the plain bytes, and not under any name the client chose.
	raw, err := os.ReadFile(f.s.path(b.ID))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, png[:200]) {
		t.Fatal("the file is stored in the clear")
	}
	got, rc, err := f.s.Open(ctx, f.jules, b.ID)
	if err != nil || !bytes.Equal(read(t, rc), png) || got.SHA256 != b.SHA256 {
		t.Fatalf("read back: %v", err)
	}
}

func TestOnlyAcceptedKindsDecidedFromTheBytes(t *testing.T) {
	f, ctx := newFx(t)
	for name, body := range map[string][]byte{
		"html":      []byte("<!doctype html><script>alert(1)</script>"),
		"svg":       []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"exe":       append([]byte("MZ"), bytes.Repeat([]byte{0}, 100)...),
		"binary":    {0x00, 0x01, 0x02, 0x03, 0x04},
		"png-named": []byte("<html>not a png</html>"),
	} {
		if _, err := f.s.Put(ctx, f.jules, "document", name+".png", bytes.NewReader(body)); !errors.Is(err, ErrType) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.s.Put(ctx, f.jules, "document", "x", bytes.NewReader(nil)); !errors.Is(err, ErrBad) {
		t.Errorf("empty: %v", err)
	}
	if _, err := f.s.Put(ctx, f.jules, "Bad Purpose", "x", bytes.NewReader(png)); !errors.Is(err, ErrBad) {
		t.Errorf("purpose: %v", err)
	}
	for kind, body := range map[string][]byte{"text/plain": []byte("Oven manual notes\nline two\n"), "application/pdf": []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n")} {
		b, err := f.s.Put(ctx, f.jules, "document", "x", bytes.NewReader(body))
		if err != nil || b.ContentType != kind {
			t.Errorf("%s: %+v %v", kind, b, err)
		}
	}
	if !Inline("image/png") || Inline("text/plain") {
		t.Fatal("inline rules")
	}
}

func TestTooLargeLeavesNothingBehind(t *testing.T) {
	f, ctx := newFx(t)
	f.s.MaxBytes = 4096
	if _, err := f.s.Put(ctx, f.jules, "document", "big.png", bytes.NewReader(append(append([]byte{}, png...), png...))); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("too large: %v", err)
	}
	var n int
	filepath.WalkDir(f.dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	if n != 0 {
		t.Fatalf("%d files left behind", n)
	}
	if _, err := f.s.Put(ctx, f.jules, "document", "ok.png", bytes.NewReader(png[:3000])); err != nil {
		t.Fatal(err)
	}
}

func TestPendingIsPrivateToTheUploaderAndCapped(t *testing.T) {
	f, ctx := newFx(t)
	b, _ := f.s.Put(ctx, f.jules, "document", "a.png", bytes.NewReader(png))
	for _, who := range []records.Actor{f.robin, f.other} {
		if _, _, err := f.s.Open(ctx, who, b.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%v could open a pending upload: %v", who, err)
		}
	}
	// Jules naming Lake's group does not help either.
	if _, _, err := f.s.Open(ctx, records.Actor{AccountID: "acc_jules", GroupID: f.other.GroupID}, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("wrong group: %v", err)
	}
	if _, _, err := f.s.Open(ctx, f.jules, "../../etc/passwd"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("path id: %v", err)
	}
	for i := 1; i < MaxPending; i++ {
		if _, err := f.s.Put(ctx, f.jules, "document", "a.png", bytes.NewReader(png)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.s.Put(ctx, f.jules, "document", "a.png", bytes.NewReader(png)); !errors.Is(err, ErrTooManyOpen) {
		t.Fatalf("cap: %v", err)
	}
	// Someone else's uploads do not count against Jules, and Robin can still upload.
	if _, err := f.s.Put(ctx, f.robin, "document", "a.png", bytes.NewReader(png)); err != nil {
		t.Fatal(err)
	}
}

func TestAttachedFileIsReadableByWhoReadsTheRecord(t *testing.T) {
	f, ctx := newFx(t)
	up := func(a records.Actor) Blob {
		b, err := f.s.Put(ctx, a, "document", "a.png", bytes.NewReader(png))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// On a shared record, everyone in the group reads it, nobody outside.
	b := up(f.jules)
	if err := f.s.Attach(ctx, f.jules, b.ID, f.shared); err != nil {
		t.Fatal(err)
	}
	for _, who := range []records.Actor{f.jules, f.robin, f.casey, f.mo} {
		if _, rc, err := f.s.Open(ctx, who, b.ID); err != nil {
			t.Fatalf("%v: %v", who, err)
		} else {
			rc.Close()
		}
	}
	if _, _, err := f.s.Open(ctx, f.other, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another group's member: %v", err)
	}
	// On a private record, only its owner: not an adult, not even with the id.
	p := up(f.jules)
	if err := f.s.Attach(ctx, f.jules, p.ID, f.private); err != nil {
		t.Fatal(err)
	}
	if _, rc, err := f.s.Open(ctx, f.jules, p.ID); err != nil {
		t.Fatal(err)
	} else {
		rc.Close()
	}
	for _, who := range []records.Actor{f.robin, f.casey, f.mo} {
		if _, _, err := f.s.Open(ctx, who, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%v read a private record's file: %v", who, err)
		}
		if _, err := f.s.Info(ctx, who, p.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%v saw its details: %v", who, err)
		}
	}
	// Attaching is only for the uploader, only once, and only to a record they can read.
	r := up(f.robin)
	if err := f.s.Attach(ctx, f.jules, r.ID, f.shared); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Jules attached Robin's upload: %v", err)
	}
	if err := f.s.Attach(ctx, f.robin, r.ID, f.private); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Robin attached to a record they cannot read: %v", err)
	}
	if err := f.s.Attach(ctx, f.robin, r.ID, f.shared); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Attach(ctx, f.robin, r.ID, f.shared); !errors.Is(err, ErrNotPending) {
		t.Fatalf("twice: %v", err)
	}
	// Once attached, the uploader cannot quietly delete it: forgetting is for pending uploads.
	if err := f.s.Forget(ctx, f.robin, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("forget attached: %v", err)
	}
}

func TestForgettingClearsTheKeyAndTheBytes(t *testing.T) {
	f, ctx := newFx(t)
	b, _ := f.s.Put(ctx, f.jules, "document", "a.png", bytes.NewReader(png))
	copyOfBytes, _ := os.ReadFile(f.s.path(b.ID))
	if err := f.s.Forget(ctx, f.robin, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else forgot it: %v", err)
	}
	if err := f.s.Forget(ctx, f.jules, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f.s.path(b.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the file is still there")
	}
	var wrapped []byte
	f.s.DB.QueryRow(`SELECT wrapped_key FROM blobs WHERE id = ?`, b.ID).Scan(&wrapped)
	if wrapped != nil {
		t.Fatal("the key survived")
	}
	// Even with the old bytes put back, the file cannot be opened.
	os.MkdirAll(filepath.Dir(f.s.path(b.ID)), 0o700)
	os.WriteFile(f.s.path(b.ID), copyOfBytes, 0o600)
	if _, _, err := f.s.Open(ctx, f.jules, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("opened after forgetting: %v", err)
	}
	// A record's files go with it.
	a, _ := f.s.Put(ctx, f.jules, "document", "a.png", bytes.NewReader(png))
	f.s.Attach(ctx, f.jules, a.ID, f.shared)
	if err := f.s.ForgetRecord(ctx, f.jules.GroupID, f.shared); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.s.Open(ctx, f.jules, a.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("record's file survived: %v", err)
	}
}

func TestDamageShowsAsAnErrorNotWrongBytes(t *testing.T) {
	f, ctx := newFx(t)
	b, _ := f.s.Put(ctx, f.jules, "document", "a.png", bytes.NewReader(png))
	raw, _ := os.ReadFile(f.s.path(b.ID))
	raw[len(raw)/2] ^= 0xff
	os.WriteFile(f.s.path(b.ID), raw, 0o600)
	_, rc, err := f.s.Open(ctx, f.jules, b.ID)
	if err == nil {
		defer rc.Close()
		if _, err = io.ReadAll(rc); err == nil {
			t.Fatal("damaged bytes read without an error")
		}
	}
}

func TestSweepRemovesWhatNobodyCanReach(t *testing.T) {
	f, ctx := newFx(t)
	stale, _ := f.s.Put(ctx, f.jules, "document", "stale.png", bytes.NewReader(png))
	kept, _ := f.s.Put(ctx, f.jules, "document", "kept.png", bytes.NewReader(png))
	f.s.Attach(ctx, f.jules, kept.ID, f.shared)
	// A file with no row, and a leftover of an interrupted upload.
	orphan := filepath.Join(f.dir, "zz", "blob_01ABCDEFGHJKMNPQRSTVWXYZab")
	os.MkdirAll(filepath.Dir(orphan), 0o700)
	os.WriteFile(orphan, []byte("x"), 0o600)
	os.MkdirAll(filepath.Join(f.dir, tmpDir), 0o700)
	leftover := filepath.Join(f.dir, tmpDir, "up-1")
	os.WriteFile(leftover, []byte("x"), 0o600)
	old := f.now.Add(-2 * time.Hour)
	os.Chtimes(orphan, old, old)
	os.Chtimes(leftover, old, old)
	// Within a day nothing pending goes; the orphans are older than an hour.
	if n, err := f.s.Sweep(ctx); err != nil || n != 2 {
		t.Fatalf("first sweep: %d %v", n, err)
	}
	if _, err := os.Stat(f.s.path(stale.ID)); err != nil {
		t.Fatal("a fresh upload was swept")
	}
	*f.now = f.now.Add(25 * time.Hour)
	if n, err := f.s.Sweep(ctx); err != nil || n != 1 {
		t.Fatalf("second sweep: %d %v", n, err)
	}
	if _, err := os.Stat(f.s.path(stale.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the stale upload stayed")
	}
	if _, rc, err := f.s.Open(ctx, f.jules, kept.ID); err != nil {
		t.Fatalf("an attached file was swept: %v", err)
	} else {
		rc.Close()
	}
	// A closed group's files go.
	f.s.DB.Exec(`DELETE FROM blobs WHERE 0`)
	gone, err := f.s.Put(ctx, f.other, "document", "a.png", bytes.NewReader(png))
	if err != nil {
		t.Fatalf("put in Lake: %v", err)
	}
	f.s.DB.Exec(`UPDATE blobs SET group_id = 'grp_closed' WHERE id = ?`, gone.ID)
	if n, err := f.s.Sweep(ctx); err != nil || n != 1 {
		t.Fatalf("closed group sweep: %d %v", n, err)
	}
}

// A record removed for good, by the bin or by the retention purge, takes its
// files with it: the sweep removes any attached file whose record is gone, so
// no module has to remember to do it.
func TestSweepRemovesFilesOfRecordsRemovedForGood(t *testing.T) {
	f, ctx := newFx(t)
	b, err := f.s.Put(ctx, f.jules, "document", "a.png", bytes.NewReader(png))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.Attach(ctx, f.jules, b.ID, f.shared); err != nil {
		t.Fatal(err)
	}
	if n, err := f.s.Sweep(ctx); err != nil || n != 0 {
		t.Fatalf("sweep with the record alive: %d %v", n, err)
	}
	if err := f.rs.Delete(ctx, f.jules, f.shared); err != nil {
		t.Fatal(err)
	}
	if n, _ := f.s.Sweep(ctx); n != 0 {
		t.Fatalf("a record in the bin keeps its file: swept %d", n)
	}
	if err := f.rs.PermanentDelete(ctx, f.jules, f.shared, true); err != nil {
		t.Fatal(err)
	}
	if n, err := f.s.Sweep(ctx); err != nil || n != 1 {
		t.Fatalf("sweep after removal for good: %d %v", n, err)
	}
	if _, _, err := f.s.Open(ctx, f.jules, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("file still readable: %v", err)
	}
}

// Every file must belong to something the daily sweep can tell is alive. A file attached to a record goes when the
// record is removed for good; a file whose owner is not a record is looked after by its own module and must be listed
// in selfManaged, and AttachTo refuses anything else. This fails if a new kind of owner is added without that.
func TestEveryKindOfFileOwnerIsCoveredByTheSweep(t *testing.T) {
	f, ctx := newFx(t)
	for _, purpose := range selfManaged {
		b, err := f.s.Put(ctx, f.jules, purpose, "x.png", bytes.NewReader(realPNG(t)))
		if err != nil {
			t.Fatalf("%s: %v", purpose, err)
		}
		if err := f.s.AttachTo(ctx, f.jules, b.ID, "msg_not_a_record"); err != nil {
			t.Fatalf("%s: %v", purpose, err)
		}
		*f.now = f.now.Add(72 * time.Hour)
		if _, err := f.s.Sweep(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(f.s.path(b.ID)); err != nil {
			t.Fatalf("a %s file with an owner that is not a record was swept: %v", purpose, err)
		}
	}
	// A purpose that is not listed cannot be given to something that is not a record.
	doc, _ := f.s.Put(ctx, f.jules, "document", "d.png", bytes.NewReader(png))
	if err := f.s.AttachTo(ctx, f.jules, doc.ID, "not_a_record"); !errors.Is(err, ErrBad) {
		t.Fatalf("AttachTo accepted a file that the sweep would destroy: %v", err)
	}
	// And Attach refuses an owner that is not a record, so no other path leaves a file the sweep cannot account for.
	if err := f.s.Attach(ctx, f.jules, doc.ID, "not_a_record"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Attach accepted something that is not a record: %v", err)
	}
}

// realPNG is a small picture that decodes, as the metadata cleaning for chat pictures needs.
func realPNG(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := pngenc.Encode(&out, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
