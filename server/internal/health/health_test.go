package health

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
)

var seq atomic.Int64

func cid() string {
	return "c" + string(rune('a'+seq.Add(1)%26)) + strings.Repeat("x", int(seq.Load()))
}

func ptr[T any](v T) *T { return &v }

// Entries are the maker's alone: another adult, the Group Admin and a child read none of them, whatever their role.
func TestAGroupAdminWhoIsNotTheMakerReadsNoHealthEntry(t *testing.T) {
	f, ctx := newFx(t)
	e, err := f.h.Add(ctx, f.robin, Input{Kind: KindMeasure, Metric: "weight", Value: "72,5", Unit: "kg", Note: "after breakfast", ChangeID: cid()})
	if err != nil {
		t.Fatal(err)
	}
	if e.Value != "72,5" || e.Unit != "kg" || e.Number != 72.5 || e.Source != SourceManual {
		t.Fatalf("the typed value and unit are kept as typed: %+v", e)
	}
	for name, who := range map[string]Actor{"the Group Admin": f.jules, "a child": f.casey, "a teenager": f.mo} {
		l, err := f.h.List(ctx, who, Filter{})
		if err != nil || len(l) != 0 {
			t.Fatalf("%s lists someone else's entry: %v %v", name, l, err)
		}
		if _, err := f.h.Edit(ctx, who, e.ID, e.Revision, Edit{Note: ptr("mine now")}, cid()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s edited it: %v", name, err)
		}
		if err := f.h.Remove(ctx, who, e.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("%s removed it: %v", name, err)
		}
		if _, err := f.rs.Get(ctx, who, e.ID); err == nil {
			t.Fatalf("%s read the record itself", name)
		}
	}
	if l, _ := f.h.List(ctx, f.robin, Filter{}); len(l) != 1 {
		t.Fatalf("the maker lists their own: %d", len(l))
	}
	// Deleted, it is still not the Group Admin's to see in the recycle bin.
	if err := f.h.Remove(ctx, f.robin, e.ID); err != nil {
		t.Fatal(err)
	}
	if bin, _ := f.rs.RecycleBin(ctx, f.jules); len(bin) != 0 {
		t.Fatalf("a Group Admin sees the deleted entry in the bin: %+v", bin)
	}
}

func TestMeasurementsKeepWhatWasTypedAndNeverInventAZero(t *testing.T) {
	f, ctx := newFx(t)
	bp, err := f.h.Add(ctx, f.robin, Input{Kind: KindMeasure, Metric: "Blood pressure", Value: "120/80", Unit: "mmHg", ChangeID: cid()})
	if err != nil || bp.Metric != "blood_pressure" || bp.Number != 120 || bp.Number2 != 80 {
		t.Fatalf("blood pressure: %+v %v", bp, err)
	}
	custom, err := f.h.Add(ctx, f.robin, Input{Kind: KindMeasure, Metric: "Peak flow", Value: "410", Unit: "L/min", Source: SourceEstimated, ChangeID: cid()})
	if err != nil || custom.Metric != "Peak flow" || custom.Source != SourceEstimated {
		t.Fatalf("a custom metric: %+v %v", custom, err)
	}
	for _, bad := range []Input{
		{Kind: KindMeasure, Metric: "weight", Value: "", ChangeID: cid()},
		{Kind: KindMeasure, Metric: "weight", Value: "heavy", ChangeID: cid()},
		{Kind: KindMeasure, Metric: "weight", Value: "-3", ChangeID: cid()},
		{Kind: KindMeasure, Metric: "blood_pressure", Value: "120", ChangeID: cid()},
		{Kind: KindMeasure, Metric: "", Value: "5", ChangeID: cid()},
		{Kind: KindMeasure, Metric: "weight", Value: "70", Source: SourceImported, ChangeID: cid()},
		{Kind: KindMeasure, Metric: "weight", Value: "70", At: "2099-01-01T00:00:00Z", ChangeID: cid()},
		{Kind: KindWater, Value: "0", Unit: "ml", ChangeID: cid()},
		{Kind: "mood", Value: "5", ChangeID: cid()},
		{Kind: KindMeasure, Metric: "weight", Value: "70"},
	} {
		if _, err := f.h.Add(ctx, f.robin, bad); !errors.Is(err, ErrBad) {
			t.Fatalf("accepted %+v: %v", bad, err)
		}
	}
	// A correction keeps what is typed; the number follows it.
	got, err := f.h.Edit(ctx, f.robin, bp.ID, bp.Revision, Edit{Value: ptr("118/76")}, cid())
	if err != nil || got.Value != "118/76" || got.Number != 118 || got.Number2 != 76 || got.Revision != bp.Revision+1 {
		t.Fatalf("edit: %+v %v", got, err)
	}
	if _, err := f.h.Edit(ctx, f.robin, bp.ID, got.Revision, Edit{Source: ptr(SourceImported)}, cid()); !errors.Is(err, ErrBad) {
		t.Fatalf("an entry was made out to be imported by hand: %v", err)
	}
}

func TestWaterAndSleepCheckInsAndFilters(t *testing.T) {
	f, ctx := newFx(t)
	if _, err := f.h.Add(ctx, f.casey, Input{Kind: KindWater, Value: "250", Unit: "ml", ChangeID: cid()}); err != nil {
		t.Fatalf("a young child logs water: %v", err)
	}
	if _, err := f.h.Add(ctx, f.robin, Input{Kind: KindWater, Value: "1 cup", ChangeID: cid()}); !errors.Is(err, ErrBad) {
		t.Fatalf("water is a number: %v", err)
	}
	if _, err := f.h.Add(ctx, f.robin, Input{Kind: KindWater, Value: "16", Unit: "oz", ChangeID: cid()}); err != nil {
		t.Fatal(err)
	}
	s, err := f.h.Add(ctx, f.robin, Input{Kind: KindSleep, From: "2026-12-19T22:30:00Z", At: "2026-12-20T06:30:00Z", Quality: 4, ChangeID: cid()})
	if err != nil || s.Number != 480 || s.Quality != 4 {
		t.Fatalf("sleep: %+v %v", s, err)
	}
	for _, bad := range []Input{
		{Kind: KindSleep, From: "2026-12-20T06:30:00Z", At: "2026-12-19T22:30:00Z", ChangeID: cid()},
		{Kind: KindSleep, From: "2026-12-18T22:30:00Z", At: "2026-12-20T06:30:00Z", ChangeID: cid()},
		{Kind: KindSleep, From: "2026-12-19T22:30:00Z", At: "2026-12-20T06:30:00Z", Quality: 9, ChangeID: cid()},
	} {
		if _, err := f.h.Add(ctx, f.robin, bad); !errors.Is(err, ErrBad) {
			t.Fatalf("accepted %+v: %v", bad, err)
		}
	}
	if l, _ := f.h.List(ctx, f.robin, Filter{Kind: KindSleep}); len(l) != 1 {
		t.Fatalf("sleep filter: %d", len(l))
	}
	if l, _ := f.h.List(ctx, f.robin, Filter{}); len(l) != 2 || l[0].At < l[1].At {
		t.Fatalf("a person lists only their own, newest first: %+v", l)
	}
	if l, _ := f.h.List(ctx, f.casey, Filter{}); len(l) != 1 || l[0].Kind != KindWater {
		t.Fatalf("a child lists their own: %+v", l)
	}
}

func TestAFriendKeepsNoHealthRecordAndASwitchedOffAreaRefuses(t *testing.T) {
	f, ctx := newFx(t)
	if err := f.p.SetPreset(ctx, "acc_jules", f.group, f.caseyMem, "friend"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.Add(ctx, f.casey, Input{Kind: KindWater, Value: "250", Unit: "ml", ChangeID: cid()}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a friend logged water: %v", err)
	}
	if _, err := f.h.List(ctx, f.casey, Filter{}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a friend listed: %v", err)
	}
}
