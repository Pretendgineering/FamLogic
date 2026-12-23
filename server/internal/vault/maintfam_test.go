package vault

import (
	"strings"
	"testing"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/maintenance"
)

// DATA-01: an asset is a note with its details, jobs and history, never a cost,
// and an edit to the note changes nothing.
func TestAssetNoteIsReadOnlyAndLeavesCostsOut(t *testing.T) {
	f, ctx := newFx(t)
	ms := &maintenance.Service{Records: f.rs, Allow: f.allow, Now: func() time.Time { return *f.now }}
	f.e.Families = append(f.e.Families, &Maintenance{Records: f.rs})
	if err := f.e.SetEditor(ctx, f.group, "acc_robin"); err != nil {
		t.Fatal(err)
	}
	house, err := ms.CreateAsset(ctx, f.jules, maintenance.AssetInput{Kind: "home", Name: "Cedar house", Location: "12 Cedar Lane", Fields: []maintenance.Field{{Label: "Boiler", Value: "Combi, 2019"}}, ChangeID: "a1"})
	if err != nil {
		t.Fatal(err)
	}
	rule, err := ms.SetRule(ctx, f.jules, maintenance.RuleInput{Asset: house.ID, Title: "Clean gutters", EveryDays: 180, SeasonFrom: "10-01", SeasonTo: "11-30", ChangeID: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ms.LogService(ctx, f.jules, maintenance.ServiceInput{Asset: house.ID, Rule: rule.ID, Title: "Gutters cleared", On: "2026-10-12",
		Cost: &maintenance.CostInput{Cents: 12345, Currency: "USD", Kind: maintenance.CostActual}, ChangeID: "s1"}); err != nil {
		t.Fatal(err)
	}
	f.sync(t)
	p := f.path("Maintenance", "Cedar house.md")
	note := read(t, p)
	for _, want := range []string{"type: asset", "Where: 12 Cedar Lane", "- Boiler: Combi, 2019", "- Clean gutters: every 180 days (only 10-01 to 11-30)", "- 2026-10-12: Gutters cleared"} {
		if !strings.Contains(note, want) {
			t.Fatalf("missing %q in:\n%s", want, note)
		}
	}
	if strings.Contains(note, "123.45") || strings.Contains(note, "12345") || strings.Contains(note, "USD") {
		t.Fatalf("a cost reached the file:\n%s", note)
	}
	edit(t, p, func(s string) string { return strings.Replace(s, "Combi, 2019", "Heat pump", 1) })
	f.sync(t)
	got, _ := ms.Assets(ctx, f.jules)
	if len(got) != 1 || got[0].Fields[0].Value != "Combi, 2019" {
		t.Fatalf("the asset after the edit: %+v", got)
	}
	if rep := f.sync(t); rep != (Report{}) {
		t.Fatalf("a settled pass did %+v", rep)
	}
}
