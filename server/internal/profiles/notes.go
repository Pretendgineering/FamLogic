package profiles

import "github.com/pretendgineering/famlogic/server/internal/records"

// CardNote is a card with the sections that go with it, for the vault mirror.
type CardNote struct {
	Record   records.Record
	Person   Person
	Sections []SectionRecord
}

// SectionRecord is a section with the record it came from, so the mirror can check
// who the section is shown to.
type SectionRecord struct {
	Record  records.Record
	Section Section
}

// CardsFrom pairs every card in the group's profile records with its sections,
// in the order the records came. It reads no viewer: the caller keeps only what
// is shown to the whole group.
func CardsFrom(recs []records.Record) []CardNote {
	byID := map[string]*CardNote{}
	var order []*CardNote
	for _, r := range recs {
		if str(r.Payload, "type") == typePerson {
			n := &CardNote{Record: r, Person: personOf(r, "")}
			byID[r.ID] = n
			order = append(order, n)
		}
	}
	for _, r := range recs {
		if str(r.Payload, "type") == typeSection {
			if n := byID[str(r.Payload, "person")]; n != nil {
				n.Sections = append(n.Sections, SectionRecord{Record: r, Section: sectionOf(r)})
			}
		}
	}
	out := make([]CardNote, 0, len(order))
	for _, n := range order {
		out = append(out, *n)
	}
	return out
}
