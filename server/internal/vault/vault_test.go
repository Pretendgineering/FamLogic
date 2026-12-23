package vault

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

type fx struct {
	e            *Engine
	ts           *tasks.Service
	rs           *records.Service
	db           *sql.DB
	allow        records.Authorize
	root         string
	group        string
	jules, robin records.Actor
	robinMem     string
	now          *time.Time
}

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
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(context.Background(), db, master, nil, clock)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"acc_jules", "acc_robin"} {
		if _, err := db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
	}
	cat, _ := policy.Load()
	g, p := groups.NewService(db, clock), policy.NewService(db, cat, clock)
	ctx := context.Background()
	cedar, err := g.Create(ctx, "acc_jules", "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	inv, _ := g.Invite(ctx, "acc_jules", cedar.GroupID)
	m, err := g.Accept(ctx, "acc_robin", inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetPreset(ctx, "acc_jules", cedar.GroupID, m.MembershipID, "adult"); err != nil {
		t.Fatal(err)
	}
	allow := func(ctx context.Context, acc, grp, area, action string) (bool, error) {
		d, err := p.Check(ctx, acc, grp, area, action)
		return d.Allowed, err
	}
	rs := &records.Service{DB: db, Seal: kr, Now: clock, Allow: allow}
	ts := &tasks.Service{DB: db, Records: rs, Allow: allow, Now: clock}
	root := filepath.Join(dir, "vault")
	e := &Engine{DB: db, Root: root, Now: clock, Families: []Family{&Tasks{Records: rs, Service: ts, Now: clock}}}
	return &fx{e: e, ts: ts, rs: rs, db: db, allow: allow, root: root, group: cedar.GroupID, robinMem: m.MembershipID, now: &now,
		jules: records.Actor{AccountID: "acc_jules", GroupID: cedar.GroupID}, robin: records.Actor{AccountID: "acc_robin", GroupID: cedar.GroupID}}, ctx
}

var everyone = &policy.Audience{Kind: policy.AudienceEveryone}

func (f *fx) shared(t *testing.T, title string, items ...string) tasks.Task {
	t.Helper()
	k, err := f.ts.Create(context.Background(), f.jules, tasks.CreateInput{Title: title, Items: items, Audience: everyone, ChangeID: "c-" + title})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func (f *fx) sync(t *testing.T) Report {
	t.Helper()
	r, err := f.e.Sync(context.Background(), f.group)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (f *fx) path(parts ...string) string {
	return filepath.Join(append([]string{f.root, "Cedar"}, parts...)...)
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func edit(t *testing.T, p string, fn func(string) string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(fn(read(t, p))), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMirrorsOnlySharedTasks(t *testing.T) {
	f, ctx := newFx(t)
	k := f.shared(t, "Weekly groceries", "Milk", "Eggs")
	// A private task and one shared with chosen people are not mirrored.
	if _, err := f.ts.Create(ctx, f.jules, tasks.CreateInput{Title: "Surprise gift", ChangeID: "p1"}); err != nil {
		t.Fatal(err)
	}
	sel := &policy.Audience{Kind: policy.AudienceSelected, IDs: []string{f.robinMem}}
	if _, err := f.ts.Create(ctx, f.jules, tasks.CreateInput{Title: "Just us", Audience: sel, ChangeID: "p2"}); err != nil {
		t.Fatal(err)
	}
	rep := f.sync(t)
	if rep.Written != 1 {
		t.Fatalf("report %+v", rep)
	}
	text := read(t, f.path("Tasks", "Weekly groceries.md"))
	for _, want := range []string{"famlogic_id: " + k.ID, "visibility: everyone", "# Weekly groceries", "- [ ] Milk <!--", "- [ ] Eggs <!--"} {
		if !strings.Contains(text, want) {
			t.Fatalf("note lacks %q:\n%s", want, text)
		}
	}
	if entries, _ := os.ReadDir(f.path("Tasks")); len(entries) != 1 {
		t.Fatalf("mirrored %d notes", len(entries))
	}
	// A second pass changes nothing.
	if rep := f.sync(t); rep != (Report{}) {
		t.Fatalf("idle pass did %+v", rep)
	}
}

// 02L acceptance: adding a line to a shared checklist in Obsidian updates the list.
func TestExternalLineIsApplied(t *testing.T) {
	f, ctx := newFx(t)
	k := f.shared(t, "Weekly groceries", "Milk")
	f.sync(t)
	p := f.path("Tasks", "Weekly groceries.md")
	add := func(s string) string { return strings.TrimRight(s, "\n") + "\n- [ ] Oranges\n" }

	// With no vault editor set, the edit is kept for review and the note restored.
	edit(t, p, add)
	if rep := f.sync(t); rep.Flagged != 1 || rep.Applied != 0 {
		t.Fatalf("no editor: %+v", rep)
	}
	got, _ := f.ts.Get(ctx, f.jules, k.ID)
	if len(got.Items) != 1 || strings.Contains(read(t, p), "Oranges") {
		t.Fatalf("an edit with no editor changed things: %+v", got.Items)
	}
	rv, _ := f.e.Reviews(ctx, f.group)
	if len(rv) != 1 || !strings.Contains(read(t, f.e.abs(rv[0].CopyPath)), "Oranges") || !strings.Contains(rv[0].Reason, "No vault editor") {
		t.Fatalf("review: %+v", rv)
	}

	// With an editor, the same edit is applied as that person.
	if err := f.e.SetEditor(ctx, f.group, "acc_robin"); err != nil {
		t.Fatal(err)
	}
	edit(t, p, add)
	if rep := f.sync(t); rep.Applied != 1 || rep.Flagged != 0 {
		t.Fatalf("with editor: %+v", rep)
	}
	got, _ = f.ts.Get(ctx, f.jules, k.ID)
	if len(got.Items) != 2 || got.Items[1].Text != "Oranges" || got.Revision != 2 {
		t.Fatalf("task after edit: %+v", got)
	}
	if !strings.Contains(read(t, p), "- [ ] Oranges <!--"+got.Items[1].ID+"-->") {
		t.Fatalf("note was not rewritten with the new id:\n%s", read(t, p))
	}
	// Replaying the same edit never adds it twice.
	if rep := f.sync(t); rep != (Report{}) {
		t.Fatalf("settled pass did %+v", rep)
	}
	if err := f.e.SetEditor(ctx, f.group, "acc_nobody"); err == nil {
		t.Fatal("an account outside the group became the editor")
	}
}

// DATA-01: a forged owner or status line, and a progress tick, change nothing.
func TestForgedFieldsAreIgnored(t *testing.T) {
	f, ctx := newFx(t)
	k := f.shared(t, "Pack bags", "Towels")
	f.sync(t)
	if err := f.e.SetEditor(ctx, f.group, "acc_robin"); err != nil {
		t.Fatal(err)
	}
	p := f.path("Tasks", "Pack bags.md")
	edit(t, p, func(s string) string {
		s = strings.Replace(s, "owner_id: "+k.Owner, "owner_id: "+f.robinMem, 1)
		s = strings.Replace(s, "status: open", "status: done", 1)
		s = strings.Replace(s, "- [ ] Towels", "- [x] Towels", 1)
		return strings.Replace(s, "priority: normal", "priority: high", 1)
	})
	rep := f.sync(t)
	if rep.Applied != 1 {
		t.Fatalf("%+v", rep)
	}
	got, _ := f.ts.Get(ctx, f.jules, k.ID)
	if got.Owner != k.Owner || got.Status != "open" || got.Items[0].Done || got.Priority != "high" {
		t.Fatalf("forged fields took effect, or the allowed change was lost: %+v", got)
	}
	rv, _ := f.e.Reviews(ctx, f.group)
	if len(rv) != 1 || !strings.Contains(rv[0].Reason, "owner_id") || !strings.Contains(rv[0].Reason, "status") || !strings.Contains(rv[0].Reason, "progress ticks") {
		t.Fatalf("review: %+v", rv)
	}
	if !strings.Contains(read(t, p), "owner_id: "+k.Owner) {
		t.Fatalf("the note kept the forged owner:\n%s", read(t, p))
	}
}

func TestMalformedNoteKeepsLastValidState(t *testing.T) {
	f, ctx := newFx(t)
	k := f.shared(t, "Plan trip", "Passports")
	f.sync(t)
	if err := f.e.SetEditor(ctx, f.group, "acc_robin"); err != nil {
		t.Fatal(err)
	}
	p := f.path("Tasks", "Plan trip.md")
	before := read(t, p)
	for _, bad := range []func(string) string{
		func(s string) string { return strings.Replace(s, "---\n", "", 1) },                                // no opening line
		func(s string) string { return strings.Replace(s, "famlogic_id: "+k.ID, "famlogic_id: other", 1) }, // another id
		func(s string) string { return strings.Replace(s, "# Plan trip", "no title here", 1) },
		func(s string) string { return strings.Replace(s, "priority: normal", "priority: ???", 1) },
	} {
		edit(t, p, bad)
		if rep := f.sync(t); rep.Flagged != 1 || rep.Applied != 0 {
			t.Fatalf("bad edit: %+v", rep)
		}
		if read(t, p) != before {
			t.Fatalf("the last valid note was not restored:\n%s", read(t, p))
		}
	}
	got, _ := f.ts.Get(ctx, f.jules, k.ID)
	if got.Revision != 1 || got.Title != "Plan trip" {
		t.Fatalf("task changed: %+v", got)
	}
	if rv, _ := f.e.Reviews(ctx, f.group); len(rv) != 4 {
		t.Fatalf("%d review items", len(rv))
	}
}

// A stale note merges with a newer change to another field, and a clash on the
// same field keeps both versions for review (02M).
func TestStaleNoteMergesOrKeepsBoth(t *testing.T) {
	f, ctx := newFx(t)
	k := f.shared(t, "Book dentist")
	f.sync(t)
	if err := f.e.SetEditor(ctx, f.group, "acc_robin"); err != nil {
		t.Fatal(err)
	}
	p := f.path("Tasks", "Book dentist.md")
	// The app changes the title while the note is edited for the due date.
	newTitle := "Book the dentist"
	if _, err := f.ts.Edit(ctx, f.jules, k.ID, 1, tasks.EditInput{Title: &newTitle}, "app1"); err != nil {
		t.Fatal(err)
	}
	edit(t, p, func(s string) string { return strings.Replace(s, "due: null", "due: 2026-12-30T09:00:00Z", 1) })
	if rep := f.sync(t); rep.Applied != 1 {
		rv, _ := f.e.Reviews(ctx, f.group)
		t.Fatalf("%+v %+v", rep, rv)
	}
	got, _ := f.ts.Get(ctx, f.jules, k.ID)
	if got.Title != newTitle || got.Due != "2026-12-30T09:00:00Z" {
		t.Fatalf("merge: %+v", got)
	}
	// Now both change the due date from the same starting point.
	due := "2027-01-05T09:00:00Z"
	if _, err := f.ts.Edit(ctx, f.jules, k.ID, got.Revision, tasks.EditInput{Due: &due}, "app2"); err != nil {
		t.Fatal(err)
	}
	// The note on disk is at the older revision; edit its due date.
	p = f.path("Tasks", "Book the dentist.md")
	edit(t, p, func(s string) string {
		return strings.Replace(s, "due: 2026-12-30T09:00:00Z", "due: 2027-02-01T09:00:00Z", 1)
	})
	f.sync(t)
	cs, err := f.rs.Conflicts(ctx, f.jules, k.ID)
	if err != nil || len(cs) == 0 {
		t.Fatalf("a clash on one field was not kept for review: %v %v", cs, err)
	}
}

func TestRenameSameTitleAndRemoval(t *testing.T) {
	f, ctx := newFx(t)
	a := f.shared(t, "Laundry")
	f.sync(t)
	b, err := f.ts.Create(ctx, f.jules, tasks.CreateInput{Title: "Laundry", Audience: everyone, ChangeID: "dup"})
	if err != nil {
		t.Fatal(err)
	}
	f.sync(t)
	entries, _ := os.ReadDir(f.path("Tasks"))
	if len(entries) != 2 {
		t.Fatalf("two notes with one title: %d files", len(entries))
	}
	if _, err := os.Stat(f.path("Tasks", "Laundry.md")); err != nil || !strings.Contains(read(t, f.path("Tasks", "Laundry.md")), a.ID) {
		t.Fatal("the first note lost its plain name")
	}
	// Renaming in the app moves the file; the id inside is what ties it to the record.
	nt := "Wash the sheets"
	if _, err := f.ts.Edit(ctx, f.jules, a.ID, 1, tasks.EditInput{Title: &nt}, "r1"); err != nil {
		t.Fatal(err)
	}
	if rep := f.sync(t); rep.Moved != 1 {
		t.Fatalf("%+v", rep)
	}
	if _, err := os.Stat(f.path("Tasks", "Laundry.md")); err == nil && strings.Contains(read(t, f.path("Tasks", "Laundry.md")), a.ID) {
		t.Fatal("the old file stayed")
	}
	if !strings.Contains(read(t, f.path("Tasks", "Wash the sheets.md")), a.ID) {
		t.Fatal("the renamed note is missing")
	}
	// A note a person added their own line to keeps it when the app rewrites the note.
	edit(t, f.path("Tasks", "Wash the sheets.md"), func(s string) string { return strings.Replace(s, "kind:", "mood: calm\nkind:", 1) })
	f.sync(t) // flagged or applied; the note is rewritten either way
	// Deleting in the app removes the note; unsaved edits are kept for review.
	edit(t, f.path("Tasks", "Laundry ("+suffix(b.ID)+").md"), func(s string) string { return s + "\nextra thoughts\n" })
	if err := f.ts.Delete(ctx, f.jules, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.ts.Delete(ctx, f.jules, a.ID); err != nil {
		t.Fatal(err)
	}
	rep := f.sync(t)
	if rep.Removed != 2 {
		t.Fatalf("%+v", rep)
	}
	left, _ := os.ReadDir(f.path("Tasks"))
	if len(left) != 0 {
		t.Fatalf("notes left behind: %v", left)
	}
	if rv, _ := f.e.Reviews(ctx, f.group); len(rv) == 0 || !strings.Contains(rv[len(rv)-1].Reason, "unsaved edits") {
		t.Fatalf("the edited note was dropped without a copy: %+v", rv)
	}
}

func TestUnknownMetadataSurvivesAndNamesStayInside(t *testing.T) {
	f, ctx := newFx(t)
	k := f.shared(t, "../../etc/passwd")
	f.sync(t)
	var found string
	filepath.Walk(f.root, func(p string, i os.FileInfo, _ error) error {
		if strings.HasSuffix(p, ".md") {
			found = p
		}
		return nil
	})
	if found == "" || !within(f.root, found) || filepath.Dir(found) != f.path("Tasks") {
		t.Fatalf("note path %q", found)
	}
	edit(t, found, func(s string) string { return strings.Replace(s, "kind:", "mood: calm\nkind:", 1) })
	if err := f.e.SetEditor(ctx, f.group, "acc_robin"); err != nil {
		t.Fatal(err)
	}
	f.sync(t)
	pri := "high"
	if _, err := f.ts.Edit(ctx, f.jules, k.ID, 1, tasks.EditInput{Priority: &pri}, "u1"); err != nil {
		t.Fatal(err)
	}
	f.sync(t)
	if !strings.Contains(read(t, found), "mood: calm") || !strings.Contains(read(t, found), "priority: high") {
		t.Fatalf("unknown metadata was lost or the change missed:\n%s", read(t, found))
	}
}

func TestFrontMatterRoundTrip(t *testing.T) {
	m := Meta{{"a", "plain"}, {"b", "needs: quotes, and # more"}, {"c", nil}, {"d", true}, {"e", 7}, {"f", []string{"x", "y, z", ""}}, {"g", "123"}, {"h", "null"}}
	got, body, err := Split(m.Render() + "\n# T\n")
	if err != nil || body != "# T\n" || len(got) != len(m) {
		t.Fatalf("%v %q %v", got, body, err)
	}
	for i, kv := range m {
		if !same(got[i].Value, kv.Value) {
			t.Fatalf("%s: %#v != %#v", kv.Key, got[i].Value, kv.Value)
		}
	}
	for _, bad := range []string{"no fence", "---\nbroken line\n---\n", "---\na: 1\na: 2\n---\n", "---\na: [x\n---\n", "---\na: \"x\n---\n", "---\na: 1\n"} {
		if _, _, err := Split(bad); err == nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
}

// The runner takes an edit in without anyone calling Sync, from the watcher.
func TestRunnerTakesInEdits(t *testing.T) {
	f, ctx := newFx(t)
	k := f.shared(t, "Weekly groceries", "Milk")
	if err := f.e.SetEditor(ctx, f.group, "acc_robin"); err != nil {
		t.Fatal(err)
	}
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	r := &Runner{Engine: f.e, Interval: time.Hour, Settle: 50 * time.Millisecond, Logf: func(string, ...any) {}}
	go func() { r.Run(rctx); close(done) }()
	defer func() { cancel(); <-done }()
	p := f.path("Tasks", "Weekly groceries.md")
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 100; i++ {
			if ok() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", what)
	}
	waitFor("the first note", func() bool { _, err := os.Stat(p); return err == nil })
	edit(t, p, func(s string) string { return strings.TrimRight(s, "\n") + "\n- [ ] Oranges\n" })
	waitFor("the edit to be applied", func() bool {
		got, err := f.ts.Get(ctx, f.jules, k.ID)
		return err == nil && len(got.Items) == 2
	})
}
