package profiles

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// CareCardPrefix starts every Care Card secret, so a leaked one is recognisable.
const CareCardPrefix = "cc_"

// MaxCardLife is the longest a Care Card can last. Every card expires.
const MaxCardLife = 90 * 24 * time.Hour

// ErrGone is what a recipient gets for a card that is unknown, expired or
// revoked: all three look the same, so nothing is learned about the profile.
var ErrGone = errors.New("this care card is not available")

// Pick names the details of one section to include.
type Pick struct {
	Section string   `json:"section"`
	Fields  []string `json:"fields"`
}

// CareCard is a card as the people who manage it see it. The secret is not in it.
type CareCard struct {
	ID         string
	ProfileID  string
	Recipient  string
	Template   string
	Picks      []Pick
	AllowPrint bool
	CreatedBy  string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	RevokedAt  time.Time // zero while live
	Opened     int       // how many times it was opened
	LastOpened time.Time
}

// Live reports whether the card still opens.
func (c CareCard) Live(now time.Time) bool { return c.RevokedAt.IsZero() && now.Before(c.ExpiresAt) }

// CareInput is a new card.
type CareInput struct {
	Recipient  string
	Template   string
	Picks      []Pick
	ExpiresAt  time.Time
	AllowPrint bool
}

// CareView is what the recipient (or the preview) shows.
type CareView struct {
	Name       string
	Recipient  string
	ExpiresAt  time.Time
	AllowPrint bool
	Sections   []CareSection
	// Hidden counts chosen sections a manager's preview leaves out because that manager may not
	// read them. The recipient's own view is never trimmed, so it is always zero there.
	Hidden int
}

// CareSection is one block of chosen details.
type CareSection struct {
	Kind   string
	Title  string
	Fields []CareField
}

// CareField is one chosen detail.
type CareField struct{ Label, Value string }

func hashSecret(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func (s *Service) needShare(ctx context.Context, a Actor) error {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, "share")
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotAllowed
	}
	return nil
}

// CreateCareCard makes a card for a named recipient and returns its secret,
// which is never available again. The person must be allowed to share, can only
// pick details they can read themselves, and can never pick gift ideas.
func (s *Service) CreateCareCard(ctx context.Context, a Actor, profileID string, in CareInput) (CareCard, string, error) {
	if err := s.needShare(ctx, a); err != nil {
		return CareCard{}, "", err
	}
	rec := strings.TrimSpace(in.Recipient)
	now := s.now()
	switch {
	case rec == "" || !validText(rec, 80):
		return CareCard{}, "", fmt.Errorf("%w: name who the card is for, up to 80 characters", ErrBad)
	case !validText(in.Template, 40):
		return CareCard{}, "", fmt.Errorf("%w: unknown template", ErrBad)
	case !in.ExpiresAt.After(now):
		return CareCard{}, "", fmt.Errorf("%w: choose a time in the future for the card to expire", ErrBad)
	case in.ExpiresAt.After(now.Add(MaxCardLife)):
		return CareCard{}, "", fmt.Errorf("%w: a care card lasts at most 90 days", ErrBad)
	case len(in.Picks) == 0:
		return CareCard{}, "", fmt.Errorf("%w: choose at least one detail to include", ErrBad)
	}
	d, err := s.Get(ctx, a, profileID)
	if err != nil {
		return CareCard{}, "", err
	}
	byID := map[string]Section{}
	for _, sec := range d.Sections {
		byID[sec.ID] = sec
	}
	total := 0
	seen := map[string]bool{}
	var clean []Pick
	for _, p := range in.Picks {
		sec, ok := byID[p.Section]
		if !ok || sec.Kind == KindGifts || seen[p.Section] {
			return CareCard{}, "", fmt.Errorf("%w: a chosen section is not available to share", ErrBad)
		}
		seen[p.Section] = true
		have := map[string]bool{}
		for _, f := range sec.Fields {
			have[f.ID] = true
		}
		var keep []string
		for _, f := range p.Fields {
			if !have[f] {
				return CareCard{}, "", fmt.Errorf("%w: a chosen detail is not available to share", ErrBad)
			}
			keep = append(keep, f)
		}
		if len(keep) == 0 {
			continue
		}
		total += len(keep)
		clean = append(clean, Pick{Section: p.Section, Fields: keep})
	}
	if total == 0 || total > 200 {
		return CareCard{}, "", fmt.Errorf("%w: choose between 1 and 200 details", ErrBad)
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return CareCard{}, "", err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return CareCard{}, "", err
	}
	token := CareCardPrefix + base64.RawURLEncoding.EncodeToString(raw)
	sel, _ := json.Marshal(clean)
	pr := 0
	if in.AllowPrint {
		pr = 1
	}
	c := CareCard{ID: ids.New("ccd", now), ProfileID: profileID, Recipient: rec, Template: in.Template, Picks: clean, AllowPrint: in.AllowPrint,
		CreatedBy: me, CreatedAt: now, ExpiresAt: in.ExpiresAt.UTC()}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO care_cards (id, group_id, profile_id, recipient, template, selection, allow_print, token_hash, created_by, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.ID, a.GroupID, profileID, rec, in.Template, string(sel), pr, hashSecret(token), me,
		now.Format(time.RFC3339Nano), c.ExpiresAt.Format(time.RFC3339Nano)); err != nil {
		return CareCard{}, "", err
	}
	return c, token, nil
}

const careCols = `c.id, c.profile_id, c.recipient, c.template, c.selection, c.allow_print, c.created_by, c.created_at, c.expires_at, c.revoked_at,
	(SELECT COUNT(*) FROM care_card_access x WHERE x.card_id = c.id), (SELECT MAX(at) FROM care_card_access x WHERE x.card_id = c.id)`

func scanCard(sc interface{ Scan(...any) error }) (CareCard, error) {
	var c CareCard
	var sel, created, expires string
	var revoked, last sql.NullString
	var pr int
	if err := sc.Scan(&c.ID, &c.ProfileID, &c.Recipient, &c.Template, &sel, &pr, &c.CreatedBy, &created, &expires, &revoked, &c.Opened, &last); err != nil {
		return CareCard{}, err
	}
	_ = json.Unmarshal([]byte(sel), &c.Picks)
	c.AllowPrint = pr == 1
	c.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	c.ExpiresAt, _ = time.Parse(time.RFC3339Nano, expires)
	if revoked.Valid {
		c.RevokedAt, _ = time.Parse(time.RFC3339Nano, revoked.String)
	}
	if last.Valid {
		c.LastOpened, _ = time.Parse(time.RFC3339Nano, last.String)
	}
	return c, nil
}

// CareCards lists the cards made for a profile, newest first, for someone who
// may share it.
func (s *Service) CareCards(ctx context.Context, a Actor, profileID string) ([]CareCard, error) {
	if err := s.needShare(ctx, a); err != nil {
		return nil, err
	}
	if _, _, err := s.card(ctx, a, profileID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+careCols+` FROM care_cards c WHERE c.group_id = ? AND c.profile_id = ? ORDER BY c.created_at DESC, c.id DESC`, a.GroupID, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CareCard{}
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) loadCard(ctx context.Context, a Actor, id string) (CareCard, error) {
	if err := s.needShare(ctx, a); err != nil {
		return CareCard{}, err
	}
	c, err := scanCard(s.DB.QueryRowContext(ctx, `SELECT `+careCols+` FROM care_cards c WHERE c.id = ? AND c.group_id = ?`, id, a.GroupID))
	if errors.Is(err, sql.ErrNoRows) {
		return CareCard{}, ErrNotFound
	}
	return c, err
}

// RevokeCareCard stops a card working at once. Revoking twice is fine.
func (s *Service) RevokeCareCard(ctx context.Context, a Actor, id string) (CareCard, error) {
	c, err := s.loadCard(ctx, a, id)
	if err != nil {
		return CareCard{}, err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return CareCard{}, err
	}
	if c.RevokedAt.IsZero() {
		now := s.now()
		if _, err := s.DB.ExecContext(ctx, `UPDATE care_cards SET revoked_at = ?, revoked_by = ? WHERE id = ? AND revoked_at IS NULL`, now.Format(time.RFC3339Nano), me, id); err != nil {
			return CareCard{}, err
		}
		c.RevokedAt = now
	}
	return c, nil
}

// CareCardAccess lists when a card was opened, newest first.
func (s *Service) CareCardAccess(ctx context.Context, a Actor, id string) ([]time.Time, error) {
	if _, err := s.loadCard(ctx, a, id); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT at FROM care_card_access WHERE card_id = ? ORDER BY at DESC, id DESC LIMIT 500`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []time.Time{}
	for rows.Next() {
		var at string
		if err := rows.Scan(&at); err != nil {
			return nil, err
		}
		t, _ := time.Parse(time.RFC3339Nano, at)
		out = append(out, t)
	}
	return out, rows.Err()
}

// view builds what a card shows right now from the profile's own records.
func (s *Service) view(ctx context.Context, group string, c CareCard, readable map[string]bool) (CareView, error) {
	all, err := s.Records.ListUnfiltered(ctx, group, Family)
	if err != nil {
		return CareView{}, err
	}
	secs := map[string]Section{}
	var person *Person
	for _, r := range all {
		switch str(r.Payload, "type") {
		case typePerson:
			if r.ID == c.ProfileID {
				p := personOf(r, "")
				person = &p
			}
		case typeSection:
			if str(r.Payload, "person") == c.ProfileID {
				secs[r.ID] = sectionOf(r)
			}
		}
	}
	if person == nil {
		return CareView{}, ErrGone
	}
	v := CareView{Name: shownNameOf(*person), Recipient: c.Recipient, ExpiresAt: c.ExpiresAt, AllowPrint: c.AllowPrint, Sections: []CareSection{}}
	for _, p := range c.Picks {
		sec, ok := secs[p.Section]
		if !ok || sec.Kind == KindGifts {
			continue
		}
		if readable != nil && !readable[p.Section] {
			v.Hidden++
			continue
		}
		want := map[string]bool{}
		for _, f := range p.Fields {
			want[f] = true
		}
		out := CareSection{Kind: sec.Kind, Title: sec.Title, Fields: []CareField{}}
		for _, f := range sec.Fields {
			if want[f.ID] {
				out.Fields = append(out.Fields, CareField{Label: f.Label, Value: f.Value})
			}
		}
		if len(out.Fields) > 0 {
			v.Sections = append(v.Sections, out)
		}
	}
	return v, nil
}

func shownNameOf(p Person) string {
	if p.PreferredName != "" {
		return p.PreferredName
	}
	return p.Name
}

// PreviewCareCard shows a manager exactly what the recipient would see. It is
// not logged as an opening.
func (s *Service) PreviewCareCard(ctx context.Context, a Actor, id string) (CareView, error) {
	c, err := s.loadCard(ctx, a, id)
	if err != nil {
		return CareView{}, err
	}
	// A preview shows what the recipient would see, but only the parts the previewer may read
	// themselves: being allowed to share a card is not a right to read every detail on it, and a
	// Group Admin who is not named on a private section must not learn it from a preview.
	d, err := s.Get(ctx, a, c.ProfileID)
	if err != nil {
		return CareView{}, err
	}
	readable := map[string]bool{}
	for _, sec := range d.Sections {
		readable[sec.ID] = true
	}
	return s.view(ctx, a.GroupID, c, readable)
}

// OpenCareCard is what the recipient's link does. It needs no account. An
// unknown, expired or revoked secret all give ErrGone. Each opening is logged.
func (s *Service) OpenCareCard(ctx context.Context, secret string) (CareView, error) {
	if !strings.HasPrefix(secret, CareCardPrefix) || len(secret) > 100 {
		return CareView{}, ErrGone
	}
	var group string
	c, err := scanCardGroup(s.DB.QueryRowContext(ctx, `SELECT `+careCols+`, c.group_id FROM care_cards c WHERE c.token_hash = ?`, hashSecret(secret)), &group)
	if err != nil {
		return CareView{}, ErrGone
	}
	now := s.now()
	if !c.Live(now) {
		return CareView{}, ErrGone
	}
	v, err := s.view(ctx, group, c, nil)
	if err != nil {
		return CareView{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO care_card_access (id, card_id, at) VALUES (?, ?, ?)`, ids.New("cca", now), c.ID, now.Format(time.RFC3339Nano)); err != nil {
		return CareView{}, err
	}
	return v, nil
}

func scanCardGroup(row *sql.Row, group *string) (CareCard, error) {
	var c CareCard
	var sel, created, expires string
	var revoked, last sql.NullString
	var pr int
	if err := row.Scan(&c.ID, &c.ProfileID, &c.Recipient, &c.Template, &sel, &pr, &c.CreatedBy, &created, &expires, &revoked, &c.Opened, &last, group); err != nil {
		return CareCard{}, err
	}
	_ = json.Unmarshal([]byte(sel), &c.Picks)
	c.AllowPrint = pr == 1
	c.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	c.ExpiresAt, _ = time.Parse(time.RFC3339Nano, expires)
	if revoked.Valid {
		c.RevokedAt, _ = time.Parse(time.RFC3339Nano, revoked.String)
	}
	return c, nil
}
