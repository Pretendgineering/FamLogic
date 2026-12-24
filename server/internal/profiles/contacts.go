package profiles

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Contacts (spec 06AR): an address book of people who need not be members.
// A contact is a record of type "contact". Its private notes live in a second,
// private record that only its writer can read, so sharing a contact never
// shares the notes. A link from a contact to a profile (a vet to a pet) is
// one-way and never opens the profile.

const typeContact, typeNotes = "contact", "contact_notes"

// Detail kinds on a contact.
var detailKinds = map[string]bool{"phone": true, "email": true, "address": true, "other": true}

var preferred = map[string]bool{"": true, "call": true, "text": true, "email": true}

// ErrDuplicate means a contact like this one may already exist; the caller shows
// the candidates and sends the contact again with confirm to add it anyway.
var ErrDuplicate = errors.New("a contact like this already exists")

// ContactDetail is one phone number, email address or address.
type ContactDetail struct {
	ID    string
	Kind  string // phone, email, address, other
	Label string // Work, Mobile, Home
	Value string
}

// Contact is a contact as its reader sees it.
type Contact struct {
	ID           string
	Revision     int
	Name         string
	Nickname     string
	Organization string
	Title        string
	Relationship string
	Emergency    bool
	Preferred    string // call, text, email or empty
	Birthday     string
	Details      []ContactDetail
	Links        []string // profile ids the reader may see
	Member       string   // linked account, if any
	Shared       bool     // visible beyond its writer
	Audience     policy.Audience
	Owner        string
	Notes        string // the reader's own notes; empty unless they wrote this contact
	HasNotes     bool
	Photo        string // stored file id of a cropped square photo, or empty
	PhotoRev     int
	Emoji        string // a picture to show when there is no photo; one emoji, or empty
}

// ContactInput is a new or changed contact. Edit uses it whole.
type ContactInput struct {
	Name, Nickname, Organization, Title, Relationship string
	Emergency                                         bool
	Preferred, Birthday, Member                       string
	Details                                           []ContactDetail
	Links                                             []string
	Notes                                             string
	// Emoji is the picture shown when there is no photo. Nil leaves it as it is on an edit, so a client that does
	// not know the field never drops it.
	Emoji *string
	// Shared makes it visible to everyone in the group; false keeps it personal.
	Shared   bool
	Audience *policy.Audience // overrides Shared when set
	Confirm  bool             // add it although a similar contact exists
	ChangeID string
}

func (in ContactInput) check() error {
	if n := strings.TrimSpace(in.Name); n == "" || !validText(n, 100) {
		return fmt.Errorf("%w: give a name of up to 100 characters", ErrBad)
	}
	for _, v := range []struct {
		s string
		n int
	}{{in.Nickname, 60}, {in.Organization, 100}, {in.Title, 100}, {in.Relationship, 80}} {
		if !validText(v.s, v.n) {
			return fmt.Errorf("%w: a field is too long", ErrBad)
		}
	}
	if in.Emoji != nil && (!validText(*in.Emoji, 16) || strings.TrimSpace(*in.Emoji) != *in.Emoji) {
		return fmt.Errorf("%w: a picture is one emoji", ErrBad)
	}
	if !preferred[in.Preferred] || !validBirthday(in.Birthday) || !validText(in.Notes, 5000) {
		return fmt.Errorf("%w: check the preferred method, birthday and notes", ErrBad)
	}
	if len(in.Details) > 30 || len(in.Links) > 30 {
		return fmt.Errorf("%w: too many details or links", ErrBad)
	}
	for _, d := range in.Details {
		if !detailKinds[d.Kind] || strings.TrimSpace(d.Value) == "" || !validText(d.Value, 500) || !validText(d.Label, 40) {
			return fmt.Errorf("%w: every detail needs a kind (phone, email, address, other) and a value", ErrBad)
		}
	}
	return nil
}

var digits = regexp.MustCompile(`\D+`)

// keys are what makes two contacts look alike: the same name, a phone number
// with the same last nine digits, or the same email address.
func keys(name string, details []ContactDetail) []string {
	out := []string{"n:" + strings.ToLower(strings.Join(strings.Fields(name), " "))}
	for _, d := range details {
		switch d.Kind {
		case "phone":
			if n := digits.ReplaceAllString(d.Value, ""); len(n) >= 7 {
				if len(n) > 9 {
					n = n[len(n)-9:]
				}
				out = append(out, "p:"+n)
			}
		case "email":
			out = append(out, "e:"+strings.ToLower(strings.TrimSpace(d.Value)))
		}
	}
	return out
}

func detailsOf(p map[string]any) []ContactDetail {
	var out []ContactDetail
	raw, _ := p["details"].([]any)
	for _, x := range raw {
		m, _ := x.(map[string]any)
		out = append(out, ContactDetail{ID: str(m, "id"), Kind: str(m, "kind"), Label: str(m, "label"), Value: str(m, "value")})
	}
	return out
}

func strList(p map[string]any, k string) []string {
	raw, _ := p[k].([]any)
	var out []string
	for _, x := range raw {
		if v, ok := x.(string); ok {
			out = append(out, v)
		}
	}
	return out
}

func contactOf(r records.Record) Contact {
	p := r.Payload
	return Contact{ID: r.ID, Revision: r.Revision, Name: str(p, "name"), Nickname: str(p, "nickname"), Organization: str(p, "organization"), Title: str(p, "title"),
		Relationship: str(p, "relationship"), Emergency: p["emergency"] == true, Preferred: str(p, "preferred"), Birthday: str(p, "birthday"),
		Details: detailsOf(p), Links: strList(p, "links"), Member: str(p, "member"), Audience: r.Audience, Owner: r.OwnerID,
		Shared: r.Class != records.ClassPrivate && r.Audience.Kind != policy.AudiencePrivate, HasNotes: str(p, "notes_id") != "", Photo: str(p, "photo"), PhotoRev: int(num(p, "photo_rev")), Emoji: str(p, "emoji")}
}

func (s *Service) buildDetails(in []ContactDetail) []any {
	out := make([]any, 0, len(in))
	for _, d := range in {
		id := d.ID
		if id == "" {
			id = ids.New("cd", s.now())
		}
		out = append(out, map[string]any{"id": id, "kind": d.Kind, "label": strings.TrimSpace(d.Label), "value": strings.TrimSpace(d.Value)})
	}
	return out
}

// visibleLinks keeps the links to profiles the actor may read: following a link
// never reveals a profile the person could not already see.
func (s *Service) visibleLinks(ctx context.Context, a Actor, links []string) ([]string, error) {
	var out []string
	for _, id := range links {
		if _, err := s.Records.Get(ctx, a, id); err == nil {
			out = append(out, id)
		} else if !errors.Is(err, records.ErrNotFound) {
			return nil, err
		}
	}
	return out, nil
}

// Similar lists the contacts the actor can read that look like this one.
func (s *Service) Similar(ctx context.Context, a Actor, name string, details []ContactDetail, except string) ([]Contact, error) {
	want := map[string]bool{}
	for _, k := range keys(name, details) {
		want[k] = true
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	var out []Contact
	for _, r := range recs {
		if str(r.Payload, "type") != typeContact || r.ID == except {
			continue
		}
		c := contactOf(r)
		for _, k := range keys(c.Name, c.Details) {
			if want[k] {
				out = append(out, c)
				break
			}
		}
	}
	return out, nil
}

// CreateContact adds a contact. Personal contacts (the default) need
// create_personal and are the writer's alone; shared ones need create_shared.
// A contact that looks like an existing one is refused with ErrDuplicate unless
// confirmed. Notes are kept in a private record either way.
func (s *Service) CreateContact(ctx context.Context, a Actor, in ContactInput) (Contact, []Contact, error) {
	if err := in.check(); err != nil {
		return Contact{}, nil, err
	}
	if in.ChangeID == "" {
		return Contact{}, nil, fmt.Errorf("%w: missing change id", ErrBad)
	}
	if !in.Confirm {
		if sim, err := s.Similar(ctx, a, in.Name, in.Details, ""); err != nil {
			return Contact{}, nil, err
		} else if len(sim) > 0 {
			return Contact{}, sim, ErrDuplicate
		}
	}
	links, err := s.checkLinks(ctx, a, in.Links)
	if err != nil {
		return Contact{}, nil, err
	}
	class, aud := records.ClassPrivate, policy.Audience{Kind: policy.AudiencePrivate}
	switch {
	case in.Audience != nil && in.Audience.Kind != policy.AudiencePrivate:
		class, aud = records.ClassShared, *in.Audience
	case in.Shared:
		class, aud = records.ClassShared, policy.Audience{Kind: policy.AudienceEveryone}
	}
	if in.Member != "" {
		if err := s.checkMember(ctx, a.GroupID, in.Member); err != nil {
			return Contact{}, nil, err
		}
	}
	payload := map[string]any{"type": typeContact, "name": strings.TrimSpace(in.Name), "nickname": in.Nickname, "organization": in.Organization,
		"title": in.Title, "relationship": in.Relationship, "emergency": in.Emergency, "preferred": in.Preferred, "birthday": in.Birthday,
		"details": s.buildDetails(in.Details), "links": toAnyStrings(links), "member": in.Member, "notes_id": ""}
	if in.Emoji != nil {
		payload["emoji"] = *in.Emoji
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: class, Audience: aud, Payload: payload, ChangeID: in.ChangeID})
	if err != nil {
		return Contact{}, nil, err
	}
	c := contactOf(res.Record)
	if strings.TrimSpace(in.Notes) != "" && !res.Replayed {
		nid, err := s.writeNotes(ctx, a, c.ID, "", in.Notes, in.ChangeID+":notes")
		if err != nil {
			return Contact{}, nil, err
		}
		if _, err := s.Records.UpdateGranted(ctx, a, c.ID, 1, map[string]any{"notes_id": nid}, in.ChangeID+":nid", "-"); err != nil {
			return Contact{}, nil, err
		}
		c.HasNotes, c.Notes = true, in.Notes
	}
	return c, nil, nil
}

func toAnyStrings(in []string) []any {
	out := make([]any, 0, len(in))
	for _, x := range in {
		out = append(out, x)
	}
	return out
}

// checkLinks keeps only links to cards the actor can read, refusing the rest.
func (s *Service) checkLinks(ctx context.Context, a Actor, links []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, id := range links {
		if seen[id] {
			continue
		}
		seen[id] = true
		r, err := s.Records.Get(ctx, a, id)
		if err != nil || str(r.Payload, "type") != typePerson {
			return nil, fmt.Errorf("%w: a linked profile is not available", ErrBad)
		}
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

// writeNotes stores or updates a contact's private notes.
func (s *Service) writeNotes(ctx context.Context, a Actor, contactID, notesID, text, changeID string) (string, error) {
	if notesID == "" {
		res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassPrivate,
			Payload: map[string]any{"type": typeNotes, "contact": contactID, "text": text}, ChangeID: changeID})
		if err != nil {
			return "", err
		}
		return res.Record.ID, nil
	}
	r, err := s.Records.Get(ctx, a, notesID)
	if err != nil {
		return "", err
	}
	_, err = s.Records.Update(ctx, a, notesID, r.Revision, map[string]any{"text": text}, changeID)
	return notesID, err
}

// GetContact returns a contact the actor may read, with their own notes when
// they wrote it.
func (s *Service) GetContact(ctx context.Context, a Actor, id string) (Contact, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Contact{}, err
	}
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return Contact{}, err
	}
	if str(r.Payload, "type") != typeContact {
		return Contact{}, ErrNotFound
	}
	c := contactOf(r)
	if c.Links, err = s.visibleLinks(ctx, a, c.Links); err != nil {
		return Contact{}, err
	}
	if c.Owner == me && c.HasNotes {
		if n, err := s.Records.Get(ctx, a, str(r.Payload, "notes_id")); err == nil {
			c.Notes = str(n.Payload, "text")
		}
	}
	c.HasNotes = c.HasNotes && c.Owner == me // others are not told notes exist
	return c, nil
}

// Contacts lists the contacts the actor may read, by name.
func (s *Service) Contacts(ctx context.Context, a Actor) ([]Contact, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	out := []Contact{}
	for _, r := range recs {
		if str(r.Payload, "type") == typeContact {
			c := contactOf(r)
			c.Links = nil
			if c.Owner == me && c.HasNotes { // the list carries my own notes, so no client has to ask twice
				if n, err := s.Records.Get(ctx, a, str(r.Payload, "notes_id")); err == nil {
					c.Notes = str(n.Payload, "text")
				}
			}
			c.HasNotes = c.HasNotes && c.Owner == me
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name); a != b {
			return a < b
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// EditContact replaces a contact's details. The owner edits with edit_own and
// anyone else with edit_shared, as for every record; only the writer changes
// the notes. Sharing is changed with ShareContact.
func (s *Service) EditContact(ctx context.Context, a Actor, id string, base int, in ContactInput) (Contact, error) {
	if err := in.check(); err != nil {
		return Contact{}, err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Contact{}, err
	}
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return Contact{}, err
	}
	if str(r.Payload, "type") != typeContact {
		return Contact{}, ErrNotFound
	}
	if !in.Confirm {
		if sim, err := s.Similar(ctx, a, in.Name, in.Details, id); err != nil {
			return Contact{}, err
		} else if len(sim) > 0 {
			return Contact{}, ErrDuplicate
		}
	}
	links, err := s.checkLinks(ctx, a, in.Links)
	if err != nil {
		return Contact{}, err
	}
	if in.Member != "" {
		if err := s.checkMember(ctx, a.GroupID, in.Member); err != nil {
			return Contact{}, err
		}
	}
	patch := map[string]any{"name": strings.TrimSpace(in.Name), "nickname": in.Nickname, "organization": in.Organization, "title": in.Title,
		"relationship": in.Relationship, "emergency": in.Emergency, "preferred": in.Preferred, "birthday": in.Birthday,
		"details": s.buildDetails(in.Details), "links": toAnyStrings(links), "member": in.Member}
	if in.Emoji != nil {
		patch["emoji"] = *in.Emoji
	}
	notesID := str(r.Payload, "notes_id")
	if r.OwnerID == me && in.Notes != "" || (r.OwnerID == me && notesID != "") {
		nid, err := s.writeNotes(ctx, a, id, notesID, in.Notes, in.ChangeID+":notes")
		if err != nil {
			return Contact{}, err
		}
		patch["notes_id"] = nid
	}
	if _, err := s.Records.Update(ctx, a, id, base, patch, in.ChangeID); err != nil {
		return Contact{}, err
	}
	return s.GetContact(ctx, a, id)
}

// ShareContact sets who reads a contact: nobody else, everyone, or chosen
// people. Only the writer, or someone with the share grant, may. The writer's
// private notes are never shared.
func (s *Service) ShareContact(ctx context.Context, a Actor, id string, aud policy.Audience) (Contact, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Contact{}, err
	}
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || str(r.Payload, "type") != typeContact {
		return Contact{}, ErrNotFound
	}
	if r.OwnerID != me {
		if err := s.needShare(ctx, a); err != nil {
			return Contact{}, err
		}
	}
	if aud.Kind == policy.AudiencePrivate {
		return Contact{}, fmt.Errorf("%w: to stop sharing, delete the contact or choose specific people", ErrBad)
	}
	if err := s.Records.ReplaceAudience(ctx, a.GroupID, id, aud); err != nil {
		return Contact{}, err
	}
	return s.GetContact(ctx, a, id)
}

// DeleteContact moves a contact (and its notes) to the recycle bin.
func (s *Service) DeleteContact(ctx context.Context, a Actor, id string) error {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || str(r.Payload, "type") != typeContact {
		return ErrNotFound
	}
	if err := s.Records.Delete(ctx, a, id); err != nil {
		return err
	}
	if n := str(r.Payload, "notes_id"); n != "" {
		_ = s.Records.Delete(ctx, a, n) // the writer's own; a failure leaves it unreachable anyway
	}
	return nil
}
