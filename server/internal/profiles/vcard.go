package profiles

import (
	"context"
	"fmt"
	"strings"
)

// vCard 3.0 is what phones and address books exchange. Only the fields a
// contact holds are read and written; notes are never exported unless asked.

func esc(s string) string {
	r := strings.NewReplacer(`\`, `\\`, "\n", `\n`, ",", `\,`, ";", `\;`)
	return r.Replace(s)
}

func unesc(s string) string {
	r := strings.NewReplacer(`\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";", `\\`, `\`)
	return r.Replace(s)
}

// ExportVCard writes one contact the actor may read. Private notes go out only
// when the writer asks for them.
func (s *Service) ExportVCard(ctx context.Context, a Actor, id string, withNotes bool) (string, error) {
	c, err := s.GetContact(ctx, a, id)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("BEGIN:VCARD\r\nVERSION:3.0\r\n")
	fmt.Fprintf(&b, "FN:%s\r\n", esc(c.Name))
	if c.Nickname != "" {
		fmt.Fprintf(&b, "NICKNAME:%s\r\n", esc(c.Nickname))
	}
	if c.Organization != "" {
		fmt.Fprintf(&b, "ORG:%s\r\n", esc(c.Organization))
	}
	if c.Title != "" {
		fmt.Fprintf(&b, "TITLE:%s\r\n", esc(c.Title))
	}
	if c.Birthday != "" && !strings.HasPrefix(c.Birthday, "--") {
		fmt.Fprintf(&b, "BDAY:%s\r\n", c.Birthday)
	}
	for _, d := range c.Details {
		t := ""
		if d.Label != "" {
			t = ";TYPE=" + strings.ToUpper(strings.Map(func(r rune) rune {
				if r == ' ' || r == ';' || r == ',' || r == ':' {
					return '-'
				}
				return r
			}, d.Label))
		}
		switch d.Kind {
		case "phone":
			fmt.Fprintf(&b, "TEL%s:%s\r\n", t, esc(d.Value))
		case "email":
			fmt.Fprintf(&b, "EMAIL%s:%s\r\n", t, esc(d.Value))
		case "address":
			fmt.Fprintf(&b, "ADR%s:;;%s;;;;\r\n", t, esc(d.Value))
		}
	}
	if withNotes && c.Notes != "" {
		fmt.Fprintf(&b, "NOTE:%s\r\n", esc(c.Notes))
	}
	b.WriteString("END:VCARD\r\n")
	return b.String(), nil
}

// ParseVCards reads contacts from vCard text (2.1, 3.0 or 4.0 as phones write
// them). Lines it does not know are skipped. At most 500 cards are read.
func ParseVCards(text string) []ContactInput {
	// Unfold continuation lines.
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\n ", "")
	text = strings.ReplaceAll(text, "\n\t", "")
	var out []ContactInput
	var cur *ContactInput
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		up := strings.ToUpper(line)
		switch {
		case up == "BEGIN:VCARD":
			cur = &ContactInput{}
		case up == "END:VCARD":
			if cur != nil && strings.TrimSpace(cur.Name) != "" && len(out) < 500 {
				out = append(out, *cur)
			}
			cur = nil
		case cur != nil:
			i := strings.Index(line, ":")
			if i < 0 {
				continue
			}
			prop, val := line[:i], line[i+1:]
			name, params, _ := strings.Cut(prop, ";")
			label := ""
			for _, p := range strings.Split(params, ";") {
				if k, v, ok := strings.Cut(p, "="); ok && strings.EqualFold(k, "TYPE") {
					label = strings.Title(strings.ToLower(strings.Split(v, ",")[0])) //nolint:staticcheck // labels are plain ASCII words
				}
			}
			switch strings.ToUpper(name) {
			case "FN":
				cur.Name = unesc(val)
			case "NICKNAME":
				cur.Nickname = unesc(val)
			case "ORG":
				cur.Organization = unesc(strings.Split(val, ";")[0])
			case "TITLE":
				cur.Title = unesc(val)
			case "BDAY":
				v := strings.ReplaceAll(val, "-", "")
				if len(v) == 8 {
					cur.Birthday = v[:4] + "-" + v[4:6] + "-" + v[6:]
				}
				if !validBirthday(cur.Birthday) {
					cur.Birthday = ""
				}
			case "TEL":
				cur.Details = append(cur.Details, ContactDetail{Kind: "phone", Label: label, Value: unesc(val)})
			case "EMAIL":
				cur.Details = append(cur.Details, ContactDetail{Kind: "email", Label: label, Value: unesc(val)})
			case "ADR":
				var parts []string
				for _, p := range strings.Split(val, ";") {
					if p = strings.TrimSpace(unesc(p)); p != "" {
						parts = append(parts, p)
					}
				}
				if len(parts) > 0 {
					cur.Details = append(cur.Details, ContactDetail{Kind: "address", Label: label, Value: strings.Join(parts, ", ")})
				}
			}
		}
	}
	// Drop details that do not pass the same checks as typed ones.
	for i := range out {
		var keep []ContactDetail
		for _, d := range out[i].Details {
			if strings.TrimSpace(d.Value) != "" && validText(d.Value, 500) && validText(d.Label, 40) {
				keep = append(keep, d)
			}
		}
		if len(keep) > 30 {
			keep = keep[:30]
		}
		out[i].Details = keep
		if !validText(out[i].Name, 100) || !validText(out[i].Nickname, 60) || !validText(out[i].Organization, 100) || !validText(out[i].Title, 100) {
			out[i].Name = ""
		}
	}
	var ok []ContactInput
	for _, c := range out {
		if strings.TrimSpace(c.Name) != "" {
			ok = append(ok, c)
		}
	}
	return ok
}

// ImportPreview lists what a vCard file holds and which cards look like a
// contact the actor can already see, so nothing is added blindly.
type ImportItem struct {
	Contact ContactInput
	Similar []Contact
}

// PreviewImport reads vCard text and flags likely duplicates. It stores nothing.
func (s *Service) PreviewImport(ctx context.Context, a Actor, text string) ([]ImportItem, error) {
	cards := ParseVCards(text)
	out := make([]ImportItem, 0, len(cards))
	for _, c := range cards {
		sim, err := s.Similar(ctx, a, c.Name, c.Details, "")
		if err != nil {
			return nil, err
		}
		out = append(out, ImportItem{Contact: c, Similar: sim})
	}
	return out, nil
}

// ImportContacts adds the chosen cards (by position in the file) as personal or
// shared contacts. A card that looks like an existing contact is skipped and
// reported unless addDuplicates is set. A retry adds each card once.
func (s *Service) ImportContacts(ctx context.Context, a Actor, text string, picks []int, shared, addDuplicates bool, changeID string) (added []Contact, skipped []string, err error) {
	if changeID == "" {
		return nil, nil, fmt.Errorf("%w: missing change id", ErrBad)
	}
	cards := ParseVCards(text)
	seen := map[int]bool{}
	for _, i := range picks {
		if i < 0 || i >= len(cards) || seen[i] {
			return nil, nil, fmt.Errorf("%w: choose cards from the file", ErrBad)
		}
		seen[i] = true
	}
	for _, i := range picks {
		in := cards[i]
		in.Shared, in.Confirm, in.ChangeID = shared, addDuplicates, fmt.Sprintf("%s:%d", changeID, i)
		c, _, err := s.CreateContact(ctx, a, in)
		if err == ErrDuplicate {
			skipped = append(skipped, in.Name)
			continue
		}
		if err != nil {
			return added, skipped, err
		}
		added = append(added, c)
	}
	return added, skipped, nil
}
