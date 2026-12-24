package records

import (
	"errors"
	"testing"

	"github.com/pretendgineering/famlogic/server/internal/policy"
)

func TestDeleteAndRestore(t *testing.T) {
	f, ctx := newFx(t)
	res, err := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"title": "Trash"}, ChangeID: "d1"})
	if err != nil {
		t.Fatal(err)
	}
	id := res.Record.ID
	if err := f.s.Delete(ctx, f.jules, id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.Get(ctx, f.robin, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a deleted record is gone from reads: %v", err)
	}
	bin, err := f.s.RecycleBin(ctx, f.jules)
	if err != nil || len(bin) != 1 || bin[0].ID != id {
		t.Fatalf("bin: %+v %v", bin, err)
	}
	if err := f.s.Restore(ctx, f.jules, id); err != nil {
		t.Fatal(err)
	}
	if got, err := f.s.Get(ctx, f.robin, id); err != nil || got.Payload["title"] != "Trash" {
		t.Fatalf("restored: %+v %v", got, err)
	}
}

func TestPrivateRecordStaysPrivateInTheBin(t *testing.T) {
	f, ctx := newFx(t)
	res, err := f.s.Create(ctx, f.robin, CreateInput{Family: "calendar", Class: ClassPrivate, Payload: map[string]any{"title": "Gift list"}, ChangeID: "d2"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.Delete(ctx, f.robin, res.Record.ID); err != nil {
		t.Fatal(err)
	}
	if bin, _ := f.s.RecycleBin(ctx, f.jules); len(bin) != 0 {
		t.Fatalf("a Group Admin must not see a private record in the bin: %+v", bin)
	}
	if err := f.s.Restore(ctx, f.jules, res.Record.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a Group Admin cannot restore it: %v", err)
	}
	if err := f.s.Restore(ctx, f.robin, res.Record.ID); err != nil {
		t.Fatal(err)
	}
}

func TestPermanentDeleteNeedsConfirmation(t *testing.T) {
	f, ctx := newFx(t)
	res, _ := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"title": "Old"}, ChangeID: "d3"})
	id := res.Record.ID
	if err := f.s.Delete(ctx, f.jules, id); err != nil {
		t.Fatal(err)
	}
	if err := f.s.PermanentDelete(ctx, f.jules, id, false); !errors.Is(err, ErrNotConfirmed) {
		t.Fatalf("unconfirmed: %v", err)
	}
	if err := f.s.PermanentDelete(ctx, f.jules, id, true); err != nil {
		t.Fatal(err)
	}
	if bin, _ := f.s.RecycleBin(ctx, f.jules); len(bin) != 0 {
		t.Fatalf("bin after purge: %+v", bin)
	}
	if err := f.s.Restore(ctx, f.jules, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("restore after purge: %v", err)
	}
}

func TestRestoreNeedsTheGrant(t *testing.T) {
	f, ctx := newFx(t)
	res, _ := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"title": "Dishes"}, ChangeID: "d4"})
	if err := f.s.Delete(ctx, f.jules, res.Record.ID); err != nil {
		t.Fatal(err)
	}
	// Casey (Younger Child) has no restore grant for shared records.
	if err := f.s.Restore(ctx, f.casey, res.Record.ID); err == nil {
		t.Fatal("a member without the grant restored a record")
	}
}

func TestRestorePreviousVersion(t *testing.T) {
	f, ctx := newFx(t)
	res, _ := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"title": "v1"}, ChangeID: "d5"})
	id := res.Record.ID
	if _, err := f.s.Update(ctx, f.jules, id, 1, map[string]any{"title": "v2"}, "d5b"); err != nil {
		t.Fatal(err)
	}
	vs, err := f.s.Versions(ctx, f.jules, id)
	if err != nil || len(vs) < 2 {
		t.Fatalf("versions: %+v %v", vs, err)
	}
	out, err := f.s.RestoreVersion(ctx, f.jules, id, 1, "d5c")
	if err != nil || out.Record.Revision != 3 || out.Record.Payload["title"] != "v1" {
		t.Fatalf("restore version: %+v %v", out, err)
	}
}

func TestChangeFeedShowsOnlyWhatTheReaderMaySee(t *testing.T) {
	f, ctx := newFx(t)
	shared, _ := f.s.Create(ctx, f.jules, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"title": "Trash"}, ChangeID: "f1"})
	private, _ := f.s.Create(ctx, f.robin, CreateInput{Family: "calendar", Class: ClassPrivate, Payload: map[string]any{"title": "Gift list"}, ChangeID: "f2"})
	if _, err := f.s.Update(ctx, f.jules, shared.Record.ID, 1, map[string]any{"title": "Trash and recycling"}, "f3"); err != nil {
		t.Fatal(err)
	}
	// Jules (a Group Admin) sees the shared record's two changes, and nothing of Robin's private one.
	ch, next, err := f.s.Changes(ctx, f.jules, 0, 50)
	if err != nil || len(ch) != 2 || ch[0].Kind != "chores.created" || ch[1].Kind != "chores.updated" {
		t.Fatalf("jules: %+v %v", ch, err)
	}
	for _, c := range ch {
		if c.RecordID == private.Record.ID {
			t.Fatal("a private record leaked into someone else's feed")
		}
	}
	// The cursor moves past the entry Jules cannot see, so asking again from it returns nothing.
	if again, _, _ := f.s.Changes(ctx, f.jules, next, 50); len(again) != 0 {
		t.Fatalf("after the cursor: %+v", again)
	}
	// Robin sees the shared changes and their own private one.
	rc, _, _ := f.s.Changes(ctx, f.robin, 0, 50)
	if len(rc) != 3 {
		t.Fatalf("robin: %+v", rc)
	}
	// Reading after a given sequence returns only later changes.
	if part, _, _ := f.s.Changes(ctx, f.jules, ch[0].Seq, 50); len(part) != 1 || part[0].Kind != "chores.updated" {
		t.Fatalf("partial: %+v", part)
	}
	// Someone who is not a member is refused.
	if _, _, err := f.s.Changes(ctx, Actor{"acc_stranger", f.group}, 0, 10); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stranger: %v", err)
	}
}

// A sealed record with an audience of its own (a health entry) is not listed in a Group Admin's bin just because it
// was deleted, while the person who made it still sees it there and a shared one is still listed.
func TestASealedRecordDoesNotShowInAnAdminsBinUnlessTheyMayReadIt(t *testing.T) {
	f, ctx := newFx(t)
	res, err := f.s.Create(ctx, f.robin, CreateInput{Family: "calendar", Class: ClassSensitive, Audience: policy.Audience{Kind: policy.AudiencePrivate}, Payload: map[string]any{"type": "entry"}, ChangeID: "d3"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.Delete(ctx, f.robin, res.Record.ID); err != nil {
		t.Fatal(err)
	}
	if bin, _ := f.s.RecycleBin(ctx, f.jules); len(bin) != 0 {
		t.Fatalf("a Group Admin sees a sealed record in the bin: %+v", bin)
	}
	if bin, _ := f.s.RecycleBin(ctx, f.robin); len(bin) != 1 {
		t.Fatalf("the maker no longer sees it: %+v", bin)
	}
	shared, err := f.s.Create(ctx, f.robin, CreateInput{Family: "chores", Class: ClassShared, Audience: everyone(), Payload: map[string]any{"title": "Trash"}, ChangeID: "d4"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.Delete(ctx, f.robin, shared.Record.ID); err != nil {
		t.Fatal(err)
	}
	if bin, _ := f.s.RecycleBin(ctx, f.jules); len(bin) != 1 || bin[0].ID != shared.Record.ID {
		t.Fatalf("a shared record the admin can read is still listed: %+v", bin)
	}
}
