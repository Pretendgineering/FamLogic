// Package profiles keeps what a family knows about each person: a profile card
// and sections of details, for people with accounts and without (a baby, a
// grandparent who never signs in). Spec 06AP.
//
// Every profile is a record in the common record store. The card holds the
// basics (name, birthday, icon). Each section (contact details, health, sizes,
// a gift ideas list) is its own record with its own audience, which is how a
// field-level permission is kept: a person sees a section only when its
// audience includes them, whatever their role. Health sections are stored
// sealed under the sensitive class. A gift ideas list is never readable by its
// subject, not even a Group Admin.
package profiles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Family is the record family and the permission area.
const Family = "profiles"

// Record types inside the family.
const (
	typePerson  = "person"
	typeSection = "section"
)

// Section kinds (06AP). Custom sections carry a title of the person's choosing.
const (
	KindContact  = "contact"  // phones, emails, addresses
	KindFamily   = "family"   // relationships, guardians, emergency contacts
	KindHealth   = "health"   // allergies, conditions, medicines, care instructions
	KindSchool   = "school"   // school, teachers, schedule, transport
	KindLikes    = "likes"    // foods, interests, dislikes, comfort items
	KindRoutines = "routines" // bedtime, dietary, special instructions
	KindSizes    = "sizes"    // clothing and shoe sizes, with a last-updated time
	KindGifts    = "gifts"    // gift ideas, hidden from the subject
	KindCustom   = "custom"

	// Kinds for pets (06AQ).
	KindIdentity = "identity" // breed, sex, microchip, adoption date
	KindFeeding  = "feeding"  // diet, portions, walks, instructions
	KindVet      = "vet"      // vet, vaccinations, insurance (sealed)
)

var kinds = map[string]bool{KindContact: true, KindFamily: true, KindHealth: true, KindSchool: true, KindLikes: true,
	KindRoutines: true, KindSizes: true, KindGifts: true, KindCustom: true, KindIdentity: true, KindFeeding: true, KindVet: true}

// Errors, safe to show.
var (
	ErrBad        = errors.New("that profile is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Person is a profile card as its reader sees it.
type Person struct {
	ID            string
	Revision      int
	Name          string
	PreferredName string
	Pronouns      string
	Birthday      string // 2006-01-02, or --01-02 when the year is not known
	Emoji         string
	Color         string // #rrggbb or empty
	Member        string // membership id once an account is linked, else empty
	Species       string // empty for a person; set for a pet (06AQ)
	Memorial      bool   // a pet remembered: history kept, care stopped
	Photo         string // stored file id of the cropped photo, or empty
	PhotoRev      int    // goes up with each new photo, so clients fetch it once
	Mine          bool   // this card is the reader's own
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Field is one detail in a section. UpdatedAt is when its value last changed.
type Field struct {
	ID        string
	Label     string
	Value     string
	UpdatedAt string
}

// Section is one block of details about a person.
type Section struct {
	ID        string
	Person    string
	Revision  int
	Kind      string
	Title     string
	Fields    []Field
	Audience  policy.Audience
	Sensitive bool
	Owner     string // membership id of whoever made it
	UpdatedAt time.Time
}

// Detail is a card with the sections its reader may see.
type Detail struct {
	Person   Person
	Sections []Section
}

// Service stores and changes profiles.
type Service struct {
	DB      *sql.DB
	Records *records.Service
	Allow   records.Authorize
	Now     func() time.Time
	// Notify and Settings turn on size reminders; nil leaves them off.
	Notify   Notifier
	Settings SettingsReader
	// Files keeps card photos; nil leaves photos off.
	Files PhotoFiles
	// Events puts a vet visit's next appointment on a calendar; nil leaves that off.
	Events EventMaker
}

// Actor is who is acting, in one group.
type Actor = records.Actor

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) membership(ctx context.Context, a Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func validText(s string, max int) bool {
	return utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}

func validBirthday(s string) bool {
	if s == "" {
		return true
	}
	if strings.HasPrefix(s, "--") {
		_, err := time.Parse("2006-01-02", "2000-"+s[2:])
		return err == nil
	}
	t, err := time.Parse("2006-01-02", s)
	return err == nil && t.Year() >= 1850
}

func validColor(s string) bool {
	if s == "" {
		return true
	}
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, c := range s[1:] {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

// CardInput is the basics of a card. Used by Create and, with pointers, Edit.
type CardInput struct {
	Name          string
	PreferredName string
	Pronouns      string
	Birthday      string
	Emoji         string
	Color         string
	Species       string // a pet's species; empty for a person
}

func (in CardInput) check() error {
	if n := strings.TrimSpace(in.Name); n == "" || !validText(n, 100) {
		return fmt.Errorf("%w: give a name of up to 100 characters", ErrBad)
	}
	return in.checkRest()
}

func (in CardInput) checkRest() error {
	switch {
	case !validText(in.PreferredName, 100):
		return fmt.Errorf("%w: a preferred name is up to 100 characters", ErrBad)
	case !validText(in.Pronouns, 60):
		return fmt.Errorf("%w: pronouns are up to 60 characters", ErrBad)
	case !validBirthday(in.Birthday):
		return fmt.Errorf("%w: a birthday looks like 2016-04-09, or --04-09 without the year", ErrBad)
	case !validText(in.Emoji, 16):
		return fmt.Errorf("%w: an icon is one emoji", ErrBad)
	case !validText(in.Species, 40):
		return fmt.Errorf("%w: a species is up to 40 characters", ErrBad)
	case !validColor(in.Color):
		return fmt.Errorf("%w: a colour looks like #3366aa", ErrBad)
	}
	return nil
}

// CreateInput is a new card. Member links an account at once; leave it empty for
// someone without one.
type CreateInput struct {
	CardInput
	Member   string
	ChangeID string
}

// Create makes a profile card for someone. Writing your own needs edit_own;
// writing anyone else's needs edit_shared and creating in the shared place.
// A person has at most one card.
func (s *Service) Create(ctx context.Context, a Actor, in CreateInput) (Person, error) {
	if err := in.check(); err != nil {
		return Person{}, err
	}
	if in.ChangeID == "" {
		return Person{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Person{}, err
	}
	grant := "create_shared"
	if in.Member != "" {
		if err := s.checkMember(ctx, a.GroupID, in.Member); err != nil {
			return Person{}, err
		}
		if taken, err := s.cardOf(ctx, a.GroupID, in.Member); err != nil {
			return Person{}, err
		} else if taken != "" {
			return Person{}, fmt.Errorf("%w: that person already has a profile", ErrBad)
		}
		if in.Member == me {
			grant = "edit_own"
		}
	}
	if grant == "create_shared" && in.Member != "" {
		if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, "edit_shared"); err != nil {
			return Person{}, err
		} else if !ok {
			return Person{}, ErrNotAllowed
		}
	}
	res, err := s.Records.CreateGranted(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassShared,
		Audience: policy.Audience{Kind: policy.AudienceEveryone},
		Payload: map[string]any{"type": typePerson, "name": strings.TrimSpace(in.Name), "preferred_name": in.PreferredName,
			"pronouns": in.Pronouns, "birthday": in.Birthday, "emoji": in.Emoji, "color": in.Color, "member": in.Member, "species": strings.TrimSpace(in.Species), "memorial": false},
		ChangeID: in.ChangeID}, grant)
	if err != nil {
		return Person{}, err
	}
	return personOf(res.Record, me), nil
}

// checkMember confirms a membership belongs to the group and is still in it.
func (s *Service) checkMember(ctx context.Context, group, member string) error {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, member, group).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: that person is not in this group", ErrBad)
	}
	return nil
}

// cardOf returns the id of the card linked to a membership, or "".
func (s *Service) cardOf(ctx context.Context, group, member string) (string, error) {
	all, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return "", err
	}
	for _, r := range all {
		if str(r.Payload, "type") == typePerson && str(r.Payload, "member") == member {
			return r.ID, nil
		}
	}
	return "", nil
}

func str(p map[string]any, k string) string {
	v, _ := p[k].(string)
	return v
}

func personOf(r records.Record, me string) Person {
	m := str(r.Payload, "member")
	return Person{ID: r.ID, Revision: r.Revision, Name: str(r.Payload, "name"), PreferredName: str(r.Payload, "preferred_name"),
		Pronouns: str(r.Payload, "pronouns"), Birthday: str(r.Payload, "birthday"), Emoji: str(r.Payload, "emoji"),
		Color: str(r.Payload, "color"), Member: m, Species: str(r.Payload, "species"), Memorial: r.Payload["memorial"] == true, Photo: str(r.Payload, "photo"), PhotoRev: int(num(r.Payload, "photo_rev")), Mine: m != "" && m == me, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func sectionOf(r records.Record) Section {
	sec := Section{ID: r.ID, Person: str(r.Payload, "person"), Revision: r.Revision, Kind: str(r.Payload, "kind"), Title: str(r.Payload, "title"),
		Audience: r.Audience, Sensitive: r.Class == records.ClassSensitive, Owner: r.OwnerID, UpdatedAt: r.UpdatedAt, Fields: []Field{}}
	raw, _ := r.Payload["fields"].([]any)
	for _, x := range raw {
		m, _ := x.(map[string]any)
		sec.Fields = append(sec.Fields, Field{ID: str(m, "id"), Label: str(m, "label"), Value: str(m, "value"), UpdatedAt: str(m, "updated_at")})
	}
	return sec
}

// List returns the cards the actor may read, by name.
func (s *Service) List(ctx context.Context, a Actor) ([]Person, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil, err
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	var out []Person
	for _, r := range recs {
		if str(r.Payload, "type") == typePerson {
			out = append(out, personOf(r, me))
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

// Get returns one card with the sections the actor may read. A section they may
// not read is not mentioned.
func (s *Service) Get(ctx context.Context, a Actor, id string) (Detail, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Detail{}, err
	}
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return Detail{}, err
	}
	if r.Family != Family || str(r.Payload, "type") != typePerson {
		return Detail{}, ErrNotFound
	}
	d := Detail{Person: personOf(r, me), Sections: []Section{}}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return Detail{}, err
	}
	for _, x := range recs {
		if str(x.Payload, "type") == typeSection && str(x.Payload, "person") == id {
			d.Sections = append(d.Sections, sectionOf(x))
		}
	}
	sort.Slice(d.Sections, func(i, j int) bool { return d.Sections[i].ID < d.Sections[j].ID })
	return d, nil
}

// canEdit says whether the actor may change this card and its sections: the
// person themself with edit_own, anyone else with edit_shared.
func (s *Service) canEdit(ctx context.Context, a Actor, me string, p Person) error {
	action := "edit_shared"
	if p.Member != "" && p.Member == me {
		action = "edit_own"
	}
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, action)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotAllowed
	}
	return nil
}

func (s *Service) card(ctx context.Context, a Actor, id string) (Person, string, error) {
	me, err := s.membership(ctx, a)
	if err != nil {
		return Person{}, "", err
	}
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return Person{}, "", err
	}
	if str(r.Payload, "type") != typePerson {
		return Person{}, "", ErrNotFound
	}
	return personOf(r, me), me, nil
}

// EditInput names what changes on a card; nil leaves a field alone.
type EditInput struct {
	Name, PreferredName, Pronouns, Birthday, Emoji, Color, Species *string
}

// Edit changes a card. A stale base revision is merged with newer changes.
func (s *Service) Edit(ctx context.Context, a Actor, id string, base int, in EditInput, changeID string) (Person, error) {
	p, me, err := s.card(ctx, a, id)
	if err != nil {
		return Person{}, err
	}
	if err := s.canEdit(ctx, a, me, p); err != nil {
		return Person{}, err
	}
	merged := CardInput{Name: p.Name, PreferredName: p.PreferredName, Pronouns: p.Pronouns, Birthday: p.Birthday, Emoji: p.Emoji, Color: p.Color, Species: p.Species}
	patch := map[string]any{}
	set := func(dst *string, v *string, key string) {
		if v != nil {
			*dst = *v
			patch[key] = *v
		}
	}
	if in.Name != nil {
		t := strings.TrimSpace(*in.Name)
		in.Name = &t
	}
	set(&merged.Name, in.Name, "name")
	set(&merged.PreferredName, in.PreferredName, "preferred_name")
	set(&merged.Pronouns, in.Pronouns, "pronouns")
	set(&merged.Birthday, in.Birthday, "birthday")
	set(&merged.Emoji, in.Emoji, "emoji")
	set(&merged.Color, in.Color, "color")
	set(&merged.Species, in.Species, "species")
	if err := merged.check(); err != nil {
		return Person{}, err
	}
	if len(patch) == 0 {
		return p, nil
	}
	res, err := s.Records.UpdateGranted(ctx, a, id, base, patch, changeID, "-")
	if err != nil {
		return Person{}, err
	}
	return personOf(res.Record, me), nil
}

// Link connects an account to a card that has none, or takes it off with an
// empty membership. The card and everything in its sections stay as they are.
// A person cannot be linked to a card whose gift ideas list they made, and is
// taken out of that list's audience, so linking never shows them a list.
func (s *Service) Link(ctx context.Context, a Actor, id string, base int, member string, changeID string) (Person, error) {
	p, me, err := s.card(ctx, a, id)
	if err != nil {
		return Person{}, err
	}
	if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, "edit_shared"); err != nil {
		return Person{}, err
	} else if !ok {
		return Person{}, ErrNotAllowed
	}
	if member != "" {
		if err := s.checkMember(ctx, a.GroupID, member); err != nil {
			return Person{}, err
		}
		if taken, err := s.cardOf(ctx, a.GroupID, member); err != nil {
			return Person{}, err
		} else if taken != "" && taken != id {
			return Person{}, fmt.Errorf("%w: that person already has a profile", ErrBad)
		}
		all, err := s.Records.ListUnfiltered(ctx, a.GroupID, Family)
		if err != nil {
			return Person{}, err
		}
		for _, r := range all {
			if str(r.Payload, "type") == typeSection && str(r.Payload, "person") == id && str(r.Payload, "kind") == KindGifts && r.OwnerID == member {
				return Person{}, fmt.Errorf("%w: that person made this card's gift ideas list; they cannot also be its subject", ErrBad)
			}
		}
		for _, r := range all {
			if str(r.Payload, "type") != typeSection || str(r.Payload, "person") != id || str(r.Payload, "kind") != KindGifts {
				continue
			}
			var keep []string
			for _, x := range r.Audience.IDs {
				if x != member {
					keep = append(keep, x)
				}
			}
			if len(keep) != len(r.Audience.IDs) {
				if len(keep) == 0 {
					keep = []string{r.OwnerID}
				}
				if err := s.Records.ReplaceAudience(ctx, a.GroupID, r.ID, policy.Audience{Kind: policy.AudienceSelected, IDs: keep}); err != nil {
					return Person{}, err
				}
			}
		}
	}
	if p.Member == member {
		return p, nil
	}
	res, err := s.Records.UpdateGranted(ctx, a, id, base, map[string]any{"member": member}, changeID, "-")
	if err != nil {
		return Person{}, err
	}
	return personOf(res.Record, me), nil
}

// Delete moves a card to the recycle bin. Its sections stay with it and come
// back when it does.
func (s *Service) Delete(ctx context.Context, a Actor, id string) error {
	if _, _, err := s.card(ctx, a, id); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}

// Restore brings a deleted card back.
func (s *Service) Restore(ctx context.Context, a Actor, id string) error {
	return s.Records.Restore(ctx, a, id)
}

// FieldInput is one detail the person typed. An existing field keeps its id so
// that its last-updated time only moves when its value does.
type FieldInput struct {
	ID    string
	Label string
	Value string
}

// SectionInput is a new section.
type SectionInput struct {
	Kind     string
	Title    string
	Fields   []FieldInput
	Audience *policy.Audience // nil takes the kind's default
	ChangeID string
}

func checkFields(in []FieldInput) error {
	if len(in) > 60 {
		return fmt.Errorf("%w: a section holds up to 60 details", ErrBad)
	}
	seen := map[string]bool{}
	for _, f := range in {
		if strings.TrimSpace(f.Label) == "" || !validText(f.Label, 80) || !validText(f.Value, 2000) {
			return fmt.Errorf("%w: every detail needs a label of up to 80 characters and a value of up to 2000", ErrBad)
		}
		if f.ID != "" {
			if seen[f.ID] {
				return fmt.Errorf("%w: a detail is listed twice", ErrBad)
			}
			seen[f.ID] = true
		}
	}
	return nil
}

// buildFields makes the stored fields. A detail whose id and value match the
// old one keeps its time; a changed or new one is stamped now.
func (s *Service) buildFields(old []Field, in []FieldInput) ([]any, error) {
	prev := map[string]Field{}
	for _, f := range old {
		prev[f.ID] = f
	}
	now := s.now().Format(time.RFC3339)
	out := make([]any, 0, len(in))
	for _, f := range in {
		id, at := f.ID, now
		if id != "" {
			o, ok := prev[id]
			if !ok {
				return nil, fmt.Errorf("%w: unknown detail %q", ErrBad, id)
			}
			if o.Value == f.Value && o.Label == strings.TrimSpace(f.Label) {
				at = o.UpdatedAt
			}
		} else {
			id = ids.New("pf", s.now())
		}
		out = append(out, map[string]any{"id": id, "label": strings.TrimSpace(f.Label), "value": f.Value, "updated_at": at})
	}
	return out, nil
}

// eligible lists the memberships that can be in an audience now.
func (s *Service) eligible(ctx context.Context, group string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND removed_at IS NULL
		AND NOT (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?))`, group, s.now().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// managers lists the members who may change anyone's card.
func (s *Service) managers(ctx context.Context, group string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, account_id FROM memberships WHERE group_id = ? AND removed_at IS NULL`, group)
	if err != nil {
		return nil, err
	}
	type pair struct{ id, acc string }
	var all []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.id, &p.acc); err != nil {
			rows.Close()
			return nil, err
		}
		all = append(all, p)
	}
	rows.Close()
	var out []string
	for _, p := range all {
		if ok, err := s.Allow(ctx, p.acc, group, Family, "edit_shared"); err != nil {
			return nil, err
		} else if ok {
			out = append(out, p.id)
		}
	}
	return out, nil
}

func uniqSorted(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range in {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	sort.Strings(out)
	return out
}

func without(in []string, drop string) []string {
	var out []string
	for _, x := range in {
		if x != drop {
			out = append(out, x)
		}
	}
	return out
}

// defaultAudience is who reads a new section when the writer does not choose.
// Most sections are for everyone in the group. Health is for the person, those
// who may change anyone's card, and the writer. A gift ideas list is for every
// eligible member except its subject.
func (s *Service) defaultAudience(ctx context.Context, a Actor, kind string, p Person, me string) (policy.Audience, error) {
	switch kind {
	case KindHealth, KindVet:
		mgr, err := s.managers(ctx, a.GroupID)
		if err != nil {
			return policy.Audience{}, err
		}
		el, err := s.eligible(ctx, a.GroupID)
		if err != nil {
			return policy.Audience{}, err
		}
		want := map[string]bool{}
		for _, e := range el {
			want[e] = true
		}
		var ids []string
		for _, x := range append(mgr, p.Member, me) {
			if want[x] {
				ids = append(ids, x)
			}
		}
		return policy.Audience{Kind: policy.AudienceSelected, IDs: uniqSorted(ids)}, nil
	case KindGifts:
		el, err := s.eligible(ctx, a.GroupID)
		if err != nil {
			return policy.Audience{}, err
		}
		return policy.Audience{Kind: policy.AudienceSelected, IDs: uniqSorted(without(el, p.Member))}, nil
	}
	return policy.Audience{Kind: policy.AudienceEveryone}, nil
}

// checkAudience applies what no one may override: the subject never reads their
// own gift ideas list, and a section is never private by accident.
func checkAudience(kind string, p Person, aud policy.Audience) error {
	if aud.Kind == policy.AudiencePrivate {
		return fmt.Errorf("%w: choose who can see this section", ErrBad)
	}
	if kind == KindGifts {
		if aud.Kind == policy.AudienceEveryone {
			return fmt.Errorf("%w: a gift ideas list is never shown to the person it is about", ErrBad)
		}
		for _, x := range aud.IDs {
			if p.Member != "" && x == p.Member {
				return fmt.Errorf("%w: a gift ideas list is never shown to the person it is about", ErrBad)
			}
		}
	}
	return nil
}

// AddSection adds a section to a card. A gift ideas list cannot be written by
// the person it is about.
func (s *Service) AddSection(ctx context.Context, a Actor, personID string, in SectionInput) (Section, error) {
	if in.ChangeID == "" {
		return Section{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	if !kinds[in.Kind] {
		return Section{}, fmt.Errorf("%w: unknown section kind %q", ErrBad, in.Kind)
	}
	title := strings.TrimSpace(in.Title)
	if (in.Kind == KindCustom && title == "") || !validText(title, 80) {
		return Section{}, fmt.Errorf("%w: a custom section needs a title of up to 80 characters", ErrBad)
	}
	if err := checkFields(in.Fields); err != nil {
		return Section{}, err
	}
	for _, f := range in.Fields {
		if f.ID != "" {
			return Section{}, fmt.Errorf("%w: new details have no id", ErrBad)
		}
	}
	p, me, err := s.card(ctx, a, personID)
	if err != nil {
		return Section{}, err
	}
	if err := s.canEdit(ctx, a, me, p); err != nil {
		return Section{}, err
	}
	if in.Kind == KindGifts && p.Member != "" && p.Member == me {
		return Section{}, ErrNotAllowed
	}
	aud := policy.Audience{}
	if in.Audience != nil {
		aud = *in.Audience
	} else if aud, err = s.defaultAudience(ctx, a, in.Kind, p, me); err != nil {
		return Section{}, err
	}
	if err := checkAudience(in.Kind, p, aud); err != nil {
		return Section{}, err
	}
	fields, err := s.buildFields(nil, in.Fields)
	if err != nil {
		return Section{}, err
	}
	class := records.ClassShared
	if in.Kind == KindHealth || in.Kind == KindVet {
		class = records.ClassSensitive
	}
	res, err := s.Records.CreateGranted(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: class, Audience: aud,
		Payload:  map[string]any{"type": typeSection, "person": personID, "kind": in.Kind, "title": title, "fields": fields},
		ChangeID: in.ChangeID}, "-")
	if err != nil {
		return Section{}, err
	}
	return sectionOf(res.Record), nil
}

// section loads a section the actor may read, with the card it belongs to.
func (s *Service) section(ctx context.Context, a Actor, id string) (Section, Person, string, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return Section{}, Person{}, "", err
	}
	if str(r.Payload, "type") != typeSection {
		return Section{}, Person{}, "", ErrNotFound
	}
	sec := sectionOf(r)
	// The card is always everyone's, but a deleted card hides its sections.
	p, me, err := s.card(ctx, a, sec.Person)
	if err != nil {
		return Section{}, Person{}, "", err
	}
	return sec, p, me, nil
}

// SectionEdit names what changes in a section; nil leaves it alone. Fields
// replaces the whole list.
type SectionEdit struct {
	Title  *string
	Fields *[]FieldInput
}

// EditSection changes a section. A detail keeps its last-updated time unless
// its value changes.
func (s *Service) EditSection(ctx context.Context, a Actor, id string, base int, in SectionEdit, changeID string) (Section, error) {
	sec, p, me, err := s.section(ctx, a, id)
	if err != nil {
		return Section{}, err
	}
	if err := s.canEdit(ctx, a, me, p); err != nil {
		return Section{}, err
	}
	patch := map[string]any{}
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if (sec.Kind == KindCustom && t == "") || !validText(t, 80) {
			return Section{}, fmt.Errorf("%w: a custom section needs a title of up to 80 characters", ErrBad)
		}
		patch["title"] = t
	}
	if in.Fields != nil {
		if err := checkFields(*in.Fields); err != nil {
			return Section{}, err
		}
		f, err := s.buildFields(sec.Fields, *in.Fields)
		if err != nil {
			return Section{}, err
		}
		patch["fields"] = f
	}
	if len(patch) == 0 {
		return sec, nil
	}
	res, err := s.Records.UpdateGranted(ctx, a, id, base, patch, changeID, "-")
	if err != nil {
		return Section{}, err
	}
	return sectionOf(res.Record), nil
}

// SetAudience changes who reads a section. It needs the right to change the
// card and either the share grant or having written the section. A gift ideas
// list can never include its subject.
func (s *Service) SetAudience(ctx context.Context, a Actor, id string, aud policy.Audience) (Section, error) {
	sec, p, me, err := s.section(ctx, a, id)
	if err != nil {
		return Section{}, err
	}
	if err := s.canEdit(ctx, a, me, p); err != nil {
		return Section{}, err
	}
	if sec.Owner != me {
		if ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, "share"); err != nil {
			return Section{}, err
		} else if !ok {
			return Section{}, ErrNotAllowed
		}
	}
	if err := checkAudience(sec.Kind, p, aud); err != nil {
		return Section{}, err
	}
	if err := s.Records.ReplaceAudience(ctx, a.GroupID, id, aud); err != nil {
		return Section{}, err
	}
	sec.Audience = aud
	return sec, nil
}

// DeleteSection moves a section to the recycle bin.
func (s *Service) DeleteSection(ctx context.Context, a Actor, id string) error {
	_, p, me, err := s.section(ctx, a, id)
	if err != nil {
		return err
	}
	if err := s.canEdit(ctx, a, me, p); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}

// ScreenPeople lists the family cards a shared screen may show: cards shared
// with the whole group, and only the name, emoji, colour and whether it is a
// pet or a remembered pet. Birthday, pronouns, account link and photo stay off
// the wall. It runs with no account, so the caller must already have checked
// that the screen may show family members.
func (s *Service) ScreenPeople(ctx context.Context, groupID string) ([]Person, error) {
	recs, err := s.Records.ListUnfiltered(ctx, groupID, Family)
	if err != nil {
		return nil, err
	}
	var out []Person
	for _, r := range recs {
		if str(r.Payload, "type") != typePerson || r.Class == records.ClassPrivate || r.Audience.Kind != policy.AudienceEveryone {
			continue
		}
		p := personOf(r, "")
		out = append(out, Person{ID: p.ID, Name: p.Name, PreferredName: p.PreferredName, Emoji: p.Emoji, Color: p.Color, Species: p.Species, Memorial: p.Memorial})
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := strings.ToLower(out[i].Name), strings.ToLower(out[j].Name); a != b {
			return a < b
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}
