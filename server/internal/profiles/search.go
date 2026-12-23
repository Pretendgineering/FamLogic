package profiles

import (
	"context"

	"github.com/pretendgineering/famlogic/server/internal/search"
)

// ContactsSearch lets Universal Search find contacts the actor may read.
// Their own private notes on a contact are not searched.
type ContactsSearch struct{ S *Service }

var _ search.Adapter = ContactsSearch{}

func (ContactsSearch) Module() string  { return "contacts" }
func (ContactsSearch) Label() string   { return "Contacts" }
func (ContactsSearch) Kinds() []string { return []string{"contact"} }

func (a ContactsSearch) Search(ctx context.Context, act Actor, q search.Query) ([]search.Hit, error) {
	list, err := a.S.Contacts(ctx, act)
	if err != nil {
		return nil, nil
	}
	m := search.NewMatcher(q.Text)
	var out []search.Hit
	for _, c := range list {
		snip, ok := m.Match(c.Name, c.Nickname, c.Organization, c.Title, c.Relationship)
		if !ok {
			continue
		}
		out = append(out, search.Hit{Kind: "contact", ID: c.ID, Title: c.Name, Snippet: snip})
	}
	return out, nil
}

// ProfilesSearch lets Universal Search find family member and pet cards the
// actor's own Profiles list shows.
type ProfilesSearch struct{ S *Service }

var _ search.Adapter = ProfilesSearch{}

func (ProfilesSearch) Module() string  { return "profiles" }
func (ProfilesSearch) Label() string   { return "Profiles" }
func (ProfilesSearch) Kinds() []string { return []string{"person", "pet"} }

func (a ProfilesSearch) Search(ctx context.Context, act Actor, q search.Query) ([]search.Hit, error) {
	list, err := a.S.List(ctx, act)
	if err != nil {
		return nil, nil
	}
	m := search.NewMatcher(q.Text)
	var out []search.Hit
	for _, p := range list {
		snip, ok := m.Match(p.Name, p.PreferredName, p.Species)
		if !ok {
			continue
		}
		kind := "person"
		if p.Species != "" {
			kind = "pet"
		}
		out = append(out, search.Hit{Kind: kind, ID: p.ID, Title: p.Name, Snippet: snip})
	}
	return out, nil
}
