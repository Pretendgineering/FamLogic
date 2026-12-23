package vault

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/maintenance"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Maintenance mirrors the assets everyone in the group may read: what it is,
// where it is, its details, its job schedules and what was done. The note is
// read-only (Proposed): schedules, meters and history are checked in the app,
// where a reading never goes down and a change never rewrites the past. Costs,
// receipts and a vehicle's card have their own permissions and are never written.
type Maintenance struct {
	Records *records.Service
}

func (m *Maintenance) Folder() string { return "Maintenance" }

func (m *Maintenance) Items(ctx context.Context, group string) ([]Item, error) {
	list, err := m.Records.ListUnfiltered(ctx, group, maintenance.Family)
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, n := range maintenance.NotesFrom(list) {
		if !eligible(n.Record) || n.Asset.Archived {
			continue
		}
		out = append(out, assetNoteItem(n))
	}
	return out, nil
}

func assetNoteItem(n maintenance.AssetNote) Item {
	a := n.Asset
	meta := Meta{
		{"schema", 1}, {"type", "asset"}, {"famlogic_id", a.ID}, {"group_id", n.Record.GroupID}, {"owner_id", n.Record.OwnerID},
		{"visibility", "everyone"}, {"revision", a.Revision}, {"kind", a.Kind},
	}
	var b strings.Builder
	b.WriteString("# " + oneLine(a.Name) + "\n")
	if a.Location != "" {
		b.WriteString("\nWhere: " + oneLine(a.Location) + "\n")
	}
	if len(a.Fields) > 0 {
		b.WriteString("\n## Details\n\n")
		for _, f := range a.Fields {
			b.WriteString("- " + oneLine(f.Label) + ": " + oneLine(f.Value) + "\n")
		}
	}
	rules := append([]maintenance.Rule{}, n.Rules...)
	sort.Slice(rules, func(i, j int) bool { return rules[i].Title < rules[j].Title })
	var live []maintenance.Rule
	for _, r := range rules {
		if r.Enabled && r.EffectiveUntil == "" {
			live = append(live, r)
		}
	}
	if len(live) > 0 {
		b.WriteString("\n## Jobs\n\n")
		for _, r := range live {
			var every []string
			if r.EveryDays > 0 {
				every = append(every, fmt.Sprintf("every %d days", r.EveryDays))
			}
			if r.EveryMeter > 0 {
				every = append(every, fmt.Sprintf("every %g of use", r.EveryMeter))
			}
			line := "- " + oneLine(r.Title) + ": " + strings.Join(every, " or ")
			if r.SeasonFrom != "" {
				line += fmt.Sprintf(" (only %s to %s)", r.SeasonFrom, r.SeasonTo)
			}
			b.WriteString(line + "\n")
		}
	}
	done := append([]maintenance.Entry{}, n.Done...)
	sort.Slice(done, func(i, j int) bool {
		if done[i].On != done[j].On {
			return done[i].On > done[j].On
		}
		return done[i].ID < done[j].ID
	})
	if len(done) > 0 {
		b.WriteString("\n## Done\n\n")
		for _, e := range done {
			line := "- " + e.On + ": " + oneLine(e.Title)
			if e.Notes != "" {
				line += " (" + oneLine(e.Notes) + ")"
			}
			b.WriteString(line + "\n")
		}
	}
	return Item{ID: a.ID, Revision: a.Revision, Title: a.Name, Meta: meta, Body: b.String()}
}

// Apply changes nothing: assets, schedules and history are changed in the app. A
// note that was edited is reported, and the next pass writes it back.
func (m *Maintenance) Apply(ctx context.Context, editor records.Actor, id string, base int, written, note Note, changeID string) ([]string, error) {
	if strings.TrimSpace(note.Body) != strings.TrimSpace(written.Body) {
		return []string{"the asset, its jobs and its history (change them in the app)"}, nil
	}
	return nil, nil
}
