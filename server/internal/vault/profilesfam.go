package vault

import (
	"context"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/profiles"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Profiles mirrors family cards that everyone in the group may read, with only
// the sections that are plain family knowledge (Proposed): likes, routines,
// identity and feeding details of a pet, and custom sections. Contact
// details, relatives and emergency contacts, school, sizes, health, vet, gift ideas and anything sealed or shown
// to fewer people are never written, and neither is a photo. The note is
// read-only: a card is changed in the app, where who may change it is checked.
type Profiles struct {
	Records *records.Service
}

func (p *Profiles) Folder() string { return "People" }

var mirrorKinds = map[string]bool{
	profiles.KindLikes: true, profiles.KindRoutines: true,
	profiles.KindIdentity: true, profiles.KindFeeding: true, profiles.KindCustom: true,
}

func (p *Profiles) Items(ctx context.Context, group string) ([]Item, error) {
	list, err := p.Records.ListUnfiltered(ctx, group, profiles.Family)
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, c := range profiles.CardsFrom(list) {
		if !eligible(c.Record) {
			continue
		}
		out = append(out, cardItem(c))
	}
	return out, nil
}

func cardItem(c profiles.CardNote) Item {
	pn := c.Person
	meta := Meta{
		{"schema", 1}, {"type", "profile"}, {"famlogic_id", pn.ID}, {"group_id", c.Record.GroupID}, {"owner_id", c.Record.OwnerID},
		{"visibility", "everyone"}, {"revision", pn.Revision},
	}
	if pn.Species != "" {
		meta = append(meta, KV{"species", oneLine(pn.Species)})
	}
	name := pn.Name
	if pn.PreferredName != "" {
		name = pn.PreferredName
	}
	var b strings.Builder
	b.WriteString("# " + oneLine(name) + "\n")
	if pn.PreferredName != "" && pn.PreferredName != pn.Name {
		b.WriteString("\nFull name: " + oneLine(pn.Name) + "\n")
	}
	if pn.Pronouns != "" {
		b.WriteString("\nPronouns: " + oneLine(pn.Pronouns) + "\n")
	}
	if pn.Birthday != "" {
		b.WriteString("\nBirthday: " + pn.Birthday + "\n")
	}
	if pn.Memorial {
		b.WriteString("\nIn memory.\n")
	}
	secs := append([]profiles.SectionRecord{}, c.Sections...)
	sort.Slice(secs, func(i, j int) bool { return secs[i].Section.ID < secs[j].Section.ID })
	for _, s := range secs {
		if !eligible(s.Record) || !mirrorKinds[s.Section.Kind] || len(s.Section.Fields) == 0 {
			continue
		}
		title := s.Section.Title
		if title == "" {
			title = strings.ToUpper(s.Section.Kind[:1]) + s.Section.Kind[1:]
		}
		b.WriteString("\n## " + oneLine(title) + "\n\n")
		for _, f := range s.Section.Fields {
			b.WriteString("- " + oneLine(f.Label) + ": " + oneLine(f.Value) + "\n")
		}
	}
	return Item{ID: pn.ID, Revision: pn.Revision, Title: name, Meta: meta, Body: b.String()}
}

// Apply changes nothing: a card is changed in the app. An edited note is
// reported, and the next pass writes the card back.
func (p *Profiles) Apply(ctx context.Context, editor records.Actor, id string, base int, written, note Note, changeID string) ([]string, error) {
	if strings.TrimSpace(note.Body) != strings.TrimSpace(written.Body) {
		return []string{"the card (change it in the app)"}, nil
	}
	return nil, nil
}
